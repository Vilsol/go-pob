// @vitest-environment jsdom
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render } from '@testing-library/svelte';
import type { BoardRow } from '../run/store';
import Headline from './Headline.svelte';
import { FIXTURES, fixtureRow } from '../board/fixtures';
import { timeText } from '../board/format';

afterEach(cleanup);
const pageErrors: string[] = [];
beforeAll(() => {
  window.addEventListener('error', (e) => pageErrors.push(e.error ? String(e.error) : e.message));
});
afterEach(() => {
  expect(pageErrors.splice(0, pageErrors.length), 'the mounted headline threw').toEqual([]);
});

const mount = (row: BoardRow | undefined, extra: Record<string, unknown> = {}) => {
  const ongo = vi.fn();
  const view = render(Headline, { props: { row, ongo, ...extra } });
  const head = view.container.querySelector<HTMLElement>('[data-headline]')!;
  const slot = (id: string) => head.querySelector<HTMLElement>(`:scope > [data-slot="${id}"]`)!;
  const slots = () => [...head.querySelectorAll<HTMLElement>(':scope > [data-slot]')].map((t) => t.dataset.slot);
  const value = (id: string) => slot(id).querySelector<HTMLElement>('.stat-value')!.textContent!.replace(/\s+/g, ' ').trim();
  const sub = (id: string) => slot(id).querySelector<HTMLElement>('.stat-sub')?.textContent!.replace(/\s+/g, ' ').trim();
  return { view, head, slot, slots, value, sub, ongo };
};

