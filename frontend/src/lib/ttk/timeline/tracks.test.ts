import { describe, expect, it } from 'vitest';
import { readFile } from 'node:fs/promises';
import type { result } from '$lib/types';
import { trackRows } from './tracks';
import { paceRuns } from './series';

const fixture = async (name: string) =>
  JSON.parse(await readFile(`${import.meta.dirname}/../../../../../ttk/result/testdata/${name}.json`, 'utf8')) as result.ResultPlain;

const skill = (i: number, rate: number): result.TrackPlain =>
  ({ ID: `skill:${i}`, Group: 'actions', Kind: 'marks', Label: `Skill ${i}`, RatePerSecond: rate, Skill: i }) as result.TrackPlain;
const condition = (id: string): result.TrackPlain => ({ ID: id, Group: 'enemy', Kind: 'intervals', Label: id, UptimeFraction: 0.5 }) as result.TrackPlain;

// the boss fixture's main skill with `own` more skills acting on their own clock, and the enemy's tracks replaced
const withSkills = (r: result.ResultPlain, own: number, enemy: result.TrackPlain[], annotations?: result.AnnotationPlain[]) => {
  const fight = r.Median!;
  const rotation = [
    { ...r.Rotation![0], Role: 'main' },
    ...Array.from({ length: own }, (_, i) => ({ ...r.Rotation![0], Skill: `Own ${i}`, Role: 'independent' }))
  ];
  const tracks = [...fight.Tracks!.filter((t) => t.Group !== 'enemy'), ...Array.from({ length: own }, (_, i) => skill(i + 1, 0.5 + i)), ...enemy];
  const f = { ...fight, Tracks: tracks, Annotations: annotations ?? fight.Annotations } as result.FightPlain;
  return { r: { ...r, Rotation: rotation } as result.ResultPlain, f };
};

describe('the tracks fold rows of one kind', () => {
  it('folds more than two skills on their own clock into one summary row, with their combined rate', async () => {
    const { r, f } = await fixture('boss').then((b) => withSkills(b, 4, []));
    const { rows } = trackRows(r, f, f.Overview);
    const summary = rows.find((x) => x.id === 'fold:role:independent')!;
    expect(summary.label).toBe('Own clock · 4');
    expect(summary.skills).toEqual([1, 2, 3, 4]);
    expect(summary.number).toBeCloseTo(0.5 + 1.5 + 2.5 + 3.5, 12);
    expect(rows.filter((x) => x.id.startsWith('skill:')).map((x) => x.id)).toEqual(['skill:0']);
    // where the first of them stood: right after the main skill
    expect(rows.map((x) => x.id).indexOf('fold:role:independent')).toBe(rows.map((x) => x.id).indexOf('skill:0') + 1);
  });

  it('keeps two of a kind as rows of their own', async () => {
    const { r, f } = await fixture('boss').then((b) => withSkills(b, 2, []));
    const ids = trackRows(r, f, f.Overview).rows.map((x) => x.id);
    expect(ids).toContain('skill:1');
    expect(ids).toContain('skill:2');
    expect(ids.some((x) => x.startsWith('fold:'))).toBe(false);
  });

  it('folds the enemy track and two enemy conditions into one summary', async () => {
    const { r, f } = await fixture('boss').then((b) => withSkills(b, 0, [condition('full life'), condition('low life')], []));
    const { rows, constant } = trackRows(r, f, f.Overview);
    const summary = rows.find((x) => x.id === 'fold:enemy')!;
    expect(summary.label).toBe('Enemy · 3');
    expect(summary.members!.map((m) => [m.id, !!m.bare])).toEqual([
      ['full life', false],
      ['low life', false],
      ['enemy', true]
    ]);
    expect(constant.map((c) => c.id)).toEqual(['onslaught']);
  });

  it('counts an enemy track with nothing on it in the constant row', async () => {
    const { r, f } = await fixture('boss').then((b) => withSkills(b, 0, [], []));
    const { rows, constant } = trackRows(r, f, f.Overview);
    expect(rows.map((x) => x.id)).not.toContain('enemy');
    expect(constant.map((c) => [c.id, c.value])).toEqual([
      ['onslaught', '100%'],
      ['enemy', 'one phase']
    ]);
    // with a phase change it has something to draw
    const boss = await fixture('boss');
    expect(trackRows(boss, boss.Median!, boss.Median!.Overview).rows.map((x) => x.id)).toContain('enemy');
  });
});

describe('pace as runs', () => {
  const cols = (pace: number[]) => ({ StartSeconds: 0, ColumnSeconds: 1, Columns: pace.length });
  const view = (n: number) => ({ start: 0, end: n });
  const x = (t: number) => t;

  it('reads a hit-by-hit rhythm as its trend, not as a zigzag', () => {
    const pace = Array.from({ length: 40 }, (_, i) => (i % 2 ? 0 : 2.2));
    expect(paceRuns(cols(pace), pace, view(40), x, 0, 0)).toHaveLength(40);
    expect(paceRuns(cols(pace), pace, view(40), x, 8, 6)).toEqual([{ start: 0, end: 40, faster: true }]);
  });

  it('keeps runs at least the minimum width and merges a narrower one into its wider neighbour', () => {
    const pace = [...Array<number>(20).fill(1.5), ...Array<number>(3).fill(0.5), ...Array<number>(10).fill(1.5), ...Array<number>(12).fill(0.5)];
    expect(paceRuns(cols(pace), pace, view(pace.length), x, 0, 6)).toEqual([
      { start: 0, end: 33, faster: true },
      { start: 33, end: 45, faster: false }
    ]);
    expect(paceRuns(cols(pace), pace, view(pace.length), x, 0, 2)).toHaveLength(4);
  });
});

describe("a skill's own tracks", () => {
  it('follow the skill, named by what they add, with the full name kept', async () => {
    const r = JSON.parse(await readFile(`${import.meta.dirname}/../../../../../ttk/result/testdata/engine/brand-map-boss.json`, 'utf8')) as result.ResultPlain;
    const f = r.Averaged!;
    const { rows } = trackRows(r, f, f.Overview);
    const at = rows.findIndex((x) => x.id === 'skill:5');
    expect(rows.slice(at, at + 3).map((x) => [x.id, x.label, x.full, x.parent])).toEqual([
      ['skill:5', 'Penance Brand', undefined, undefined],
      ['skill:5:attached', 'attached', 'Penance Brand attached', 'skill:5'],
      ['skill:5:cast', 'casts', 'Penance Brand casts', 'skill:5']
    ]);
    // a flask or any other buff between them would not split the skill from its tracks
    const moved = { ...f, Tracks: [f.Tracks!.find((t) => t.ID === 'skill:5:cast')!, ...f.Tracks!.filter((t) => t.ID !== 'skill:5:cast')] };
    const again = trackRows(r, moved, f.Overview).rows;
    const i = again.findIndex((x) => x.id === 'skill:5');
    expect(again.slice(i, i + 3).map((x) => x.id)).toEqual(['skill:5', 'skill:5:cast', 'skill:5:attached']);
  });
});
