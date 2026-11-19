import { describe, expect, it } from 'vitest';
import { readFile } from 'node:fs/promises';
import type { result } from '$lib/types';
import { clampWindow, createTimeScale, fightBounds, ladderSlots, presets, reveal, secondsPerPixel, timeToX, xToTime, zoomAbout } from './scale';
import { damageText, hitsText, percentText, resolutionText, timeText } from './format';

const FIXTURES = `${import.meta.dirname}/../../../../../ttk/result/testdata`;
const fixture = async (name: string) => JSON.parse(await readFile(`${FIXTURES}/${name}.json`, 'utf8')) as result.ResultPlain;

describe('the time scale', () => {
  const bounds = { start: 0, end: 10 };

  it('maps time to pixels and back', () => {
    const w = { start: 2, end: 6 };
    expect(timeToX(4, w, 800)).toBe(400);
    expect(xToTime(200, w, 800)).toBe(3);
    expect(secondsPerPixel({ start: 0, end: 20 }, 1000)).toBe(0.02);
  });

  it('zooms about the pointer, keeping that time under the same pixel', () => {
    const w = zoomAbout(bounds, 2.5, 0.5, bounds);
    expect(w.end - w.start).toBe(5);
    expect(timeToX(2.5, w, 1000)).toBeCloseTo(timeToX(2.5, bounds, 1000));
  });

  it('never leaves the fight and never zooms out past it', () => {
    expect(zoomAbout(bounds, 5, 4, bounds)).toEqual(bounds);
    expect(clampWindow({ start: 8, end: 12 }, bounds)).toEqual({ start: 6, end: 10 });
    expect(clampWindow({ start: 4, end: 4 }, bounds).end).toBeGreaterThan(4);
  });

  it('pans the least distance that shows a time', () => {
    expect(reveal({ start: 0, end: 2 }, 3, bounds)).toEqual({ start: 1, end: 3 });
    expect(reveal({ start: 0, end: 2 }, 1, bounds)).toEqual({ start: 0, end: 2 });
  });

  it('is a store the account bars can read', () => {
    const s = createTimeScale(bounds);
    const seen: { start: number; end: number }[] = [];
    const stop = s.subscribe((w) => seen.push(w));
    s.zoomAbout(10, 0.5);
    s.reset();
    stop();
    expect(seen).toEqual([bounds, { start: 5, end: 10 }, bounds]);
  });
});

describe('the presets and the axis bounds, from the fixtures', () => {
  it('offers each boss phase and the span around lethal on a boss fight', async () => {
    const r = await fixture('boss');
    const b = fightBounds(r, r.Median!);
    expect(b.end).toBe(Math.max(...r.Sampled!.Bins!.map((x) => x.EndSeconds), r.Median!.EndSeconds));
    const p = presets(r.Median!, b);
    expect(p.map((x) => x.label)).toEqual(['All', 'Phase 1', 'Phase 2', 'Around TTL']);
    const lethal = p.find((x) => x.id === 'lethal')!.window;
    expect(lethal.start).toBeLessThan(r.Median!.LethalSeconds);
    expect(lethal.end).toBeGreaterThan(r.Median!.DeadSeconds);
  });

  it('adds the first and last 10 s to a long fight', async () => {
    const r = await fixture('four-minute');
    const p = presets(r.Averaged!, fightBounds(r, r.Averaged!));
    expect(p.find((x) => x.id === 'first')!.window).toEqual({ start: 0, end: 10 });
    expect(p.find((x) => x.id === 'last')!.window.end).toBeCloseTo(r.Averaged!.EndSeconds);
  });

  it('reaches the high end of a ranged result', async () => {
    const r = await fixture('ranged');
    expect(fightBounds(r, r.Averaged!).end).toBeGreaterThanOrEqual(r.Ranged!.AllHigh.DeadSeconds);
  });

  it('gives a ladder its slots until 99.9% of kills', async () => {
    const r = await fixture('two-hit');
    const slots = ladderSlots(r.Hits);
    const sum = slots.reduce((a, o) => a + o.ProbabilityFraction, 0);
    expect(sum).toBeGreaterThanOrEqual(0.999);
    expect(sum - slots.at(-1)!.ProbabilityFraction).toBeLessThan(0.999);
  });
});

describe('the formats of section 7.12', () => {
  it('writes time by its size', () => {
    expect(timeText(0.3)).toBe('0.30 s');
    expect(timeText(9.999)).toBe('10.0 s');
    expect(timeText(26.405)).toBe('26.4 s');
    expect(timeText(239.37)).toBe('3:59');
    expect(timeText(600)).toBe('10:00');
  });

  it('writes hits exactly to 999, then in thousands', () => {
    expect(hitsText(139)).toBe('139');
    expect(hitsText(2.0304)).toBe('2.03');
    expect(hitsText(1819)).toBe('1.8k');
  });

  it('writes damage, percentages and the resolution', () => {
    expect(damageText(16_900_000)).toBe('16.9M');
    expect(damageText(1_450_000)).toBe('1.45M');
    expect(percentText(0.81)).toBe('81%');
    expect(percentText(0.00002)).toBe('<0.1%');
    expect(resolutionText(0.02)).toBe('1 px = 20 ms');
    expect(resolutionText(1.5)).toBe('1 px = 1.50 s');
  });
});