describe('the headline: one row of six figures', () => {
  it('a boss fight: TTK, TTL, vs flat, hits, spread and change, each value from the result', () => {
    const f = FIXTURES.boss;
    const a = f.Result.Averaged!;
    const { head, slot, slots, value, sub } = mount(fixtureRow('boss'));
    expect(head.dataset.headline).toBe('boss');
    expect(slots()).toEqual(['ttk', 'ttl', 'flat', 'hits', 'spread', 'change']);
    expect(Number(slot('ttk').dataset.value)).toBe(a.DeadSeconds);
    expect(slot('ttk').querySelector('.stat-value')!.className).toContain('value-ttk');
    expect(Number(slot('ttl').dataset.value)).toBe(a.LethalSeconds);
    expect(slot('ttl').querySelector('.stat-value')!.className).toContain('value-ttl');
    expect(Number(slot('ttl').querySelector<HTMLElement>('[data-before]')!.dataset.before)).toBeCloseTo(a.DeadSeconds - a.LethalSeconds, 12);
    expect(Number(slot('flat').dataset.flat)).toBe(f.Summary.FlatSeconds);
    expect(Number(slot('flat').dataset.value)).toBeCloseTo(a.DeadSeconds / f.Summary.FlatSeconds, 12);
    expect(Number(slot('hits').dataset.value)).toBe(f.Result.Hits.ExpectedHits);
    // one bar per sampled bin, the median's bin marked
    const bars = [...slot('spread').querySelectorAll<HTMLElement>('[data-bin]')];
    expect(bars.map((b) => Number(b.dataset.runs))).toEqual(f.Result.Sampled!.Bins!.map((b) => b.Runs));
    expect(bars.filter((b) => b.classList.contains('mid'))).toHaveLength(1);
    const p = f.Result.Sampled!.Percentiles;
    const range = slot('spread').querySelector<HTMLElement>('[data-p5]')!;
    expect([Number(range.dataset.p5), Number(range.dataset.p95)]).toEqual([p.P5Seconds, p.P95Seconds]);
    // without a range TTK names the fight it is; without a baseline Change says so under its dash
    expect(head.textContent).not.toMatch(/no ranged input/);
    expect(sub('ttk')).toBe('averaged fight');
    expect(value('change')).toBe('–');
    expect(sub('change')).toBe('no earlier run');
    expect(slot('ttk').dataset.movementNotice).toBe('plain');
    expect(slot('ttk').querySelector<HTMLElement>('[data-info-dot]')!.dataset.infoDot).toContain('Movement and dodging are not modelled.');
    expect(head.querySelector('[data-bound]')).toBeNull();
  });

  it('a short kill leads with hits and the one-shot chance in the same six slots', () => {
    const f = FIXTURES['two-hit'];
    const { head, slot, slots, value, sub } = mount(fixtureRow('two-hit'));
    expect(head.dataset.headline).toBe('hits');
    expect(slots()).toEqual(['hits', 'one-shot', 'ttk', 'ttl', 'flat', 'change']);
    const likeliest = f.Result.Hits.Outcomes!.reduce((a, b) => (b.ProbabilityFraction > a.ProbabilityFraction ? b : a));
    expect(Number(slot('hits').dataset.likeliest)).toBe(likeliest.Hits);
    expect(value('hits')).toBe(String(likeliest.Hits));
    expect(sub('hits')).toBe(`${Math.round(likeliest.ProbabilityFraction * 100)}% of kills`);
    expect(Number(slot('one-shot').dataset.value)).toBe(f.Result.Hits.OneShotFraction);
    expect(sub('one-shot')).toBe(f.Result.Hits.Outcomes!.find((o) => o.Hits === 1)!.Condition);
    expect(Number(slot('ttk').querySelector<HTMLElement>('[data-actions]')!.dataset.actions)).toBe(f.Result.Averaged!.Actions);
  });

  it('a long kill gives the spread as a figure and the prominent movement notice', () => {
    const f = FIXTURES['four-minute'];
    const { head, slot, value } = mount(fixtureRow('four-minute'));
    expect(head.dataset.headline).toBe('long');
    expect(Number(slot('spread').dataset.stdDev)).toBe(f.Result.Sampled!.StdDevSeconds);
    expect(value('spread')).toMatch(/^±/);
    expect(slot('ttk').dataset.movementNotice).toBe('prominent');
  });

  it('a ranged result writes its range under TTK; low and high pick the bound the timeline draws', async () => {
    const f = FIXTURES.ranged;
    const onbound = vi.fn();
    const { head, slot, ongo } = mount(fixtureRow('ranged'), { onbound });
    expect(head.dataset.headline).toBe('ranged');
    const range = slot('ttk').querySelector<HTMLElement>('[data-bound]')!;
    expect(Number(range.dataset.rangeLow)).toBe(f.Result.Ranged!.AllLow.DeadSeconds);
    expect(Number(range.dataset.rangeHigh)).toBe(f.Result.Ranged!.AllHigh.DeadSeconds);
    expect(range.dataset.bound).toBe('low');
    expect(range.querySelector('[data-bound-pick="low"]')!.getAttribute('aria-pressed')).toBe('true');
    await fireEvent.click(range.querySelector('[data-bound-pick="high"]')!);
    expect(onbound).toHaveBeenCalledWith('high');
    expect(range.querySelector('[data-largest-input]')!.getAttribute('data-largest-input')).toBe(f.Result.Ranged!.Inputs![0].ID);
    await fireEvent.click(range.querySelector('[data-largest-input]')!.closest('button')!);
    expect(ongo).toHaveBeenCalledWith('assumed');
  });

  it('a pack leads with kills per second, then pack TTL and pack TTK', () => {
    const f = FIXTURES.pack;
    const { head, slot, slots, sub } = mount(fixtureRow('pack'));
    expect(head.dataset.headline).toBe('pack');
    expect(slots()).toEqual(['kps', 'ttl', 'ttk', 'hits', 'flat', 'change']);
    expect(Number(slot('kps').dataset.value)).toBe(f.Result.Pack!.KillsPerSecond);
    expect(sub('kps')).toBe(`${f.Result.Pack!.Count} enemies`);
    expect(slot('ttl').querySelector('.stat-label')!.textContent).toBe('Pack TTL');
    expect(sub('ttl')).toBe(`${f.Result.Pack!.TargetsPerAction} per action`);
  });

  it('"not killed" spans the row, with the pool left', () => {
    const f = FIXTURES['not-killed'];
    const { head, slot, slots, value } = mount(fixtureRow('not-killed'));
    expect(head.dataset.headline).toBe('not-killed');
    expect(slots()).toEqual(['not-killed']);
    expect(slot('not-killed').className).toContain('span-all');
    expect(Number(slot('not-killed').dataset.cap)).toBe(f.Result.Status.CapSeconds);
    expect(value('not-killed')).toBe('not killed in 10:00');
    expect(Number(slot('not-killed').querySelector<HTMLElement>('[data-pool-left]')!.dataset.poolLeft)).toBe(f.Result.Averaged!.EndPoolDamage);
  });

  it('a map index shows its total in the first slot', () => {
    const { head, slot } = mount(fixtureRow('map'));
    expect(head.dataset.headline).toBe('map');
    expect(Number(slot('map').dataset.mapTotal)).toBe(FIXTURES.map.Result.Map!.TotalSeconds);
    expect(head.querySelectorAll(':scope > [data-slot]')).toHaveLength(6);
  });

  it('a failed run spans the row with its reason', () => {
    const r = fixtureRow('boss', { state: 'failed' });
    const row = { ...r, result: { ...r.result!, Status: { ...r.result!.Status, Outcome: 'failed' as const, Reason: 'engine not in this version yet' } } };
    const { slot, sub } = mount(row);
    expect(slot('failed').dataset.reason).toBe('engine not in this version yet');
    expect(sub('failed')).toBe('engine not in this version yet');
  });

  it('the change: signed seconds in the better tone, the percent and what it was; a click opens Compare', async () => {
    const f = FIXTURES.boss;
    const { slot, value, sub, ongo } = mount(fixtureRow('boss', { improvedBy: 0.6 }), { baselineLabel: '1 edit ago: Equip Mageblood' });
    expect(slot('change').dataset.change).toBe('time');
    expect(value('change')).toBe('−0.60 s');
    expect(slot('change').querySelector('.stat-value')!.className).toContain('value-better');
    expect(Number(slot('change').dataset.was)).toBeCloseTo(f.Summary.DeadSeconds + 0.6, 12);
    expect(sub('change')).toMatch(/^−\d+% · was /);
    const src = slot('change').querySelector<HTMLElement>('[data-sourced]')!;
    expect(src.dataset.sourced).toContain('1 edit ago: Equip Mageblood');
    await fireEvent.click(src);
    expect(ongo).toHaveBeenCalledWith('compare');
  });

  it('says where each figure comes from and where a click goes', async () => {
    const { slot, ongo } = mount(fixtureRow('boss'));
    const sources = (id: string) => [...slot(id).querySelectorAll<HTMLElement>('[data-sourced]')].filter((s) => s.dataset.sourced !== 'none');
    for (const id of ['ttk', 'ttl', 'flat', 'hits', 'spread']) expect(sources(id).length, id).toBeGreaterThan(0);
    await fireEvent.click(sources('ttk')[0]);
    await fireEvent.click(sources('ttl')[0]);
    await fireEvent.click(sources('flat')[0]);
    await fireEvent.click(sources('flat')[1]);
    expect(ongo.mock.calls.map((c: unknown[]) => c[0] as string)).toEqual(['distribution', 'simulated', 'bars', 'calcs']);
    expect(sources('flat')[1].dataset.sourced).toMatch(/^Pool .* ÷ Full DPS .* from Calcs\.$/);
  });

  it('a stale result keeps its numbers, dimmed, and the change is not offered', () => {
    const { head, value } = mount(fixtureRow('boss', { state: 'stale', improvedBy: 1 }));
    expect(head.dataset.dim).toBe('true');
    expect(Number(head.dataset.ttk)).toBe(FIXTURES.boss.Result.Averaged!.DeadSeconds);
    expect(value('change')).toBe('–');
  });

  // the benchmark brand fight: hits not exact, every sampled fight ending at once, nothing in flight at the kill
  it('a short, steady kill: no lone dash, no solid strip, and TTL is the kill, not a death', () => {
    const row = fixtureRow('boss');
    const r = row.result!;
    const a = r.Averaged!;
    const p = r.Sampled!.Percentiles;
    const at = p.P50Seconds;
    const result = {
      ...r,
      Averaged: { ...a, LethalSeconds: a.DeadSeconds },
      Hits: { ...r.Hits, Exact: false, OneShotFraction: 0 },
      Rotation: [{ ...r.Rotation![0], Skill: 'Flame Surge', Role: 'main' as const }],
      Sampled: { ...r.Sampled!, StdDevSeconds: 0, Percentiles: { P5Seconds: at, P25Seconds: at, P50Seconds: at, P75Seconds: at, P95Seconds: at } }
    };
    const { head, slot, value, sub } = mount({ ...row, result });
    expect(sub('ttl')).toBe('same as TTK');
    expect(head.textContent).not.toMatch(/death/);
    expect(sub('hits')).toBe('Flame Surge');
    expect(slot('spread').querySelector('[data-spark]')).toBeNull();
    expect(value('spread')).toBe('±0.00 s');
    expect(sub('spread')).toBe(`${r.Sampled!.Runs} fights, all ${timeText(at)}`);
    for (const id of ['ttk', 'ttl', 'flat', 'hits', 'spread', 'change']) expect(sub(id), id).not.toBe('–');
  });

  it('before a result, six dashed slots hold the space', () => {
    const { head, slots } = mount(fixtureRow('boss', { state: 'running', noResult: true }));
    expect(head.dataset.headline).toBe('none');
    expect(slots()).toEqual(['empty', 'empty', 'empty', 'empty', 'empty', 'empty']);
    expect(head.querySelector(':scope > [data-slot] .stat-sub')!.textContent).toBe('running…');
  });
});
