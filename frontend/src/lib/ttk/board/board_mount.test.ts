// @vitest-environment jsdom
import '$lib/design/pointer_event_polyfill';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render } from '@testing-library/svelte';
import type { enemy } from '$lib/types';
import type { BoardRow } from '../run/store';
import Board from './Board.svelte';
import { FIXTURES, fixtureBoard, fixtureRow, type FixtureName } from './fixtures';
import type { ViewStorage } from './view_state';
import { quickPicks } from '../run/encounters';

afterEach(cleanup);
const pageErrors: string[] = [];
beforeAll(() => {
  window.addEventListener('error', (e) => pageErrors.push(e.error ? String(e.error) : e.message));
});
afterEach(() => {
  expect(pageErrors.splice(0, pageErrors.length), 'the mounted board threw').toEqual([]);
});

const memory = (init: Record<string, string> = {}): (() => ViewStorage) => {
  const m = new Map(Object.entries(init));
  return () => ({ getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v) });
};

const rowOf = (el: HTMLElement, key: string) => [...el.querySelectorAll<HTMLElement>('[data-row]')].find((r) => r.dataset.row === key)!;

const handlers = () => ({
  onselect: vi.fn(),
  onlink: vi.fn(),
  onmove: vi.fn(),
  onadd: vi.fn(),
  onrun: vi.fn(),
  onrunall: vi.fn(),
  onautorun: vi.fn(),
  onpickbaseline: vi.fn(),
  onpin: vi.fn(),
  onunpin: vi.fn()
});

const mount = (rows: BoardRow[], extra: Record<string, unknown> = {}) => {
  const on = handlers();
  const view = render(Board, {
    props: { rows, selected: rows[0]?.key, configSetTitle: 'Default', autoRun: true, storage: memory({ 'ttk:board:folded': '0' }), ...on, ...extra }
  });
  const row = (key: string) => rowOf(view.container, key);
  const cell = (key: string, col: string) => row(key).querySelector<HTMLElement>(`[data-col="${col}"]`)!;
  return { view, on, row, cell };
};

const nameOf = (n: FixtureName) => FIXTURES[n].Result.Encounter.Name;

