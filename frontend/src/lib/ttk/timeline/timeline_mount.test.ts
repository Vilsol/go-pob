// @vitest-environment jsdom

import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, within } from '@testing-library/svelte';
import { readFile } from 'node:fs/promises';
import type { result } from '$lib/types';
import Timeline from './Timeline.svelte';
import { FOLD_KEY, GROUPS_KEY } from './storage';
import type { TimelineProps } from './types';

globalThis.PointerEvent ??= class extends MouseEvent {
  pointerId: number;
  constructor(type: string, init: PointerEventInit = {}) {
    super(type, init);
    this.pointerId = init.pointerId ?? 0;
  }
} as unknown as typeof PointerEvent;
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

afterEach(cleanup);
const pageErrors: string[] = [];
beforeAll(() => {
  window.addEventListener('error', (e) => pageErrors.push(e.error ? String(e.error) : e.message));
});
beforeEach(() => localStorage.clear());
afterEach(() => {
  expect(pageErrors.splice(0, pageErrors.length), 'the mounted timeline threw').toEqual([]);
});

const FIXTURES = `${import.meta.dirname}/../../../../../ttk/result/testdata`;
const cache = new Map<string, result.ResultPlain>();
const fixture = async (name: string) => {
  if (!cache.has(name)) cache.set(name, JSON.parse(await readFile(`${FIXTURES}/${name}.json`, 'utf8')) as result.ResultPlain);
  return cache.get(name)!;
};

const WIDE = { width: 1920, height: 1080 };
// jsdom lays nothing out: the plot falls back to the viewport less the readout and the label column
const LABEL = 150;
const PLOT = 1920 - 520 - LABEL;

const mount = (props: TimelineProps) => render(Timeline, { props: { viewport: WIDE, ...props } });

const q = (el: HTMLElement, sel: string) => el.querySelector<HTMLElement>(sel);
const all = (el: HTMLElement, sel: string) => [...el.querySelectorAll<HTMLElement>(sel)];
const num = (el: HTMLElement | null, key: string) => Number(el!.dataset[key]);
const marker = (el: HTMLElement, name: string) => q(el, `[data-plot] [data-marker="${name}"]`);

