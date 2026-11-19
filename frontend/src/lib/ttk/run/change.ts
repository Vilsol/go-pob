import type { result } from '$lib/types';
import type { UndoView } from '$lib/go/undo';

type Summary = result.SummaryPlain;

// the change column (section 7.3): time and percent; inside the row's own range or sampling error; expected hits and
// one-shot chance for short kills, where a time change would read zero for an item that helped; or a changed outcome
export type Change =
  | { form: 'time'; seconds: number; fraction: number; better: boolean }
  | { form: 'inside'; seconds: number }
  | { form: 'hits'; hits: number; oneShot: number; better: boolean }
  | { form: 'outcome'; from: result.Outcome; to: result.Outcome; better: boolean };

const KILLED: result.Outcome = 'killed';

export const changeOf = (current: Summary | undefined, baseline: Summary | undefined): Change | undefined => {
  if (!current || !baseline) return undefined;
  if (current.Outcome === 'failed' || baseline.Outcome === 'failed') return undefined;
  if (current.Outcome !== baseline.Outcome) {
    return { form: 'outcome', from: baseline.Outcome, to: current.Outcome, better: current.Outcome === KILLED };
  }
  if (current.Outcome !== KILLED) return undefined;
  if (current.Exact && baseline.Exact) {
    const hits = current.ExpectedHits - baseline.ExpectedHits;
    const oneShot = current.OneShotFraction - baseline.OneShotFraction;
    return { form: 'hits', hits, oneShot, better: hits < 0 || (hits === 0 && oneShot > 0) };
  }
  const seconds = current.DeadSeconds - baseline.DeadSeconds;
  const noise = Math.max(current.RangeHighSeconds - current.RangeLowSeconds, current.SamplingErrorSeconds, baseline.SamplingErrorSeconds);
  if (Math.abs(seconds) <= noise) return { form: 'inside', seconds };
  return { form: 'time', seconds, fraction: baseline.DeadSeconds > 0 ? seconds / baseline.DeadSeconds : 0, better: seconds < 0 };
};

export type StatusCounts = { faster: number; inside: number; slower: number; biggest?: { name: string; seconds: number } };

// "Since 'Equip Mageblood': 5 faster, 1 inside its range, 0 slower. Biggest: Maven -14 s."
export const statusCounts = (rows: { name: string; change?: Change }[]): StatusCounts => {
  const out: StatusCounts = { faster: 0, inside: 0, slower: 0 };
  for (const { name, change: c } of rows) {
    if (!c) continue;
    if (c.form === 'inside') out.inside++;
    else if (c.better) out.faster++;
    else out.slower++;
    if (c.form === 'time' && (!out.biggest || Math.abs(c.seconds) > Math.abs(out.biggest.seconds))) out.biggest = { name, seconds: c.seconds };
  }
  return out;
};

export const formatSeconds = (s: number) => `${s > 0 ? '+' : s < 0 ? '-' : ''}${Math.abs(s) >= 10 ? Math.abs(s).toFixed(0) : Math.abs(s).toPrecision(2)} s`;

export const statusSentence = (label: string, c: StatusCounts) =>
  `Since '${label}': ${c.faster} faster, ${c.inside} inside its range, ${c.slower} slower.` +
  (c.biggest ? ` Biggest: ${c.biggest.name} ${formatSeconds(c.biggest.seconds)}.` : '');

// a build state's place in the undo history: the time of the step that made it, or the history's base
export type UndoPosition = number | 'base';

export const undoPosition = (view: UndoView | undefined): UndoPosition | undefined => {
  if (!view) return undefined;
  return view.undone < view.steps.length ? view.steps[view.undone].at : 'base';
};

const indexOf = (view: UndoView, p: UndoPosition) => (p === 'base' ? view.steps.length : view.steps.findIndex((s) => s.at === p));

// the undo steps between a baseline and now, oldest first; ahead is true when the baseline was undone past
export const stepsBetween = (view: UndoView | undefined, from: UndoPosition | undefined): { steps: string[]; ahead: boolean } | undefined => {
  const now = undoPosition(view);
  if (!view || from === undefined || now === undefined) return undefined;
  const a = indexOf(view, from);
  const b = indexOf(view, now);
  if (a < 0 || b < 0) return undefined;
  const lo = Math.min(a, b);
  const hi = Math.max(a, b);
  return {
    steps: view.steps
      .slice(lo, hi)
      .map((s) => s.action)
      .reverse(),
    ahead: a < b
  };
};

export const baselineLabel = (between: { steps: string[]; ahead: boolean } | undefined) => {
  if (!between) return 'an earlier build state';
  const n = between.steps.length;
  if (n === 0) return 'this build state';
  return `${n} ${n === 1 ? 'edit' : 'edits'} ${between.ahead ? 'undone' : 'ago'}: ${between.steps.join(', ')}`;
};