describe('the board, from the fixtures', () => {
  it('gives each fixture its own row with the values of its summary', () => {
    const { cell, row } = mount(fixtureBoard());
    for (const n of ['boss', 'two-hit', 'four-minute', 'ranged', 'pack'] as FixtureName[]) {
      const s = FIXTURES[n].Summary;
      const key = nameOf(n);
      expect(row(key).dataset.state, n).toBe('fresh');
      expect(Number(cell(key, 'ttk').dataset.ttk), n).toBe(s.DeadSeconds);
      expect(Number(cell(key, 'ttl').dataset.ttl), n).toBe(s.LethalSeconds);
      expect(Number(cell(key, 'hits').dataset.hits), n).toBe(s.ExpectedHits);
      expect(Number(cell(key, 'vsFlat').dataset.vsFlat), n).toBeCloseTo(s.DeadSeconds / s.FlatSeconds, 12);
    }
    expect(row(nameOf('not-killed')).dataset.state).toBe('not-killed');
    expect(cell(nameOf('not-killed'), 'ttk').textContent).toContain('10:00');
    expect(cell(nameOf('not-killed'), 'change').querySelector('[data-change]')!.getAttribute('data-change')).toBe('none');
    expect(row(nameOf('map')).dataset.kind).toBe('map');
    expect(Number(cell(nameOf('map'), 'ttk').dataset.ttk)).toBe(FIXTURES.map.Result.Map!.TotalSeconds);
  });

  it('writes the second line: kind, level, start, mods and any setting that is not the default', () => {
    const r = fixtureRow('boss');
    const withSetting = { ...r, summary: { ...r.summary, Settings: ['action delay 0.10 s'] } };
    const { row } = mount([withSetting]);
    const note = row(r.key).querySelector('[data-note]')!.textContent!.replace(/\s+/g, ' ');
    expect(note).toBe(`boss · L85 · cold start · 1 mod · action delay 0.10 s`);
  });

  it('keeps cells quiet: = for lethal at death, - with no ranged input, - when the hit distribution was not exact', () => {
    const boss = fixtureRow('boss');
    const same = { ...boss, key: 'same', current: { ...boss.current!, LethalSeconds: boss.current!.DeadSeconds } };
    const { cell } = mount([boss, same, fixtureRow('ranged', { index: 2 }), fixtureRow('two-hit', { index: 3 })]);
    expect(cell('same', 'ttl').dataset.quiet).toBe('equal');
    expect(cell('same', 'ttl').textContent!.trim()).toBe('=');
    expect(cell(boss.key, 'range').textContent!.trim()).toBe('-');
    expect(cell(nameOf('ranged'), 'range').dataset.inputs).toBe(String(FIXTURES.ranged.Summary.RangedInputs));
    expect(Number(cell(nameOf('ranged'), 'range').dataset.rangeLow)).toBe(FIXTURES.ranged.Summary.RangeLowSeconds);
    expect(cell(nameOf('ranged'), 'range').textContent).toContain('2 inputs');
    expect(cell(boss.key, 'oneShot').textContent!.trim()).toBe('-');
    expect(Number(cell(nameOf('two-hit'), 'oneShot').dataset.oneShot)).toBe(FIXTURES['two-hit'].Summary.OneShotFraction);
  });

  it('draws the spread in the form the result chose', () => {
    const { cell } = mount(fixtureBoard());
    const two = cell(nameOf('two-hit'), 'spread').querySelector<HTMLElement>('[data-spread]')!;
    expect(two.dataset.spread).toBe('hits');
    const bars = [...two.querySelectorAll<HTMLElement>('[data-spread-bar]')];
    expect(bars.map((b) => Number(b.dataset.hits))).toEqual(FIXTURES['two-hit'].Summary.Outcomes!.map((o) => o.Hits));
    expect(bars.map((b) => Number(b.dataset.probability))).toEqual(FIXTURES['two-hit'].Summary.Outcomes!.map((o) => o.ProbabilityFraction));

    const boss = cell(nameOf('boss'), 'spread').querySelector<HTMLElement>('[data-spread]')!;
    expect(boss.dataset.spread).toBe('histogram');
    expect([...boss.querySelectorAll<HTMLElement>('[data-spread-bar]')].map((b) => Number(b.dataset.runs))).toEqual(
      FIXTURES.boss.Summary.Bins!.map((b) => b.Runs)
    );

    const long = cell(nameOf('four-minute'), 'spread').querySelector<HTMLElement>('[data-spread]')!;
    expect(long.dataset.spread).toBe('figure');
    expect(Number(long.dataset.stdDev)).toBe(FIXTURES['four-minute'].Summary.StdDevSeconds);
  });

  it('gives a pack row kills per second and every other row -', () => {
    const { cell } = mount(fixtureBoard());
    expect(Number(cell(nameOf('pack'), 'kps').dataset.kps)).toBe(FIXTURES.pack.Summary.KillsPerSecond);
    expect(cell(nameOf('boss'), 'kps').textContent!.trim()).toBe('-');
  });

  it('has no kills per second column without a pack', () => {
    const { view } = mount([fixtureRow('boss')]);
    expect(view.container.querySelector('[data-head="kps"]')).toBeNull();
  });
});

