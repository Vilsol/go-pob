import { describe, expect, it } from 'vitest';
import { readFile } from 'node:fs/promises';
import type { result } from '$lib/types';
import { FIXTURES, FIXTURE_NAMES } from '.';
import { trimResult } from './trim';

// the page's fixtures are cut from the result type's own; this fails when those move, and says how to follow them
const SOURCE = `${import.meta.dirname}/../../../../../../ttk/result/testdata`;

const source = async (name: string) => JSON.parse(await readFile(`${SOURCE}/${name}.json`, 'utf8')) as result.ResultPlain;

describe('the board fixtures', () => {
  it.each(FIXTURE_NAMES)('%s is the result type fixture, cut down', async (name) => {
    const r = await source(name);
    expect(FIXTURES[name].Result, `re-cut ${name}.json with trimResult from the result type's fixture`).toEqual(JSON.parse(JSON.stringify(trimResult(r))));
  });

  it.each(FIXTURE_NAMES)('%s carries the board summary of that result', async (name) => {
    const r = await source(name);
    const s = FIXTURES[name].Summary;
    expect(s.Fingerprint).toEqual(r.Fingerprint);
    expect(s.Encounter).toEqual(r.Encounter);
    expect(s.Outcome).toBe(r.Status.Outcome);
    expect(s.Spread).toBe(r.Spread);
    expect(s.Exact).toBe(r.Hits.Exact);
    expect(s.ExpectedHits).toBe(r.Hits.ExpectedHits);
    expect(s.OneShotFraction).toBe(r.Hits.OneShotFraction);
    expect(s.DeadSeconds).toBe(r.Map ? r.Map.TotalSeconds : (r.Averaged?.DeadSeconds ?? 0));
    expect(s.LethalSeconds).toBe(r.Map ? r.Map.TotalSeconds : (r.Averaged?.LethalSeconds ?? 0));
    expect(s.RangedInputs).toBe(r.Ranged?.Inputs?.length ?? 0);
    expect(s.KillsPerSecond).toBe(r.Pack?.KillsPerSecond ?? 0);
    expect(s.StdDevSeconds).toBe(r.Sampled?.StdDevSeconds ?? 0);
    expect(s.Bins ?? null).toEqual(r.Sampled?.Bins ?? null);
  });
});
