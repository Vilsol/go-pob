import type { api, enemy, result } from '$lib/types';
import type { BoardRow, RowState } from '../../run/store';
import { changeOf } from '../../run/change';
import boss from './boss.json';
import twoHit from './two-hit.json';
import fourMinute from './four-minute.json';
import ranged from './ranged.json';
import pack from './pack.json';
import notKilled from './not-killed.json';
import map from './map.json';
import stock from './stock.json';
import mods from './mods.json';

// the result type's fixtures, cut down to what the board, headline and setup read, each with its board summary
export type FixtureName = 'boss' | 'two-hit' | 'four-minute' | 'ranged' | 'pack' | 'not-killed' | 'map';
export type Fixture = { Summary: result.SummaryPlain; Result: result.ResultPlain };

export const FIXTURES = {
  boss,
  'two-hit': twoHit,
  'four-minute': fourMinute,
  ranged,
  pack,
  'not-killed': notKilled,
  map
} as unknown as Record<FixtureName, Fixture>;

export const FIXTURE_NAMES = Object.keys(FIXTURES) as FixtureName[];

// the stock enemies as the time-to-kill worker lists them, plus two sample map bosses the game data would add
export const STOCK = stock as unknown as enemy.StockEntryPlain[];

// a sample of the monster-mod catalogue: one of each mark the picker shows
export const MODS = mods as unknown as api.MonsterModPlain[];

const settings = (s: Partial<enemy.Settings> = {}): enemy.Settings => ({ Start: '', ActionDelay: 0, ReactionTime: 0, Count: 0, TargetsPerAction: 0, ...s });

export const savedEncounter = (r: result.ResultPlain, modIds: string[] = []): enemy.Encounter => ({
  Name: r.Encounter.Name,
  Enemy: {
    Stock: r.Encounter.Kind === 'pack' ? 'monster' : 'uber-elder',
    Variety: '',
    Level: r.Encounter.AreaLevel,
    Rarity: r.Encounter.Kind === 'pack' ? 'rare' : ''
  },
  Mods: modIds,
  Settings: settings(r.Encounter.Kind === 'pack' ? { Count: r.Pack?.Count ?? 6, TargetsPerAction: r.Pack?.TargetsPerAction ?? 3 } : {})
});

// a baseline that the current result beats by the given seconds (or hits, for a kill of a few hits)
export const baselineOf = (s: result.SummaryPlain, by: number): result.SummaryPlain =>
  s.Exact
    ? { ...s, ExpectedHits: s.ExpectedHits + by, OneShotFraction: Math.max(0, s.OneShotFraction - by / 4) }
    : { ...s, DeadSeconds: s.DeadSeconds + by, LethalSeconds: s.LethalSeconds + by };

export type RowOptions = {
  key?: string;
  index?: number;
  saved?: boolean;
  state?: RowState;
  phase?: result.Phase;
  progress?: result.ProgressPlain;
  dimmed?: boolean;
  reason?: string;
  // seconds (or hits) the baseline was slower by; undefined: no baseline
  improvedBy?: number;
  noResult?: boolean;
  mods?: string[];
};

// one board row as the run store emits it, from a fixture
export const fixtureRow = (name: FixtureName, o: RowOptions = {}): BoardRow => {
  const f = FIXTURES[name];
  const r = f.Result;
  const encounter = savedEncounter(r, o.mods ?? (r.Encounter.MonsterMods ? ['MonsterSpeedAndDamageFixedReward1'] : []));
  const baseline = o.improvedBy === undefined ? undefined : baselineOf(f.Summary, o.improvedBy);
  const state = o.state ?? (r.Status.Outcome === 'not-killed' ? 'not-killed' : r.Status.Outcome === 'failed' ? 'failed' : 'fresh');
  const current = o.noResult ? undefined : f.Summary;
  return {
    key: o.key ?? r.Encounter.Name,
    index: o.index ?? 0,
    saved: o.saved ?? true,
    encounter,
    request: {
      Name: r.Encounter.Name,
      Kind: r.Encounter.Kind,
      Enemy: { ID: encounter.Enemy.Stock, AreaLevel: r.Encounter.AreaLevel },
      MonsterMods: encounter.Mods,
      Start: r.Encounter.Start,
      ActionDelaySeconds: 0,
      ReactionSeconds: 0
    },
    summary: r.Encounter,
    fingerprint: r.Fingerprint,
    seed: 1,
    state,
    phase: o.phase,
    progress: o.progress,
    result: o.noResult ? undefined : r,
    current,
    dimmed: o.dimmed ?? state === 'stale',
    reason: o.reason,
    baseline,
    change: state === 'stale' || !current ? undefined : changeOf(current, baseline)
  };
};

// a board of every fixture in the fixtures' own order
export const fixtureBoard = (o: Partial<Record<FixtureName, RowOptions>> = {}): BoardRow[] =>
  FIXTURE_NAMES.map((n, index) => fixtureRow(n, { index, ...o[n] }));

export const fixtureSets: api.ConfigSetEncountersPlain[] = [
  { ID: 1, Title: 'Default', Names: FIXTURE_NAMES.map((n) => FIXTURES[n].Result.Encounter.Name) },
  { ID: 2, Title: 'Bossing', Names: ['Uber Shaper', 'The Maven'] },
  { ID: 3, Title: 'Empty set', Names: [] }
];
