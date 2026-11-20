// @vitest-environment jsdom

import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render } from '@testing-library/svelte';
import { createRawSnippet } from 'svelte';
import { readFile } from 'node:fs/promises';
import type { result } from '$lib/types';
import TtkTabs from './TtkTabs.svelte';
import type { TtkTabsProps } from './props';
import { RANKING, RESULTS } from '../account/fixtures';
import { guardMounts, near, num } from '../account/mount';

guardMounts();

const mount = (props: TtkTabsProps) => render(TtkTabs, { props });
const all = (c: HTMLElement, sel: string) => [...c.querySelectorAll<HTMLElement>(sel)];

// sources (each with its share of overkill) = pool - left at the end + added - culled + overkill
const conserves = (el: HTMLElement) => {
  const sources = all(el, '[data-source]').reduce((s, e) => s + num(e, 'damage'), 0);
  const line = (id: string) => num(el.querySelector(`[data-ledger-line="${id}"]`)!, 'damage');
  near(sources, line('PoolDamage') - line('EndPoolDamage') + line('AddedDamage') - line('CulledDamage') + line('OverkillDamage'));
};

describe('the ledger tab', () => {
  for (const name of ['boss', 'twoHit', 'fourMinute', 'ranged', 'pack', 'notKilled'] as const) {
    it(`${name}: lists every source by bucket, with overkill and committed-but-never-dealt apart, and conserves damage`, () => {
      const r = RESULTS[name];
      const fight = r.Averaged!;
      const { container } = mount({ result: r, fight, tab: 'ledger' });
      const ledgers = all(container, '[data-ledger]');
      expect(ledgers.length).toBe(fight.Ledgers!.length);
      for (const [i, l] of fight.Ledgers!.entries()) {
        const el = ledgers[i];
        expect(all(el, '[data-bucket-head]').map((h) => h.textContent)).toEqual(fight.Buckets!.map((b) => b.Label.toUpperCase()));
        for (const s of l.Sources!) {
          const row = el.querySelector<HTMLElement>(`[data-source="${s.Source}"]`)!;
          expect(num(row, 'damage')).toBe(s.Damage);
          expect(all(row, '[data-bucket]').map((c) => num(c, 'damage'))).toEqual(s.BucketDamage);
        }
        expect(num(el.querySelector('[data-ledger-line="OverkillDamage"]')!, 'damage')).toBe(l.OverkillDamage);
        expect(num(el.querySelector('[data-ledger-line="CommittedNeverDealtDamage"]')!, 'damage')).toBe(l.CommittedNeverDealtDamage);
        conserves(el);
      }
    });
  }

  it('names each enemy of a pack', () => {
    const r = RESULTS.pack;
    const { container } = mount({ result: r, fight: r.Averaged, tab: 'ledger' });
    expect(all(container, '[data-ledger] caption').map((c) => c.textContent)).toEqual([
      'Goatman 1',
      'Goatman 2',
      'Goatman 3',
      'Goatman Shaman 1',
      'Goatman Shaman 2',
      'Goatman Shaman 3'
    ]);
  });

  it('follows a brushed window', () => {
    const r = RESULTS.boss;
    const l = r.Averaged!.Ledgers![0];
    const brushed = { StartSeconds: 3.3, EndSeconds: 8.25, Ledgers: [{ ...l, Sources: l.Sources!.map((s) => ({ ...s, BucketDamage: undefined })) }] };
    const { container } = mount({ result: r, fight: r.Averaged, brushed: brushed as unknown as result.WindowPlain, tab: 'ledger' });
    expect(container.querySelector('[data-ledger-window]')!.textContent).toBe('3.30 s – 8.25 s');
    expect(all(container, '[data-bucket-head]')).toEqual([]);
    conserves(container.querySelector('[data-ledger]')!);
  });
  it("gives a brushed window's ledger the fight's buckets cut to the window as its columns", () => {
    const r = RESULTS.boss;
    const l = r.Averaged!.Ledgers![0];
    const buckets = [
      { StartSeconds: 3.3, EndSeconds: 5, Label: 'phase 1' },
      { StartSeconds: 5, EndSeconds: 8.25, Label: 'phase 2' }
    ];
    const ledger = { ...l, Sources: l.Sources!.map((s) => ({ ...s, BucketDamage: [s.Damage / 4, (s.Damage * 3) / 4] })) };
    const brushed = { StartSeconds: 3.3, EndSeconds: 8.25, Buckets: buckets, Ledgers: [ledger] };
    const { container } = mount({ result: r, fight: r.Averaged, brushed: brushed as unknown as result.WindowPlain, tab: 'ledger' });
    expect(container.querySelectorAll('[data-bucket-head]').length).toBe(2);
    const first = ledger.Sources[0];
    expect(Number(container.querySelector<HTMLElement>('[data-bucket="1"]')!.dataset.damage)).toBe(first.BucketDamage[1]);
  });
});

