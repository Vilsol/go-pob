import type { result } from '$lib/types';

// the layout of the bars of section 7.6. Every row's seconds come from the result; this only orders the rows, places
// each bar after the one before it and picks the axis

export type Explain = 'dead' | 'lethal';
export type Grouping = 'cause' | 'phase';
export type ScaleMode = 'shared' | 'gap';

/** the timeline's seconds scale: x maps a time to a fraction (0 to 1) of the bar track's width */
// px is the timeline's own pixel layout: the bars put their track there, so they line up with the plot
export type TimeScale = { startSeconds: number; endSeconds: number; x: (seconds: number) => number; px?: { gutter: number; width: number } };

export type BarRow = {
  key: string;
  row: result.CauseRowPlain;
  // the row's seconds, or its share of one boss phase when grouped by phase
  seconds: number;
  from: number;
  to: number;
};

export type BarGroup = { id: string; label: string; rows: BarRow[] };

export type Layout = {
  groups: BarGroup[];
  // zero rows beyond the three shown as lines, folded into "n causes had no effect"
  folded: BarRow[];
  startSeconds: number;
  endSeconds: number;
  // where the first row (the reference) ends
  referenceSeconds: number;
};

// the three cause groups drawn apart, between the start row and the rows outside them: time taken away in your favour,
// time a change to the build can win back, and time the encounter and its settings add. Time taken away comes first, so
// the running total goes down before it goes up and stays inside the fight when the rows sum to its end
const GROUPS: Record<string, string> = {
  start: 'Start',
  favour: 'In your favour',
  yours: 'Yours to change',
  encounter: 'Set by the encounter',
  'not-split': 'Not split',
  luck: 'Luck in this fight'
};
const ORDER = Object.keys(GROUPS);
export const CAUSE_GROUPS = ['favour', 'yours', 'encounter'];

export const groupLabel = (g: string) => GROUPS[g] ?? g;

const ZERO_LINES = 3;

const rowsOf = (acc: result.AccountPlain) => acc.Rows ?? [];

// a row of the three cause groups that takes time away goes to "In your favour"; a settings row is the encounter's
export const groupOf = (r: result.CauseRowPlain): string => {
  if (r.Group !== 'yours' && r.Group !== 'encounter' && r.Group !== 'settings') return r.Group;
  if (r.Seconds < 0) return 'favour';
  return r.Group === 'settings' ? 'encounter' : r.Group;
};

const byGroup = (rows: readonly result.CauseRowPlain[]) => {
  const ids = [...ORDER, ...rows.map(groupOf).filter((g) => !ORDER.includes(g))];
  return [...new Set(ids)].map((id) => ({ id, label: groupLabel(id), rows: rows.filter((r) => groupOf(r) === id) })).filter((g) => g.rows.length > 0);
};

const place = (groups: { id: string; label: string; rows: { key: string; row: result.CauseRowPlain; seconds: number }[] }[], start: number) => {
  let t = start;
  return groups.map((g) => ({
    ...g,
    rows: g.rows.map((r) => {
      const from = t;
      t += r.seconds;
      return { ...r, from, to: t };
    })
  }));
};

export const layoutAccount = (acc: result.AccountPlain, grouping: Grouping, buckets: readonly result.BucketPlain[] = []): Layout => {
  const rows = rowsOf(acc);
  const zero = rows.filter((r) => r.Seconds === 0);
  const fold = zero.length > ZERO_LINES;
  const shown = fold ? rows.filter((r) => r.Seconds !== 0) : rows;
  const reference = rows.filter((r) => r.Group === 'start').reduce((s, r) => s + r.Seconds, 0);

  let groups: { id: string; label: string; rows: { key: string; row: result.CauseRowPlain; seconds: number }[] }[];
  const phased = (r: result.CauseRowPlain) => r.BucketSeconds?.length === buckets.length && buckets.length > 0;
  if (grouping === 'phase' && buckets.length > 0) {
    groups = buckets.map((b, i) => ({
      id: `bucket-${i}`,
      label: b.Label,
      // within a phase too, the rows that take time away come first
      rows: shown
        .filter((r) => phased(r) && r.BucketSeconds![i] !== 0)
        .map((r) => ({ key: `${r.Cause}@${i}`, row: r, seconds: r.BucketSeconds![i] }))
        .sort((p, q) => Number(q.seconds < 0) - Number(p.seconds < 0))
    }));
    groups.push({
      id: 'whole',
      label: 'Not split by phase',
      rows: shown.filter((r) => !phased(r) || r.Seconds === 0).map((r) => ({ key: r.Cause, row: r, seconds: r.Seconds }))
    });
    groups = groups.filter((g) => g.rows.length > 0);
  } else {
    groups = byGroup(shown).map((g) => ({ ...g, rows: g.rows.map((r) => ({ key: r.Cause, row: r, seconds: r.Seconds })) }));
  }

  const placed = place(groups, acc.StartSeconds);
  const end = placed.flatMap((g) => g.rows).at(-1)?.to ?? acc.StartSeconds;
  return {
    groups: placed,
    folded: fold ? zero.map((r) => ({ key: r.Cause, row: r, seconds: 0, from: end, to: end })) : [],
    startSeconds: acc.StartSeconds,
    endSeconds: acc.EndSeconds,
    referenceSeconds: acc.StartSeconds + reference
  };
};

