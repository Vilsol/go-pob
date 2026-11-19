import type { result } from '$lib/types';
import boss from './fixtures/boss.json';
import twoHit from './fixtures/two-hit.json';
import fourMinute from './fixtures/four-minute.json';
import ranged from './fixtures/ranged.json';
import pack from './fixtures/pack.json';
import notKilled from './fixtures/not-killed.json';
import map from './fixtures/map.json';
import ranking from './fixtures/ranking.json';

// the result fixtures of the Go result package without the plot series, for stories and mounted tests

export const FIXTURE_NAMES = ['boss', 'two-hit', 'four-minute', 'ranged', 'pack', 'not-killed', 'map', 'ranking'] as const;

export type Json = Record<string, unknown>;

const dropSeries = (fight: Json | null | undefined) => {
  if (!fight) return;
  delete fight.Overview;
  for (const k of ['Dead', 'Lethal']) if (fight[k]) delete (fight[k] as Json).States;
};

export const slim = (r: Json): Json => {
  const out = structuredClone(r);
  delete out.States;
  dropSeries(out.Averaged as Json);
  dropSeries(out.Median as Json);
  if (out.Sampled) delete (out.Sampled as Json).Band;
  return out;
};

const as = (j: unknown) => j as result.ResultPlain;

export const RESULTS = {
  boss: as(boss),
  twoHit: as(twoHit),
  fourMinute: as(fourMinute),
  ranged: as(ranged),
  pack: as(pack),
  notKilled: as(notKilled),
  map: as(map)
};

export const RANKING = ranking as unknown as result.RankingPlain;