describe('row states', () => {
  it('shows running with its phase and progress, queued, stale dimmed with numbers kept, failed with its reason', () => {
    const rows = [
      fixtureRow('boss', {
        state: 'running',
        phase: 'sampled',
        progress: { Run: 'r', Phase: 'sampled', StatesVisited: 14, SamplesDone: 50, SamplesTotal: 200 }
      }),
      fixtureRow('ranged', { index: 1, state: 'queued' }),
      fixtureRow('four-minute', { index: 2, state: 'stale' }),
      fixtureRow('two-hit', { index: 3, state: 'failed', reason: 'engine not in this version yet', noResult: true }),
      fixtureRow('pack', {
        index: 4,
        state: 'running',
        phase: 'averaged',
        progress: { Run: 'p', Phase: 'averaged', StatesVisited: 3, SamplesDone: 0, SamplesTotal: 0 }
      })
    ];
    const { row, cell } = mount(rows);
    const running = row(nameOf('boss'));
    expect(running.dataset.state).toBe('running');
    expect(running.querySelector<HTMLElement>('[data-row-state]')!.dataset.phase).toBe('sampled');
    const bar = running.querySelector<HTMLElement>('[role="progressbar"]')!;
    expect(bar.dataset.progressDone).toBe('50');
    expect(bar.dataset.progressTotal).toBe('200');
    expect(running.textContent).toContain('Sampled fights');
    // the averaged phase has no denominator: the bar is indeterminate and counts states
    const first = row(nameOf('pack')).querySelector<HTMLElement>('[role="progressbar"]')!;
    expect(first.getAttribute('aria-valuenow')).toBeNull();
    expect(first.dataset.states).toBe('3');

    expect(row(nameOf('ranged')).dataset.state).toBe('queued');
    const stale = row(nameOf('four-minute'));
    expect(stale.dataset.state).toBe('stale');
    expect(stale.dataset.dimmed).toBe('true');
    expect(Number(cell(nameOf('four-minute'), 'ttk').dataset.ttk)).toBe(FIXTURES['four-minute'].Summary.DeadSeconds);
    expect(cell(nameOf('four-minute'), 'ttk').className).toContain('text-text-3');

    const failed = row(nameOf('two-hit'));
    expect(failed.dataset.state).toBe('failed');
    expect(failed.textContent).toContain('engine not in this version yet');
    expect(cell(nameOf('two-hit'), 'ttk').dataset.ttk).toBeUndefined();
  });

  it('offers Run on a row only when auto-run is off', async () => {
    const rows = [fixtureRow('boss', { state: 'stale' })];
    const on = mount(rows, { autoRun: false });
    await fireEvent.click(on.row(rows[0].key).querySelector('[data-run]')!);
    expect(on.on.onrun).toHaveBeenCalledWith(rows[0].key);
    await fireEvent.click(on.view.container.querySelector('[data-run-all]')!);
    expect(on.on.onrunall).toHaveBeenCalledOnce();
  });
});

