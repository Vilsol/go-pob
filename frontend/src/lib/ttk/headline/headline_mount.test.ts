// @vitest-environment jsdom
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render } from '@testing-library/svelte';
import type { BoardRow } from '../run/store';
import Headline from './Headline.svelte';
import { FIXTURES, fixtureRow } from '../board/fixtures';

afterEach(cleanup);
const pageErrors: string[] = [];
beforeAll(() => {
  window.addEventListener('error', (e) => pageErrors.push(e.error ? String(e.error) : e.message));
});
afterEach(() => {
  expect(pageErrors.splice(0, pageErrors.length), 'the mounted headline threw').toEqual([]);
});

const mount = (row: BoardRow | undefined, extra: Record<string, unknown> = {}) => {
  const view = render(Headline, { props: { row, ...extra } });
  const head = view.container.querySelector<HTMLElement>('[data-headline]')!;
  const tile = (id: string) => head.querySelector<HTMLElement>(`[data-tile="${id}"]`);
  const tiles = () => [...head.querySelectorAll<HTMLElement>('[data-tile]')].map((t) => t.dataset.tile);
  return { view, head, tile, tiles };
};

const num = (el: Element | null | undefined, attr: string) =>
  Number((el as HTMLElement).querySelector<HTMLElement>(`[data-${attr}]`)!.getAttribute(`data-${attr}`));