describe('the timeline of a boss fight', () => {
  it('shows the median sampled fight by default, with its two markers and the averaged times as ticks', async () => {
    const r = await fixture('boss');
    const { container } = mount({ result: r });
    const root = q(container, '[data-timeline]')!;
    expect(root.dataset.timeline).toBe('plot');
    expect(root.dataset.fight).toBe('sampled');
    expect(root.dataset.pick).toBe('median');
    expect(num(marker(container, 'ttk'), 't')).toBe(r.Median!.DeadSeconds);
    expect(num(marker(container, 'ttl'), 't')).toBe(r.Median!.LethalSeconds);
    expect(num(marker(container, 'avg-ttk'), 't')).toBe(r.Averaged!.DeadSeconds);
    expect(num(marker(container, 'avg-ttl'), 't')).toBe(r.Averaged!.LethalSeconds);
    const tint = q(container, '[data-span="lethal-dead"]')!;
    expect([num(tint, 'start'), num(tint, 'end')]).toEqual([r.Median!.LethalSeconds, r.Median!.DeadSeconds]);
    expect(q(container, '[data-caption]')!.dataset.caption).toBe('sampled');
  });

  it('draws the plot from the result: band, reference diagonal, immune window, phase boundary and the kill-time spread', async () => {
    const r = await fixture('boss');
    const { container } = mount({ result: r });
    const fight = r.Median!;
    expect(q(container, '[data-band]')!.dataset.columns).toBe(String(r.Sampled!.Band.Columns));
    expect(all(container, '[data-band-range]').map((e) => e.dataset.bandRange)).toEqual(['5-95', '25-75']);
    expect(num(marker(container, 'flat'), 't')).toBeCloseTo(fight.PoolDamage / fight.Dead.SidebarDPS, 12);
    const immune = fight.Annotations!.find((a) => a.Kind === 'immune')!;
    const hatched = q(container, '[data-annotation="immune"]')!;
    expect([num(hatched, 'start'), num(hatched, 'end')]).toEqual([immune.StartSeconds, immune.EndSeconds]);
    expect(all(container, '[data-phase-boundary]').map((e) => num(e, 't'))).toEqual(
      fight.Annotations!.filter((a) => a.Kind === 'phase' && a.StartSeconds > 0).map((a) => a.StartSeconds)
    );
    const bins = all(container, '[data-bin]');
    expect(bins.map((b) => num(b, 'runs'))).toEqual(r.Sampled!.Bins!.map((b) => b.Runs));
    expect(bins.map((b) => num(b, 'start'))).toEqual(r.Sampled!.Bins!.map((b) => b.StartSeconds));
    expect(q(container, '[data-series="pool"]')!.getAttribute('d')).toMatch(/^M/);
    expect(q(container, '[data-series="committed"]')!.getAttribute('d')).toMatch(/^M/);
  });

  it('lays out every track kind, with the constant ones folded and counted', async () => {
    const r = await fixture('boss');
    const { container } = mount({ result: r });
    const tracks = r.Median!.Tracks!;
    const constant = tracks.filter((t) => t.Constant || t.Group === 'constant');
    expect(num(q(container, '[data-tracks]'), 'trackCount')).toBe(tracks.length - constant.length + 1);
    expect(num(q(container, '[data-constant]'), 'count')).toBe(constant.length);
    expect(q(container, '[data-track="pace"] [data-pace]')!.dataset.columns).toBe(String(r.Median!.Overview.Columns));
    // dense hits read as density, a stack without listed steps as its per-column range
    expect(q(container, '[data-track="skill:0"] [data-form]')!.dataset.form).toBe('density');
    expect(q(container, '[data-track="poison"] [data-form]')!.dataset.form).toBe('range');
    const flask = r.Median!.Overview.Tracks!.find((t) => t.Track === 'flask')!;
    expect(all(container, '[data-track="flask"] [data-interval]').map((i) => [num(i, 'start'), num(i, 'end')])).toEqual(
      flask.Intervals!.map((i) => [i.StartSeconds, i.EndSeconds])
    );
    // each label carries its one number
    const label = (id: string) => num(q(container, `[data-track="${id}"] [data-label-value]`), 'labelValue');
    expect(label('flask')).toBe(tracks.find((t) => t.ID === 'flask')!.UptimeFraction);
    expect(label('poison')).toBe(tracks.find((t) => t.ID === 'poison')!.MaxValue);
    expect(label('skill:0')).toBe(tracks.find((t) => t.ID === 'skill:0')!.RatePerSecond);
    await fireEvent.click(q(container, '[data-constant-toggle]')!);
    expect(q(container, '[data-group="constant"] [data-track="onslaught"] [data-interval]')).not.toBeNull();
  });

  it('collapses a group and remembers it in browser storage', async () => {
    const r = await fixture('boss');
    const { container } = mount({ result: r });
    const head = q(container, '[data-group-header="stacks"]')!;
    await fireEvent.click(head);
    expect(head.getAttribute('aria-expanded')).toBe('false');
    expect(q(container, '[data-track="poison"]')).toBeNull();
    expect(JSON.parse(localStorage.getItem(GROUPS_KEY)!)).toEqual(['stacks']);
  });

  it('shows the averaged fight when picked, without the ticks and with partly filled chances', async () => {
    const r = await fixture('boss');
    const { container } = mount({ result: r, fight: r.Averaged });
    expect(q(container, '[data-timeline]')!.dataset.fight).toBe('averaged');
    expect(marker(container, 'avg-ttk')).toBeNull();
    expect(num(marker(container, 'ttk'), 't')).toBe(r.Averaged!.DeadSeconds);
    expect(q(container, '[data-caption]')!.dataset.caption).toBe('averaged');
  });

  it('asks the shell for another fight from the selector', async () => {
    const r = await fixture('boss');
    const picks: unknown[] = [];
    const { getByRole } = mount({ result: r, onfight: (p) => picks.push(p) });
    const picker = getByRole('group', { name: 'Which fight is shown' });
    await fireEvent.click(within(picker).getByRole('button', { name: 'Fast' }));
    await fireEvent.click(within(picker).getByRole('button', { name: 'Slow' }));
    await fireEvent.click(within(picker).getByRole('button', { name: 'Averaged' }));
    expect(picks).toEqual([{ pick: 'fast', seed: r.Sampled!.FastSeed }, { pick: 'slow', seed: r.Sampled!.SlowSeed }, { pick: 'averaged' }]);
  });
});