describe('the change column', () => {
  it('has time and percent, ~0 inside the range, and hits and one-shot for short kills, in the better and worse tones', () => {
    const rows = [
      fixtureRow('boss', { improvedBy: 0.6 }),
      fixtureRow('ranged', { index: 1, improvedBy: 0.01 }),
      fixtureRow('two-hit', { index: 2, improvedBy: 0.12 }),
      fixtureRow('four-minute', { index: 3, improvedBy: -20 })
    ];
    const { cell } = mount(rows, { baseline: { build: 'b0', label: '1 edit ago: Equip Mageblood', pinned: false } });
    const time = cell(nameOf('boss'), 'change').querySelector<HTMLElement>('[data-change]')!;
    expect(time.dataset.change).toBe('time');
    expect(Number(time.dataset.seconds)).toBeCloseTo(-0.6, 12);
    expect(time.className).toContain('text-better');
    expect(time.textContent).toContain('−0.60 s');

    const inside = cell(nameOf('ranged'), 'change').querySelector<HTMLElement>('[data-change]')!;
    expect(inside.dataset.change).toBe('inside');
    expect(inside.textContent).toContain('inside range');
    expect(inside.className).not.toMatch(/text-(better|worse)/);

    const hits = cell(nameOf('two-hit'), 'change').querySelector<HTMLElement>('[data-change]')!;
    expect(hits.dataset.change).toBe('hits');
    expect(Number(hits.dataset.hits)).toBeCloseTo(-0.12, 12);
    expect(hits.className).toContain('text-better');

    const worse = cell(nameOf('four-minute'), 'change').querySelector<HTMLElement>('[data-change]')!;
    expect(worse.dataset.change).toBe('time');
    expect(worse.className).toContain('text-worse');
  });

  it('opens a popover with the baseline value, the current value and the steps between', async () => {
    const rows = [fixtureRow('boss', { improvedBy: 0.6 })];
    const { cell, view } = mount(rows, { baseline: { build: 'b0', label: '2 edits ago: Equip Mageblood, Allocate Heart of Flame', pinned: false } });
    await fireEvent.click(cell(rows[0].key, 'change').querySelector('[data-link="change"]')!);
    const pop = document.querySelector<HTMLElement>('[data-change-popover]')!;
    expect(pop).not.toBeNull();
    expect(Number(pop.querySelector<HTMLElement>('[data-baseline-value]')!.dataset.baselineValue)).toBeCloseTo(FIXTURES.boss.Summary.DeadSeconds + 0.6, 12);
    expect(Number(pop.querySelector<HTMLElement>('[data-current-value]')!.dataset.currentValue)).toBe(FIXTURES.boss.Summary.DeadSeconds);
    expect(pop.querySelector('[data-baseline-steps]')!.textContent).toContain('Allocate Heart of Flame');
    expect(view.container.querySelector('[data-status="none"]')).not.toBeNull();
  });

  it('writes vs flat in a neutral colour', () => {
    const { cell } = mount([fixtureRow('boss', { improvedBy: 1 })]);
    const link = cell(nameOf('boss'), 'vsFlat').querySelector('button')!;
    expect(link.className).not.toMatch(/text-(better|worse)/);
  });
});

