// @vitest-environment jsdom
import '$lib/design/pointer_event_polyfill';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, within } from '@testing-library/svelte';
import type { enemy } from '$lib/types';
import type { BoardRow } from '../run/store';
import EncounterStrip from './EncounterStrip.svelte';
import { FIXTURES, fixtureBoard, fixtureRow, fixtureSets, type FixtureName } from '../board/fixtures';
import { quickPicks } from '../run/encounters';
import { copyName } from './card';
import { timeText } from '../board/format';

afterEach(cleanup);
const pageErrors: string[] = [];
beforeAll(() => {
  window.addEventListener('error', (e) => pageErrors.push(e.error ? String(e.error) : e.message));
});
afterEach(() => {
  expect(pageErrors.splice(0, pageErrors.length), 'the mounted strip threw').toEqual([]);
});

const handlers = () => ({
  onselect: vi.fn(),
  onedit: vi.fn(),
  onrun: vi.fn(),
  onrunall: vi.fn(),
  onautorun: vi.fn(),
  onpickbaseline: vi.fn(),
  onpin: vi.fn(),
  onunpin: vi.fn(),
  onadd: vi.fn(),
  onaddmap: vi.fn(),
  onrename: vi.fn(),
  ondelete: vi.fn(),
  onmove: vi.fn(),
  oncopyto: vi.fn(),
  oncopyfrom: vi.fn()
});

const mount = (rows: BoardRow[], extra: Record<string, unknown> = {}) => {
  const on = handlers();
  const view = render(EncounterStrip, {
    props: { rows, selected: rows[0]?.key, configSet: 1, configSetTitle: 'Default', sets: fixtureSets, autoRun: true, ...on, ...extra }
  });
  const card = (key: string) => [...view.container.querySelectorAll<HTMLElement>('[data-card]')].find((c) => c.dataset.card === key)!;
  const keys = () => [...view.container.querySelectorAll<HTMLElement>('[data-card]')].map((c) => c.dataset.card);
  const picks = () => [...view.container.querySelectorAll<HTMLElement>('[data-quick-pick]')].map((b) => b.dataset.quickPick);
  return { view, on, card, keys, picks };
};

const nameOf = (n: FixtureName) => FIXTURES[n].Result.Encounter.Name;
const menuItem = (name: string) => within(document.body).getByRole('menuitem', { name });