describe('the headline, from the fixtures', () => {
  it('leads a boss fight with TTK and TTL, the averaged fight, and the percentile strip with the median written out', () => {
    const f = FIXTURES.boss;
    const { head, tile, tiles } = mount(fixtureRow('boss'));
    expect(head.dataset.headline).toBe('boss');
    expect(tiles()).toEqual(['ttk', 'ttl', 'flat', 'hits', 'change', 'sampled']);
    expect(Number(head.dataset.ttk)).toBe(f.Result.Averaged!.DeadSeconds);
    expect(Number(head.dataset.ttl)).toBe(f.Result.Averaged!.LethalSeconds);
    expect(num(tile('ttl'), 'before')).toBeCloseTo(f.Result.Averaged!.DeadSeconds - f.Result.Averaged!.LethalSeconds, 12);
    expect(num(tile('flat'), 'flat')).toBe(f.Summary.FlatSeconds);
    expect(num(tile('flat'), 'slower')).toBeCloseTo(f.Result.Averaged!.DeadSeconds / f.Summary.FlatSeconds, 12);
    const strip = tile('sampled')!.querySelector<HTMLElement>('[data-strip]')!;
    const p = f.Result.Sampled!.Percentiles;
    expect([strip.dataset.p5, strip.dataset.p25, strip.dataset.p50, strip.dataset.p75, strip.dataset.p95].map(Number)).toEqual([
      p.P5Seconds,
      p.P25Seconds,
      p.P50Seconds,
      p.P75Seconds,
      p.P95Seconds
    ]);
    expect(num(tile('sampled'), 'median')).toBe(p.P50Seconds);
    expect(tile('ttk')!.textContent).toContain('no ranged input');
    expect(head.querySelector<HTMLElement>('[data-movement-notice]')!.dataset.movementNotice).toBe('plain');
    // said behind the info dot on the TTK tile, not as a line of its own
    expect(tile('ttk')!.querySelector<HTMLElement>('[data-movement-notice] [data-info-dot]')!.dataset.infoDot).toBe('Movement and dodging are not modelled.');
    expect(head.querySelector('[data-bound]')).toBeNull();
  });

  it('leads a short kill with hits to kill and the one-shot chance', () => {
    const f = FIXTURES['two-hit'];
    const { head, tile, tiles } = mount(fixtureRow('two-hit'));
    expect(head.dataset.headline).toBe('hits');
    expect(tiles()[0]).toBe('hits');
    expect(num(tile('hits'), 'hits')).toBe(f.Result.Hits.ExpectedHits);
    expect(num(tile('hits'), 'one-shot')).toBe(f.Result.Hits.OneShotFraction);
  });

  it('gives a long kill a figure in place of the strip, and the prominent movement notice', () => {
    const f = FIXTURES['four-minute'];
    const { head, tile } = mount(fixtureRow('four-minute'));
    expect(head.dataset.headline).toBe('long');
    expect(tile('sampled')!.querySelector('[data-strip]')).toBeNull();
    expect(num(tile('sampled'), 'std-dev')).toBe(f.Result.Sampled!.StdDevSeconds);
    expect(head.querySelector<HTMLElement>('[data-movement-notice]')!.dataset.movementNotice).toBe('prominent');
    expect(tile('ttk')!.querySelector<HTMLElement>('[data-movement-notice] [data-info-dot]')!.dataset.infoDot).toMatch(
      /^Movement and dodging are not modelled\. Over a fight this long/
    );
    expect(tile('hits')!.textContent).toContain('one-shot -');
  });

  it('writes the input range as text under TTK, names the largest input, and offers the low and high bound', async () => {
    const f = FIXTURES.ranged;
    const onbound = vi.fn();
    const { head, tile, view } = mount(fixtureRow('ranged'), { bound: 'low', onbound });
    expect(head.dataset.headline).toBe('ranged');
    const range = tile('ttk')!.querySelector<HTMLElement>('[data-range-low]')!;
    expect(Number(range.dataset.rangeLow)).toBe(f.Result.Ranged!.AllLow.DeadSeconds);
    expect(Number(range.dataset.rangeHigh)).toBe(f.Result.Ranged!.AllHigh.DeadSeconds);
    expect(tile('ttk')!.querySelector<HTMLElement>('[data-largest-input]')!.dataset.largestInput).toBe(f.Result.Ranged!.Inputs![0].ID);
    expect(tile('ttk')!.textContent).toContain(f.Result.Ranged!.Inputs![0].Label);
    // the input range is text; the sampled spread is the strip, so the two never look alike
    expect(tile('ttk')!.querySelector('[data-strip]')).toBeNull();
    expect(tile('sampled')!.querySelector('[data-strip]')).not.toBeNull();
    expect(head.querySelector<HTMLElement>('[data-bound]')!.dataset.bound).toBe('low');
    await fireEvent.click(view.getByRole('button', { name: /^High/ }));
    expect(onbound).toHaveBeenCalledWith('high');
  });

  it('leads a pack with kills per second, then pack TTL and TTK', () => {
    const f = FIXTURES.pack;
    const { head, tile, tiles } = mount(fixtureRow('pack'));
    expect(head.dataset.headline).toBe('pack');
    expect(tiles().slice(0, 3)).toEqual(['kps', 'ttk', 'ttl']);
    expect(num(tile('kps'), 'kps')).toBe(f.Result.Pack!.KillsPerSecond);
    expect(tile('ttk')!.textContent).toContain('Pack TTK');
  });

  it('gives a fight not killed within the cap its own state, not a large number', () => {
    const f = FIXTURES['not-killed'];
    const { head, tile, tiles } = mount(fixtureRow('not-killed'));
    expect(head.dataset.headline).toBe('not-killed');
    expect(tiles()).toEqual(['not-killed']);
    expect(num(tile('not-killed'), 'cap')).toBe(f.Result.Status.CapSeconds);
    expect(tile('not-killed')!.textContent).toContain('10:00');
    expect(num(tile('not-killed'), 'pool-left')).toBe(f.Result.Averaged!.EndPoolDamage);
  });

  it('shows a map index as an index', () => {
    const { head, tile } = mount(fixtureRow('map'));
    expect(head.dataset.headline).toBe('map');
    expect(num(tile('map'), 'map-total')).toBe(FIXTURES.map.Result.Map!.TotalSeconds);
  });

  it('gives a failed run its reason', () => {
    const r = fixtureRow('boss');
    const failed = { ...r, result: { ...r.result!, Status: { ...r.result!.Status, Outcome: 'failed', Reason: 'engine not in this version yet' } } } as BoardRow;
    const { head } = mount(failed);
    expect(head.dataset.headline).toBe('failed');
    expect(head.querySelector('[data-reason]')!.textContent).toBe('engine not in this version yet');
  });

  it('says what changed since the baseline and what it was', () => {
    const { tile } = mount(fixtureRow('boss', { improvedBy: 0.6 }), { baselineLabel: '1 edit ago: Equip Mageblood' });
    expect(tile('change')!.querySelector<HTMLElement>('[data-change]')!.dataset.change).toBe('time');
    expect(num(tile('change'), 'was')).toBeCloseTo(FIXTURES.boss.Summary.DeadSeconds + 0.6, 12);
    expect(tile('change')!.querySelector('[data-baseline-label]')!.textContent).toContain('Equip Mageblood');
  });

  it('keeps the previous result on screen, marked, while a new one runs', () => {
    const { head } = mount(fixtureRow('boss', { state: 'running', dimmed: true }));
    expect(head.dataset.dimmed).toBe('true');
    expect(head.querySelector('[data-earlier]')).not.toBeNull();
    expect(Number(head.dataset.ttk)).toBe(FIXTURES.boss.Result.Averaged!.DeadSeconds);
  });

  it('says so before there is a result', () => {
    const { head } = mount(fixtureRow('boss', { state: 'queued', noResult: true }));
    expect(head.dataset.headline).toBe('none');
    expect(head.querySelector('[data-headline-empty]')).not.toBeNull();
  });
});
