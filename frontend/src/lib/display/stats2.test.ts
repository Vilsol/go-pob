import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { buildStatList2, displayStats2, minionDisplayStats2, type Stat2 } from './stats2';

// PoB-PoE2's own sidebar for the wasm2 fixture build (oracle/poe2_sidebar.lua, `mise run config-ui-oracles-poe2`)
type Oracle = { output: Record<string, number | true>; skillFlags: Record<string, true>; groups: [string, string][][]; warnings: string[] };
const oracle = JSON.parse(
  readFileSync(fileURLToPath(new URL('../../../../testdata/oracle/poe2_sidebar_sorceress_spark.json', import.meta.url)), 'utf8')
) as Oracle;

// a true output is present to the condition functions, as it is truthy in Lua
const output = Object.fromEntries(Object.entries(oracle.output).map(([k, v]) => [k, v === true ? 1 : v]));

describe('the PoE2 sidebar stat list', () => {
  it("lists PoB-PoE2's rows, values and groups for its own outputs", () => {
    const warnings: string[] = [];
    const groups = buildStatList2({ Output: output, SkillFlags: oracle.skillFlags }, displayStats2, warnings);
    expect(groups.map((g) => g.map((l) => [`${l.label}:`, l.value + (l.note ?? '')]))).toEqual(oracle.groups);
    // the requirement warnings name their source item or gem, a table output the calculator does not hold
    expect(warnings.map((w) => w.replace(/ of .*$/, ' of'))).toEqual(oracle.warnings.map((w) => w.replace(/ of .*$/, ' of')));
  });

  it('drops a flag-gated row when the main skill lacks the flag', () => {
    const groups = buildStatList2({ Output: output, SkillFlags: { ...oracle.skillFlags, spell: false } }, displayStats2);
    expect(groups.flat().some((l) => l.label === 'Cast Rate')).toBe(false);
  });
});

// oracle/display_stats.lua over the pinned PoB-PoE2's BuildDisplayStats.lua (`mise run mcp-data`)
type Entry = Record<string, string | boolean | string[]>;
const listOracle = (name: string) => JSON.parse(readFileSync(fileURLToPath(new URL(`../../../../mcp/${name}`, import.meta.url)), 'utf8')) as Entry[];

const STRINGS = ['stat', 'childStat', 'label', 'fmt', 'flag', 'notFlag', 'color', 'overCapStat'] as const;
const LISTS = ['modNames', 'ignoredSections'] as const;
const BOOLS = ['pc', 'mod', 'hideStat', 'warnColor', 'chaosInoc'] as const;
const FUNCS = ['condFunc', 'warnFunc', 'suffixCondFunc', 'overCapStatCondFunc'] as const;

const project = (s: Stat2): Entry => {
  const out: Entry = {};
  for (const k of STRINGS) {
    if (s[k] !== undefined) out[k] = k === 'color' ? s[k].toUpperCase() : s[k];
  }
  if (s.suffix !== undefined) out.suffix = typeof s.suffix === 'function' ? '<function>' : s.suffix;
  if (s.breakdown !== undefined) out.breakdown = s.breakdown;
  for (const k of LISTS) {
    if (s[k]) out[k] = s[k];
  }
  for (const k of BOOLS) {
    if (s[k]) out[k] = true;
  }
  for (const k of FUNCS) {
    if (s[k]) out[k] = true;
  }
  // a label-only row's condFunc takes the output alone, so it is labelCondFunc here
  if (s.labelCondFunc) out.condFunc = true;
  return out;
};

describe("the PoE2 sidebar's rows against PoB-PoE2's BuildDisplayStats.lua", () => {
  it('has the same entries, in order, with the same fields', () => {
    const expected = listOracle('display_stats_poe2.json');
    expect(expected.length).toBeGreaterThan(100);
    expect(displayStats2.map(project)).toEqual(expected);
  });

  it('has the same minion entries, in order, with the same fields', () => {
    const expected = listOracle('minion_display_stats_poe2.json');
    expect(expected.length).toBeGreaterThan(20);
    expect(minionDisplayStats2.map(project)).toEqual(expected);
  });
});
