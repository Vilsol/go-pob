import type { result } from '$lib/types';
import { damageText, hitsText, percentText, timeText } from './format';
import { columnAt, pointAt, stateAt, stepAt } from './series';
import type { Row } from './tracks';

// what the fight is at one time, read out of the series the window already holds: the plot's tooltip, each track's
// label beside the cursor and the inspector's first block all show these values

export type Tone = '' | 'better' | 'worse' | 'ttk' | 'ttl';
export type Value = { value: string; unit?: string; tone?: Tone; data: number | string };

const listedMarks = (w: result.WindowPlain) => (w.HitMarks && w.HitMarks.length === w.HitCount ? w.HitMarks : undefined);
const listedIntervals = (s?: result.TrackWindowPlain) => (s?.Intervals && s.Intervals.length === s.ElementCount ? s.Intervals : undefined);
const listedSteps = (s?: result.TrackWindowPlain) => (s?.Steps && s.Steps.length === s.ElementCount ? s.Steps : undefined);

// hits of the given columns up to and including column `col`, summed as the worker reduced them
const hitsThrough = (w: result.WindowPlain, col: number, skill?: number) => {
  let n = 0;
  for (const s of w.Skills ?? []) {
    if (skill !== undefined && s.Skill !== skill) continue;
    for (let i = 0; i <= col; i++) n += (s.Hits?.[i] ?? 0) + (s.Crits?.[i] ?? 0) + (s.Misses?.[i] ?? 0);
  }
  return n;
};

export type Pool = { pool: number; pending: number };

// the pool and the damage still pending at t: the listed corners, else the column's low end
export const poolAt = (w: result.WindowPlain, t: number): Pool | undefined => {
  const p = pointAt(w.Points, t);
  if (p) return { pool: p.PoolDamage, pending: p.PendingDamage };
  const col = columnAt(w, t);
  if (col < 0 || !w.PoolMinDamage) return undefined;
  const pool = w.PoolMinDamage[col];
  return { pool, pending: w.CommittedMinDamage ? pool - w.CommittedMinDamage[col] : 0 };
};

export type Hit = { n: number; of: number; kind?: result.HitKind };

// the hit the fight is at: the last listed hit at or before t (with its kind when one lands within `near` seconds),
// else the count the whole fight's columns give up to t
export const hitAt = (w: result.WindowPlain, whole: result.WindowPlain, of: number, t: number, near: number, skill?: number): Hit | undefined => {
  // a skill's own count needs its hits from the fight's start, so a zoomed window counts by columns
  const marks = skill === undefined || w.StartSeconds <= 1e-9 ? listedMarks(w)?.filter((h) => skill === undefined || h.Skill === skill) : undefined;
  if (marks) {
    let n = 0;
    let kind: result.HitKind | undefined;
    for (const h of marks) {
      if (h.TimeSeconds <= t + 1e-9) n = skill === undefined ? h.Ordinal : n + 1;
      if (Math.abs(h.TimeSeconds - t) <= near && h.Kind !== 'hit') kind = h.Kind;
    }
    return { n, of, kind };
  }
  const col = columnAt(whole, t);
  return col < 0 ? undefined : { n: hitsThrough(whole, col, skill), of };
};

export const paceAt = (w: result.WindowPlain, t: number) => {
  const col = columnAt(w, t);
  return col >= 0 ? w.PaceFraction?.[col] : undefined;
};

export const paceValue = (f: number, blocked = false): Value => ({
  value: percentText(f),
  unit: blocked ? 'immune' : undefined,
  tone: f >= 1 ? 'better' : 'worse',
  data: f
});

// the enemy's own state at t: immune or guarded from the fight's annotations, in the cull range or on low life by where
// the pool is against those levels, else its phase
export const enemyAt = (fight: result.FightPlain, t: number, pool?: number): Value | undefined => {
  const on = (a: result.AnnotationPlain) => t >= a.StartSeconds && t < a.EndSeconds;
  const ann = fight.Annotations ?? [];
  const block = ann.find((a) => (a.Kind === 'immune' || a.Kind === 'guarded') && on(a));
  if (block) return { value: block.Kind, tone: 'worse', data: block.Kind };
  const left = pool === undefined || !(fight.PoolDamage > 0) ? undefined : pool / fight.PoolDamage;
  const below = (kind: result.AnnotationKind) => ann.find((a) => a.Kind === kind && on(a) && left !== undefined && left <= a.LevelFraction);
  const cull = below('cull');
  if (cull) return { value: 'cull', unit: `below ${percentText(cull.LevelFraction)}`, data: 'cull' };
  if (below('low-life')) return { value: 'low life', data: 'low-life' };
  const phase = ann.find((a) => a.Kind === 'phase' && on(a));
  if (phase) return { value: phase.Label, data: phase.Label };
  return undefined;
};

const stepUnit = (row: Row) => (row.group === 'charges' ? 'charges' : row.group === 'stacks' ? 'stacks' : '');