describe('the encounter cards', () => {
  it('one card per encounter: name, leading figure, change and one meta line; the selected card is marked', () => {
    const rows = [
      fixtureRow('boss', { improvedBy: 0.6 }),
      fixtureRow('pack', { index: 1, improvedBy: -0.2 }),
      fixtureRow('ranged', { index: 2, improvedBy: 0.01 })
    ];
    const { card, keys } = mount(rows);
    expect(keys()).toEqual(rows.map((r) => r.key));
    const boss = card(nameOf('boss'));
    expect(boss.getAttribute('aria-current')).toBe('true');
    expect(card(nameOf('pack')).getAttribute('aria-current')).toBeNull();
    expect(boss.querySelector('[data-select]')!.textContent).toBe(nameOf('boss'));
    expect(boss.querySelector<HTMLElement>('[data-figure]')!.dataset.figure).toBe(timeText(FIXTURES.boss.Summary.DeadSeconds).replace(/ s$/, ''));
    expect(boss.querySelector('[data-figure]')!.className).toContain('is-ttk');
    const change = boss.querySelector<HTMLElement>('[data-card-change]')!;
    expect(change.dataset.cardChange).toBe('time');
    expect(change.textContent).toBe('▼ 0.60');
    expect(change.className).toContain('is-better');
    expect(boss.querySelector('[data-meta]')!.textContent).toBe('boss · L85 · cold · 70% less taken');
    // a pack leads with kills per second, its meta line says its size
    const pack = card(nameOf('pack'));
    expect(pack.querySelector('[data-figure]')!.textContent!.replace(/\s+/g, ' ')).toBe(`${FIXTURES.pack.Summary.KillsPerSecond.toFixed(2)} kills/s`);
    expect(pack.querySelector('[data-card-change]')!.className).toContain('is-worse');
    expect(pack.querySelector('[data-meta]')!.textContent).toMatch(/^pack ×\d+ · \d+ per action$/);
    expect(card(nameOf('ranged')).querySelector('[data-card-change]')!.textContent).toBe('~0');
  });

  it('every state a run has: running with progress, queued, failed with its reason, not killed, stale, and the unsaved enemy with Save', async () => {
    const rows = [
      fixtureRow('boss', {
        state: 'running',
        phase: 'sampled',
        progress: { Run: 'r', Phase: 'sampled', StatesVisited: 14, SamplesDone: 50, SamplesTotal: 200 }
      }),
      fixtureRow('ranged', { index: 1, state: 'queued' }),
      fixtureRow('two-hit', { index: 2, state: 'failed', reason: 'main skill deals no damage', noResult: true }),
      fixtureRow('not-killed', { index: 3 }),
      fixtureRow('four-minute', { index: 4, state: 'stale' }),
      fixtureRow('pack', { key: '', saved: false, state: 'idle', noResult: true })
    ];
    const { card, on } = mount(rows);
    const running = card(nameOf('boss'));
    expect(running.dataset.state).toBe('running');
    expect(Number(running.querySelector<HTMLElement>('[data-progress]')!.dataset.progress)).toBe(0.25);
    expect(running.querySelector('[data-state-line]')!.textContent).toBe('sampling 50 / 200');
    expect(card(nameOf('ranged')).querySelector('[data-state-line]')!.textContent).toBe('queued');
    const failed = card(nameOf('two-hit'));
    expect(failed.querySelector('[data-state-line]')!.textContent).toBe('main skill deals no damage');
    expect(failed.querySelector('[data-state-line]')!.className).toContain('is-worse');
    expect(failed.querySelector('[data-figure]')!.textContent).toBe('–');
    const nk = card(nameOf('not-killed'));
    expect(nk.querySelector('[data-figure]')!.textContent).toBe('> 10:00');
    expect(nk.querySelector('[data-figure]')!.className).toContain('is-worse');
    const stale = card(nameOf('four-minute'));
    expect(stale.dataset.dimmed).toBe('true');
    expect(stale.textContent).toContain('stale');
    expect(stale.querySelector('[data-card-change]'), 'a stale card offers no change').toBeNull();
    const unsaved = card('');
    expect(unsaved.dataset.saved).toBe('false');
    expect(unsaved.querySelector('[data-select]')!.textContent).toBe("Config's enemy");
    await fireEvent.click(unsaved.querySelector('[data-save-row]')!);
    expect(on.onadd).toHaveBeenCalledWith(rows[5].encounter);
  });

  it('the card selects, the pencil edits, and the meta line says where it comes from and opens the drawer', async () => {
    const rows = fixtureBoard().slice(0, 2);
    const { card, on } = mount(rows);
    await fireEvent.click(card(rows[1].key).querySelector('[data-select]')!);
    expect(on.onselect).toHaveBeenCalledWith(rows[1].key);
    await fireEvent.click(card(rows[1].key).querySelector('[data-edit-encounter]')!);
    expect(on.onedit).toHaveBeenCalledWith(rows[1].key);
    const meta = card(rows[0].key).querySelector<HTMLElement>('[data-sourced]')!;
    expect(meta.dataset.sourced).toContain("this encounter's own settings");
    await fireEvent.click(meta);
    expect(on.onedit).toHaveBeenLastCalledWith(rows[0].key);
  });

  it('the menu runs, renames, duplicates, copies to another config set and deletes', async () => {
    const rows = fixtureBoard().slice(0, 3);
    const { card, on } = mount(rows);
    const open = async (key: string) => fireEvent.click(card(key).querySelector('[data-card-menu]')!);
    await open(rows[1].key);
    await fireEvent.click(menuItem('Run now'));
    expect(on.onrun).toHaveBeenCalledWith(rows[1].key);

    await open(rows[1].key);
    await fireEvent.click(menuItem('Duplicate'));
    expect((on.onadd.mock.lastCall![0] as enemy.Encounter).Name).toBe(`${rows[1].encounter.Name} (2)`);

    await open(rows[1].key);
    expect(within(document.body).queryByRole('menuitem', { name: 'Default' }), 'not to its own set').toBeNull();
    await fireEvent.click(menuItem('Bossing'));
    expect(on.oncopyto).toHaveBeenCalledWith(2, [rows[1].encounter.Name]);

    await open(rows[2].key);
    await fireEvent.click(menuItem('Delete'));
    expect(on.ondelete).toHaveBeenCalledWith(rows[2].index);

    await open(rows[0].key);
    await fireEvent.click(menuItem('Rename'));
    const input = card(rows[0].key).querySelector<HTMLInputElement>('[data-rename]')!;
    input.value = 'Elder, renamed';
    await fireEvent.keyDown(input, { key: 'Enter' });
    expect(on.onrename).toHaveBeenCalledWith(rows[0].index, { ...rows[0].encounter, Name: 'Elder, renamed' });
    // Escape leaves the name as it was
    await open(rows[0].key);
    await fireEvent.click(menuItem('Rename'));
    const again = card(rows[0].key).querySelector<HTMLInputElement>('[data-rename]')!;
    again.value = 'nope';
    await fireEvent.keyDown(again, { key: 'Escape' });
    expect(on.onrename).toHaveBeenCalledOnce();
    expect(card(rows[0].key).querySelector('[data-rename]')).toBeNull();
  });

  it('reorders by dragging a card onto another, or with Alt and the arrows; the order is the run order', async () => {
    const rows = fixtureBoard().slice(0, 3);
    const { card, on } = mount(rows);
    const data = new Map<string, string>();
    const dataTransfer = {
      setData: (k: string, v: string) => data.set(k, v),
      getData: (k: string) => data.get(k) ?? '',
      get types() {
        return [...data.keys()];
      },
      effectAllowed: ''
    };
    await fireEvent.dragStart(card(rows[0].key), { dataTransfer });
    await fireEvent.dragOver(card(rows[2].key), { dataTransfer });
    expect(card(rows[2].key).dataset.over).toBe('true');
    await fireEvent.drop(card(rows[2].key), { dataTransfer });
    expect(on.onmove).toHaveBeenCalledWith(rows[0].index, rows[2].index);
    await fireEvent.keyDown(card(rows[1].key).querySelector('[data-select]')!, { key: 'ArrowLeft', altKey: true });
    expect(on.onmove).toHaveBeenLastCalledWith(rows[1].index, rows[0].index);
    await fireEvent.keyDown(card(rows[0].key).querySelector('[data-select]')!, { key: 'ArrowLeft', altKey: true });
    expect(on.onmove, 'the first card cannot move left').toHaveBeenCalledTimes(2);
  });

  it('writes nothing on mounting', () => {
    const { on } = mount(fixtureBoard());
    for (const f of Object.values(on)) expect(f).not.toHaveBeenCalled();
  });
});