// "Zoom to gap" is the default when the gap between the reference and the total is under a quarter of the total
export const defaultScale = (layout: Layout): ScaleMode => {
  const total = layout.endSeconds - layout.startSeconds;
  const gap = layout.endSeconds - layout.referenceSeconds;
  return total > 0 && Math.abs(gap) < total / 4 ? 'gap' : 'shared';
};

export type Axis = { lo: number; hi: number; x: (s: number) => number; zoomed: boolean };

// the axis of the bars: the timeline's own scale when it is given and shared, else one fitted to the bars; zoomed to
// the gap it starts where the reference ends, or lower when a row takes time away
export const axisOf = (layout: Layout, mode: ScaleMode, extra: number[], shared?: TimeScale): Axis => {
  const bars = layout.groups.flatMap((g) => g.rows);
  const ends = [layout.endSeconds, ...bars.map((b) => b.to), ...extra];
  const hi = Math.max(...ends);
  if (mode === 'gap') {
    const inner = bars.filter((b) => b.row.Group !== 'start').flatMap((b) => [b.from, b.to]);
    const lo = Math.min(layout.referenceSeconds, ...inner, ...extra);
    const span = hi - lo || 1;
    return { lo, hi, x: (s) => (s - lo) / span, zoomed: true };
  }
  if (shared) return { lo: shared.startSeconds, hi: shared.endSeconds, x: shared.x, zoomed: false };
  const lo = Math.min(layout.startSeconds, ...bars.map((b) => Math.min(b.from, b.to)));
  const span = hi - lo || 1;
  return { lo, hi, x: (s) => (s - lo) / span, zoomed: false };
};

export type Drawn = { left: number; width: number; broken: boolean; clipped: boolean };

// a bar between two times as CSS percentages, cut to the axis; broken when it starts before the axis, clipped when it
// runs past it
export const draw = (axis: Axis, a: number, b: number): Drawn => {
  const [p, q] = [axis.x(Math.min(a, b)), axis.x(Math.max(a, b))];
  const left = Math.min(1, Math.max(0, p));
  const right = Math.max(left, Math.min(1, q));
  return { left: left * 100, width: Math.max(0, right - left) * 100, broken: p < -1e-9, clipped: q > 1 + 1e-9 };
};

export const accountOf = (fight: result.FightPlain | undefined, explain: Explain): result.AccountPlain | undefined =>
  fight && (explain === 'lethal' ? fight.Lethal : fight.Dead);

// the cause panel looks a row's levers up by the kind its cause id names
export type RowKind =
  | 'reference'
  | 'enemy'
  | 'rotation'
  | 'stacks'
  | 'flask'
  | 'life-bands'
  | 'whole-hits'
  | 'encounter'
  | 'settings'
  | 'not-split'
  | 'luck'
  | 'other';

// a row's lever kind is the engine's own CauseRow.Kind; a row without one (a result older than the field) is placed by
// its group alone
const KINDS: Partial<Record<result.CauseKind, RowKind>> = {
  sidebar: 'reference',
  enemy: 'enemy',
  rotation: 'rotation',
  flask: 'flask',
  stacks: 'stacks',
  'life-bands': 'life-bands',
  'whole-hits': 'whole-hits',
  immune: 'encounter',
  recovery: 'encounter',
  'monster-mod': 'encounter',
  delays: 'settings',
  several: 'not-split',
  luck: 'luck'
};
const GROUP_KINDS: Partial<Record<result.CauseGroup, RowKind>> = {
  start: 'reference',
  luck: 'luck',
  'not-split': 'not-split',
  settings: 'settings',
  encounter: 'encounter'
};

export const kindOf = (row: result.CauseRowPlain): RowKind => (row.Kind ? KINDS[row.Kind] : undefined) ?? GROUP_KINDS[row.Group] ?? 'other';

// rows the engine can hold at their Config value for "if this were gone"
export const holdable = (row: result.CauseRowPlain) => row.Group === 'yours' || row.Group === 'encounter' || row.Group === 'settings';

// the three largest rows that time can be won back from
export const largest = (acc: result.AccountPlain, n = 3) =>
  rowsOf(acc)
    .filter((r) => holdable(r) && r.Seconds > 0)
    .sort((a, b) => b.Seconds - a.Seconds)
    .slice(0, n);
