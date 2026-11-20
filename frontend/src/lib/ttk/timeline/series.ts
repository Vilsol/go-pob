import type { result } from '$lib/types';
import type { TimeWindow } from './scale';

// geometry over series the worker already reduced to columns; nothing here loops over a fight's raw events

type Columns = { StartSeconds: number; ColumnSeconds: number; Columns: number };
type Fn = (v: number) => number;

const f = (v: number) => (Number.isFinite(v) ? Math.round(v * 100) / 100 : 0);

export const columnStart = (c: Columns, i: number) => c.StartSeconds + i * c.ColumnSeconds;

// the columns of c that overlap the view
export const visibleColumns = (c: Columns, view: TimeWindow): [number, number] => {
  if (!(c.ColumnSeconds > 0)) return [0, 0];
  const from = Math.max(0, Math.floor((view.start - c.StartSeconds) / c.ColumnSeconds));
  const to = Math.min(c.Columns, Math.ceil((view.end - c.StartSeconds) / c.ColumnSeconds));
  return [from, Math.max(from, to)];
};

export const columnAt = (c: Columns, t: number) => {
  if (!(c.ColumnSeconds > 0)) return -1;
  const i = Math.floor((t - c.StartSeconds) / c.ColumnSeconds);
  return i < 0 || i >= c.Columns ? (t === c.StartSeconds + c.Columns * c.ColumnSeconds ? c.Columns - 1 : -1) : i;
};

// a reduced pool line: each column starts at its maximum and ends at its minimum, so a hit reads as a step
export const columnPath = (c: Columns, min: readonly number[] | undefined, max: readonly number[] | undefined, x: Fn, y: Fn, view: TimeWindow) => {
  if (!min?.length) return '';
  const [from, to] = visibleColumns(c, view);
  const parts: string[] = [];
  for (let i = from; i < to; i++) {
    const x0 = f(x(columnStart(c, i)));
    const x1 = f(x(columnStart(c, i + 1)));
    const hi = max?.[i] ?? min[i];
    parts.push(`${parts.length ? 'L' : 'M'}${x0},${f(y(hi))}L${x1},${f(y(min[i]))}`);
  }
  return parts.join('');
};

// a pool line from its corners, used when the window is narrow enough to list them
export const pointsPath = (points: readonly { TimeSeconds: number; v: number }[], x: Fn, y: Fn) =>
  points.map((p, i) => `${i ? 'L' : 'M'}${f(x(p.TimeSeconds))},${f(y(p.v))}`).join('');

// the area between two column series, drawn at each column's centre
export const areaPath = (c: Columns, lo: readonly number[] | undefined, hi: readonly number[] | undefined, x: Fn, y: Fn, view: TimeWindow) => {
  if (!lo?.length || !hi?.length) return '';
  const [from, to] = visibleColumns(c, view);
  if (to - from < 1) return '';
  const mid = (i: number) => f(x(columnStart(c, i) + c.ColumnSeconds / 2));
  const top: string[] = [];
  const bottom: string[] = [];
  for (let i = from; i < to; i++) {
    top.push(`${top.length ? 'L' : 'M'}${mid(i)},${f(y(hi[i]))}`);
    bottom.push(`L${mid(i)},${f(y(lo[i]))}`);
  }
  return `${top.join('')}${bottom.reverse().join('')}Z`;
};

// a series at evenly spaced columns over [start, end], as a line through the column centres
export const evenPath = (values: readonly number[] | undefined, start: number, end: number, x: Fn, y: Fn) => {
  if (!values?.length) return '';
  const w = (end - start) / values.length;
  return values.map((v, i) => `${i ? 'L' : 'M'}${f(x(start + (i + 0.5) * w))},${f(y(v))}`).join('');
};

// a step series: each value holds until the next step
export const stepsPath = (steps: readonly result.StepPlain[], end: number, x: Fn, y: Fn) => {
  if (!steps.length) return '';
  const parts = [`M${f(x(steps[0].TimeSeconds))},${f(y(steps[0].Value))}`];
  for (let i = 1; i < steps.length; i++) parts.push(`H${f(x(steps[i].TimeSeconds))}V${f(y(steps[i].Value))}`);
  parts.push(`H${f(x(end))}`);
  return parts.join('');
};

// adjacent columns with the same coverage merge into one run, so a long interval is one rectangle
export type CoverageRun = { start: number; end: number; coverage: number };
export const coverageRuns = (c: Columns, coverage: readonly number[], view: TimeWindow): CoverageRun[] => {
  const [from, to] = visibleColumns(c, view);
  const out: CoverageRun[] = [];
  for (let i = from; i < to; i++) {
    const v = Math.min(1, Math.max(0, Math.round(coverage[i] * 100) / 100));
    const last = out.at(-1);
    if (last && last.coverage === v && last.end === columnStart(c, i)) last.end = columnStart(c, i + 1);
    else out.push({ start: columnStart(c, i), end: columnStart(c, i + 1), coverage: v });
  }
  return out.filter((r) => r.coverage > 0);
};

// the value of a step series at t
export const stepAt = (steps: readonly result.StepPlain[] | undefined, t: number) => {
  let v: number | undefined;
  for (const s of steps ?? []) {
    if (s.TimeSeconds > t) break;
    v = s.Value;
  }
  return v;
};

