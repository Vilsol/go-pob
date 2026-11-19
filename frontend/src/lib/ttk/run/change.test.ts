import { describe, expect, it } from 'vitest';
import type { result } from '$lib/types';
import type { UndoView } from '$lib/go/undo';
import { baselineLabel, changeOf, stepsBetween, undoPosition } from './change';

const s = (o: Partial<result.SummaryPlain>) =>
  ({
    Outcome: 'killed',
    DeadSeconds: 10,
    RangeLowSeconds: 10,
    RangeHighSeconds: 10,
    SamplingErrorSeconds: 0,
    Exact: false,
    ExpectedHits: 10,
    OneShotFraction: 0,
    ...o
  }) as result.SummaryPlain;

describe('the change column', () => {
  it('reads time and percent, or inside the range or the sampling error', () => {
    expect(changeOf(s({ DeadSeconds: 8 }), s({}))).toEqual({ form: 'time', seconds: -2, fraction: -0.2, better: true });
    expect(changeOf(s({ DeadSeconds: 12 }), s({}))).toEqual({ form: 'time', seconds: 2, fraction: 0.2, better: false });
    expect(changeOf(s({ DeadSeconds: 10 }), s({}))).toEqual({ form: 'inside', seconds: 0 });
    expect(changeOf(s({ DeadSeconds: 9, RangeLowSeconds: 9, RangeHighSeconds: 10.5 }), s({}))).toEqual({ form: 'inside', seconds: -1 });
    expect(changeOf(s({ DeadSeconds: 9 }), s({ SamplingErrorSeconds: 1.2 }))).toEqual({ form: 'inside', seconds: -1 });
  });

  it('reads expected hits and one-shot chance for short kills', () => {
    expect(
      changeOf(
        s({ Exact: true, ExpectedHits: 1.6, OneShotFraction: 0.4, DeadSeconds: 0.3 }),
        s({ Exact: true, ExpectedHits: 1.9, OneShotFraction: 0.1, DeadSeconds: 0.3 })
      )
    ).toMatchObject({
      form: 'hits',
      better: true
    });
  });

  it('names a changed outcome, and has nothing to say about a failed run', () => {
    expect(changeOf(s({}), s({ Outcome: 'not-killed' }))).toEqual({ form: 'outcome', from: 'not-killed', to: 'killed', better: true });
    expect(changeOf(s({ Outcome: 'failed' }), s({}))).toBeUndefined();
    expect(changeOf(s({}), undefined)).toBeUndefined();
  });
});

describe('the baseline label', () => {
  const view: UndoView = {
    steps: [
      { action: 'Allocate Heart of Flame', page: 'Tree', at: 30 },
      { action: 'Equip Mageblood', page: 'Items', at: 20 }
    ],
    undone: 0,
    max: 50
  };

  it('lists the undo steps since the baseline, oldest first', () => {
    expect(baselineLabel(stepsBetween(view, 'base'))).toBe('2 edits ago: Equip Mageblood, Allocate Heart of Flame');
    expect(baselineLabel(stepsBetween(view, 20))).toBe('1 edit ago: Allocate Heart of Flame');
  });

  it('says so when the baseline was undone past, or has left the history', () => {
    expect(baselineLabel(stepsBetween({ ...view, undone: 2 }, 30))).toBe('2 edits undone: Equip Mageblood, Allocate Heart of Flame');
    expect(undoPosition({ ...view, undone: 2 })).toBe('base');
    expect(baselineLabel(stepsBetween(view, 99))).toBe('an earlier build state');
  });
});