describe('the readout', () => {
  it('shows fight totals until the cursor is on the plot', async () => {
    const r = await fixture('boss');
    const { container } = mount({ result: r });
    const readout = q(container, '[data-readout]')!;
    expect(readout.dataset.readout).toBe('totals');
    expect(num(q(readout, '[data-item="ttk"]'), 'value')).toBe(r.Median!.DeadSeconds);
    expect(num(q(readout, '[data-item="hits"]'), 'value')).toBe(r.Median!.Hits);
  });

  it('steps with the keyboard: ] and [ to TTK and TTL, Home and End, arrows event by event', async () => {
    const r = await fixture('boss');
    const { container, getByRole } = mount({ result: r });
    const plot = getByRole('slider', { name: 'Fight timeline cursor' });
    const at = () => num(q(container, '[data-readout]'), 't');
    await fireEvent.keyDown(plot, { key: ']' });
    expect(at()).toBe(r.Median!.DeadSeconds);
    await fireEvent.keyDown(plot, { key: '[' });
    expect(at()).toBe(r.Median!.LethalSeconds);
    await fireEvent.keyDown(plot, { key: 'Home' });
    expect(at()).toBe(0);
    await fireEvent.keyDown(plot, { key: 'ArrowRight' });
    // no hits are listed in a dense window, so a step is the next column or listed span
    const ov = r.Median!.Overview;
    const next = Math.min(ov.ColumnSeconds, ...(ov.StateSpans ?? []).map((s) => s.StartSeconds).filter((t) => t > 0));
    expect(at()).toBeCloseTo(next, 9);
    await fireEvent.keyDown(plot, { key: 'End' });
    expect(at()).toBe(r.Median!.EndSeconds);
    expect(num(q(container, '[data-cursor]'), 't')).toBe(r.Median!.EndSeconds);
  });

  it('reads the state at the cursor and opens "State n of m"', async () => {
    const r = await fixture('boss');
    const states: number[] = [];
    const { container, getByRole } = mount({ result: r, onstate: (s) => states.push(s) });
    await fireEvent.keyDown(getByRole('slider', { name: 'Fight timeline cursor' }), { key: '[' });
    const readout = q(container, '[data-readout]')!;
    expect(readout.dataset.readout).toBe('cursor');
    const span = r.Median!.Overview.StateSpans!.find((s) => r.Median!.LethalSeconds >= s.StartSeconds && r.Median!.LethalSeconds < s.EndSeconds)!;
    const button = q(readout, '[data-state]')!;
    expect(num(button, 'state')).toBe(span.State);
    expect(num(button, 'stateM')).toBe(r.Median!.Dead.States!.length);
    expect(num(q(readout, '[data-item="per-hit"]'), 'value')).toBe(r.States![span.State].Calc.HitDamage);
    expect(q(readout, '[data-item="track:flask"]')).not.toBeNull();
    await fireEvent.click(button);
    expect(states).toEqual([span.State]);
  });

  it('puts the cursor where the plot is clicked', async () => {
    const r = await fixture('boss');
    const { container, getByRole } = mount({ result: r });
    const plot = getByRole('slider', { name: 'Fight timeline cursor' });
    const x = LABEL + PLOT / 2;
    await fireEvent.pointerDown(plot, { clientX: x, pointerId: 1 });
    await fireEvent.pointerUp(plot, { clientX: x, pointerId: 1 });
    const view = q(container, '[data-timeline]')!.dataset;
    expect(num(q(container, '[data-cursor]'), 't')).toBeCloseTo((Number(view.viewStart) + Number(view.viewEnd)) / 2, 9);
  });
});