describe('the ranking tab with a real tree', () => {
  it('lists what-ifs that share a name, as two tree nodes can, and says where a stopped ranking stopped', () => {
    const r = RESULTS.boss;
    const row = RANKING.Rows![0];
    const ranking = { ...RANKING, Done: 2, Total: 2008, Rows: [row, { ...row, SavedSeconds: row.SavedSeconds / 2 }] };
    const { container } = mount({ result: r, tab: 'ranking', ranking, rankingRunning: false });
    expect(all(container, '[data-rank]')).toHaveLength(2);
    expect(container.querySelector('[data-ranking-base]')!.textContent).toContain('stopped after 2 of 2008');
  });
});

describe('the ranking tab with an engine ranking', () => {
  const engineRanking = async () =>
    JSON.parse(await readFile(`${import.meta.dirname}/../../../../../ttk/result/testdata/engine/ranking.json`, 'utf8')) as result.RankingPlain;

  it('marks every estimated row and no row run on the timeline, lists the run rows first and states the error', async () => {
    const k = await engineRanking();
    const asked: (string[] | 'all')[] = [];
    const previewed: string[] = [];
    const { container } = mount({
      result: RESULTS.boss,
      tab: 'ranking',
      ranking: k,
      onsimulate: (ids) => asked.push(ids),
      onpreview: (w) => previewed.push(w)
    });
    const estimated = k.Rows!.filter((x) => x.Estimate);
    expect(estimated.length, 'the recorded ranking holds both kinds').toBeGreaterThan(0);
    expect(estimated.length).toBeLessThan(k.Rows!.length);
    for (const row of k.Rows!) {
      const el = container.querySelector<HTMLElement>(`[data-rank-id="${row.ID}"]`)!;
      expect(el.querySelector('[data-estimate-mark]') !== null, `${row.ID} ${row.WhatIf}`).toBe(row.Estimate);
      expect(el.dataset.estimate).toBe(String(row.Estimate));
    }
    const order = all(container, '[data-rank-id]').map((x) => x.dataset.estimate);
    expect(order).toEqual([...k.Rows!.filter((x) => !x.Estimate).map(() => 'false'), ...estimated.map(() => 'true')]);
    const caption = container.querySelector<HTMLElement>('[data-estimate-caption]')!;
    expect(num(caption, 'error')).toBe(k.EstimateErrorSeconds);
    expect(num(caption, 'estimated')).toBe(estimated.length);

    // two tree nodes share a name; each row is its own, by id
    const twins = k.Rows!.filter((x) => x.WhatIf === 'Projectile Damage');
    expect(new Set(twins.map((x) => x.ID)).size).toBe(2);
    await fireEvent.click(container.querySelector(`[data-preview="${twins[1].ID}"]`)!);
    expect(previewed).toEqual([twins[1].ID]);

    await fireEvent.click(container.querySelector(`[data-simulate="${estimated[0].ID}"]`)!);
    await fireEvent.click(container.querySelector('[data-simulate-all]')!);
    expect(asked).toEqual([[estimated[0].ID], 'all']);
    expect(container.querySelector(`[data-rank-id="${k.Rows![0].ID}"] [data-simulate]`), 'a row run has nothing to run').toBeNull();
  });
});