describe('the board as a control', () => {
  it('links each cell to the panel or tab that explains it', async () => {
    const { cell, on } = mount(fixtureBoard());
    const key = nameOf('ranged');
    const click = async (col: string) => fireEvent.click(cell(key, col).querySelector('[data-link]')!);
    await click('ttk');
    await click('ttl');
    await click('range');
    await click('hits');
    await click('spread');
    await click('vsFlat');
    await fireEvent.click(cell(nameOf('two-hit'), 'oneShot').querySelector('[data-link]')!);
    await fireEvent.click(cell(nameOf('pack'), 'kps').querySelector('[data-link]')!);
    await fireEvent.click(cell(nameOf('map'), 'ttk').querySelector('[data-link]')!);
    expect(on.onlink.mock.calls).toEqual([
      [key, 'bars'],
      [key, 'lethal'],
      [key, 'ranged'],
      [key, 'distribution'],
      [key, 'distribution'],
      [key, 'bars'],
      [nameOf('two-hit'), 'distribution'],
      [nameOf('pack'), 'timeline'],
      [nameOf('map'), 'map']
    ]);
  });

  it('sorts by a column head and goes back to the user order on the third click', async () => {
    const rows = fixtureBoard();
    const { view } = mount(rows);
    const order = () => [...view.container.querySelectorAll<HTMLElement>('[data-row]')].map((r) => r.dataset.row);
    const head = view.container.querySelector('[data-head="ttk"] button')!;
    await fireEvent.click(head);
    const killed = rows.filter((r) => r.current?.Outcome === 'killed').sort((a, b) => b.current!.DeadSeconds - a.current!.DeadSeconds);
    expect(order().slice(0, killed.length)).toEqual(killed.map((r) => r.key));
    expect(order().at(-1)).toBe(nameOf('not-killed'));
    expect(view.container.querySelector('[data-head="ttk"]')!.getAttribute('aria-sort')).toBe('descending');
    await fireEvent.click(head);
    expect(order().slice(0, killed.length)).toEqual(killed.reverse().map((r) => r.key));
    await fireEvent.click(head);
    expect(order()).toEqual(rows.map((r) => r.key));
  });

  it('reorders by keyboard and emits the move, which the shell writes', async () => {
    const rows = fixtureBoard();
    const { row, on } = mount(rows);
    const first = row(rows[0].key);
    expect(first.hasAttribute('data-reorder-item')).toBe(true);
    await fireEvent.keyDown(first, { key: 'ArrowDown', altKey: true });
    expect(on.onmove).toHaveBeenCalledWith(0, 1);
  });

  it('does not offer reordering while a column sort is on', async () => {
    const { view } = mount(fixtureBoard());
    await fireEvent.click(view.container.querySelector('[data-head="hits"] button')!);
    expect(view.container.querySelector('[data-reorder-item]')).toBeNull();
  });

  it('moves the focus between rows and cells with the arrows and selects with Enter', async () => {
    const rows = fixtureBoard();
    const { row, on } = mount(rows);
    const first = row(rows[0].key);
    first.focus();
    await fireEvent.keyDown(first, { key: 'ArrowDown' });
    expect(document.activeElement).toBe(row(rows[1].key));
    await fireEvent.keyDown(document.activeElement!, { key: 'ArrowRight' });
    expect((document.activeElement as HTMLElement).dataset.link).toBe('bars');
    await fireEvent.keyDown(document.activeElement!, { key: 'ArrowRight' });
    expect((document.activeElement as HTMLElement).dataset.link).toBe('lethal');
    await fireEvent.keyDown(document.activeElement!, { key: 'ArrowDown' });
    expect((document.activeElement as HTMLElement).closest<HTMLElement>('[data-row]')!.dataset.row).toBe(rows[2].key);
    expect((document.activeElement as HTMLElement).dataset.link).toBe('lethal');
    await fireEvent.keyDown(document.activeElement!, { key: 'Escape' });
    expect(document.activeElement).toBe(row(rows[2].key));
    await fireEvent.keyDown(document.activeElement!, { key: 'Enter' });
    expect(on.onselect).toHaveBeenCalledWith(rows[2].key);
  });

  it('is a real table: rows, cells and sortable column heads', () => {
    const { view } = mount(fixtureBoard());
    const table = view.getByRole('table');
    expect(table.getAttribute('aria-label')).toContain('Default');
    expect(view.getAllByRole('columnheader').length).toBe(10);
    expect(view.getAllByRole('row').length).toBe(fixtureBoard().length + 1);
    expect(view.getAllByRole('cell').length).toBe(fixtureBoard().length * 10);
  });

  it('marks the columns that drop under 1200 px and those hidden on a phone', () => {
    const { view } = mount(fixtureBoard());
    const narrowHidden = ['range', 'hits', 'oneShot', 'spread', 'vsFlat'];
    for (const c of narrowHidden) expect(view.container.querySelector(`[data-head="${c}"]`)!.className, c).toContain('max-narrow:hidden');
    for (const c of ['name', 'ttk', 'ttl', 'kps', 'change'])
      expect(view.container.querySelector(`[data-head="${c}"]`)!.className, c).not.toContain('max-narrow:hidden');
    const table = view.getByRole('table');
    expect(table.style.getPropertyValue('--board-cols-narrow').split(' ').length).toBeLessThan(table.style.getPropertyValue('--board-cols').split(' ').length);
    expect(table.dataset.phone).toBe('cards');
    const ranged = rowOf(view.container, nameOf('ranged'));
    for (const c of ['range', 'hits', 'oneShot', 'spread', 'vsFlat', 'kps'])
      expect(ranged.querySelector(`[data-col="${c}"]`)!.hasAttribute('data-phone-hide'), c).toBe(true);
    expect(ranged.querySelector('[data-col="ttk"]')!.getAttribute('data-label')).toBe('TTK');
    expect(ranged.querySelector('[data-folded-range]')).not.toBeNull();
  });
});