describe('zoom, brush and hover', () => {
  it('zooms about the pointer with the wheel and asks for the window at the plot width', async () => {
    vi.useFakeTimers();
    try {
      const r = await fixture('boss');
      const asked: unknown[] = [];
      const { container, getByRole } = mount({ result: r, onwindow: (w) => asked.push(w) });
      const root = q(container, '[data-timeline]')!;
      const end = Number(root.dataset.viewEnd);
      await fireEvent.wheel(getByRole('slider', { name: 'Fight timeline cursor' }), { deltaY: -100, clientX: LABEL });
      await vi.advanceTimersByTimeAsync(200);
      expect(Number(root.dataset.viewStart)).toBe(0);
      expect(Number(root.dataset.viewEnd)).toBeCloseTo(end * 0.8, 9);
      expect(asked).toEqual([{ StartSeconds: 0, EndSeconds: Number(root.dataset.viewEnd), Columns: PLOT }]);
      await fireEvent.dblClick(getByRole('slider', { name: 'Fight timeline cursor' }));
      expect(Number(root.dataset.viewEnd)).toBe(end);
    } finally {
      vi.useRealTimers();
    }
  });

  it('jumps to a preset and states the resolution', async () => {
    const r = await fixture('boss');
    const { container, getByRole } = mount({ result: r });
    const presets = getByRole('group', { name: 'Zoom presets' });
    await fireEvent.click(within(presets).getByRole('button', { name: 'Phase 2' }));
    const phase = r.Median!.Annotations!.find((a) => a.Label === 'Phase 2')!;
    const root = q(container, '[data-timeline]')!;
    expect([Number(root.dataset.viewStart), Number(root.dataset.viewEnd)]).toEqual([phase.StartSeconds, phase.EndSeconds]);
    expect(num(q(container, '[data-resolution]'), 'resolution')).toBeCloseTo((phase.EndSeconds - phase.StartSeconds) / PLOT, 12);
    expect(q(container, '[data-overview] [data-window-start]')!.dataset.windowStart).toBe(String(phase.StartSeconds));
  });

  it('brushes a window, emits it and clears it with Escape', async () => {
    const r = await fixture('boss');
    const brushed: unknown[] = [];
    const { container, getByRole } = mount({ result: r, onbrush: (w) => brushed.push(w) });
    const plot = getByRole('slider', { name: 'Fight timeline cursor' });
    await fireEvent.pointerDown(plot, { clientX: LABEL + 100, pointerId: 1 });
    await fireEvent.pointerMove(plot, { clientX: LABEL + 300, pointerId: 1 });
    await fireEvent.pointerUp(plot, { clientX: LABEL + 300, pointerId: 1 });
    const b = q(container, '[data-brush]')!;
    expect(brushed).toHaveLength(1);
    expect(brushed[0]).toEqual({ start: num(b, 'start'), end: num(b, 'end') });
    expect(num(b, 'end')).toBeGreaterThan(num(b, 'start'));
    await fireEvent.keyDown(plot, { key: 'Escape' });
    expect(brushed.at(-1)).toBeUndefined();
    expect(q(container, '[data-brush]')).toBeNull();
  });

  it('lights the spans and tracks it is given, and reports a hovered span', async () => {
    const r = await fixture('boss');
    const hovered: unknown[] = [];
    const spans = [{ StartSeconds: 4, EndSeconds: 6 }];
    const { container } = mount({ result: r, highlight: { spans, tracks: ['flask'] }, onhover: (h) => hovered.push(h) });
    const lit = q(container, '[data-plot] [data-highlight]')!;
    expect([num(lit, 'start'), num(lit, 'end')]).toEqual([4, 6]);
    expect(q(container, '[data-track="flask"]')!.dataset.lit).toBe('true');
    await fireEvent.pointerEnter(q(container, '[data-annotation="immune"]')!);
    await fireEvent.pointerEnter(q(container, '[data-track="flask"] [data-interval]')!);
    const iv = r.Median!.Overview.Tracks!.find((t) => t.Track === 'flask')!.Intervals![0];
    const immune = r.Median!.Annotations!.find((a) => a.Kind === 'immune')!;
    expect(hovered).toEqual([
      { annotation: 'immune', startSeconds: immune.StartSeconds, endSeconds: immune.EndSeconds },
      { track: 'flask', startSeconds: iv.StartSeconds, endSeconds: iv.EndSeconds }
    ]);
  });

  it('draws the previous run as a ghost', async () => {
    const r = await fixture('boss');
    const baseline = { GhostEndSeconds: 9, GhostPoolDamage: r.Averaged!.Overview.PoolMinDamage } as unknown as result.SummaryPlain;
    const { container } = mount({ result: r, baseline });
    expect(num(q(container, '[data-ghost="baseline"]'), 'end')).toBe(9);
    expect(q(container, '[data-ghost="baseline-committed"]')).toBeNull();
  });

  it("draws the previous run's committed damage as a second ghost when the baseline kept it", async () => {
    const r = await fixture('boss');
    const pool = r.Averaged!.Overview.PoolMinDamage;
    const baseline = { GhostEndSeconds: 9, GhostPoolDamage: pool, GhostCommittedDamage: pool } as unknown as result.SummaryPlain;
    const { container } = mount({ result: r, baseline });
    expect(num(q(container, '[data-ghost="baseline-committed"]'), 'end')).toBe(9);
  });

  it("draws a window's own ghosts over its columns, so they follow zoom, in place of the summary's", async () => {
    const r = await fixture('boss');
    const f = r.Median!;
    const o = f.Overview;
    const end = o.StartSeconds + o.Columns * o.ColumnSeconds;
    const baseline = { GhostEndSeconds: 9, GhostPoolDamage: r.Averaged!.Overview.PoolMinDamage } as unknown as result.SummaryPlain;
    const trace = { ...o, GhostPoolDamage: o.PoolMinDamage, GhostCommittedDamage: o.CommittedMinDamage } as result.WindowPlain;
    const { container } = mount({ result: r, fight: f, baseline, trace });
    const g = q(container, '[data-ghost="baseline"]')!;
    expect(g.dataset.ghostWindow).toBe('true');
    expect(num(g, 'end')).toBe(end);
    expect(q(container, '[data-ghost="baseline-committed"]')!.dataset.ghostWindow).toBe('true');
    const plain = mount({ result: r, fight: f, baseline, trace: o });
    expect(q(plain.container, '[data-ghost="baseline"]')!.dataset.ghostWindow).toBe('false');
    expect(num(q(plain.container, '[data-ghost="baseline"]'), 'end')).toBe(9);
  });

  it('folds to the 48 px strip with its two markers, and stays folded', async () => {
    const r = await fixture('boss');
    const first = mount({ result: r });
    await fireEvent.click(q(first.container, '[data-fold]')!);
    const strip = q(first.container, '[data-strip]')!;
    expect(strip.getAttribute('height')).toBe('48');
    expect(num(q(strip, '[data-marker="ttk"]'), 't')).toBe(r.Median!.DeadSeconds);
    expect(num(q(strip, '[data-marker="ttl"]'), 't')).toBe(r.Median!.LethalSeconds);
    expect(localStorage.getItem(FOLD_KEY)).toBe('true');
    cleanup();
    const again = mount({ result: r });
    expect(q(again.container, '[data-timeline]')!.dataset.folded).toBe('true');
  });
});

