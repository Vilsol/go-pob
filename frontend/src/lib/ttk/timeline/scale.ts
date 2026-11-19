import { get, writable, type Readable } from 'svelte/store';
import type { result } from '$lib/types';
import { timeText } from './format';

// the one seconds scale shared by the plot, every track, the overview and the account bars
export type TimeWindow = { start: number; end: number };

export const span = (w: TimeWindow) => w.end - w.start;

export const timeToX = (t: number, w: TimeWindow, width: number) => (span(w) > 0 ? ((t - w.start) / span(w)) * width : 0);

export const xToTime = (x: number, w: TimeWindow, width: number) => (width > 0 ? w.start + (x / width) * span(w) : w.start);

export const secondsPerPixel = (w: TimeWindow, width: number) => (width > 0 ? span(w) / width : 0);

// the smallest window a zoom reaches: a ten-thousandth of the fight, and never under a millisecond
export const minSpan = (bounds: TimeWindow) => Math.max(1e-3, span(bounds) * 1e-4);

export const clampWindow = (w: TimeWindow, bounds: TimeWindow): TimeWindow => {
  const full = span(bounds);
  let size = Math.min(full, Math.max(minSpan(bounds), span(w)));
  if (!(size > 0)) size = full;
  let start = Math.min(Math.max(w.start, bounds.start), bounds.end - size);
  if (!Number.isFinite(start)) start = bounds.start;
  return { start, end: start + size };
};

// factor < 1 zooms in, keeping time t under the same pixel
export const zoomAbout = (w: TimeWindow, t: number, factor: number, bounds: TimeWindow): TimeWindow => {
  const size = Math.min(span(bounds), Math.max(minSpan(bounds), span(w) * factor));
  const at = span(w) > 0 ? (t - w.start) / span(w) : 0.5;
  return clampWindow({ start: t - at * size, end: t - at * size + size }, bounds);
};

export const panBy = (w: TimeWindow, dt: number, bounds: TimeWindow) => clampWindow({ start: w.start + dt, end: w.end + dt }, bounds);

// the smallest move that brings t into view
export const reveal = (w: TimeWindow, t: number, bounds: TimeWindow): TimeWindow => {
  if (t >= w.start && t <= w.end) return w;
  return panBy(w, t < w.start ? t - w.start : t - w.end, bounds);
};

export type Preset = { id: string; label: string; window: TimeWindow };

const EDGE_SECONDS = 10;

// all, first 10 s, each boss phase, around lethal, last 10 s; a preset that equals "all" is left out
export const presets = (fight: result.FightPlain, bounds: TimeWindow): Preset[] => {
  const out: Preset[] = [{ id: 'all', label: 'All', window: bounds }];
  const end = fight.EndSeconds;
  if (end > EDGE_SECONDS * 2) out.push({ id: 'first', label: `First ${EDGE_SECONDS} s`, window: clampWindow({ start: 0, end: EDGE_SECONDS }, bounds) });
  for (const a of fight.Annotations ?? []) {
    if (a.Kind !== 'phase' || a.EndSeconds <= a.StartSeconds) continue;
    out.push({ id: `phase:${a.StartSeconds}`, label: a.Label, window: clampWindow({ start: a.StartSeconds, end: a.EndSeconds }, bounds) });
  }
  if (fight.Killed && fight.LethalSeconds > 0) {
    const pad = Math.max(end * 0.05, Math.min(1, end * 0.25));
    const w = clampWindow({ start: fight.LethalSeconds - pad, end: Math.max(fight.DeadSeconds, fight.LethalSeconds) + pad }, bounds);
    if (span(w) < span(bounds)) out.push({ id: 'lethal', label: 'Around TTL', window: w });
  }
  if (end > EDGE_SECONDS * 2) out.push({ id: 'last', label: `Last ${EDGE_SECONDS} s`, window: clampWindow({ start: end - EDGE_SECONDS, end }, bounds) });
  return out;
};

// the outcomes a ladder draws as slots: in order until 99.9% of kills are covered
export const ladderSlots = (h: result.HitsToKillPlain): result.HitOutcomePlain[] => {
  const out: result.HitOutcomePlain[] = [];
  let sum = 0;
  for (const o of h.Outcomes ?? []) {
    out.push(o);
    sum += o.ProbabilityFraction;
    if (sum >= 0.999) break;
  }
  return out;
};

// the axis covers the fight and every mark drawn on it: the kill-time spread, the ranged span, the ghost and, for an
// exact short kill, the ladder's slots up to 99.9% of kills
export const fightBounds = (r: result.ResultPlain, fight: result.FightPlain, baseline?: result.SummaryPlain): TimeWindow => {
  let end = fight.EndSeconds;
  const more = [r.Averaged?.EndSeconds ?? 0, baseline?.GhostEndSeconds ?? 0];
  for (const b of r.Sampled?.Bins ?? []) more.push(b.EndSeconds);
  if (r.Ranged) more.push(r.Ranged.AllLow.DeadSeconds, r.Ranged.AllHigh.DeadSeconds);
  const ladders = [r.Hits, ...(r.Pack?.Kinds ?? []).map((k) => k.Hits)].filter((h) => h.Exact);
  for (const h of ladders) more.push(ladderSlots(h).at(-1)?.Seconds ?? 0);
  for (const m of more) if (Number.isFinite(m) && m > end) end = m;
  return { start: 0, end: end > 0 ? end : 1 };
};

export const windowText = (w: TimeWindow) => `${timeText(w.start)} to ${timeText(w.end)}`;

export type ScaleLayout = { gutter: number; width: number };

export type TimeScale = Readable<TimeWindow> & {
  bounds: () => TimeWindow;
  setBounds: (b: TimeWindow) => void;
  current: () => TimeWindow;
  set: (w: TimeWindow) => void;
  reset: () => void;
  zoomAbout: (t: number, factor: number) => void;
  pan: (dt: number) => void;
  reveal: (t: number) => void;
  // where the timeline draws the window: the label column's width and the plot's width in pixels
  layout: Readable<ScaleLayout>;
  setLayout: (l: ScaleLayout) => void;
};

// the current window as a store, so the account bars read the same seconds as the plot
export const createTimeScale = (initial: TimeWindow = { start: 0, end: 1 }): TimeScale => {
  let bounds = initial;
  const store = writable<TimeWindow>(initial);
  const layout = writable<ScaleLayout>({ gutter: 0, width: 0 });
  const set = (w: TimeWindow) => {
    const next = clampWindow(w, bounds);
    const now = get(store);
    if (next.start !== now.start || next.end !== now.end) store.set(next);
  };
  return {
    subscribe: store.subscribe,
    bounds: () => bounds,
    // a new fight keeps a zoomed window where it still fits and widens a whole-fight view to the new fight
    setBounds: (b) => {
      if (b.start === bounds.start && b.end === bounds.end) return;
      const now = get(store);
      const whole = now.start <= bounds.start && now.end >= bounds.end;
      bounds = b;
      store.set(whole ? b : clampWindow(now, b));
    },
    current: () => get(store),
    set,
    reset: () => set(bounds),
    zoomAbout: (t, factor) => set(zoomAbout(get(store), t, factor, bounds)),
    pan: (dt) => set(panBy(get(store), dt, bounds)),
    reveal: (t) => set(reveal(get(store), t, bounds)),
    layout: { subscribe: layout.subscribe },
    setLayout: (l) => {
      const now = get(layout);
      if (l.gutter !== now.gutter || l.width !== now.width) layout.set(l);
    }
  };
};