describe('the quick picks and the settings', () => {
  it('are always there, whichever encounter is selected, and a pick adds its encounter', async () => {
    const rows = fixtureBoard();
    const { picks, on, view } = mount(rows, { selected: rows[3].key });
    expect(picks()).toEqual(['Uber Elder', 'Uber Shaper', 'Tier 16 map boss', 'Tier 16 rare', 'Tier 16 pack', 'Standard map', 'Custom']);
    expect(view.container.querySelector('[data-quick-pick="Tier 16 map boss"]')!.textContent).toBe('Map boss');
    await fireEvent.click(view.container.querySelector('[data-quick-pick="Tier 16 pack"]')!);
    expect((on.onadd.mock.lastCall![0] as enemy.Encounter).Settings.Count).toBeGreaterThan(1);
    await fireEvent.click(view.container.querySelector('[data-quick-pick="Standard map"]')!);
    expect(on.onaddmap).toHaveBeenCalledOnce();
    expect(view.container.querySelector('[data-empty]'), 'the explanation is for an empty build only').toBeNull();
  });

  it('on an empty build the explanation sits behind an info dot, and picks that wait for game data are marked', async () => {
    const unsaved = fixtureRow('boss', { key: '', saved: false, state: 'idle', noResult: true });
    const { view, on } = mount([unsaved], { quickPicks: quickPicks([{ ID: 'uber-elder-uber', Waits: ['MapDeviceRecipes'] }]) });
    const about = view.container.querySelector<HTMLElement>('[data-empty] [data-info-dot]')!;
    expect(about.dataset.infoDot).toContain('time to kill');
    expect(about.dataset.infoDot).toContain('time to lethal');
    const uber = view.container.querySelector<HTMLButtonElement>('[data-quick-pick="Uber Elder"]')!;
    expect(uber.disabled).toBe(true);
    expect(uber.dataset.waits).toContain('MapDeviceRecipes');
    expect(view.container.querySelector<HTMLElement>('[data-quick-pick-waits] [data-info-dot]')!.dataset.infoDot).toContain('Uber Elder');
    await fireEvent.click(uber);
    expect(on.onadd).not.toHaveBeenCalled();
  });

  it('"Copy from set" copies the ticked encounters of another set into this one', async () => {
    const { view, on } = mount(fixtureBoard());
    await fireEvent.click(view.container.querySelector('[data-copy-from-set]')!);
    const set = document.body.querySelector<HTMLElement>('[data-copy-set="2"]')!;
    expect([...document.body.querySelectorAll<HTMLElement>('[data-copy-set]')].map((s) => s.dataset.copySet)).toEqual(['2']);
    await fireEvent.click(set.querySelector('[data-copy-name="The Maven"] input') ?? set.querySelector('[data-copy-name="The Maven"]')!);
    await fireEvent.click(set.querySelector('[data-copy]')!);
    expect(on.oncopyfrom).toHaveBeenCalledWith(2, ['The Maven']);
    expect(document.body.querySelector('[data-copy-set]'), 'the popover closes on a copy').toBeNull();
  });

  it('"Copy from set" is disabled when no other set has encounters', () => {
    const { view } = mount(fixtureBoard(), { sets: [fixtureSets[0], fixtureSets[2]] });
    expect(view.container.querySelector<HTMLButtonElement>('[data-copy-from-set]')!.disabled).toBe(true);
  });

  it('the config set, the baseline, auto-run and Run all sit at the end', async () => {
    const baseline = { build: 'b0', label: '2 edits ago', pinned: false };
    const { view, on } = mount(fixtureBoard(), { baseline, choices: [{ build: 'b1', label: '1 edit ago' }], autoRun: false });
    const tools = view.container.querySelector<HTMLElement>('[data-strip-tools]')!;
    expect(tools.querySelector('[data-config-set-chip]')!.textContent).toBe('Config set Default');
    const chip = tools.querySelector<HTMLElement>('[data-baseline-chip]')!;
    expect(chip.textContent).toBe('Change vs 2 edits ago');
    await fireEvent.click(chip);
    const pick = document.body.querySelector<HTMLSelectElement>('[data-baseline-pick]')!;
    await fireEvent.change(pick, { target: { value: 'b1' } });
    expect(on.onpickbaseline).toHaveBeenCalledWith('b1');
    await fireEvent.click(document.body.querySelector('[data-pin]')!);
    expect(on.onpin).toHaveBeenCalledOnce();
    const auto = tools.querySelector<HTMLElement>('[data-auto-run]')!;
    expect(auto.getAttribute('aria-pressed')).toBe('false');
    await fireEvent.click(auto);
    expect(on.onautorun).toHaveBeenCalledWith(true);
    await fireEvent.click(tools.querySelector('[data-run-all]')!);
    expect(on.onrunall).toHaveBeenCalledOnce();
  });

  it('with no baseline the chip shows a dash, and an error is shown at the end', () => {
    const { view } = mount(fixtureBoard(), { error: 'the worker stopped' });
    expect(view.container.querySelector('[data-baseline-chip]')!.textContent).toBe('Change vs –');
    expect(view.container.querySelector<HTMLElement>('[data-ttk-error]')!.textContent).toBe('the worker stopped');
  });
});

describe('a duplicate name', () => {
  it('is the first free "<name> (n)"', () => {
    expect(copyName('Boss', ['Boss'])).toBe('Boss (2)');
    expect(copyName('Boss', ['Boss', 'Boss (2)', 'Boss (3)'])).toBe('Boss (4)');
  });
});
