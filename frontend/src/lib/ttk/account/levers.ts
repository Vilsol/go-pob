import type { result } from '$lib/types';
import { kindOf, type RowKind } from './account';
import { damage, percent, seconds, signedSeconds } from './format';

// the levers of section 7.6, read off fields of the result; a lever the result carries no field for is not written

export type Lever = { id: string; text: string };

export const REASONS: Record<string, string> = {
  'not-built-yet': 'not built yet',
  expired: 'expired',
  'reset-by-phase': 'reset by a phase',
  'waiting-on-reaction': 'waiting on reaction time',
  immune: 'immune',
  guarded: 'guarded',
  'action-delay': 'waiting out an action delay'
};

export const KIND_NOTES: Partial<Record<RowKind, string>> = {
  encounter: 'Set by the encounter.',
  settings: 'Set by your settings: the action delay and reaction time of this encounter.',
  luck: 'The dice in this fight against the expected damage of the same actions in the same states.'
};

const trackLabel = (r: result.ResultPlain, track: string) => r.Owned?.find((o) => o.Track === track)?.Label ?? track;

const list = (xs: readonly number[] | undefined) => (xs ?? []).map(seconds).join(', ');

const breakpoints = (lv: result.LeversPlain): Lever[] =>
  (lv.Breakpoints ?? []).map((b, i) => ({
    id: `breakpoint-${i}`,
    text: `${b.Label}: ${seconds(b.FromSeconds)} → ${seconds(b.ToSeconds)}${b.KillsFraction > 0 ? ` on ${percent(b.KillsFraction)} of kills` : ''}`
  }));

const onePercent = (lv: result.LeversPlain): Lever[] =>
  lv.OnePercentSeconds ? [{ id: 'one-percent', text: `1% more damage: ${signedSeconds(lv.OnePercentSeconds)}` }] : [];

const cumulative = (lv: result.LeversPlain, pool: number): Lever[] =>
  lv.CumulativeDamage?.length
    ? [
        {
          id: 'cumulative',
          text: `Pool ${damage(pool)}; damage after ${lv.CumulativeDamage.map((d, i) => `hit ${lv.FirstHit + i}: ${damage(d)}`).join(', ')}`
        }
      ]
    : [];

const flipped = (lv: result.LeversPlain, dead: number): Lever[] => {
  if (!lv.FlippedStart) return [];
  if (lv.FlippedDeadSeconds <= 0) return [{ id: 'flipped', text: `Start ${lv.FlippedStart}: not killed within the cap (now ${seconds(dead)})` }];
  return [{ id: 'flipped', text: `Start ${lv.FlippedStart}: ${signedSeconds(-lv.FlippedSavedSeconds)}, dead at ${seconds(lv.FlippedDeadSeconds)}` }];
};

const slack = (lv: result.LeversPlain): Lever[] =>
  lv.SlackFraction > 0 ? [{ id: 'slack', text: `Slack: you can lose ${percent(lv.SlackFraction)} damage before the kill needs another hit` }] : [];

const enemyDifferences = (lv: result.LeversPlain | undefined): Lever[] =>
  (lv?.EnemyDifferences ?? []).map((d, i) => ({
    id: `enemy-${i}`,
    text: `${d.Label}: ${d.EncounterValue} here, ${d.ConfigValue} in Config${d.ConfigDefault ? ' (its default)' : ''}`
  }));

const flasks = (r: result.ResultPlain, lv: result.LeversPlain, cause: string): Lever[] => {
  const all = lv.Flasks ?? [];
  const own = all.filter((f) => f.Track === cause);
  return (own.length ? own : all).flatMap((f) => {
    const name = trackLabel(r, f.Track);
    const out: Lever[] = [];
    if (f.ExpirySeconds?.length) out.push({ id: `${f.Track}:expiry`, text: `${name} runs out at ${list(f.ExpirySeconds)}` });
    if (f.RefillSeconds?.length) out.push({ id: `${f.Track}:refill`, text: `${name} is refilled at ${list(f.RefillSeconds)}` });
    if (f.CoverSeconds > 0)
      out.push({ id: `${f.Track}:cover`, text: `${name}: duration ${seconds(f.DurationSeconds)}; ${seconds(f.CoverSeconds)} would cover the kill` });
    if ((f.CoverGainPerSecond ?? 0) > 0)
      out.push({
        id: `${f.Track}:gain`,
        text: `${name}: ${(f.GainPerSecond ?? 0).toFixed(2)} charges per second; ${f.CoverGainPerSecond.toFixed(2)} would cover the kill`
      });
    return out;
  });
};

