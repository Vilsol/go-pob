import type { result } from '$lib/types';
import type { Row } from '../timeline/tracks';
import type { TimeWindow } from '../timeline/scale';

// a window's totals for the inspector, from the fields the result gives for it: its ledgers, its hit count, its
// columns and the fight's annotations. The whole fight reads its tracks' own uptime and maximum.
export type TrackTotal = { row: Row; kind: 'uptime' | 'peak'; value: number };
export type Summary = { dealt: number; share: number; hits: number; pace?: number; tracks: TrackTotal[]; immune: number };

const sum = (xs: readonly number[]) => xs.reduce((a, b) => a + b, 0);
const mean = (xs: readonly number[] | undefined) => (xs?.length ? sum(xs) / xs.length : undefined);

const ledgerDealt = (ledgers: readonly result.LedgerPlain[] | undefined) => sum((ledgers ?? []).flatMap((l) => (l.Sources ?? []).map((s) => s.Damage)));
const ledgerOverkill = (ledgers: readonly result.LedgerPlain[] | undefined) => sum((ledgers ?? []).map((l) => l.OverkillDamage));

const blocked = (fight: result.FightPlain, w: TimeWindow) =>
  sum(
    (fight.Annotations ?? [])
      .filter((a) => a.Kind === 'immune' || a.Kind === 'guarded')
      .map((a) => Math.max(0, Math.min(w.end, a.EndSeconds) - Math.max(w.start, a.StartSeconds)))
  );

export const summaryOf = (r: result.ResultPlain, fight: result.FightPlain, rows: readonly Row[], win?: result.WindowPlain, sel?: TimeWindow): Summary => {
  const pool = fight.PoolDamage > 0 ? fight.PoolDamage : 1;
  const ledgers = win ? win.Ledgers : fight.Ledgers;
  const dealt = ledgerDealt(ledgers);
  const tracks: TrackTotal[] = [];
  for (const row of rows) {
    if (!row.track) continue;
    if (row.kind === 'intervals') {
      const cover = win ? mean(win.Tracks?.find((s) => s.Track === row.id)?.CoverageFraction) : row.track.UptimeFraction;
      if (cover !== undefined) tracks.push({ row, kind: 'uptime', value: cover });
    } else if (row.kind === 'steps') {
      const s = win?.Tracks?.find((x) => x.Track === row.id);
      const peak = win ? Math.max(...(s?.MaxValue ?? []), ...(s?.Steps ?? []).map((p) => p.Value)) : row.track.MaxValue;
      if (Number.isFinite(peak)) tracks.push({ row, kind: 'peak', value: peak });
    }
  }
  const end = fight.Killed ? fight.DeadSeconds : fight.EndSeconds;
  return {
    dealt,
    share: (dealt - ledgerOverkill(ledgers)) / pool,
    hits: (win ?? fight.Overview).HitCount,
    pace: mean(win ? win.PaceFraction : fight.Overview.PaceFraction),
    tracks,
    immune: blocked(fight, sel ?? { start: 0, end })
  };
};