describe('the other forms, from their fixtures', () => {
  it('replaces the plot of a two-hit kill with the hit ladder', async () => {
    const r = await fixture('two-hit');
    const { container } = mount({ result: r });
    expect(q(container, '[data-timeline]')!.dataset.timeline).toBe('ladder');
    expect(q(container, '[data-plot]')).toBeNull();
    const outcomes = r.Hits.Outcomes!;
    const slots = all(container, '[data-slot]');
    expect(slots.map((s) => num(s, 't'))).toEqual(outcomes.slice(0, slots.length).map((o) => o.Seconds));
    expect(slots.map((s) => num(s, 'p'))).toEqual(outcomes.slice(0, slots.length).map((o) => o.ProbabilityFraction));
    expect(num(slots.at(-1)!, 'cum')).toBeGreaterThanOrEqual(0.999);
    expect(num(q(container, '[data-windup]'), 't')).toBe(outcomes[0].Seconds);
    const rows = all(container, '[data-outcome]');
    expect(rows.map((x) => num(x, 'outcome'))).toEqual(outcomes.slice(0, slots.length).map((o) => o.Hits));
    expect(num(q(container, '[data-tail]'), 'tail')).toBe(outcomes.length - slots.length);
    await fireEvent.click(q(container, '[data-tail]')!);
    expect(all(container, '[data-outcome]')).toHaveLength(outcomes.length);
    expect(all(container, '[data-breakpoint]').map((b) => num(b, 'kills'))).toEqual(r.Levers!.Breakpoints!.map((b) => b.KillsFraction));
    // the fixture predates Levers.SlackFraction: the ladder writes no slack it was not given
    expect(q(container, '[data-slack]')).toBeNull();
    expect(num(q(container, '[data-one-shot]'), 'oneShot')).toBe(r.Hits.OneShotFraction);
    cleanup();
    const given = mount({ result: { ...r, Levers: { ...r.Levers!, SlackFraction: 0.36 } } });
    expect(num(q(given.container, '[data-slack]'), 'slack')).toBe(0.36);
  });

  it('folds every track of a short kill into "constant", hides pace and reads out the hits as a table', async () => {
    const r = await fixture('two-hit');
    const { container } = mount({ result: r });
    expect(num(q(container, '[data-constant]'), 'count')).toBe(r.Median!.Tracks!.length);
    expect(q(container, '[data-track="pace"]')).toBeNull();
    const hits = all(container, '[data-hit-row]');
    expect(hits.map((h) => [num(h, 't'), h.dataset.kind])).toEqual(r.Median!.Overview.HitMarks!.map((h) => [h.TimeSeconds, h.Kind]));
  });

  it('writes a four-minute fight in minutes and seconds and draws its hits as density', async () => {
    const r = await fixture('four-minute');
    const { container, getByRole } = mount({ result: r });
    expect(num(marker(container, 'ttk'), 't')).toBe(r.Median!.DeadSeconds);
    expect(all(container, '[data-tick] text').map((t) => t.textContent)).toContain('2:00');
    expect(q(container, '[data-track="skill:0"] [data-form]')!.dataset.form).toBe('density');
    const labels = within(getByRole('group', { name: 'Zoom presets' }))
      .getAllByRole('button')
      .map((b) => b.textContent);
    expect(labels).toEqual(['All', 'First 10 s', 'Around TTL', 'Last 10 s']);
  });

  it('hatches the span between the low and high TTK of a ranged result', async () => {
    const r = await fixture('ranged');
    const { container } = mount({ result: r });
    const span = q(container, '[data-span="ranged"]')!;
    expect([num(span, 'start'), num(span, 'end')]).toEqual([r.Ranged!.AllLow.DeadSeconds, r.Ranged!.AllHigh.DeadSeconds]);
    expect(num(marker(container, 'ranged-low'), 't')).toBe(r.Ranged!.AllLow.DeadSeconds);
    expect(num(marker(container, 'ranged-high'), 't')).toBe(r.Ranged!.AllHigh.DeadSeconds);
  });

  it('gives a pack one ladder row per enemy kind, the alive line and each enemy’s lethal and death', async () => {
    const r = await fixture('pack');
    const { container } = mount({ result: r });
    expect(q(container, '[data-ladder]')!.dataset.ladder).toBe('pack');
    const kinds = all(container, '[data-ladder-kind]');
    expect(kinds.map((k) => k.dataset.ladderKind)).toEqual(r.Pack!.Kinds!.map((k) => k.Label));
    kinds.forEach((k, i) => expect(num(q(k, '[data-slot]'), 't')).toBe(r.Pack!.Kinds![i].Hits.Outcomes![0].Seconds));
    expect(num(q(container, '[data-alive]'), 'steps')).toBe(r.Pack!.Alive!.length);
    const enemies = all(container, '[data-ladder] [data-enemy]');
    expect(enemies.map((e) => [num(e, 'lethal'), num(e, 'dead')])).toEqual(r.Pack!.Enemies!.map((e) => [e.LethalSeconds, e.DeadSeconds]));
  });

  it('says a fight was not killed within the cap instead of drawing the two markers', async () => {
    const r = await fixture('not-killed');
    const { container } = mount({ result: r });
    expect(marker(container, 'ttk')).toBeNull();
    expect(marker(container, 'ttl')).toBeNull();
    expect(num(marker(container, 'cap'), 't')).toBe(r.Status.CapSeconds);
    expect(all(container, '[data-bin]')).toHaveLength(0);
    expect(num(q(container, '[data-readout] [data-item="cap"]'), 'value')).toBe(r.Status.CapSeconds);
  });
});

