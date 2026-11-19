import type { result } from '$lib/types';
import { damageText, hitsText, percentText, rateText, timeText } from './format';

// the track groups of section 7.5, in the order they are drawn
export const GROUPS: { id: result.TrackGroup; label: string }[] = [
  { id: 'pace', label: 'Pace' },
  { id: 'actions', label: 'Actions' },
  { id: 'buffs', label: 'Buffs and flasks' },
  { id: 'stacks', label: 'Stacks' },
  { id: 'charges', label: 'Charges' },
  { id: 'enemy', label: 'Enemy' }
];

export type RowKind = 'pace' | 'marks' | 'intervals' | 'steps' | 'enemies';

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

export type Group = { id: result.TrackGroup; label: string; rows: Row[] };

const SKILL_ID = /^skill:(\d+)$/;

// an action track names its rotation entry by an id of the form skill:<index>, else by the skill's name
const skillOf = (r: result.ResultPlain, t: result.TrackPlain) => {
  const m = SKILL_ID.exec(t.ID);
  if (m) return Number(m[1]);
  const i = (r.Rotation ?? []).findIndex((e) => e.Skill === t.Label);
  return i >= 0 ? i : undefined;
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
  const skill = t.Kind === 'marks' ? skillOf(r, t) : undefined;
  const cooldownSeconds = skill === undefined ? 0 : (r.Rotation?.[skill]?.CooldownSeconds ?? 0);
  const cooldown = cooldownSeconds > 0;
  return {
    id: t.ID,
    group: t.Group,
    kind: t.Kind === 'marks' ? 'marks' : t.Kind === 'steps' ? 'steps' : 'intervals',
    label: t.Label,
    number,
    value: cooldown ? `${value}, cd ${timeText(cooldownSeconds)}` : value,
    track: t,
    series,
    skill,
    cooldown
  };
};

// the groups and the constant fold for one fight: in the ladder every track folds into "constant" and the pace
// track is hidden (section 7.7)
export const trackGroups = (r: result.ResultPlain, fight: result.FightPlain, w: result.WindowPlain, ladder: boolean): { groups: Group[]; constant: Row[] } => {
  const rows: Row[] = [];
  const constant: Row[] = [];
  if (!ladder && w.PaceFraction?.length) {
    rows.push({
      id: 'pace',
      group: 'pace',
      kind: 'pace',
      label: 'Pace',
      number: r.Reference.RotationDPS,
      value: `vs ${damageText(r.Reference.RotationDPS)} DPS`
    });
  }
  for (const t of fight.Tracks ?? []) {
    const row = rowOf(r, t, w);
    if (ladder || t.Constant || t.Group === 'constant') constant.push(row);
    else rows.push(row);
  }
  if (r.Pack && !ladder) {
    const n = r.Pack.Enemies?.length ?? 0;
    rows.push({ id: 'enemies', group: 'enemy', kind: 'enemies', label: 'Each enemy', number: n, value: `${n} lethal and dead` });
  }
  const groups = GROUPS.map((g) => ({ ...g, rows: rows.filter((x) => x.group === g.id) })).filter((g) => g.rows.length);
  return { groups, constant };
};