describe('the status sentence, the folded strip and the empty build', () => {
  it('writes the status sentence over the table', () => {
    const status = {
      faster: 5,
      inside: 1,
      slower: 0,
      biggest: { name: 'Maven', seconds: -14 },
      sentence: "Since 'Equip Mageblood': 5 faster, 1 inside its range, 0 slower. Biggest: Maven −14 s."
    };
    const { view } = mount(fixtureBoard(), { baseline: { build: 'b0', label: 'Equip Mageblood', pinned: false }, status });
    const p = view.container.querySelector<HTMLElement>('[data-status]')!;
    expect(p.textContent).toBe(status.sentence);
    expect(p.dataset.faster).toBe('5');
  });

  it('starts folded to a strip of chips with one encounter, and remembers the viewer unfolding it', async () => {
    const store = memory();
    const rows = [fixtureRow('boss', { improvedBy: 0.6 })];
    const a = mount(rows, { storage: store, baseline: { build: 'b0', label: 'x', pinned: false } });
    expect(a.view.container.querySelector('[data-board]')!.getAttribute('data-folded')).toBe('true');
    const chip = a.view.container.querySelector<HTMLElement>('[data-chip]')!;
    expect(Number(chip.dataset.ttk)).toBe(FIXTURES.boss.Summary.DeadSeconds);
    expect(chip.querySelector('[data-change]')!.getAttribute('data-change')).toBe('time');
    await fireEvent.click(a.view.container.querySelector('[data-fold]')!);
    expect(a.view.container.querySelector('[data-board]')!.getAttribute('data-folded')).toBe('false');
    cleanup();
    const b = mount(rows, { storage: store });
    expect(b.view.container.querySelector('[data-board]')!.getAttribute('data-folded')).toBe('false');
  });

  it('marks a stale chip', () => {
    const { view } = mount([fixtureRow('boss', { state: 'stale' })], { storage: memory() });
    expect(view.container.querySelector('[data-chip] [data-stale-mark]')).not.toBeNull();
  });

  it('keeps working when browser storage throws', () => {
    const broken = () => ({
      getItem: () => {
        throw new Error('denied');
      },
      setItem: () => {
        throw new Error('denied');
      }
    });
    const { view } = mount(fixtureBoard(), { storage: broken });
    expect(view.container.querySelector('[data-board]')!.getAttribute('data-folded')).toBe('false');
  });

  it('shows the unsaved Config enemy row and quick picks, and writes nothing until the user adds one', async () => {
    const unsaved = fixtureRow('boss', { key: '', saved: false, state: 'idle', noResult: true });
    const { view, on, row } = mount([unsaved]);
    // the explanation sits behind the info dot beside the quick picks
    const about = view.container.querySelector<HTMLElement>('[data-empty] [data-info-dot]')!;
    expect(about.dataset.infoDot).toContain('time to kill');
    expect(about.dataset.infoDot).toContain('time to lethal');
    expect(row('').dataset.saved).toBe('false');
    expect(row('').dataset.state).toBe('idle');
    const picks = [...view.container.querySelectorAll<HTMLElement>('[data-quick-pick]')].map((b) => b.dataset.quickPick);
    expect(picks).toEqual(['Uber Elder', 'Uber Shaper', 'Tier 16 map boss', 'Tier 16 rare', 'Tier 16 pack', 'Standard map', 'Custom']);
    for (const f of Object.values(on)) expect(f).not.toHaveBeenCalled();
    await fireEvent.click(view.container.querySelector('[data-quick-pick="Uber Elder"]')!);
    expect(on.onadd).toHaveBeenCalledOnce();
    expect((on.onadd.mock.calls[0][0] as enemy.Encounter).Enemy.Stock).toBe('uber-elder-uber');
    await fireEvent.click(row('').querySelector('[data-save-row]')!);
    expect(on.onadd).toHaveBeenLastCalledWith(unsaved.encounter);
  });

  it('marks the quick picks that wait for game data before a click, and adds the standard map through its own event', async () => {
    const unsaved = fixtureRow('boss', { key: '', saved: false, state: 'idle', noResult: true });
    const onaddmap = vi.fn();
    const { view, on } = mount([unsaved], { quickPicks: quickPicks([{ ID: 'uber-elder-uber', Waits: ['MapDeviceRecipes'] }]), onaddmap });
    const uber = view.container.querySelector<HTMLButtonElement>('[data-quick-pick="Uber Elder"]')!;
    expect(uber.disabled).toBe(true);
    expect(uber.dataset.waits).toContain('MapDeviceRecipes');
    expect(view.container.querySelector<HTMLButtonElement>('[data-quick-pick="Uber Shaper"]')!.disabled).toBe(false);
    expect(view.container.querySelector<HTMLElement>('[data-quick-pick-waits] [data-info-dot]')!.dataset.infoDot).toContain('Uber Elder');
    await fireEvent.click(uber);
    expect(on.onadd).not.toHaveBeenCalled();
    await fireEvent.click(view.container.querySelector('[data-quick-pick="Standard map"]')!);
    expect(onaddmap).toHaveBeenCalledOnce();
    expect(on.onadd).not.toHaveBeenCalled();
    await fireEvent.click(view.container.querySelector('[data-quick-pick="Tier 16 pack"]')!);
    expect((on.onadd.mock.calls[0][0] as enemy.Encounter).Settings.Count).toBeGreaterThan(1);
  });
});