describe('narrow widths and short screens', () => {
  it('moves the readout under the plot as a strip under 1500 px', async () => {
    const r = await fixture('boss');
    const { container } = mount({ result: r, viewport: { width: 1400, height: 1000 } });
    expect(q(container, '[data-timeline]')!.dataset.width).toBe('mid');
    expect(q(container, '[data-readout]')!.dataset.form).toBe('strip');
  });

  it('moves the presets into a menu under 1200 px, keeping each label’s number', async () => {
    const r = await fixture('boss');
    const { container, getByRole } = mount({ result: r, viewport: { width: 1100, height: 1000 } });
    expect(getByRole('button', { name: 'Zoom' }).dataset.presets).toBe('4');
    expect(q(container, '[data-track="flask"] [data-label-value]')).not.toBeNull();
  });

  it('becomes the plot alone at 140 px with its two markers and a list of tracks on a phone', async () => {
    const r = await fixture('boss');
    const { container, getByRole } = mount({ result: r, viewport: { width: 390, height: 769 } });
    expect(q(container, '[data-timeline]')!.dataset.width).toBe('phone');
    expect(q(container, '[data-overview]')).toBeNull();
    expect(q(container, '[data-band]')).toBeNull();
    expect(marker(container, 'ttk')).not.toBeNull();
    expect(q(container, '[data-tracks]')!.dataset.list).toBe('true');
    expect(q(container, '[data-readout]')).toBeNull();
    await fireEvent.keyDown(getByRole('slider', { name: 'Fight timeline cursor' }), { key: ']' });
    expect(q(container, '[data-readout]')!.dataset.form).toBe('sheet');
  });

  it('starts the track groups collapsed under 800 px of height, all but pace', async () => {
    const r = await fixture('boss');
    const { container } = mount({ result: r, viewport: { width: 1920, height: 700 } });
    const heads = all(container, '[data-group-header]');
    expect(heads.map((h) => [h.dataset.groupHeader, h.getAttribute('aria-expanded')])).toEqual(
      heads.map((h) => [h.dataset.groupHeader, String(h.dataset.groupHeader === 'pace')])
    );
  });
});