// the pool corner at t: the later corner of a step, a straight line between corners
export const pointAt = (points: readonly result.PoolPointPlain[] | undefined, t: number): result.PoolPointPlain | undefined => {
  if (!points?.length) return undefined;
  let prev: result.PoolPointPlain | undefined;
  for (const p of points) {
    if (p.TimeSeconds > t) {
      if (!prev) return p;
      const k = (t - prev.TimeSeconds) / (p.TimeSeconds - prev.TimeSeconds);
      return {
        TimeSeconds: t,
        PoolDamage: prev.PoolDamage + k * (p.PoolDamage - prev.PoolDamage),
        PendingDamage: prev.PendingDamage + k * (p.PendingDamage - prev.PendingDamage)
      };
    }
    prev = p;
  }
  return prev;
};

// the instants the cursor steps through: every listed element of the window, else its column starts
export const eventTimes = (w: result.WindowPlain): number[] => {
  const times: number[] = [];
  for (const h of w.HitMarks ?? []) times.push(h.TimeSeconds);
  for (const p of w.Points ?? []) times.push(p.TimeSeconds);
  for (const s of w.StateSpans ?? []) times.push(s.StartSeconds);
  for (const tr of w.Tracks ?? []) {
    for (const i of tr.Intervals ?? []) times.push(i.StartSeconds, i.EndSeconds);
    for (const s of tr.Steps ?? []) times.push(s.TimeSeconds);
  }
  if (!(w.HitMarks?.length || w.Points?.length)) for (let i = 0; i <= w.Columns; i++) times.push(columnStart(w, i));
  times.push(w.EndSeconds);
  return [...new Set(times.map((t) => Math.round(t * 1e9) / 1e9))].filter((t) => t >= w.StartSeconds && t <= w.EndSeconds).sort((a, b) => a - b);
};

export const nextEvent = (times: readonly number[], t: number | undefined, dir: 1 | -1) => {
  if (!times.length) return t;
  if (t === undefined) return dir > 0 ? times[0] : times[times.length - 1];
  if (dir > 0) return times.find((v) => v > t + 1e-9) ?? times[times.length - 1];
  for (let i = times.length - 1; i >= 0; i--) if (times[i] < t - 1e-9) return times[i];
  return times[0];
};

// single hits when no two of them fall closer than about 3 px, else hit density
export const DENSITY_PX = 3;
export const hitsAreSparse = (marks: readonly result.HitMarkPlain[], x: Fn) => {
  for (let i = 1; i < marks.length; i++) if (Math.abs(x(marks[i].TimeSeconds) - x(marks[i - 1].TimeSeconds)) < DENSITY_PX) return false;
  return true;
};

// the state active at t: from the listed spans, else the column's dominant state
export const stateAt = (w: result.WindowPlain, t: number): number | undefined => {
  for (const s of w.StateSpans ?? []) if (t >= s.StartSeconds && t < s.EndSeconds) return s.State;
  const last = w.StateSpans?.at(-1);
  if (last && t === last.EndSeconds) return last.State;
  const i = columnAt(w, t);
  return i >= 0 ? w.DominantState?.[i] : undefined;
};

// pace as runs of faster and slower than flat: each column's pace is the mean over a window around it, `smooth`
// seconds wide, so a fight's hit-by-hit rhythm reads as its trend; a run narrower than `minPx` joins its wider neighbour
export type PaceRun = { start: number; end: number; faster: boolean };
export const paceRuns = (c: Columns, pace: readonly number[], view: TimeWindow, x: Fn, smooth: number, minPx = 6): PaceRun[] => {
  const [from, to] = visibleColumns(c, view);
  if (to <= from || !(c.ColumnSeconds > 0)) return [];
  const sums = [0];
  for (let i = 0; i < pace.length; i++) sums.push(sums[i] + (Number.isFinite(pace[i]) ? pace[i] : 0));
  const half = Math.max(0, Math.floor(smooth / c.ColumnSeconds / 2));
  let runs: PaceRun[] = [];
  for (let i = from; i < to; i++) {
    const a = Math.max(0, i - half);
    const b = Math.min(pace.length, i + half + 1);
    const faster = b > a && (sums[b] - sums[a]) / (b - a) >= 1;
    const last = runs.at(-1);
    if (last && last.faster === faster) last.end = columnStart(c, i + 1);
    else runs.push({ start: columnStart(c, i), end: columnStart(c, i + 1), faster });
  }
  const px = (r: PaceRun) => x(r.end) - x(r.start);
  for (;;) {
    let k = -1;
    for (let i = 0; i < runs.length; i++) if (runs.length > 1 && px(runs[i]) < minPx && (k < 0 || px(runs[i]) < px(runs[k]))) k = i;
    if (k < 0) break;
    const prev = runs[k - 1];
    const next = runs[k + 1];
    const into = !prev ? next : !next ? prev : px(prev) >= px(next) ? prev : next;
    runs[k] = { ...runs[k], faster: into.faster };
    runs = runs.reduce<PaceRun[]>((out, r) => {
      const last = out.at(-1);
      if (last && last.faster === r.faster) last.end = r.end;
      else out.push({ ...r });
      return out;
    }, []);
  }
  return runs;
};