const cull = (lv: result.LeversPlain): Lever[] => {
  if (lv.CullSeconds > 0) return [{ id: 'cull', text: `Cull takes the last ${percent(lv.CullFraction)}, reached at ${seconds(lv.CullSeconds)}` }];
  if (lv.CullFraction > 0) return [{ id: 'cull', text: `Cull at ${percent(lv.CullFraction)} of the pool: not reached` }];
  if (lv.CullingSavedSeconds > 0) return [{ id: 'cull', text: `A culling hit would save ${seconds(lv.CullingSavedSeconds)}` }];
  return [{ id: 'cull', text: 'No culling strike in this build' }];
};

const ANNOTATIONS: Partial<Record<result.CauseKind, string[]>> = { immune: ['immune', 'guarded', 'phase'], 'monster-mod': ['mod-cycle'] };

const encounter = (fight: result.FightPlain | undefined, row: result.CauseRowPlain): Lever[] => {
  const out: Lever[] = [];
  const kinds = ANNOTATIONS[row.Kind] ?? [];
  for (const [i, a] of (fight?.Annotations ?? []).entries())
    if (kinds.includes(a.Kind)) out.push({ id: `annotation-${i}`, text: `${a.Label} ${seconds(a.StartSeconds)} to ${seconds(a.EndSeconds)}: ${a.Source}` });
  if (row.Kind === 'recovery')
    for (const [i, f] of (fight?.Enemy.Added ?? []).entries()) out.push({ id: `added-${i}`, text: `${f.Source}: ${damage(f.Damage)} added to the pool` });
  return out;
};

const ranged = (r: result.ResultPlain, cause: string): Lever[] =>
  (r.Ranged?.Inputs ?? [])
    .filter((i) => i.Cause === cause)
    .map((i) => ({
      id: `ranged-${i.ID}`,
      text: `${i.Label}: ${damage(i.LowValue)} to ${damage(i.HighValue)}${i.Unit === 'damage' ? '' : ` ${i.Unit}`} (${i.Why}); this row ${seconds(i.CauseLowSeconds)} to ${seconds(i.CauseHighSeconds)}`
    }));

export const leversOf = (r: result.ResultPlain, fight: result.FightPlain | undefined, acc: result.AccountPlain, row: result.CauseRowPlain): Lever[] => {
  const lv = r.Levers;
  const averaged = r.Averaged;
  const kind = kindOf(row);
  const note = KIND_NOTES[kind];
  const out: Lever[] = note ? [{ id: 'note', text: note }] : [];
  switch (kind) {
    case 'reference':
      out.push({
        id: 'rates',
        text: `${r.Reference.SidebarLabel || 'Sidebar'} ${damage(acc.SidebarDPS)} DPS; against this enemy ${damage(acc.ConfigDPS)}; the rotation ${damage(acc.RotationDPS)}`
      });
      break;
    case 'enemy':
      out.push({
        id: 'enemy',
        text: `Against this enemy the calc gives ${damage(acc.ConfigDPS)} DPS; the sidebar's ${damage(acc.SidebarDPS)} is against Config's enemy`
      });
      out.push(...enemyDifferences(lv));
      break;
    case 'rotation':
      out.push({ id: 'rotation', text: `The rotation delivers ${damage(acc.RotationDPS)} DPS; PoB's sum of the skills is ${damage(acc.ConfigDPS)}` });
      break;
    case 'stacks':
      for (const s of lv?.StackCaps ?? [])
        out.push({ id: `cap-${s.Track}`, text: `${trackLabel(r, s.Track)} reaches ${s.MaxValue} at ${seconds(s.CapSeconds)}` });
      if (lv && averaged) out.push(...flipped(lv, averaged.DeadSeconds));
      break;
    case 'flask':
      if (lv) out.push(...flasks(r, lv, row.Cause));
      break;
    case 'life-bands':
      if (lv) out.push(...cull(lv));
      break;
    case 'whole-hits':
      if (lv) out.push(...breakpoints(lv), ...slack(lv), ...cumulative(lv, averaged?.PoolDamage ?? 0));
      break;
    case 'encounter':
      out.push(...encounter(fight, row));
      break;
    case 'not-split': {
      const unstable = (acc.Splits ?? []).filter((s) => s.Unstable).length;
      out.push({
        id: 'splits',
        text: `Split by log share in ${acc.Splits?.length ?? 0} states with ${acc.SplitCalcs} calcs, covering ${percent(acc.SplitCoveredFraction)} of the deficit${unstable ? `; ${unstable} unstable` : ''}`
      });
      break;
    }
  }
  out.push(...ranged(r, row.Cause));
  return out;
};

// the levers of the result itself: breakpoints for short fights, the slope for long ones
export const resultLevers = (r: result.ResultPlain): Lever[] => {
  const lv = r.Levers;
  if (!lv) return [];
  return [...breakpoints(lv), ...slack(lv), ...onePercent(lv)];
};

export const holdOf = (cause: string, ...sets: (readonly result.HoldPlain[] | undefined)[]) => sets.flatMap((s) => s ?? []).find((h) => h.Cause === cause);
