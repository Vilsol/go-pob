import type { result } from '$lib/types';

// The board, headline and setup read a result's scalars, ranges, hit table, percentiles and pack figures; the
// series behind the timeline and the account are dropped from their fixtures. A test regenerates this from the
// result type's own fixtures and compares.

type Json = Record<string, unknown>;

const scalars = (o: Json | null | undefined, drop: string[]): Json | null => {
  if (!o) return null;
  const out: Json = {};
  for (const [k, v] of Object.entries(o)) out[k] = drop.includes(k) ? null : v;
  return out;
};

const fight = (f: Json | null | undefined): Json | null => {
  if (!f) return null;
  return {
    ...scalars(f, ['Ledgers', 'Tracks']),
    Dead: scalars(f.Dead as Json, ['States', 'Rows', 'Splits']),
    Lethal: scalars(f.Lethal as Json, ['States', 'Rows', 'Splits']),
    Overview: scalars(f.Overview as Json, [
      'PoolMinDamage',
      'PoolMaxDamage',
      'CommittedMinDamage',
      'CommittedMaxDamage',
      'PaceFraction',
      'DominantState',
      'Skills',
      'Tracks',
      'HitMarks',
      'Points',
      'StateSpans',
      'Account',
      'Ledgers',
      'Band'
    ])
  };
};

export const trimResult = (r: result.ResultPlain): result.ResultPlain => {
  const o = r as unknown as Json;
  const sampled = o.Sampled as Json | null;
  return {
    ...o,
    States: null,
    Averaged: fight(o.Averaged as Json),
    Median: fight(o.Median as Json),
    Sampled: sampled && { ...sampled, Band: scalars(sampled.Band as Json, ['P5Damage', 'P25Damage', 'P50Damage', 'P75Damage', 'P95Damage']) }
  } as unknown as result.ResultPlain;
};

export const trimSummary = (s: result.SummaryPlain): result.SummaryPlain => ({ ...s, GhostPoolDamage: undefined });