describe('"Preview on board"', () => {
  it("adds a second change column with each encounter's change under the what-if", () => {
    const rows = fixtureBoard();
    const [a, b] = rows.filter((r) => r.saved);
    const preview = {
      whatIf: 'node:1:add',
      label: 'Allocate Heart of Flame',
      estimate: false,
      running: false,
      preview: {
        WhatIf: 'Allocate Heart of Flame',
        Rows: [
          { Encounter: a.encounter.Name, BaseDeadSeconds: 10, DeadSeconds: 9, ChangeSeconds: -1 },
          { Encounter: b.encounter.Name, BaseDeadSeconds: 2, DeadSeconds: 2.5, ChangeSeconds: 0.5 }
        ]
      }
    };
    const { cell, view } = mount(rows, { preview });
    expect(view.container.querySelector('[data-head="preview"]')).not.toBeNull();
    expect(Number(cell(a.key, 'preview').dataset.previewChange)).toBe(-1);
    expect(cell(a.key, 'preview').className).toContain('text-better');
    expect(Number(cell(b.key, 'preview').dataset.previewChange)).toBe(0.5);
    expect(cell(b.key, 'preview').className).toContain('text-worse');
    const other = rows.find((r) => r.saved && r !== a && r !== b)!;
    expect(cell(other.key, 'preview').dataset.previewChange).toBeUndefined();
    expect(cell(other.key, 'preview').textContent!.trim()).toBe('-');
    expect(cell(a.key, 'preview').dataset.previewEstimate).toBe('false');
    expect(view.container.querySelector('[data-head="preview"]')!.textContent).not.toContain('est.');
  });

  it('says when the what-if previewed was an estimate in the ranking, while its column is a run', () => {
    const rows = fixtureBoard();
    const [a] = rows.filter((r) => r.saved);
    const preview = {
      whatIf: 'node:1:add',
      label: 'Allocate Heart of Flame',
      estimate: true,
      running: false,
      preview: { WhatIf: 'Allocate Heart of Flame', Rows: [{ Encounter: a.encounter.Name, BaseDeadSeconds: 10, DeadSeconds: 9, ChangeSeconds: -1 }] }
    };
    const { cell, view } = mount(rows, { preview });
    const head = view.container.querySelector<HTMLElement>('[data-head="preview"]')!;
    expect(head.textContent).toContain('est. in ranking');
    expect(cell(a.key, 'preview').dataset.previewEstimate).toBe('true');
  });

  it('has no preview column without a preview', () => {
    const { view } = mount(fixtureBoard());
    expect(view.container.querySelector('[data-head="preview"]')).toBeNull();
  });
});
