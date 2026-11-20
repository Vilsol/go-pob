import type { result } from '$lib/types';
import { hitsText, percentText, rateText, timeText } from './format';

// the tracks of section 7.5, one row each in this order on the plot's time axis: pace, the build's own tracks, the
// enemy; tracks that never change are folded into one "constant" row
export const GROUPS: { id: result.TrackGroup; label: string }[] = [
  { id: 'pace', label: 'Pace' },
  { id: 'actions', label: 'Actions' },
  { id: 'buffs', label: 'Buffs and flasks' },
  { id: 'stacks', label: 'Stacks' },
  { id: 'charges', label: 'Charges' },
  { id: 'enemy', label: 'Enemy' }
];

export type RowKind = 'pace' | 'marks' | 'intervals' | 'steps' | 'enemy' | 'enemies';

export type Row = {
  id: string;
  group: result.TrackGroup;
  kind: RowKind;
  label: string;
  // the one number a table would give, and its text
  number: number;
  value: string;
  track?: result.TrackPlain;
  series?: result.TrackWindowPlain;
  // the rotation index of an action track
  skill?: number;
  cooldown?: boolean;
};

const numberOf = (t: result.TrackPlain, series?: result.TrackWindowPlain): [number, string] => {
  if (t.Kind === 'marks') return [t.RatePerSecond, rateText(t.RatePerSecond)];
  if (t.Kind === 'steps') return [t.MaxValue, `max ${hitsText(Math.round(t.MaxValue * 10) / 10)}`];
  if (t.UptimeFraction > 0 || t.Constant) return [t.UptimeFraction, percentText(t.UptimeFraction)];
  const n = series?.ElementCount ?? 0;
  return [n, `${n} ${n === 1 ? 'window' : 'windows'}`];
};

const rowOf = (r: result.ResultPlain, t: result.TrackPlain, w: result.WindowPlain): Row => {
  const series = w.Tracks?.find((s) => s.Track === t.ID);
  const [number, value] = numberOf(t, series);
  // an action track names its rotation entry
  const skill = t.Kind === 'marks' ? (t.Skill ?? 0) : undefined;
  const cooldownSeconds = skill === undefined ? 0 : (r.Rotation?.[skill]?.CooldownSeconds ?? 0);
  const cooldown = cooldownSeconds > 0;
  return {
    id: t.ID,
    group: t.Group,
    kind: t.Kind === 'marks' ? 'marks' : t.Kind === 'steps' ? 'steps' : 'intervals',
    label: t.Label,
    number,
    value: cooldown ? `cd ${timeText(cooldownSeconds)}` : value,
    track: t,
    series,
    skill,
    cooldown
  };
};

const phasesOf = (fight: result.FightPlain) => (fight.Annotations ?? []).filter((a) => a.Kind === 'phase').length;

// the rows and the constant fold for one fight; every encounter keeps its tracks, a short kill and a pack included
export const trackRows = (r: result.ResultPlain, fight: result.FightPlain, w: result.WindowPlain): { rows: Row[]; constant: Row[] } => {
  const rows: Row[] = [];
  const constant: Row[] = [];
  if (w.PaceFraction?.length) rows.push({ id: 'pace', group: 'pace', kind: 'pace', label: 'Pace', number: 1, value: 'vs flat' });
  for (const t of fight.Tracks ?? []) {
    const row = rowOf(r, t, w);
    if (t.Constant || t.Group === 'constant') constant.push(row);
    else rows.push(row);
  }
  const phases = phasesOf(fight);
  rows.push({ id: 'enemy', group: 'enemy', kind: 'enemy', label: 'Enemy', number: phases, value: phases > 1 ? `${phases} phases` : '' });
  if (r.Pack) {
    const n = r.Pack.Enemies?.length ?? 0;
    rows.push({ id: 'enemies', group: 'enemy', kind: 'enemies', label: 'Each enemy', number: n, value: String(n) });
  }
  const order = (x: Row) => GROUPS.findIndex((g) => g.id === x.group);
  return {
    rows: rows
      .map((x, i) => [x, i] as const)
      .sort((a, b) => order(a[0]) - order(b[0]) || a[1] - b[1])
      .map(([x]) => x),
    constant
  };
};