// the value a track has at t, written as its label beside the cursor
export const trackAt = (
  row: Row,
  ctx: { result: result.ResultPlain; fight: result.FightPlain; win: result.WindowPlain; t: number; near: number }
): Value | undefined => {
  const { result: r, fight, win, t, near } = ctx;
  const s = row.series;
  if (row.kind === 'pace') {
    const f = paceAt(win, t);
    const blocked = (fight.Annotations ?? []).some((a) => (a.Kind === 'immune' || a.Kind === 'guarded') && t >= a.StartSeconds && t < a.EndSeconds);
    return f === undefined ? undefined : paceValue(f, blocked);
  }
  if (row.kind === 'enemy') return enemyAt(fight, t, poolAt(win, t)?.pool);
  if (row.kind === 'enemies') {
    const alive = stepAt(r.Pack?.Alive, t);
    return alive === undefined ? undefined : { value: hitsText(alive), unit: 'alive', data: alive };
  }
  if (row.kind === 'marks' && row.skills) {
    // a summary row: which of its skills acts here, else how long until the next one does
    const marks = listedMarks(win)?.filter((h) => row.skills!.includes(h.Skill));
    if (!marks) return undefined;
    const here = marks.find((h) => Math.abs(h.TimeSeconds - t) <= near);
    const name = (skill: number) => row.members?.find((m) => m.skill === skill)?.label ?? '';
    if (here) return { value: 'acts', unit: name(here.Skill), tone: 'ttk', data: 0 };
    const next = marks.find((h) => h.TimeSeconds > t);
    return next
      ? { value: timeText(next.TimeSeconds - t), unit: `to ${name(next.Skill)}`, data: next.TimeSeconds - t }
      : { value: '–', unit: 'no more', data: -1 };
  }
  if (row.kind === 'marks') {
    const marks = listedMarks(win)?.filter((h) => h.Skill === row.skill);
    if (row.cooldown && marks) {
      if (marks.some((h) => Math.abs(h.TimeSeconds - t) <= near)) return { value: 'cast', tone: 'ttk', data: 0 };
      const next = marks.find((h) => h.TimeSeconds > t);
      return next
        ? { value: timeText(next.TimeSeconds - t), unit: 'to the next cast', data: next.TimeSeconds - t }
        : { value: '–', unit: 'no more casts', data: -1 };
    }
    const total = (fight.Overview.Skills ?? [])
      .filter((c) => c.Skill === row.skill)
      .reduce((n, c) => n + [...(c.Hits ?? []), ...(c.Crits ?? []), ...(c.Misses ?? [])].reduce((a, b) => a + b, 0), 0);
    const h = hitAt(win, fight.Overview, total, t, near, row.skill);
    if (!h) return undefined;
    return {
      value: `hit ${hitsText(h.n)}`,
      unit: `of ${hitsText(h.of)}${h.kind ? ` · ${h.kind}` : ''}`,
      tone: h.kind === 'crit' ? 'ttk' : h.kind === 'miss' ? 'worse' : '',
      data: h.n
    };
  }
  if (row.kind === 'intervals') {
    const ivs = listedIntervals(s);
    if (ivs) {
      const on = ivs.find((i) => t >= i.StartSeconds && t < i.EndSeconds);
      if (on)
        return {
          value: `up ${timeText(on.EndSeconds - t)}`,
          unit: on.ProbabilityFraction < 1 ? `left · ${percentText(on.ProbabilityFraction)} chance` : 'left',
          tone: 'better',
          data: on.EndSeconds - t
        };
      const next = ivs.find((i) => i.StartSeconds > t);
      return next
        ? { value: `down ${timeText(next.StartSeconds - t)}`, unit: 'to refill', tone: 'worse', data: -(next.StartSeconds - t) }
        : { value: 'down', tone: 'worse', data: 0 };
    }
    const col = columnAt(win, t);
    if (col >= 0 && s?.CoverageFraction) return { value: `up ${percentText(s.CoverageFraction[col])}`, unit: 'of this column', data: s.CoverageFraction[col] };
    if (row.track?.Constant) return { value: 'up', unit: 'throughout', tone: 'better', data: 1 };
    return undefined;
  }
  if (row.kind === 'steps') {
    const steps = listedSteps(s);
    const v = steps ? stepAt(steps, t) : undefined;
    if (v !== undefined) return { value: hitsText(Math.round(v * 10) / 10), unit: stepUnit(row), data: v };
    const col = columnAt(win, t);
    if (col >= 0 && s?.MaxValue) {
      const lo = s.MinValue?.[col] ?? s.MaxValue[col];
      const hi = s.MaxValue[col];
      return { value: lo === hi ? hitsText(hi) : `${hitsText(lo)}–${hitsText(hi)}`, unit: stepUnit(row), data: hi };
    }
  }
  return undefined;
};

export type At = {
  t: number;
  pool?: Pool;
  hit?: Hit;
  pace?: number;
  // the visited state at t, its place among the fight's visited states and its average hit
  state?: number;
  n: number;
  m: number;
  perHit?: number;
};

export const fightAt = (r: result.ResultPlain, fight: result.FightPlain, win: result.WindowPlain, t: number, near: number): At => {
  const state = stateAt(win, t);
  const visited = fight.Dead.States ?? [];
  return {
    t,
    pool: poolAt(win, t),
    // every skill's hits, counted against every hit of the fight
    hit: hitAt(win, fight.Overview, fight.Overview.HitCount, t, near),
    pace: paceAt(win, t),
    state,
    n: state === undefined ? -1 : visited.findIndex((u) => u.State === state),
    m: visited.length,
    perHit: state !== undefined ? r.States?.[state]?.Calc.HitDamage : undefined
  };
};

export const poolText = (p: number, pool: number) => ({ value: percentText(p / (pool > 0 ? pool : 1)), unit: damageText(p) });