describe('the distribution tab', () => {
  it('draws the histogram with percentiles and the sampled mean beside the expected value, and a clicked bar emits its seed', async () => {
    const r = RESULTS.boss;
    const s = r.Sampled!;
    const seeds: number[] = [];
    const { container } = mount({ result: r, tab: 'distribution', onseed: (seed) => seeds.push(seed) });
    const bins = all(container, '[data-bin]');
    expect(bins.map((b) => num(b, 'runs'))).toEqual(s.Bins!.map((b) => b.Runs));
    expect(bins.reduce((n, b) => n + num(b, 'runs'), 0)).toBe(s.KilledRuns);
    expect(all(container, '[data-percentile]').map((p) => num(p, 'seconds'))).toEqual([
      s.Percentiles.P5Seconds,
      s.Percentiles.P25Seconds,
      s.Percentiles.P50Seconds,
      s.Percentiles.P75Seconds,
      s.Percentiles.P95Seconds
    ]);
    const mean = container.querySelector<HTMLElement>('[data-sampled-mean]')!;
    expect(num(mean, 'sampledMean')).toBe(s.MeanSeconds);
    expect(num(mean, 'expected')).toBe(r.Averaged!.DeadSeconds);
    await fireEvent.click(bins[2]);
    expect(seeds).toEqual([s.Bins![2].Seed]);
  });

  it('gives a short kill the exact table of hits to kill with the time of each', () => {
    const r = RESULTS.twoHit;
    const { container } = mount({ result: r, tab: 'distribution' });
    const rows = all(container, '[data-hits-table="fight"] [data-outcome]');
    expect(rows.map((o) => [num(o, 'outcome'), num(o, 'seconds'), num(o, 'probability')])).toEqual(
      r.Hits.Outcomes!.map((o) => [o.Hits, o.Seconds, o.ProbabilityFraction])
    );
  });

  it('gives a pack one exact table per enemy kind', () => {
    const r = RESULTS.pack;
    const { container } = mount({ result: r, tab: 'distribution' });
    expect(all(container, '[data-hits-table]').map((t) => t.dataset.hitsTable)).toEqual(r.Pack!.Kinds!.map((k) => `${k.Label} × ${k.Count}`));
  });

  it('says when no sampled fight killed within the cap', () => {
    const { container } = mount({ result: RESULTS.notKilled, tab: 'distribution' });
    expect(container.querySelector('[data-no-kills]')!.textContent).toContain(`0 of ${RESULTS.notKilled.Sampled!.Runs} sampled fights`);
  });
});

describe('the assumed and ranged tab', () => {
  it('sorts ranged inputs by swing, with low and high results, the row each feeds and the caption that swings do not add up', async () => {
    const r = RESULTS.ranged;
    const drawn: string[] = [];
    const { container } = mount({ result: r, tab: 'assumed', onranged: (i) => drawn.push(`${i.Low.Fight.Bound}-${i.High.Fight.Bound}:${i.ID}`) });
    const rows = all(container, '[data-ranged]');
    expect(rows.map((x) => x.dataset.ranged)).toEqual(r.Ranged!.Inputs!.map((i) => i.ID));
    const swings = rows.map((x) => num(x, 'swing'));
    expect([...swings].sort((a, b) => b - a)).toEqual(swings);
    for (const [k, i] of r.Ranged!.Inputs!.entries()) {
      expect(num(rows[k], 'low')).toBe(i.Low.DeadSeconds);
      expect(num(rows[k], 'high')).toBe(i.High.DeadSeconds);
      expect(rows[k].querySelector<HTMLElement>('[data-feeds]')!.textContent).toBe(r.Averaged!.Dead.Rows!.find((x) => x.Cause === i.Cause)!.Label);
    }
    expect(container.querySelector<HTMLElement>('[data-swing-caption] [data-info-dot]')!.dataset.infoDot).toContain('do not add up to the total range');
    await fireEvent.click(container.querySelector('[data-draw-ranged]')!);
    expect(drawn).toEqual([`${r.Ranged!.Inputs![0].Low.Fight.Bound}-${r.Ranged!.Inputs![0].High.Fight.Bound}:${r.Ranged!.Inputs![0].ID}`]);
  });

  it('links each assumed state to its Config option; with no ranged input there is no ranged table and no sentence', async () => {
    const r = RESULTS.boss;
    const opened: string[] = [];
    const { container } = mount({ result: r, tab: 'assumed', onconfig: (o) => opened.push(o) });
    expect(all(container, '[data-assumed]').map((a) => a.dataset.assumed)).toEqual(r.Assumed!.map((a) => a.ConfigOption));
    await fireEvent.click(container.querySelector('[data-config-link]')!.closest('button')!);
    expect(opened).toEqual([r.Assumed![0].ConfigOption]);
    expect(container.querySelector('[data-ranged]')).toBeNull();
    expect(container.querySelector('[data-assumed-tab] p')).toBeNull();
  });
});