describe('the forms a window reaches when it is narrow or chance-driven', () => {
  // a trace over the shown fight with its listed elements replaced, as a zoomed window answers
  const traceOf = (f: result.FightPlain, change: Partial<result.WindowPlain>) => ({ ...f.Overview, ...change }) as result.WindowPlain;
  const marks = (times: number[]) =>
    times.map((t, i) => ({ TimeSeconds: t, Ordinal: i + 1, Skill: 0, Enemy: 0, Kind: (['hit', 'crit', 'miss'] as const)[i % 3], Damage: 1, PoolDamage: 1 }));

  it('draws single hits marked hit, crit or miss when no two fall within 3 px, else density', async () => {
    const r = await fixture('boss');
    const f = r.Median!;
    const sparse = mount({ result: r, trace: traceOf(f, { HitCount: 3, HitMarks: marks([1, 3, 5]) }) });
    const row = q(sparse.container, '[data-track="skill:0"]')!;
    expect(q(row, '[data-form]')!.dataset.form).toBe('hits');
    expect(all(row, '[data-hit]').map((h) => [num(h, 't'), h.dataset.kind])).toEqual([
      [1, 'hit'],
      [3, 'crit'],
      [5, 'miss']
    ]);
    cleanup();
    // 1 ms apart is well under 3 px at this zoom
    const dense = mount({ result: r, trace: traceOf(f, { HitCount: 3, HitMarks: marks([1, 1.001, 5]) }) });
    expect(q(dense.container, '[data-track="skill:0"] [data-form]')!.dataset.form).toBe('density');
  });

  it('draws an interval shorter than a pixel as the share of its column it covered', async () => {
    const r = await fixture('boss');
    const f = r.Median!;
    const flask = f.Overview.Tracks!.find((t) => t.Track === 'flask')!;
    const flicker = { ...flask, ElementCount: 2, Intervals: [{ ...flask.Intervals![0], StartSeconds: 1, EndSeconds: 1.0001 }, flask.Intervals![1]] };
    const { container } = mount({ result: r, trace: traceOf(f, { Tracks: f.Overview.Tracks!.map((t) => (t.Track === 'flask' ? flicker : t)) }) });
    const row = q(container, '[data-track="flask"]')!;
    expect(q(row, '[data-form]')!.dataset.form).toBe('coverage');
    const runs = all(row, '[data-coverage]');
    expect(runs.length).toBeGreaterThan(0);
    for (const run of runs) expect(Number(run.getAttribute('opacity'))).toBe(num(run, 'coverage'));
  });

  it('fills a chance-driven state in the averaged fight by its probability', async () => {
    const r = await fixture('boss');
    const f = r.Averaged!;
    const flask = f.Overview.Tracks!.find((t) => t.Track === 'flask')!;
    const chance = { ...flask, Intervals: flask.Intervals!.map((i) => ({ ...i, ProbabilityFraction: 0.4 })) };
    const { container } = mount({ result: r, fight: f, trace: traceOf(f, { Tracks: f.Overview.Tracks!.map((t) => (t.Track === 'flask' ? chance : t)) }) });
    const rects = all(container, '[data-track="flask"] [data-interval]');
    expect(rects.map((x) => [num(x, 'p'), x.getAttribute('opacity')])).toEqual(chance.Intervals.map(() => [0.4, '0.4']));
  });

  it('draws a listed step series as steps, here the pack’s alive count in the constant fold', async () => {
    const r = await fixture('pack');
    const { container } = mount({ result: r });
    await fireEvent.click(q(container, '[data-constant-toggle]')!);
    const alive = r.Median!.Overview.Tracks!.find((t) => t.Track === 'alive')!;
    expect(num(q(container, '[data-track="alive"] [data-form="steps"]'), 'steps')).toBe(alive.Steps!.length);
  });

  it('draws the low-life and cull levels of a long fight', async () => {
    const r = await fixture('four-minute');
    const { container } = mount({ result: r });
    const levels = r.Median!.Annotations!.filter((a) => a.Kind === 'low-life' || a.Kind === 'cull');
    expect(all(container, '[data-level]').map((l) => [l.dataset.level, num(l, 'fraction')])).toEqual(levels.map((a) => [a.Kind, a.LevelFraction]));
  });
});

describe('touch and the overview drive the same scale', () => {
  it('pinches the plot with two pointers', async () => {
    const r = await fixture('four-minute');
    const { container, getByRole } = mount({ result: r });
    const plot = getByRole('slider', { name: 'Fight timeline cursor' });
    const root = q(container, '[data-timeline]')!;
    const before = Number(root.dataset.viewEnd) - Number(root.dataset.viewStart);
    await fireEvent.pointerDown(plot, { clientX: LABEL + 400, pointerId: 1 });
    await fireEvent.pointerDown(plot, { clientX: LABEL + 500, pointerId: 2 });
    await fireEvent.pointerMove(plot, { clientX: LABEL + 700, pointerId: 2 });
    await fireEvent.pointerUp(plot, { clientX: LABEL + 700, pointerId: 2 });
    await fireEvent.pointerUp(plot, { clientX: LABEL + 400, pointerId: 1 });
    expect(Number(root.dataset.viewEnd) - Number(root.dataset.viewStart)).toBeCloseTo(before / 3, 6);
    expect(q(container, '[data-brush]')).toBeNull();
  });

  it('drags the overview window', async () => {
    const r = await fixture('four-minute');
    const { container, getByRole } = mount({ result: r });
    await fireEvent.click(within(getByRole('group', { name: 'Zoom presets' })).getByRole('button', { name: 'First 10 s' }));
    const overview = q(container, '[data-overview] svg')!;
    const ov = q(container, '[data-overview]')!.dataset;
    const total = Number(ov.end) - Number(ov.start);
    await fireEvent.pointerDown(overview, { clientX: 1, pointerId: 1 });
    await fireEvent.pointerMove(overview, { clientX: 1 + PLOT / 10, pointerId: 1 });
    await fireEvent.pointerUp(overview, { clientX: 1 + PLOT / 10, pointerId: 1 });
    const root = q(container, '[data-timeline]')!;
    expect(Number(root.dataset.viewStart)).toBeCloseTo(total / 10, 6);
    expect(Number(root.dataset.viewEnd) - Number(root.dataset.viewStart)).toBeCloseTo(10, 6);
  });

  it('scrubs the cursor with a drag on a phone', async () => {
    const r = await fixture('boss');
    const { container, getByRole } = mount({ result: r, viewport: { width: 390, height: 769 } });
    const plot = getByRole('slider', { name: 'Fight timeline cursor' });
    await fireEvent.pointerDown(plot, { clientX: 100, pointerId: 1 });
    await fireEvent.pointerMove(plot, { clientX: 200, pointerId: 1 });
    const mid = num(q(container, '[data-readout]'), 't');
    await fireEvent.pointerMove(plot, { clientX: 250, pointerId: 1 });
    await fireEvent.pointerUp(plot, { clientX: 250, pointerId: 1 });
    expect(num(q(container, '[data-readout]'), 't')).toBeGreaterThan(mid);
    expect(q(container, '[data-brush]')).toBeNull();
  });
});

