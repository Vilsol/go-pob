// @vitest-environment jsdom

import { afterEach, beforeAll, describe, expect, it, vi, type MockInstance } from 'vitest';
import { cleanup, fireEvent, render } from '@testing-library/svelte';
import { get } from 'svelte/store';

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

afterEach(cleanup);
const pageErrors: string[] = [];
beforeAll(() => {
  window.addEventListener('error', (e) => pageErrors.push(e.error ? String(e.error) : e.message));
});
afterEach(() => {
  expect(pageErrors.splice(0, pageErrors.length), 'the mounted page threw').toEqual([]);
});

const BUILD = '0001-necromancer-unknown.xml';

let edit: MockInstance<(source: string, action?: string) => Promise<void>>;

beforeAll(async () => {
  await bootWorker(currentBuild);
  await loadCorpusBuild(BUILD);
  vi.spyOn(workerInstance, 'Tick').mockResolvedValue(undefined);
  edit = vi.spyOn(workerInstance, 'Edit');
}, 120_000);

const build = () => workerInstance.currentBuild!;
const names = (configSet = 0) => (types.exposition.TtkEncounters(build().EncounterList(configSet)).unwrap() ?? []).map((e) => e.Name);

// the page's own encounter writes against the real build; the time-to-kill worker runs in this process
const mount = () => {
  const client = localClient(new TtkCore());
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

const rowKeys = (view: { container: HTMLElement }) => [...view.container.querySelectorAll<HTMLElement>('[data-row]')].map((r) => r.dataset.row);

describe('the time-to-kill page writes encounters through the build', () => {
  it('writes nothing on opening, then adds, edits, reorders, deletes and copies through Edit', async () => {
    expect(get(currentBuild), 'the harness publishes the build').toBeDefined();
    const before = types.builds.SerializeBuild(build()).unwrap();
    const { view } = mount();
    await vi.waitFor(() => expect(rowKeys(view)).toEqual(['']));
    await vi.waitFor(() => expect(view.container.querySelector('[data-row]')?.getAttribute('data-state')).toBe('failed'));
    expect(edit, 'opening the page issues no write').not.toHaveBeenCalled();
    expect(types.builds.SerializeBuild(build()).unwrap(), 'opening the page changes nothing in the build').toEqual(before);

    await fireEvent.click(view.getByText('Uber Elder', { selector: 'button' }));
    await vi.waitFor(() => expect(names()).toEqual(['Uber Elder']));
    expect(edit).toHaveBeenCalledTimes(1);
    expect(edit).toHaveBeenLastCalledWith('TtkEncounters', 'Added encounter Uber Elder');
    await vi.waitFor(() => expect(rowKeys(view)).toEqual(['Uber Elder']));

    await fireEvent.click(view.container.querySelector('[data-row="Uber Elder"] [data-toggle-start]')!);
    await vi.waitFor(() => expect(types.exposition.TtkEncounters(build().EncounterList(0)).unwrap()?.[0].Settings.Start).toBe('warm'));
    expect(edit).toHaveBeenLastCalledWith('TtkEncounters', 'Edited encounter Uber Elder');

    await vi.waitFor(() => expect(view.getByText('Uber Shaper', { selector: 'button' })).toBeTruthy());
    await fireEvent.click(view.getByText('Uber Shaper', { selector: 'button' }));
    await vi.waitFor(() => expect(rowKeys(view)).toEqual(['Uber Elder', 'Uber Shaper']));
    await fireEvent.click(view.container.querySelector('[data-row="Uber Shaper"] [data-move-up]')!);
    await vi.waitFor(() => expect(names()).toEqual(['Uber Shaper', 'Uber Elder']));
    expect(edit).toHaveBeenLastCalledWith('TtkEncounters', 'Moved encounter Uber Shaper');

    await vi.waitFor(() => expect(rowKeys(view)).toEqual(['Uber Shaper', 'Uber Elder']));
    await fireEvent.click(view.container.querySelector('[data-row="Uber Shaper"] [data-delete]')!);
    await vi.waitFor(() => expect(names()).toEqual(['Uber Elder']));
    expect(edit).toHaveBeenLastCalledWith('TtkEncounters', 'Deleted encounter Uber Shaper');
    expect(edit).toHaveBeenCalledTimes(5);
  });

  it('copies another config set’s encounters into the active one', async () => {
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
    await vi.waitFor(() => expect(view.container.querySelector(`[data-copy-set="${second}"]`)).not.toBeNull());
    await fireEvent.click(view.container.querySelector(`[data-copy-set="${second}"]`)!);
    await vi.waitFor(() => expect(names()).toEqual(['Uber Elder', 'T16 rares']));
    expect(edit.mock.calls.length).toBe(calls + 1);
    expect(edit).toHaveBeenLastCalledWith('TtkEncounters', 'Copied encounter T16 rares');
    expect(names(second), 'a copy leaves its source alone').toEqual(['T16 rares']);
  });
});