describe('the simulated tab', () => {
  it('lists what is simulated here and what is not, beside what Config said', () => {
    const r = RESULTS.boss;
    const { container } = mount({ result: r, tab: 'simulated' });
    const owned = all(container, '[data-owned]');
    expect(owned.filter((o) => o.dataset.simulated === 'true').map((o) => o.dataset.owned)).toEqual(r.Owned!.filter((o) => o.Simulated).map((o) => o.ID));
    expect(owned.filter((o) => o.dataset.simulated === 'false').map((o) => o.dataset.owned)).toEqual(r.Owned!.filter((o) => !o.Simulated).map((o) => o.ID));
  });

  it('says, for a cold start, what was built up, what was averaged and what stayed at Config, each with why', async () => {
    const r = JSON.parse(await readFile(`${import.meta.dirname}/../../../../../ttk/result/testdata/engine/boss.json`, 'utf8')) as result.ResultPlain;
    const { container } = mount({ result: r, tab: 'simulated' });
    const tab = container.querySelector<HTMLElement>('[data-simulated-tab]')!;
    expect(tab.dataset.start).toBe('cold');
    expect(tab.querySelector<HTMLElement>('thead [data-info-dot]')!.dataset.infoDot).toContain('starts cold');
    const here = (id: string) => container.querySelector<HTMLElement>(`[data-owned="${id}"]`)!;
    for (const o of r.Owned!.filter((x) => x.Simulated)) expect(here(o.ID).children[1].textContent, o.ID).toBe('built up');
    expect(here('averaged').dataset.averaged).toBe('true');
    const wither = here('stacks:multiplierWitheredStackCount');
    expect(wither.dataset.averaged).toBe('false');
    expect(wither.children[1].textContent).toBe('Config value');
    expect(wither.children[2].textContent).toContain('15');
    expect(wither.querySelector<HTMLElement>('[data-why]')!.dataset.why).toContain('not the rate a hit or cast applies one');
    // every state left out says the engine's own reason
    for (const o of r.Owned!.filter((x) => !x.Simulated)) {
      expect(o.Why, o.ID).toBeTruthy();
      expect(here(o.ID).querySelector<HTMLElement>('[data-why]')!.dataset.why, o.ID).toBe(o.Why);
    }
  });
});

describe('the ranking tab', () => {
  it('starts on a button', async () => {
    let asked = 0;
    const { container } = mount({ result: RESULTS.boss, tab: 'ranking', onrank: () => asked++ });
    expect(container.querySelector('[data-ranking-empty]')).not.toBeNull();
    await fireEvent.click(container.querySelector('[data-ranking-start]')!);
    expect(asked).toBe(1);
  });

  it('shows progress and a stop while it runs', async () => {
    let stopped = 0;
    const partial = { ...RANKING, Done: 2, Rows: RANKING.Rows!.slice(0, 2) };
    const { container } = mount({ result: RESULTS.boss, tab: 'ranking', ranking: partial, rankingRunning: true, onstoprank: () => stopped++ });
    const p = container.querySelector<HTMLElement>('[data-ranking-progress]')!;
    expect([num(p, 'done'), num(p, 'total')]).toEqual([2, RANKING.Total]);
    expect(container.querySelector('[role="progressbar"]')!.getAttribute('aria-valuenow')).toBe('2');
    await fireEvent.click(container.querySelector('[data-ranking-stop]')!);
    expect(stopped).toBe(1);
  });

  it('ranks what-ifs by time saved with the change in expected hits, the next breakpoint and the bar each shrinks', async () => {
    const r = RESULTS.boss;
    const previewed: string[] = [];
    const { container } = mount({ result: r, tab: 'ranking', ranking: RANKING, onpreview: (w) => previewed.push(w) });
    const rows = all(container, '[data-rank]');
    expect(rows.map((x) => [x.dataset.rank, num(x, 'saved'), num(x, 'deltaHits'), x.dataset.shrinks])).toEqual(
      RANKING.Rows!.map((x) => [x.WhatIf, x.SavedSeconds, x.DeltaExpectedHits, x.Shrinks])
    );
    expect(rows[0].querySelector('[data-breakpoint]')!.textContent).toBe('3.6% more damage removes one hit');
    expect(rows[0].textContent).toContain(r.Averaged!.Dead.Rows!.find((x) => x.Cause === RANKING.Rows![0].Shrinks)!.Label);
    await fireEvent.click(container.querySelector('[data-preview]')!);
    expect(previewed).toEqual([RANKING.Rows![0].WhatIf]);
    const preview = container.querySelector<HTMLElement>(`[data-preview-of="${RANKING.Previews![0].WhatIf}"]`)!;
    expect(all(preview, '[data-preview-row]').map((x) => num(x, 'change'))).toEqual(RANKING.Previews![0].Rows!.map((x) => x.ChangeSeconds));
  });
});

