// @vitest-environment jsdom

import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, within } from '@testing-library/svelte';
import { readFile } from 'node:fs/promises';
import type { result } from '$lib/types';
import Timeline from './Timeline.svelte';
import { createTimeScale } from './scale';
import { columnAt } from './series';
import type { TimelineProps } from './types';

globalThis.PointerEvent ??= class extends MouseEvent {
  pointerId: number;
  pointerType: string;
  constructor(type: string, init: PointerEventInit = {}) {
    super(type, init);
    this.pointerId = init.pointerId ?? 0;
    this.pointerType = init.pointerType ?? 'mouse';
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
// jsdom lays nothing out: the plot falls back to the viewport less the app's sidebar, the inspector and the label column,
// and every row of the panel shares that width; pointer x is measured from the plot's own left edge
const PLOT = 1920 - 320 - 272 - 148 - 60;

const mount = (props: TimelineProps) => render(Timeline, { props: { viewport: WIDE, ...props } });

const q = (el: HTMLElement, sel: string) => el.querySelector<HTMLElement>(sel);
const all = (el: HTMLElement, sel: string) => [...el.querySelectorAll<HTMLElement>(sel)];
const num = (el: HTMLElement | null, key: string) => Number(el!.dataset[key]);
const marker = (el: HTMLElement, name: string) => q(el, `[data-plot] [data-marker="${name}"]`);
const view = (el: HTMLElement) => {
  const d = q(el, '[data-timeline]')!.dataset;
  return { start: Number(d.viewStart), end: Number(d.viewEnd) };
};
const timeAtX = (el: HTMLElement, x: number) => {
  const v = view(el);
  return v.start + (x / PLOT) * (v.end - v.start);
};
const plotOf = (getByRole: (role: string, o: { name: string }) => HTMLElement) => getByRole('slider', { name: 'Fight timeline cursor' });

describe('the timeline of a boss fight', () => {
  it('shows the median sampled fight by default, with its two markers and the averaged times as ticks', async () => {
    const r = await fixture('boss');
    const { container } = mount({ result: r });
    const root = q(container, '[data-timeline]')!;
    expect(root.dataset.timeline).toBe('plot');
    expect(root.dataset.fight).toBe('sampled');
    expect(root.dataset.pick).toBe('median');
    expect(num(root, 'plotWidth')).toBe(PLOT);
    expect(num(marker(container, 'ttk'), 't')).toBe(r.Median!.DeadSeconds);
    expect(num(marker(container, 'ttl'), 't')).toBe(r.Median!.LethalSeconds);
    expect(q(container, '[data-marker-label="ttk"]')!.textContent).toBe(`TTK ${r.Median!.DeadSeconds.toFixed(2)}`);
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
    const hatched = q(container, '[data-plot] [data-annotation="immune"]')!;
    expect([num(hatched, 'start'), num(hatched, 'end')]).toEqual([immune.StartSeconds, immune.EndSeconds]);
    expect(all(container, '[data-plot] [data-phase-boundary]').map((e) => num(e, 't'))).toEqual(
      fight.Annotations!.filter((a) => a.Kind === 'phase' && a.StartSeconds > 0).map((a) => a.StartSeconds)
    );
    const bins = all(container, '[data-bin]');
    expect(bins.map((b) => num(b, 'runs'))).toEqual(r.Sampled!.Bins!.map((b) => b.Runs));
    expect(bins.map((b) => num(b, 'start'))).toEqual(r.Sampled!.Bins!.map((b) => b.StartSeconds));
    expect(q(container, '[data-series="pool"]')!.getAttribute('d')).toMatch(/^M/);
    expect(q(container, '[data-series="committed"]')!.getAttribute('d')).toMatch(/^M/);
  });

  it('lays out one row per track on the plot’s width, with the constant ones folded and counted', async () => {
    const r = await fixture('boss');
    const { container } = mount({ result: r });
    const tracks = r.Median!.Tracks!;
    const constant = tracks.filter((t) => t.Constant || t.Group === 'constant');
    // pace, the build's tracks and the enemy
    expect(num(q(container, '[data-tracks]'), 'trackCount')).toBe(tracks.length - constant.length + 2);
    expect(all(container, '[data-tracks] [data-track] svg').every((s) => s.getAttribute('width') === String(PLOT))).toBe(true);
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
    expect(q(container, '[data-track="onslaught"][data-group="constant"] [data-interval]')).not.toBeNull();
  });

  it('draws the enemy row from the fight’s annotations, with help on the rows every build has', async () => {
    const r = await fixture('boss');
    const { container } = mount({ result: r });
    const fight = r.Median!;
    const enemy = q(container, '[data-track="enemy"]')!;
    const immune = fight.Annotations!.find((a) => a.Kind === 'immune')!;
    expect(num(q(enemy, '[data-annotation="immune"]'), 'start')).toBe(immune.StartSeconds);
    expect(num(q(enemy, '[data-label-value]'), 'labelValue')).toBe(fight.Annotations!.filter((a) => a.Kind === 'phase').length);
    for (const row of ['pace', 'enemy']) expect(q(container, `[data-track="${row}"] [data-info-dot]`), row).not.toBeNull();
    expect(q(container, '[data-constant] [data-info-dot]')!.dataset.infoDot).toContain('Onslaught');
    expect(q(container, '.group-title [data-info-dot]')!.dataset.infoDot).toContain('Pace, Enemy and the constant row');
  });

  it('shows the averaged fight when picked, without the ticks', async () => {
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

describe('one cursor through the plot and every track', () => {
  it('shows the whole fight’s totals until the pointer is on the axis', async () => {
    const r = await fixture('boss');
    const { container } = mount({ result: r });
    const f = r.Median!;
    const readout = q(container, '[data-readout]')!;
    expect(readout.dataset.readout).toBe('totals');
    expect(num(q(readout, '[data-readout-figure]'), 'readoutFigure')).toBe(f.DeadSeconds);
    const sources = f.Ledgers!.flatMap((l) => l.Sources!.map((s) => s.Damage)).reduce((a, b) => a + b, 0);
    expect(num(q(readout, '[data-item="dealt"]'), 'value')).toBeCloseTo(sources, 6);
    expect(num(q(readout, '[data-item="hits"]'), 'value')).toBe(f.Overview.HitCount);
    expect(num(q(readout, '[data-item="track:flask"]'), 'value')).toBe(f.Tracks!.find((t) => t.ID === 'flask')!.UptimeFraction);
    expect(num(q(readout, '[data-item="track:poison"]'), 'value')).toBe(f.Tracks!.find((t) => t.ID === 'poison')!.MaxValue);
    const immune = f.Annotations!.find((a) => a.Kind === 'immune')!;
    expect(num(q(readout, '[data-item="immune"]'), 'value')).toBeCloseTo(immune.EndSeconds - immune.StartSeconds, 9);
  });

  it('hovering the plot moves one cursor through it and every track, each with its own value, and the tooltip', async () => {
    const r = await fixture('boss');
    const { container, getByRole } = mount({ result: r });
    const f = r.Median!;
    const x = PLOT * 0.4;
    await fireEvent.pointerMove(plotOf(getByRole), { clientX: x });
    const t = timeAtX(container, x);
    const readout = q(container, '[data-readout]')!;
    expect(readout.dataset.readout).toBe('cursor');
    expect(num(readout, 't')).toBeCloseTo(t, 9);
    expect(num(q(container, '[data-plot] [data-cursor]'), 't')).toBeCloseTo(t, 9);
    // every track row carries the cursor at the same x, and its own value there
    for (const row of all(container, '[data-tracks] [data-track]'))
      expect(Number(q(row, '[data-track-cursor]')!.style.left.replace('px', '')), row.dataset.track).toBeCloseTo(x, 6);
    const col = columnAt(f.Overview, t);
    expect(num(q(container, '[data-track="pace"] [data-track-value]'), 'trackValue')).toBe(f.Overview.PaceFraction![col]);
    const poison = f.Overview.Tracks!.find((s) => s.Track === 'poison')!;
    expect(num(q(container, '[data-track="poison"] [data-track-value]'), 'trackValue')).toBe(poison.MaxValue![col]);
    const flask = f.Overview.Tracks!.find((s) => s.Track === 'flask')!.Intervals!;
    const on = flask.find((i) => t >= i.StartSeconds && t < i.EndSeconds);
    const flaskValue = num(q(container, '[data-track="flask"] [data-track-value]'), 'trackValue');
    if (on) expect(flaskValue).toBeCloseTo(on.EndSeconds - t, 9);
    else expect(flaskValue).toBeLessThanOrEqual(0);
    // the tooltip: pool and pending at that column, and the pace
    const tip = q(container, '[data-tip]')!;
    expect(num(q(tip, '[data-tip-pool]'), 'tipPool')).toBe(f.Overview.PoolMinDamage![col]);
    expect(num(q(tip, '[data-tip-pending]'), 'tipPending')).toBe(f.Overview.PoolMinDamage![col] - f.Overview.CommittedMinDamage![col]);
    expect(num(q(tip, '[data-tip-pace]'), 'tipPace')).toBe(f.Overview.PaceFraction![col]);
    expect(tip.classList.contains('flip')).toBe(false);
    // the inspector's first block reads the same values
    expect(num(q(readout, '[data-item="pool"]'), 'value')).toBe(f.Overview.PoolMinDamage![col]);
    expect(num(q(readout, '[data-item="track:poison"]'), 'value')).toBe(poison.MaxValue![col]);
    await fireEvent.pointerLeave(plotOf(getByRole));
    expect(q(container, '[data-readout]')!.dataset.readout).toBe('totals');
    expect(q(container, '[data-track-cursor]')).toBeNull();
  });

  it('flips the tooltip and the track labels near the right edge, and scrubs from the tracks too', async () => {
    const r = await fixture('boss');
    const { container, getByRole } = mount({ result: r });
    await fireEvent.pointerMove(q(container, '[data-tracks]')!, { clientX: PLOT * 0.9 });
    expect(num(q(container, '[data-readout]'), 't')).toBeCloseTo(timeAtX(container, PLOT * 0.9), 9);
    const labels = all(container, '[data-track-value]');
    expect(labels.length).toBeGreaterThan(0);
    expect(labels.every((v) => v.dataset.flip === 'true')).toBe(true);
    await fireEvent.pointerMove(plotOf(getByRole), { clientX: PLOT * 0.9 });
    expect(q(container, '[data-tip]')!.classList.contains('flip')).toBe(true);
  });

  it('steps with the keyboard: ] and [ to TTK and TTL, Home and End, arrows event by event', async () => {
    const r = await fixture('boss');
    const { container, getByRole } = mount({ result: r });
    const plot = plotOf(getByRole);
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
    // the keyboard drives the same cursor through the tracks
    expect(all(container, '[data-tracks] [data-track-cursor]').length).toBe(num(q(container, '[data-tracks]'), 'trackCount'));
    await fireEvent.keyDown(plot, { key: 'Escape' });
    expect(q(container, '[data-readout]')!.dataset.readout).toBe('totals');
  });

  it('reads the state at the cursor and opens "State n of m"', async () => {
    const r = await fixture('boss');
    const states: number[] = [];
    const { container, getByRole } = mount({ result: r, onstate: (s) => states.push(s) });
    await fireEvent.keyDown(plotOf(getByRole), { key: '[' });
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

  it('marks the values that have a source: pool, pending, per hit, pace and a simulated track with the Config value it replaced', async () => {
    const r = await fixture('boss');
    const { container, getByRole } = mount({ result: r });
    await fireEvent.keyDown(plotOf(getByRole), { key: '[' });
    const readout = q(container, '[data-readout]')!;
    for (const item of ['pool', 'pending', 'per-hit', 'pace'])
      expect(q(readout, `[data-item="${item}"] [data-sourced]`)!.dataset.sourced, item).not.toBe('none');
    const flask = r.Owned!.find((o) => o.Track === 'flask')!;
    expect(q(readout, '[data-item="track:flask"] [data-sourced]')!.dataset.sourced).toContain(`Config says ${flask.ConfigValue}`);
  });
});

describe('zoom, selection and hover', () => {
  it('zooms the plot and every track about the pointer with the wheel and asks for the window at the plot width', async () => {
    vi.useFakeTimers();
    try {
      const r = await fixture('boss');
      const asked: unknown[] = [];
      const { container, getByRole } = mount({ result: r, onwindow: (w) => asked.push(w) });
      const end = view(container).end;
      const flaskBefore = q(container, '[data-track="flask"] [data-interval]')!.getAttribute('width');
      await fireEvent.wheel(plotOf(getByRole), { deltaY: -100, clientX: 0 });
      await vi.advanceTimersByTimeAsync(200);
      expect(view(container).start).toBe(0);
      expect(view(container).end).toBeCloseTo(end * 0.8, 9);
      expect(asked).toEqual([{ StartSeconds: 0, EndSeconds: view(container).end, Columns: PLOT }]);
      expect(q(container, '[data-track="flask"] [data-interval]')!.getAttribute('width')).not.toBe(flaskBefore);
      expect(num(q(container, '[data-overview] [data-window-end]'), 'windowEnd')).toBeCloseTo(end * 0.8, 9);
      // a double click on the zoom strip returns to the whole fight
      await fireEvent.dblClick(q(container, '[data-overview]')!);
      expect(view(container).end).toBe(end);
    } finally {
      vi.useRealTimers();
    }
  });

  it('zooms to a span dragged on the strip, moves the window dragged from inside it, and the ticks follow', async () => {
    const r = await fixture('four-minute');
    const { container } = mount({ result: r });
    const strip = q(container, '[data-overview]')!;
    const whole = view(container);
    await fireEvent.pointerDown(strip, { clientX: PLOT * 0.25, pointerId: 1 });
    await fireEvent.pointerMove(strip, { clientX: PLOT * 0.5, pointerId: 1 });
    await fireEvent.pointerUp(strip, { clientX: PLOT * 0.5, pointerId: 1 });
    expect(view(container).start).toBeCloseTo(whole.end * 0.25, 6);
    expect(view(container).end).toBeCloseTo(whole.end * 0.5, 6);
    const ticks = all(container, '[data-tick]').map((t) => num(t, 'tick'));
    expect(ticks.length).toBeGreaterThan(1);
    expect(ticks.every((t) => t >= whole.end * 0.25 - 1e-6 && t <= whole.end * 0.5 + 1e-6)).toBe(true);
    // from inside the window a drag moves it
    await fireEvent.pointerDown(strip, { clientX: PLOT * 0.3, pointerId: 2 });
    await fireEvent.pointerMove(strip, { clientX: PLOT * 0.4, pointerId: 2 });
    await fireEvent.pointerUp(strip, { clientX: PLOT * 0.4, pointerId: 2 });
    expect(view(container).start).toBeCloseTo(whole.end * 0.35, 6);
    expect(view(container).end - view(container).start).toBeCloseTo(whole.end * 0.25, 6);
  });

  it('selects a window with a drag, names it on the Reset chip and clears it with the chip, Escape or a double click', async () => {
    const r = await fixture('boss');
    const brushed: unknown[] = [];
    const { container, getByRole } = mount({ result: r, onbrush: (w) => brushed.push(w) });
    const plot = plotOf(getByRole);
    const drag = async () => {
      await fireEvent.pointerDown(plot, { clientX: 100, pointerId: 1 });
      await fireEvent.pointerMove(plot, { clientX: 300, pointerId: 1 });
      await fireEvent.pointerUp(plot, { clientX: 300, pointerId: 1 });
    };
    await drag();
    const b = q(container, '[data-brush]')!;
    expect(brushed).toHaveLength(1);
    expect(brushed[0]).toEqual({ start: num(b, 'start'), end: num(b, 'end') });
    expect(num(b, 'start')).toBeCloseTo(timeAtX(container, 100), 9);
    expect(num(b, 'end')).toBeCloseTo(timeAtX(container, 300), 9);
    const chip = q(container, '[data-reset]')!;
    expect(chip.textContent).toMatch(/selected · Reset$/);
    await fireEvent.click(chip);
    expect(brushed.at(-1)).toBeUndefined();
    expect(q(container, '[data-reset]')).toBeNull();
    await drag();
    await fireEvent.keyDown(plot, { key: 'Escape' });
    expect(q(container, '[data-brush]')).toBeNull();
    await drag();
    await fireEvent.dblClick(plot);
    expect(q(container, '[data-brush]')).toBeNull();
    expect(brushed.filter((x) => x === undefined)).toHaveLength(3);
  });

  it('selects exactly the span of a clicked track interval, named after its track', async () => {
    const r = await fixture('boss');
    const brushed: unknown[] = [];
    const { container } = mount({ result: r, onbrush: (w) => brushed.push(w) });
    const iv = r.Median!.Overview.Tracks!.find((t) => t.Track === 'flask')!.Intervals![1];
    await fireEvent.click(all(container, '[data-track="flask"] [data-interval]')[1]);
    expect(brushed).toEqual([{ start: iv.StartSeconds, end: iv.EndSeconds }]);
    const label = r.Median!.Tracks!.find((t) => t.ID === 'flask')!.Label;
    expect(q(container, '[data-reset]')!.textContent).toContain(label);
  });

  it('sums the selected window in the inspector once the worker answers it, with the pointer off the axis', async () => {
    const r = await fixture('boss');
    const f = r.Median!;
    const v = mount({ result: r });
    const plot = plotOf(v.getByRole);
    await fireEvent.pointerDown(plot, { clientX: 100, pointerId: 1 });
    await fireEvent.pointerMove(plot, { clientX: 400, pointerId: 1 });
    await fireEvent.pointerUp(plot, { clientX: 400, pointerId: 1 });
    await fireEvent.pointerLeave(plot);
    const b = q(v.container, '[data-brush]')!;
    const readout = () => q(v.container, '[data-readout]')!;
    expect(readout().dataset.readout).toBe('selection');
    expect(q(readout(), '[data-readout-waiting]')).not.toBeNull();
    const ledgers = [{ ...f.Ledgers![0], Sources: [{ Source: 'a', Damage: 1000 }], OverkillDamage: 0 }];
    const brushed = { ...f.Overview, StartSeconds: num(b, 'start'), EndSeconds: num(b, 'end'), HitCount: 7, Ledgers: ledgers } as result.WindowPlain;
    await v.rerender({ result: r, viewport: WIDE, brushed, selection: { start: num(b, 'start'), end: num(b, 'end') } });
    expect(num(q(readout(), '[data-item="hits"]'), 'value')).toBe(7);
    expect(num(q(readout(), '[data-item="dealt"]'), 'value')).toBe(1000);
    expect(num(q(readout(), '[data-item="share"]'), 'value')).toBe(1000 / f.PoolDamage);
    expect(num(q(readout(), '[data-readout-figure]'), 'readoutFigure')).toBeCloseTo(num(b, 'end') - num(b, 'start'), 9);
  });

  it('lights the spans and tracks it is given, and reports a hovered span', async () => {
    const r = await fixture('boss');
    const hovered: unknown[] = [];
    const spans = [{ StartSeconds: 4, EndSeconds: 6 }];
    const { container } = mount({ result: r, highlight: { spans, tracks: ['flask'] }, onhover: (h) => hovered.push(h) });
    const lit = q(container, '[data-plot] [data-highlight]')!;
    expect([num(lit, 'start'), num(lit, 'end')]).toEqual([4, 6]);
    expect(q(container, '[data-track="flask"]')!.dataset.lit).toBe('true');
    await fireEvent.pointerEnter(q(container, '[data-plot] [data-annotation="immune"]')!);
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
    expect(q(container, '[data-ghost-note]')!.textContent).toBe('grey = last run');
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
});

describe('every encounter keeps the plot and its tracks', () => {
  const box = (el: HTMLElement) => q(el, '[role="slider"][aria-label="Fight timeline cursor"]')!.style.height;

  it('draws a two-hit kill on its own plot, with the hit ladder one switch away in the plot’s own box', async () => {
    const r = await fixture('two-hit');
    const { container, getByRole } = mount({ result: r });
    const root = q(container, '[data-timeline]')!;
    expect(root.dataset.timeline).toBe('plot');
    expect(num(marker(container, 'ttk'), 't')).toBe(r.Median!.DeadSeconds);
    const height = box(container);
    const views = getByRole('group', { name: "What the plot's box shows" });
    await fireEvent.click(within(views).getByRole('button', { name: 'Hit ladder' }));
    expect(root.dataset.timeline).toBe('ladder');
    expect(box(container)).toBe(height);
    const alt = q(container, '[data-plot-alt="ladder"]')!;
    const outcomes = r.Hits.Outcomes!;
    const slots = all(alt, '[data-slot]');
    expect(slots.map((s) => num(s, 't'))).toEqual(outcomes.slice(0, slots.length).map((o) => o.Seconds));
    expect(slots.map((s) => num(s, 'p'))).toEqual(outcomes.slice(0, slots.length).map((o) => o.ProbabilityFraction));
    expect(num(slots.at(-1)!, 'cum')).toBeGreaterThanOrEqual(0.999);
    const rows = all(alt, '[data-outcome]');
    expect(rows.map((x) => num(x, 'outcome'))).toEqual(outcomes.slice(0, slots.length).map((o) => o.Hits));
    await fireEvent.click(q(alt, '[data-tail]')!);
    expect(all(alt, '[data-outcome]')).toHaveLength(outcomes.length);
    expect(all(alt, '[data-breakpoint]').map((b) => num(b, 'kills'))).toEqual(r.Levers!.Breakpoints!.map((b) => b.KillsFraction));
    expect(num(q(alt, '[data-one-shot]'), 'oneShot')).toBe(r.Hits.OneShotFraction);
    expect(all(alt, '[data-pool-mark]').map((m) => num(m, 'poolMark'))).toEqual(r.Levers!.CumulativeDamage!.map((c) => c / r.Averaged!.PoolDamage));
    await fireEvent.click(within(views).getByRole('button', { name: 'Plot' }));
    expect(root.dataset.timeline).toBe('plot');
    expect(q(container, '[data-plot-alt]')).toBeNull();
  });

  it('keeps a short kill’s tracks and lists its hits in the inspector’s hits table', async () => {
    const r = await fixture('two-hit');
    const { container } = mount({ result: r });
    expect(q(container, '[data-track="pace"]')).not.toBeNull();
    expect(q(container, '[data-track="skill:0"] [data-form]')!.dataset.form).toBe('hits');
    // one phase and never immune: the enemy track has nothing to draw and is counted in the constant row
    expect(q(container, '[data-tracks] > [data-track="enemy"]')).toBeNull();
    expect(num(q(container, '[data-constant]'), 'count')).toBe(r.Median!.Tracks!.filter((t) => t.Constant).length + 1);
    await fireEvent.click(q(container, '[data-hits-table]')!);
    const hits = all(container, '[data-hit-row]');
    expect(hits.map((h) => [num(h, 't'), h.dataset.kind])).toEqual(r.Median!.Overview.HitMarks!.map((h) => [h.TimeSeconds, h.Kind]));
  });

  it('gives a pack its own plot with the alive line, and its enemies in the plot’s box', async () => {
    const r = await fixture('pack');
    const boss = mount({ result: await fixture('boss') });
    const height = box(boss.container);
    boss.unmount();
    const { container, getByRole } = mount({ result: r });
    expect(box(container)).toBe(height);
    expect(num(q(container, '[data-plot] [data-alive]'), 'steps')).toBe(r.Pack!.Alive!.length);
    expect(all(container, '[data-track="enemies"] [data-enemy]')).toHaveLength(r.Pack!.Enemies!.length);
    await fireEvent.click(within(getByRole('group', { name: "What the plot's box shows" })).getByRole('button', { name: 'Enemies' }));
    expect(box(container)).toBe(height);
    const alt = q(container, '[data-plot-alt="enemies"]')!;
    expect(q(alt, '[data-ladder]')!.dataset.ladder).toBe('pack');
    const kinds = all(alt, '[data-ladder-kind]');
    expect(kinds.map((k) => k.dataset.ladderKind)).toEqual(r.Pack!.Kinds!.map((k) => k.Label));
    kinds.forEach((k, i) => expect(num(q(k, '[data-slot]'), 't')).toBe(r.Pack!.Kinds![i].Hits.Outcomes![0].Seconds));
    const enemies = all(alt, '[data-ladder] [data-enemy]');
    expect(enemies.map((e) => [num(e, 'lethal'), num(e, 'dead')])).toEqual(r.Pack!.Enemies!.map((e) => [e.LethalSeconds, e.DeadSeconds]));
  });

  it('offers no second view for a fight of many hits', async () => {
    const r = await fixture('boss');
    const { container, queryByRole } = mount({ result: r });
    expect(queryByRole('group', { name: "What the plot's box shows" })).toBeNull();
    expect(q(container, '[data-timeline]')!.dataset.alt).toBeUndefined();
  });

  it('writes a four-minute fight in minutes and seconds and draws its hits as density', async () => {
    const r = await fixture('four-minute');
    const { container } = mount({ result: r });
    expect(num(marker(container, 'ttk'), 't')).toBe(r.Median!.DeadSeconds);
    expect(all(container, '[data-tick]').map((t) => t.textContent)).toContain('2:00');
    expect(q(container, '[data-track="skill:0"] [data-form]')!.dataset.form).toBe('density');
  });

  it('hatches the span between the low and high TTK of a ranged result', async () => {
    const r = await fixture('ranged');
    const { container } = mount({ result: r });
    const span = q(container, '[data-span="ranged"]')!;
    expect([num(span, 'start'), num(span, 'end')]).toEqual([r.Ranged!.AllLow.DeadSeconds, r.Ranged!.AllHigh.DeadSeconds]);
    expect(num(marker(container, 'ranged-low'), 't')).toBe(r.Ranged!.AllLow.DeadSeconds);
    expect(num(marker(container, 'ranged-high'), 't')).toBe(r.Ranged!.AllHigh.DeadSeconds);
  });

  it('says a fight was not killed within the cap instead of drawing the two markers', async () => {
    const r = await fixture('not-killed');
    const { container } = mount({ result: r });
    expect(marker(container, 'ttk')).toBeNull();
    expect(marker(container, 'ttl')).toBeNull();
    expect(num(marker(container, 'cap'), 't')).toBe(r.Status.CapSeconds);
    expect(q(container, '[data-marker-label="cap"]')!.textContent).toContain('not killed in');
    expect(all(container, '[data-bin]')).toHaveLength(0);
    expect(num(q(container, '[data-readout] [data-readout-figure]'), 'readoutFigure')).toBe(r.Status.CapSeconds);
  });
});

describe('on a phone', () => {
  it('keeps the plot at 160 px with its markers and the tracks as rows, and has no tooltip', async () => {
    const r = await fixture('boss');
    const { container, getByRole } = mount({ result: r, viewport: { width: 390, height: 769 } });
    expect(q(container, '[data-timeline]')!.dataset.width).toBe('phone');
    expect(plotOf(getByRole).style.height).toBe('160px');
    expect(q(container, '[data-overview]')).not.toBeNull();
    expect(marker(container, 'ttk')).not.toBeNull();
    expect(q(container, '[data-track="flask"] [data-track-strip]')).not.toBeNull();
    await fireEvent.keyDown(plotOf(getByRole), { key: ']' });
    expect(q(container, '[data-readout]')!.dataset.readout).toBe('cursor');
    expect(q(container, '[data-tip]')).toBeNull();
  });

  it('scrubs the cursor with a drag', async () => {
    const r = await fixture('boss');
    const { container, getByRole } = mount({ result: r, viewport: { width: 390, height: 769 } });
    const plot = plotOf(getByRole);
    await fireEvent.pointerDown(plot, { clientX: 100, pointerId: 1, pointerType: 'touch' });
    await fireEvent.pointerMove(plot, { clientX: 150, pointerId: 1, pointerType: 'touch' });
    const mid = num(q(container, '[data-readout]'), 't');
    await fireEvent.pointerMove(plot, { clientX: 200, pointerId: 1, pointerType: 'touch' });
    await fireEvent.pointerUp(plot, { clientX: 200, pointerId: 1, pointerType: 'touch' });
    expect(num(q(container, '[data-readout]'), 't')).toBeGreaterThan(mid);
    expect(q(container, '[data-brush]')).toBeNull();
  });

  it('pinches the plot with two pointers', async () => {
    const r = await fixture('four-minute');
    const { container, getByRole } = mount({ result: r });
    const plot = plotOf(getByRole);
    const before = view(container).end - view(container).start;
    await fireEvent.pointerDown(plot, { clientX: 400, pointerId: 1 });
    await fireEvent.pointerDown(plot, { clientX: 500, pointerId: 2 });
    await fireEvent.pointerMove(plot, { clientX: 700, pointerId: 2 });
    await fireEvent.pointerUp(plot, { clientX: 700, pointerId: 2 });
    await fireEvent.pointerUp(plot, { clientX: 400, pointerId: 1 });
    expect(view(container).end - view(container).start).toBeCloseTo(before / 3, 6);
    expect(q(container, '[data-brush]')).toBeNull();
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

  it('labels the skill track with its hit number and a crit or miss at the cursor', async () => {
    const r = await fixture('boss');
    const f = r.Median!;
    const { container, getByRole } = mount({ result: r, trace: traceOf(f, { HitCount: 3, HitMarks: marks([1, 3, 5]) }) });
    await fireEvent.pointerMove(plotOf(getByRole), { clientX: (3 / view(container).end) * PLOT });
    const label = q(container, '[data-track="skill:0"] [data-track-value]')!;
    expect(num(label, 'trackValue')).toBe(2);
    expect(label.textContent).toContain('crit');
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
    for (const run of runs) expect(Number(run.getAttribute('opacity'))).toBeCloseTo(0.25 + 0.75 * num(run, 'coverage'), 9);
  });

  it('fills a chance-driven state in the averaged fight by its probability', async () => {
    const r = await fixture('boss');
    const f = r.Averaged!;
    const flask = f.Overview.Tracks!.find((t) => t.Track === 'flask')!;
    const chance = { ...flask, Intervals: flask.Intervals!.map((i) => ({ ...i, ProbabilityFraction: 0.4 })) };
    const { container } = mount({ result: r, fight: f, trace: traceOf(f, { Tracks: f.Overview.Tracks!.map((t) => (t.Track === 'flask' ? chance : t)) }) });
    const rects = all(container, '[data-track="flask"] [data-interval]');
    expect(rects.map((x) => [num(x, 'p'), Number(x.getAttribute('opacity'))])).toEqual(chance.Intervals.map(() => [0.4, 0.25 + 0.75 * 0.4]));
  });

  it('draws a listed step series as steps, here the pack’s alive count', async () => {
    const r = await fixture('pack');
    const { container } = mount({ result: r });
    const alive = r.Median!.Overview.Tracks!.find((t) => t.Track === 'alive')!;
    expect(num(q(container, '[data-track="alive"] [data-form="steps"]'), 'steps')).toBe(alive.Steps!.length);
  });

  it('draws the low-life and cull levels of a long fight', async () => {
    const r = await fixture('four-minute');
    const { container } = mount({ result: r });
    const levels = r.Median!.Annotations!.filter((a) => a.Kind === 'low-life' || a.Kind === 'cull');
    expect(all(container, '[data-plot] [data-level]').map((l) => [l.dataset.level, num(l, 'fraction')])).toEqual(levels.map((a) => [a.Kind, a.LevelFraction]));
  });
});

describe('what the shell wires', () => {
  it('shares its scale with the account rows, and its plot width', async () => {
    const r = await fixture('boss');
    const scale = createTimeScale();
    const layouts: unknown[] = [];
    const stop = scale.layout.subscribe((l) => layouts.push(l));
    const { container } = mount({ result: r, scale });
    expect(layouts.at(-1)).toEqual({ gutter: 0, width: PLOT });
    scale.set({ start: 2, end: 4 });
    await Promise.resolve();
    expect(q(container, '[data-timeline]')!.dataset.viewStart).toBe('2');
    stop();
  });

  it('brings a cursor set from outside into view', async () => {
    const r = await fixture('four-minute');
    const scale = createTimeScale();
    const v = mount({ result: r, scale });
    scale.set({ start: 0, end: 10 });
    await v.rerender({ result: r, scale, viewport: WIDE, cursor: r.Median!.LethalSeconds });
    expect(view(v.container).end).toBeCloseTo(r.Median!.LethalSeconds, 9);
    expect(num(q(v.container, '[data-readout]'), 't')).toBe(r.Median!.LethalSeconds);
  });

  it('labels a dimmed result behind the panel’s info dot', async () => {
    const r = await fixture('boss');
    const { container } = mount({ result: { ...r, Median: undefined, Sampled: undefined }, dimmed: true });
    expect(q(container, '[data-timeline]')!.dataset.dimmed).toBe('true');
    await fireEvent.focus(q(container, '[data-caption] button')!);
    expect(document.querySelector('[data-dimmed-note]')!.textContent).toContain('while the sampled fights run');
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
    await fireEvent.focus(q(container, '[data-caption] button')!);
    expect(document.querySelector('[data-info-tip]')!.textContent).toContain('from the bar picked in the spread');
    await fireEvent.click(option);
    expect(picks).toEqual([{ pick: 'bin', seed: bin.Seed }]);
  });
});

describe('the readout held in the inspector column', () => {
  it('renders in the given element at every width, and leaves with the timeline', async () => {
    const r = await fixture('boss');
    for (const width of [1920, 1280, 390]) {
      const target = document.body.appendChild(document.createElement('div'));
      const { container, unmount } = render(Timeline, { props: { result: r, viewport: { width, height: 1000 }, readoutTarget: target } });
      expect(q(container, 'section[data-readout]'), `${width}`).toBeNull();
      expect(q(target, 'section[data-readout]')?.dataset.readout, `${width}`).toBe('totals');
      unmount();
      expect(target.children.length, `${width}`).toBe(0);
      target.remove();
    }
  });
});

describe('a summary row of skills of one kind', () => {
  it('opens in place on click and stays open for this viewer', async () => {
    const boss = await fixture('boss');
    const f = boss.Median!;
    const own = [1, 2, 3, 4];
    const r = {
      ...boss,
      Rotation: [{ ...boss.Rotation![0], Role: 'main' }, ...own.map((i) => ({ ...boss.Rotation![0], Skill: `Own ${i}`, Role: 'independent' }))],
      Median: {
        ...f,
        Tracks: [
          ...f.Tracks!,
          ...own.map((i) => ({ ID: `skill:${i}`, Group: 'actions', Kind: 'marks', Label: `Own ${i}`, RatePerSecond: 1, Skill: i }) as result.TrackPlain)
        ]
      }
    } as result.ResultPlain;
    const first = mount({ result: r });
    const summary = q(first.container, '[data-tracks] > [data-track="fold:role:independent"]')!;
    expect(summary.dataset.fold).toBe('4');
    expect(summary.dataset.open).toBe('false');
    expect(all(first.container, '[data-tracks] > [data-member]')).toHaveLength(0);
    await fireEvent.click(q(summary, '[data-fold-toggle]')!);
    expect(all(first.container, '[data-tracks] > [data-member]').map((m) => m.dataset.track)).toEqual(own.map((i) => `skill:${i}`));
    first.unmount();
    const again = mount({ result: r });
    expect(q(again.container, '[data-track="fold:role:independent"]')!.dataset.open).toBe('true');
    expect(all(again.container, '[data-tracks] > [data-member]')).toHaveLength(4);
  });
});

describe('the plot’s flags', () => {
  it('lethal at death: one flag reads both, and none stacks on another', async () => {
    const boss = await fixture('boss');
    const separate = mount({ result: boss });
    expect(all(separate.container, '[data-marker-label]').map((l) => l.dataset.markerLabel)).toEqual(['ttl', 'ttk']);
    separate.unmount();
    const m = boss.Median!;
    const r = { ...boss, Median: { ...m, LethalSeconds: m.DeadSeconds } } as result.ResultPlain;
    const { container } = mount({ result: r });
    const labels = all(container, '[data-marker-label]');
    expect(labels.map((l) => [l.dataset.markerLabel, l.dataset.both, l.textContent])).toEqual([['ttk', '', `TTL = TTK ${m.DeadSeconds.toFixed(2)}`]]);
  });
});
