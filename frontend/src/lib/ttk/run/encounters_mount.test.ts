// @vitest-environment jsdom

import { afterEach, beforeAll, describe, expect, it, vi, type MockInstance } from 'vitest';
import { cleanup, fireEvent, render, within } from '@testing-library/svelte';
import { get } from 'svelte/store';

globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

vi.mock('$lib/go/worker', async () => {
  const { remoteWorker } = await import('../../../../harness/component/go_runtime');
  return { syncWrap: remoteWorker(), syncWorker: undefined };
});

const { bootWorker, loadCorpusBuild } = await import('../../../../harness/component/go_runtime');
const { currentBuild } = await import('$lib/global');
const { workerInstance } = await import('$lib/go/sync_worker');
const types = await import('$lib/types');
const { RunStore } = await import('./store');
const { TtkCore } = await import('./core');
const { localClient } = await import('./client');
const { encounterEditor } = await import('./encounters');
const { pageEncounters } = await import('./page');
const AppTtk = (await import('../AppTtk.svelte')).default;

if (!HTMLDialogElement.prototype.showModal) {
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  HTMLDialogElement.prototype.close = function () {
    this.open = false;
    this.dispatchEvent(new Event('close'));
  };
}

afterEach(cleanup);
const pageErrors: string[] = [];
beforeAll(() => {
  window.addEventListener('error', (e) => pageErrors.push(e.error ? String(e.error) : e.message));
});
afterEach(() => {
  expect(pageErrors.splice(0, pageErrors.length), 'the mounted page threw').toEqual([]);
});

// a small build: every write exports the build and the time-to-kill worker parses it again, which a 2.7 MB build
// makes take seconds
const BUILD = '0280-elementalist-fireball.xml';

let edit: MockInstance<(source: string, action?: string) => Promise<void>>;

beforeAll(async () => {
  await bootWorker(currentBuild);
  await loadCorpusBuild(BUILD);
  vi.spyOn(workerInstance, 'Tick').mockResolvedValue(undefined);
  edit = vi.spyOn(workerInstance, 'Edit');
}, 120_000);

const build = () => workerInstance.currentBuild!;
const names = (configSet = 0) => (types.exposition.TtkEncounters(build().EncounterList(configSet)).unwrap() ?? []).map((e) => e.Name);

// the page's own encounter writes against the real build; the time-to-kill worker runs in this process with a stand-in
// engine that fails every run at once, since what is under test is the writes, not the runs
const mount = () => {
  const core = new TtkCore();
  core.useFixtures([]);
  const client = localClient(core);
  const store = new RunStore({
    client: () => client,
    exportBuild: () => Promise.resolve(workerInstance.ExportCode()),
    history: () => Promise.resolve(workerInstance.GetUndoHistory()),
    buildId: () => undefined
  });
  const editor = encounterEditor(() => client, {
    ...pageEncounters,
    tick: (action) => {
      pageEncounters.tick(action);
      store.buildChanged();
    }
  });
  const view = render(AppTtk, { props: { store, editor, release: () => {} } });
  return { view, store };
};

// the encounter strip's cards
const cardKeys = (view: { container: HTMLElement }) => [...view.container.querySelectorAll<HTMLElement>('[data-card]')].map((r) => r.dataset.card);
const cardOf = (view: { container: HTMLElement }, key: string) =>
  [...view.container.querySelectorAll<HTMLElement>('[data-card]')].find((c) => c.dataset.card === key)!;
const menu = async (view: { container: HTMLElement }, key: string, item: string) => {
  await fireEvent.click(cardOf(view, key).querySelector('[data-card-menu]')!);
  await fireEvent.click(within(document.body).getByRole('menuitem', { name: item }));
};

