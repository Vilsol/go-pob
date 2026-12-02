import type { result } from '$lib/types';
import { hitsText, percentText, rateText, timeText } from './format';

// the tracks of section 7.5, one row each in this order on the plot's time axis: pace, the build's own tracks, the
// enemy; tracks that never change are folded into one "constant" row, and so is an enemy track with nothing on it. More
// than two rows of one kind (skills of one rotation role, the enemy's tracks) fold into one summary row that opens in place.
export const GROUPS: { id: result.TrackGroup; label: string }[] = [
  { id: 'pace', label: 'Pace' },
  { id: 'actions', label: 'Actions' },
  { id: 'buffs', label: 'Buffs and flasks' },
  { id: 'stacks', label: 'Stacks' },
  { id: 'charges', label: 'Charges' },
  { id: 'enemy', label: 'Enemy' }
];

export type RowKind = 'pace' | 'marks' | 'intervals' | 'steps' | 'enemy' | 'enemies' | 'stack';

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
  // a summary row: the rows it folds, and for skills their rotation indexes, drawn as one density strip
  members?: Row[];
  skills?: number[];
  // an enemy track with nothing to draw in this fight
  bare?: boolean;
  // a track of one skill's own, shown under that skill's row: the skill's row, and the name in full
  parent?: string;
  full?: string;
};

// the folded skills' kind, by how the rotation uses them
const ROLE_LABEL: Record<string, string> = { independent: 'Own clock', cooldown: 'Cooldowns', spam: 'Other skills' };
const FOLD_OVER = 2;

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

const skillSummary = (k: string, members: Row[]): Row => {
  const rate = members.reduce((n, x) => n + (x.track?.RatePerSecond ?? 0), 0);
  return {
    id: `fold:${k}`,
    group: 'actions',
    kind: 'marks',
    label: `${ROLE_LABEL[k.slice('role:'.length)]} · ${members.length}`,
    number: rate,
    value: rateText(rate),
    members,
    skills: members.map((x) => x.skill!)
  };
};

const enemySummary = (members: Row[]): Row => ({
  id: 'fold:enemy',
  group: 'enemy',
  kind: 'stack',
  label: `Enemy · ${members.length}`,
  number: members.length,
  value: '',
  members
});

// the rows of one kind, when there are more than two of them, become one summary row where the first of them stood
const fold = (r: result.ResultPlain, rows: Row[]): Row[] => {
  const kindOf = (x: Row): string | undefined => {
    if (x.kind === 'marks' && x.skill !== undefined) {
      const role = r.Rotation?.[x.skill]?.Role;
      return role && ROLE_LABEL[role] ? `role:${role}` : undefined;
    }
    if (x.group === 'enemy' && x.kind !== 'enemies') return 'enemy';
    return undefined;
  };
  const kinds = new Map<string, Row[]>();
  for (const x of rows) {
    const k = kindOf(x);
    if (k) kinds.set(k, [...(kinds.get(k) ?? []), x]);
  }
  const out: Row[] = [];
  for (const x of rows) {
    const k = kindOf(x);
    const members = k ? kinds.get(k)! : [];
    if (!k || members.length <= FOLD_OVER) out.push(x);
    else if (members[0] === x) out.push(k === 'enemy' ? enemySummary(members) : skillSummary(k, members));
  }
  return out;
};

// a skill's own tracks (a brand attached, its casts) name the skill once: each follows the skill's row and keeps only
// what it adds to the name
const nest = (rows: Row[]): Row[] => {
  const parentOf = (x: Row) => rows.find((p) => p !== x && x.id.startsWith(`${p.id}:`) && x.label.startsWith(`${p.label} `));
  const under = new Map<Row, Row[]>();
  for (const x of rows) {
    const p = parentOf(x);
    if (p) under.set(p, [...(under.get(p) ?? []), { ...x, label: x.label.slice(p.label.length + 1), full: x.label, parent: p.id }]);
  }
  return rows.flatMap((x) => (parentOf(x) ? [] : [x, ...(under.get(x) ?? [])]));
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
  const enemy: Row = { id: 'enemy', group: 'enemy', kind: 'enemy', label: 'Enemy', number: phases, value: phases > 1 ? `${phases} phases` : '' };
  // nothing to draw: one phase and no immune, guarded or monster-mod window
  const bare = phases <= 1 && !(fight.Annotations ?? []).some((a) => a.Kind === 'immune' || a.Kind === 'guarded' || a.Kind === 'mod-cycle');
  const enemyTracks = rows.filter((x) => x.group === 'enemy');
  if (bare && enemyTracks.length + 1 <= FOLD_OVER) constant.push({ ...enemy, value: 'one phase', bare });
  else rows.push({ ...enemy, bare });
  if (r.Pack) {
    const n = r.Pack.Enemies?.length ?? 0;
    rows.push({ id: 'enemies', group: 'enemy', kind: 'enemies', label: 'Each enemy', number: n, value: String(n) });
  }
  const order = (x: Row) => GROUPS.findIndex((g) => g.id === x.group);
  const sorted = rows
    .map((x, i) => [x, i] as const)
    .sort((a, b) => order(a[0]) - order(b[0]) || a[1] - b[1])
    .map(([x]) => x);
  return { rows: nest(fold(r, sorted)), constant };
};