describe('what the shell wires', () => {
  it('shares its scale and its pixel layout with the account panel', async () => {
    const { createTimeScale } = await import('./scale');
    const r = await fixture('boss');
    const scale = createTimeScale();
    const layouts: unknown[] = [];
    const stop = scale.layout.subscribe((l) => layouts.push(l));
    const { container } = mount({ result: r, scale });
    expect(layouts.at(-1)).toEqual({ gutter: LABEL, width: PLOT });
    scale.set({ start: 2, end: 4 });
    await Promise.resolve();
    expect(q(container, '[data-timeline]')!.dataset.viewStart).toBe('2');
    stop();
  });

  it('brings a cursor set from outside into view', async () => {
    const r = await fixture('four-minute');
    const view = mount({ result: r });
    await fireEvent.click(within(view.getByRole('group', { name: 'Zoom presets' })).getByRole('button', { name: 'First 10 s' }));
    await view.rerender({ result: r, viewport: WIDE, cursor: r.Median!.LethalSeconds });
    const root = q(view.container, '[data-timeline]')!;
    expect(Number(root.dataset.viewEnd)).toBeCloseTo(r.Median!.LethalSeconds, 9);
    expect(num(q(view.container, '[data-readout]'), 't')).toBe(r.Median!.LethalSeconds);
  });

  it('labels a dimmed result', async () => {
    const r = await fixture('boss');
    const { container } = mount({ result: { ...r, Median: undefined, Sampled: undefined }, dimmed: true });
    expect(q(container, '[data-timeline]')!.dataset.dimmed).toBe('true');
    expect(q(container, '[data-dimmed-note]')!.textContent).toContain('while the sampled fights run');
  });

  it('marks how much of the pool each expected hit leaves done', async () => {
    const r = await fixture('two-hit');
    const { container } = mount({ result: r });
    expect(all(container, '[data-pool-mark]').map((m) => num(m, 'poolMark'))).toEqual(r.Levers!.CumulativeDamage!.map((c) => c / r.Averaged!.PoolDamage));
    expect(num(q(container, '[data-segment="overkill"]'), 'damage')).toBe(r.Averaged!.Dead.OverkillDamage);
  });
});

describe('a fight from the spread', () => {
  it('offers the fight behind a distribution bar when the shell shows one, and says which it is', async () => {
    const r = await fixture('boss');
    const bin = r.Sampled!.Bins![3];
    const fight = { ...r.Median!, Pick: 'bin', Seed: bin.Seed } as result.FightPlain;
    const picks: unknown[] = [];
    const { container, getByRole } = mount({ result: r, fight, onfight: (p) => picks.push(p) });
    const option = within(getByRole('group', { name: 'Which fight is shown' })).getByRole('button', { name: 'From the spread' });
    expect(option.getAttribute('aria-pressed')).toBe('true');
    expect(q(container, '[data-caption]')!.textContent).toContain('from the bar picked in the spread');
    await fireEvent.click(option);
    expect(picks).toEqual([{ pick: 'bin', seed: bin.Seed }]);
  });
});

describe('the readout held elsewhere on the page', () => {
  it('renders in the given element in its panel form at every width, and leaves with the timeline', async () => {
    const r = await fixture('boss');
    for (const width of [1920, 1280, 390]) {
      const target = document.body.appendChild(document.createElement('div'));
      const { container, unmount } = render(Timeline, { props: { result: r, viewport: { width, height: 1000 }, readoutTarget: target } });
      expect(q(container, 'aside[data-readout]'), `${width}`).toBeNull();
      expect(q(target, 'aside[data-readout]')?.dataset.form, `${width}`).toBe('panel');
      unmount();
      expect(target.children.length, `${width}`).toBe(0);
      target.remove();
    }
  });
});