describe('the time-to-kill page writes encounters through the build', () => {
  it('writes nothing on opening, then adds, edits, duplicates, renames, reorders and deletes through Edit, one write each', async () => {
    expect(get(currentBuild), 'the harness publishes the build').toBeDefined();
    const before = types.builds.SerializeBuild(build()).unwrap();
    const { view } = mount();
    await vi.waitFor(() => expect(cardKeys(view)).toEqual(['']));
    await vi.waitFor(() => expect(cardOf(view, '').getAttribute('data-state')).toBe('failed'));
    expect(edit, 'opening the page issues no write').not.toHaveBeenCalled();
    // toEqual walks a serialised build element by element, so compare bytes
    const after = types.builds.SerializeBuild(build()).unwrap();
    expect(Buffer.from(after!).equals(Buffer.from(before!)), 'opening the page changes nothing in the build').toBe(true);

    await fireEvent.click(view.container.querySelector('[data-quick-pick="Tier 16 rare"]')!);
    await vi.waitFor(() => expect(names()).toEqual(['Tier 16 rare']));
    expect(edit).toHaveBeenCalledTimes(1);
    expect(edit).toHaveBeenLastCalledWith('TtkEncounters', 'Added encounter Tier 16 rare');
    await vi.waitFor(() => expect(cardKeys(view)).toEqual(['Tier 16 rare']));

    await fireEvent.click(cardOf(view, 'Tier 16 rare').querySelector('[data-edit-encounter]')!);
    const start = view.container.querySelector<HTMLElement>('[data-drawer] [data-start]')!;
    await fireEvent.click(within(start).getByText('Warm'));
    await vi.waitFor(() => expect(types.exposition.TtkEncounters(build().EncounterList(0)).unwrap()?.[0].Settings.Start).toBe('warm'));
    expect(edit).toHaveBeenLastCalledWith('TtkEncounters', 'Edited encounter Tier 16 rare');
    expect(edit).toHaveBeenCalledTimes(2);
    await fireEvent.click(view.container.querySelector('[data-drawer] [data-done]')!);

    await menu(view, 'Tier 16 rare', 'Duplicate');
    await vi.waitFor(() => expect(names()).toEqual(['Tier 16 rare', 'Tier 16 rare (2)']));
    expect(edit).toHaveBeenLastCalledWith('TtkEncounters', 'Added encounter Tier 16 rare (2)');
    expect(edit).toHaveBeenCalledTimes(3);

    await vi.waitFor(() => expect(cardKeys(view)).toEqual(['Tier 16 rare', 'Tier 16 rare (2)']));
    await menu(view, 'Tier 16 rare (2)', 'Rename');
    const input = cardOf(view, 'Tier 16 rare (2)').querySelector<HTMLInputElement>('[data-rename]')!;
    input.value = 'Uber Shaper';
    await fireEvent.keyDown(input, { key: 'Enter' });
    await vi.waitFor(() => expect(names()).toEqual(['Tier 16 rare', 'Uber Shaper']));
    expect(edit).toHaveBeenCalledTimes(4);
    expect(edit.mock.lastCall![1]).toContain('Uber Shaper');

    await vi.waitFor(() => expect(cardKeys(view)).toEqual(['Tier 16 rare', 'Uber Shaper']));
    await fireEvent.keyDown(cardOf(view, 'Uber Shaper').querySelector('[data-select]')!, { key: 'ArrowLeft', altKey: true });
    await vi.waitFor(() => expect(names()).toEqual(['Uber Shaper', 'Tier 16 rare']));
    expect(edit).toHaveBeenLastCalledWith('TtkEncounters', 'Moved encounter Uber Shaper');
    expect(edit).toHaveBeenCalledTimes(5);

    await vi.waitFor(() => expect(cardKeys(view)).toEqual(['Uber Shaper', 'Tier 16 rare']));
    await menu(view, 'Uber Shaper', 'Delete');
    await vi.waitFor(() => expect(names()).toEqual(['Tier 16 rare']));
    expect(edit).toHaveBeenLastCalledWith('TtkEncounters', 'Deleted encounter Uber Shaper');
    expect(edit).toHaveBeenCalledTimes(6);
  });
  it('copies another config set’s encounters into the active one, and an encounter to another set', async () => {
    const b = build();
    const second = b.NewConfigSet('Mapping');
    const line = types.exposition
      .TtkCreateEncounter('', {
        Name: 'T16 rares',
        Enemy: { Stock: 'monster', Variety: '', Level: 83, Rarity: 'rare' },
        Settings: { Start: '', ActionDelay: 0, ReactionTime: 0, Count: 6, TargetsPerAction: 2 }
      })
      .unwrap().Line;
    expect(b.SetEncounterList(second, line)).toBe(true);
    const calls = edit.mock.calls.length;

    const { view } = mount();
    await vi.waitFor(() => expect(view.container.querySelector<HTMLButtonElement>('[data-copy-from-set]')!.disabled).toBe(false));
    await fireEvent.click(view.container.querySelector('[data-copy-from-set]')!);
    await vi.waitFor(() => expect(document.body.querySelector(`[data-copy-set="${second}"]`)).not.toBeNull());
    const set = within(document.body.querySelector<HTMLElement>(`[data-copy-set="${second}"]`)!);
    await fireEvent.click(set.getByText('All'));
    await fireEvent.click(set.getByRole('button'));
    await vi.waitFor(() => expect(names()).toEqual(['Tier 16 rare', 'T16 rares']));
    expect(edit.mock.calls.length).toBe(calls + 1);
    expect(edit).toHaveBeenLastCalledWith('TtkEncounters', 'Copied encounter T16 rares');
    expect(names(second), 'a copy leaves its source alone').toEqual(['T16 rares']);

    await vi.waitFor(() => expect(cardKeys(view)).toEqual(['Tier 16 rare', 'T16 rares']));
    await menu(view, 'Tier 16 rare', 'Mapping');
    await vi.waitFor(() => expect(names(second)).toEqual(['T16 rares', 'Tier 16 rare']));
    expect(edit.mock.calls.length).toBe(calls + 2);
    expect(names(), 'a copy to another set leaves this one alone').toEqual(['Tier 16 rare', 'T16 rares']);
  });

  it('adds the standard map over the list, and marks the stock fights that wait before a click', async () => {
    const calls = edit.mock.calls.length;
    const { view } = mount();
    await vi.waitFor(() => expect(view.container.querySelector('[data-quick-pick="Uber Elder"]')?.hasAttribute('disabled')).toBe(true));
    await fireEvent.click(view.container.querySelector('[data-quick-pick="Standard map"]')!);
    await vi.waitFor(() => expect(names()).toEqual(['Tier 16 rare', 'T16 rares', 'Tier 16 map boss', 'Standard map']));
    expect(edit.mock.calls.length).toBe(calls + 1);
    expect(edit).toHaveBeenLastCalledWith('TtkEncounters', 'Added map index Standard map');
    const map = types.exposition.TtkEncounters(build().EncounterList(0)).unwrap()![3];
    expect(map.Map?.map((l) => l.Encounter)).toEqual(['T16 rares', 'Tier 16 rare', '', 'Tier 16 map boss']);
  });
});