describe('the tabs', () => {
  it('remember the open tab, and work with storage blocked', async () => {
    localStorage.clear();
    const first = mount({ result: RESULTS.boss });
    expect(first.container.querySelector<HTMLElement>('[data-ttk-tabs]')!.dataset.ttkTabs).toBe('ledger');
    await fireEvent.click(first.getByRole('tab', { name: 'Distribution' }));
    expect(localStorage.getItem('ttk:tab')).toBe('distribution');
    first.unmount();
    const again = mount({ result: RESULTS.boss });
    expect(again.container.querySelector<HTMLElement>('[data-ttk-tabs]')!.dataset.ttkTabs).toBe('distribution');
    again.unmount();
    localStorage.clear();

    const blocked = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    try {
      const view = mount({ result: RESULTS.boss });
      await fireEvent.click(view.getByRole('tab', { name: 'Ranking' }));
      expect(view.container.querySelector('[data-ranking-tab]')).not.toBeNull();
    } finally {
      blocked.mockRestore();
    }
  });

  it('name Ledger, Distribution, Assumed, Simulated, Ranking and Compare with their counts, and Map only for a map index', () => {
    const r = RESULTS.ranged;
    const view = mount({ result: r, compareCount: 4 });
    const names = () => view.getAllByRole('tab').map((t) => t.textContent!.replace(/\s+/g, ' ').trim());
    expect(names()).toEqual([
      'Ledger',
      'Distribution',
      `Assumed${(r.Ranged?.Inputs?.length ?? 0) + (r.Assumed?.length ?? 0)}`,
      `Simulated${r.Owned!.length}`,
      'Ranking',
      'Compare4'
    ]);
    view.unmount();
    const map = mount({ result: RESULTS.map, map: RESULTS.map.Map, tab: 'map' });
    expect(map.getAllByRole('tab').at(-1)!.textContent).toBe('Map');
    expect(map.container.querySelector<HTMLElement>('[data-map-index]')).not.toBeNull();
    map.unmount();
    const leftOpen = mount({ result: RESULTS.boss, tab: 'map' });
    expect(leftOpen.container.querySelector<HTMLElement>('[data-ttk-tabs]')!.dataset.ttkTabs, 'Map without a map index shows the Ledger').toBe('ledger');
  });

  it('Compare holds the board it is given, with or without a result', () => {
    const compare = createRawSnippet(() => ({ render: () => '<div data-compare-board>board</div>' }));
    const view = mount({ compare, compareCount: 2, tab: 'compare' });
    expect(view.container.querySelector('[data-compare-board]')).not.toBeNull();
    view.unmount();
    const empty = mount({ tab: 'ledger' });
    expect(empty.container.querySelector('[data-tab-empty]')!.textContent).toBe('–');
  });

  it('tells a map index to pick a line', () => {
    const { container } = mount({ result: RESULTS.map, tab: 'ledger' });
    expect(container.querySelector<HTMLElement>('[data-ledger-empty]')!.title).toContain('select one of its lines');
  });
});
