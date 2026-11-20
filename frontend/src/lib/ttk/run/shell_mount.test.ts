// @vitest-environment jsdom

import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render } from '@testing-library/svelte';
import { readFile } from 'node:fs/promises';
import type { api, result } from '$lib/types';
import type { TtkClient } from './client';
import type { RunUpdate } from './core';
import type { EncounterEditor } from './encounters';
import { fightBounds } from '../timeline/scale';

vi.mock('$lib/go/worker', () => ({ syncWrap: undefined, syncWorker: undefined }));
vi.mock('$app/navigation', () => ({ goto: vi.fn() }));

const { RunStore } = await import('./store');
const AppTtk = (await import('../AppTtk.svelte')).default;

globalThis.PointerEvent ??= class extends MouseEvent {
  pointerId: number;
  constructor(type: string, init: PointerEventInit = {}) {
    super(type, init);
    this.pointerId = init.pointerId ?? 0;
  }
} as unknown as typeof PointerEvent;
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

afterEach(cleanup);
const pageErrors: string[] = [];
beforeAll(() => {
  window.addEventListener('error', (e) => pageErrors.push(e.error ? String(e.error) : e.message));
});
beforeEach(() => localStorage.clear());
afterEach(() => {
  expect(pageErrors.splice(0, pageErrors.length), 'the mounted page threw').toEqual([]);
});

const FIXTURES = `${import.meta.dirname}/../../../../../ttk/result/testdata`;
const loaded = new Map<string, result.ResultPlain>();
const fixture = async (name: string) => {
  if (!loaded.has(name)) loaded.set(name, JSON.parse(await readFile(`${FIXTURES}/${name}.json`, 'utf8')) as result.ResultPlain);
  return loaded.get(name)!;
};

const WIDE = { width: 1920, height: 1080 };

const fingerprintOf = (name: string): result.FingerprintPlain => ({ Build: 'b', Encounter: name, Enemy: 'x', Data: 'd', Engine: 'fixtures' });

const boardOf = (results: result.ResultPlain[]): api.BoardPlain =>
  ({
    Build: 'b',
    ConfigSet: 1,
    ConfigSetTitle: 'Default',
    Sets: [{ ID: 1, Title: 'Default', Names: results.map((r) => r.Encounter.Name) }],
    Error: '',
    Rows: results.map((r) => ({
      Saved: true,
      Encounter: {
        Name: r.Encounter.Name,
        Enemy: { Stock: 'monster', Variety: '', Level: 83, Rarity: 'rare' },
        Settings: { Start: '', ActionDelay: 0, ReactionTime: 0, Count: 0, TargetsPerAction: 0 }
      },
      Request: {
        Name: r.Encounter.Name,
        Kind: r.Encounter.Kind,
        Enemy: { ID: 'monster', AreaLevel: 83 },
        Start: 'cold',
        ActionDelaySeconds: 0,
        ReactionSeconds: 0
      },
      Summary: r.Encounter,
      Fingerprint: fingerprintOf(r.Encounter.Name),
      Seed: 1
    }))
  }) as unknown as api.BoardPlain;

const summaryOf = (r: result.ResultPlain, f: result.FingerprintPlain) =>
  ({
    Fingerprint: f,
    Outcome: r.Status.Outcome,
    DeadSeconds: r.Averaged?.DeadSeconds ?? 0,
    LethalSeconds: r.Averaged?.LethalSeconds ?? 0,
    FlatSeconds: 0,
    Exact: r.Hits.Exact,
    ExpectedHits: r.Hits.ExpectedHits,
    OneShotFraction: r.Hits.OneShotFraction,
    KillsPerSecond: r.Pack?.KillsPerSecond ?? 0
  }) as unknown as result.SummaryPlain;

type Asked = {
  trace: result.TraceQuery[];
  seed: result.SeedRequest[];
  hold: result.HoldRequest[];
  rank: result.RankRequest[];
  preview: result.PreviewRequest[];
};

type Engine = { ranking?: result.RankingPlain; waits?: api.StockWaitsPlain[] };

// a worker that answers every run with a recorded result, its windows with the fight's overview, a seed with the
// median fight, and ranking with the engine's own refusal
const replaying = (results: result.ResultPlain[], asked: Asked, engine: Engine = {}): TtkClient => {
  const byRun = new Map<string, result.ResultPlain>();
  const fightOf = (ref: result.FightRef) => {
    const r = byRun.get(ref.Run)!;
    return ref.Kind === 'sampled' ? (r.Median ?? r.Averaged!) : r.Averaged!;
  };
  return {
    setBuild: () => Promise.resolve(boardOf(results)),
    run: (saved, req) => {
      const r = results.find((x) => x.Encounter.Name === saved.Name)!;
      byRun.set(req.Run, r);
      const f = fingerprintOf(saved.Name);
      return Promise.resolve<RunUpdate>({
        run: req.Run,
        progress: { Run: req.Run, Phase: 'holds', StatesVisited: 1, SamplesDone: 0, SamplesTotal: 0 },
        phases: 5,
        done: true,
        result: { ...r, Fingerprint: f },
        summary: summaryOf(r, f)
      });
    },
    cancel: () => Promise.resolve(),
    trace: (q) => {
      asked.trace.push(q);
      const f = fightOf(q.Fight);
      // a window carries its own account, as the engine's do
      return Promise.resolve({
        ...f.Overview,
        StartSeconds: q.StartSeconds,
        EndSeconds: q.EndSeconds,
        Account: { ...f.Dead, StartSeconds: q.StartSeconds, EndSeconds: q.EndSeconds }
      });
    },
    seed: (q) => {
      asked.seed.push(q);
      const r = byRun.get(q.Run)!;
      return Promise.resolve({ ...(r.Median ?? r.Averaged!), Seed: q.Seed, Pick: 'bin' });
    },
    hold: (q) => {
      asked.hold.push(q);
      return Promise.resolve({ Cause: q.Cause, Killed: true, DeadSeconds: 1, LethalSeconds: 1, SavedSeconds: 0.5 });
    },
    rank: (q, onUpdate) => {
      asked.rank.push(q);
      const k = engine.ranking;
      if (!k) return Promise.reject(new Error('ranking is not in this version of the engine yet'));
      onUpdate?.({ Ranking: { ...k, Done: 1, Rows: k.Rows?.slice(0, 1) }, Done: false, Queued: 0, Simulated: 0 });
      return new Promise((resolve) => setTimeout(() => resolve({ Ranking: k, Done: true, Queued: 0, Simulated: 0 }), 50));
    },
    preview: (q) => {
      asked.preview.push(q);
      return Promise.resolve(engine.ranking?.Previews?.find((p) => p.WhatIf === q.WhatIf));
    },
    cancelRank: () => Promise.resolve(),
    stockEnemies: () =>
      Promise.resolve({
        Enemies: [{ ID: 'monster', Name: 'Monster', Kind: 'monster', Varieties: [], Arena: '', Uber: false, MapBoss: false, LifeTable: false, Level: 0 }],
        Waits: [],
        EnemyWaits: engine.waits
      }),
    monsterMods: () =>
      Promise.resolve({ Mods: [{ ID: 'MonsterIncreasedLife1', Label: 'Increased life', Timed: false, WikiValue: false, Inert: false }], Waits: [] })
  } as Partial<TtkClient> as TtkClient;
};

const noEdits = {} as EncounterEditor;

const mountResults = async (results: result.ResultPlain[], engine: Engine = {}, viewport = WIDE) => {
  const asked: Asked = { trace: [], seed: [], hold: [], rank: [], preview: [] };
  const client = replaying(results, asked, engine);
  const store = new RunStore({
    client: () => client,
    exportBuild: () => Promise.resolve('code'),
    history: () => Promise.resolve(undefined),
    buildId: () => undefined,
    startJob: () => ({
      id: 'j',
      phase: function () {
        return this;
      },
      progress: function () {
        return this;
      },
      end: () => {}
    })
  });
  const view = render(AppTtk, { props: { store, editor: noEdits, release: () => {}, viewport } });
  const c = view.container;
  await vi.waitFor(() => expect(c.querySelector<HTMLElement>('section[data-headline]')?.dataset.headline).not.toBe('none'));
  return { view, c, asked, results, store };
};

const mount = async (...names: string[]) => mountResults(await Promise.all(names.map(fixture)));

const q = (c: Element, sel: string) => c.querySelector<HTMLElement>(sel);
const num = (el: HTMLElement | null, attr: string) => Number(el!.dataset[attr]);
const fightEnd = (r: result.ResultPlain, f: result.FightPlain) => fightBounds(r, f).end;
const near = (a: number, b: number) => expect(Math.abs(a - b)).toBeLessThanOrEqual(1e-9 * Math.max(1, Math.abs(a), Math.abs(b)));
const tabNamed = (c: Element, name: RegExp) => [...c.querySelectorAll<HTMLElement>('[role="tab"]')].find((t) => name.test(t.textContent ?? ''))!;

describe('the time-to-kill page renders every form from a result (gate 12)', () => {
  it('a boss fight: TTK and TTL in the headline, the dead marker at TTK, bars that end at TTK, a fresh board row', async () => {
    const { c, results } = await mount('boss');
    const r = results[0];
    const fight = r.Median ?? r.Averaged!;
    const h = q(c, 'section[data-headline]')!.dataset;
    expect(h.headline).toBe('boss');
    expect(Number(h.ttk)).toBe(r.Averaged!.DeadSeconds);
    expect(Number(h.ttl)).toBe(r.Averaged!.LethalSeconds);
    near(num(q(c, '[data-plot] [data-marker="ttk"]'), 't'), fight.DeadSeconds);
    near(num(q(c, '[data-bar="end"]'), 'seconds'), fight.DeadSeconds);
    expect(q(c, '[data-card]')!.dataset.state).toBe('fresh');
  });

  it('a short kill: hits and one-shot chance lead, the plot stays with the hit ladder one switch away', async () => {
    const { c, results } = await mount('two-hit');
    const r = results[0];
    const h = q(c, 'section[data-headline]')!.dataset;
    expect(h.headline).toBe('hits');
    expect(num(q(c, 'section[data-headline] [data-slot="one-shot"]'), 'value')).toBe(r.Hits.OneShotFraction);
    expect(q(c, '[data-plot]')).not.toBeNull();
    expect(q(c, '[data-timeline]')!.dataset.alt).toBe('ladder');
  });

  it('a four-minute kill: a figure instead of the strip', async () => {
    const { c, results } = await mount('four-minute');
    const r = results[0];
    expect(q(c, 'section[data-headline]')!.dataset.headline).toBe('long');
    near(num(q(c, '[data-plot] [data-marker="ttk"]'), 't'), (r.Median ?? r.Averaged!).DeadSeconds);
  });

  it('a ranged result: the input range in the headline, and the other bound asked for as one ghost line', async () => {
    const { c, results, asked } = await mount('ranged');
    const r = results[0];
    const h = q(c, 'section[data-headline]')!.dataset;
    expect(h.headline).toBe('ranged');
    expect(num(q(c, 'section[data-headline] [data-range-low]'), 'rangeLow')).toBe(r.Ranged!.AllLow.DeadSeconds);
    await vi.waitFor(() => expect(asked.trace.some((t) => t.Fight.Ranged === '*' && t.Fight.Bound === 'high')).toBe(true));
  });

  it('a pack: kills per second lead', async () => {
    const { c, results } = await mount('pack');
    const h = q(c, 'section[data-headline]')!.dataset;
    expect(h.headline).toBe('pack');
    expect(num(q(c, 'section[data-headline] [data-slot="kps"]'), 'value')).toBe(results[0].Pack!.KillsPerSecond);
  });

  it('not killed: its own headline state, the cap marker, the row marked', async () => {
    const { c, results } = await mount('not-killed');
    const r = results[0];
    expect(q(c, 'section[data-headline]')!.dataset.headline).toBe('not-killed');
    near(num(q(c, '[data-plot] [data-marker="cap"]'), 't'), r.Status.CapSeconds);
    expect(q(c, '[data-card]')!.dataset.state).toBe('not-killed');
  });
});

describe('the panels are tied together (section 7.2)', () => {
  it('selecting an encounter card loads that fight into every panel below', async () => {
    const { c } = await mount('boss', 'two-hit');
    expect(q(c, 'section[data-headline]')!.dataset.headline).toBe('boss');
    expect(q(c, '[data-plot]')).not.toBeNull();
    const second = c.querySelectorAll<HTMLElement>('[data-card]')[1];
    await fireEvent.click(q(second, '[data-select]')!);
    await vi.waitFor(() => expect(q(c, 'section[data-headline]')!.dataset.headline).toBe('hits'));
    await vi.waitFor(() => expect(q(c, '[data-timeline]')!.dataset.alt).toBe('ladder'));
    expect(q(c, '[data-plot]')).not.toBeNull();
  });

  it("the bars share the timeline's seconds of the whole fight", async () => {
    const { c, results } = await mount('boss');
    const tl = q(c, '[data-timeline]')!;
    const fight = results[0].Median ?? results[0].Averaged!;
    expect(q(c, '[data-account]')!.dataset.scale).toBe('shared');
    expect(parseFloat(q(c, '[data-bar-fill="end"]')!.style.width)).toBeCloseTo((fight.DeadSeconds / num(tl, 'viewEnd')) * 100, 9);
  });

  for (const width of [1920, 1280, 390]) {
    it(`on the shared scale the last bar ends under the TTK marker at ${width} px`, async () => {
      const { c } = await mountResults([await fixture('boss')], {}, { width, height: 1000 });
      const account = q(c, '[data-account]')!;
      if (account.dataset.scale !== 'shared') await fireEvent.click([...account.querySelectorAll('button')].find((b) => b.textContent === 'Shared scale')!);
      await vi.waitFor(() => expect(account.dataset.scale).toBe('shared'));
      // the bars' cell and the plot share one width, so the end bar's end in pixels is the TTK marker's x
      const marker = q(c, '[data-plot] [data-marker="ttk"]');
      const end = q(c, '[data-bar-fill="end"]')!;
      const plot = num(q(c, '[data-timeline]'), 'plotWidth');
      expect(Math.abs(((parseFloat(end.style.left) + parseFloat(end.style.width)) / 100) * plot - num(marker, 'x'))).toBeLessThan(1e-6);
    });
  }

  it('hovering a bar lights its spans on the timeline; its "Zoom to it" zooms the timeline to them and asks for that window', async () => {
    const { c, asked, results } = await mount('boss');
    const fight = results[0].Median ?? results[0].Averaged!;
    const row = fight.Dead.Rows!.find((x) => (x.Spans?.length ?? 0) > 0)!;
    const bar = q(c, `[data-bar="${row.Cause}"]`)!;
    await fireEvent.pointerEnter(bar);
    await fireEvent.mouseEnter(bar);
    await fireEvent.focus(bar);
    await vi.waitFor(() => expect(q(c, '[data-plot] [data-highlight]')).not.toBeNull());
    await fireEvent.click(bar);
    await fireEvent.click(q(c, `[data-inspector] [data-zoom-to="${row.Cause}"]`)!);
    const lo = Math.min(...row.Spans!.map((s) => s.StartSeconds));
    const hi = Math.max(...row.Spans!.map((s) => s.EndSeconds));
    await vi.waitFor(() => expect([num(q(c, '[data-timeline]'), 'viewStart'), num(q(c, '[data-timeline]'), 'viewEnd')]).toEqual([lo, hi]));
    expect(q(c, '[data-ttk-page]')!.dataset.shown).toBe('timeline');
    await vi.waitFor(() => expect(asked.trace.some((t) => t.StartSeconds === lo && t.EndSeconds === hi && t.Columns > 0)).toBe(true));
    // the bars stay on the whole fight
    expect(parseFloat(q(c, '[data-bar-fill="end"]')!.style.width)).toBeLessThan(100.0001);
    expect(parseFloat(q(c, '[data-bar-fill="end"]')!.style.width)).toBeCloseTo((fight.DeadSeconds / fightEnd(results[0], fight)) * 100, 9);
  });

  it('hovering a span on the timeline lights the bar it feeds', async () => {
    const { c } = await mount('boss');
    await fireEvent.pointerEnter(q(c, '[data-annotation="immune"]')!);
    await vi.waitFor(() => expect(q(c, '[data-bar="immune"]')!.dataset.lit).toBe('true'));
    await fireEvent.pointerEnter(q(c, '[data-track="flask"] [data-interval]')!);
    await vi.waitFor(() => expect(q(c, '[data-bar="flask"]')!.dataset.lit).toBe('true'));
  });

  it('brushing a window asks the worker for it and re-scopes the bars to it', async () => {
    const { c, asked, view } = await mount('boss');
    const plot = view.getByRole('slider', { name: 'Fight timeline cursor' });
    await fireEvent.pointerDown(plot, { clientX: 250, pointerId: 1 });
    await fireEvent.pointerMove(plot, { clientX: 450, pointerId: 1 });
    await fireEvent.pointerUp(plot, { clientX: 450, pointerId: 1 });
    const b = q(c, '[data-brush]')!;
    await vi.waitFor(() => expect(asked.trace.some((t) => t.StartSeconds === num(b, 'start') && t.EndSeconds === num(b, 'end'))).toBe(true));
    await vi.waitFor(() => expect(q(c, '[data-reset]')).not.toBeNull());
  });

  it('every Compare cell links to its panel: TTL opens the timeline at the lethal marker, TTK the bars', async () => {
    const { c, results } = await mount('boss', 'two-hit');
    await fireEvent.click(tabNamed(c, /Compare/));
    await fireEvent.click(q(c, '[data-row] [data-link="lethal"]')!);
    expect(q(c, '[data-ttk-page]')!.dataset.shown).toBe('timeline');
    await vi.waitFor(() => near(num(q(c, '[data-plot] [data-cursor]'), 't'), results[0].Averaged!.LethalSeconds));
    const scrolled = vi.fn();
    Element.prototype.scrollIntoView = scrolled;
    try {
      await fireEvent.click(q(c, '[data-row] [data-link="bars"]')!);
      expect(q(c, '[data-ttk-page]')!.dataset.shown).toBe('account');
      // the TTK link goes to the fight panel's "where the time went" rows
      expect(scrolled.mock.contexts).toContain(q(c, '[data-panel="timeline"] [data-account]'));
    } finally {
      delete (Element.prototype as Partial<Element>).scrollIntoView;
    }
  });

  it("the setup drawer opens from the card's pencil and gets its catalogues from the worker", async () => {
    const { c } = await mount('boss');
    await fireEvent.click(q(c, '[data-card] [data-edit-encounter]')!);
    await vi.waitFor(() => expect(q(c, '[data-drawer]')!.textContent).toContain('Monster'));
  });

  it('"if this were gone" and a fight from the distribution are asked of the row\'s own run', async () => {
    const { c, asked, results } = await mount('boss');
    // pinning a row the result has no re-run for offers one
    const fight = results[0].Median ?? results[0].Averaged!;
    const free = fight.Dead.Rows!.find(
      (x) => ['yours', 'encounter'].includes(x.Group) && x.Seconds > 0 && !results[0].Holds?.some((h) => h.Cause === x.Cause)
    )!;
    await fireEvent.click(q(c, `[data-bar="${free.Cause}"]`)!);
    const req = q(c, '[data-hold-request]')!;
    await fireEvent.click(req);
    await vi.waitFor(() => expect(asked.hold.map((h) => [h.Run.startsWith('ttk-'), h.Cause])).toEqual([[true, free.Cause]]));
    await fireEvent.click(tabNamed(c, /Distribution/));
    const bin = [...c.querySelectorAll<HTMLButtonElement>('button[data-bin]')].find((b) => !b.disabled)!;
    await fireEvent.click(bin);
    const seed = results[0].Sampled!.Bins![Number(bin.dataset.bin)].Seed;
    await vi.waitFor(() => expect(asked.seed.map((s) => s.Seed)).toEqual([seed]));
    expect(asked.seed[0].Run).toMatch(/^ttk-/);
  });

  it('ranking starts through the run store and says when the engine cannot rank', async () => {
    const { c, asked } = await mount('boss');
    await fireEvent.click(tabNamed(c, /Ranking/));
    await fireEvent.click(q(c, '[data-ranking-start]')!);
    await vi.waitFor(() => expect(q(c, '[data-ranking-error]')?.textContent).toContain('not in this version'));
    expect(asked.rank).toHaveLength(1);
  });
});

describe('the assembled page at three widths (section 7.12)', () => {
  // the inspector's two blocks sit in the fight band's inspector column at every width
  const FORMS = [
    { width: 1920, form: 'wide', plotHeight: '220px' },
    { width: 1280, form: 'mid', plotHeight: '220px' },
    { width: 390, form: 'phone', plotHeight: '160px' }
  ] as const;
  for (const f of FORMS) {
    it(`at ${f.width} px: the board, the headline, the timeline in its ${f.form} form, the bars and the tabs`, async () => {
      const { c } = await mountResults(await Promise.all(['boss', 'two-hit'].map(fixture)), {}, { width: f.width, height: 1000 });
      expect(c.querySelectorAll('[data-frame-band="strip"] [data-card]').length).toBe(2);
      expect(q(c, 'section[data-headline]')!.dataset.headline).toBe('boss');
      const tl = q(c, '[data-timeline]')!;
      expect(tl.dataset.width).toBe(f.form);
      expect(q(tl, 'section[data-readout]')).toBeNull();
      expect(q(c, '[data-frame-band="fight"] [data-inspector] section[data-readout]')?.dataset.readout).toBe('totals');
      expect(q(c, '[data-frame-band="fight"] [data-inspector] [data-cause-panel]')).not.toBeNull();
      expect(q(tl, '[role="slider"][aria-label="Fight timeline cursor"]')!.style.height).toBe(f.plotHeight);
      expect(q(c, '[data-account] [data-bars]')).not.toBeNull();
      expect(q(c, '[data-panel="tabs"] [role="tablist"]')).not.toBeNull();
      expect(q(c, '[data-edit-encounter]')).not.toBeNull();
    });
  }
});

describe('packs, the map index and ranking (sections 7.9 and 7.13)', () => {
  it('a map index: its table, and selecting a line shows that encounter below it while the map stays selected', async () => {
    const [map, pack, boss] = await Promise.all(['map', 'pack', 'boss'].map(fixture));
    const names: Record<string, string> = { pack: pack.Encounter.Name, ranged: boss.Encounter.Name, boss: boss.Encounter.Name };
    const lines = map.Map!.Lines!.map((l) => (l.Encounter ? { ...l, Encounter: names[l.Encounter], Label: names[l.Encounter] } : l));
    const indexed = { ...map, Map: { ...map.Map!, Lines: lines } };
    const { c } = await mountResults([indexed, pack, boss]);
    expect(q(c, 'section[data-headline]')!.dataset.headline).toBe('map');
    expect(q(c, '[data-plot]')).toBeNull();
    await fireEvent.click(q(c, '[data-map-line="pack"] button')!);
    await vi.waitFor(() => expect(q(c, '[data-map-line-shown]')!.dataset.mapLineShown).toBe(pack.Encounter.Name));
    expect(q(c, 'section[data-headline]')!.dataset.headline).toBe('map');
    expect(q(c, '[data-panel="map"] [data-map-line="pack"]')!.dataset.selected).toBe('true');
    await vi.waitFor(() => expect(q(c, '[data-panel="timeline"]')).not.toBeNull());
    expect(q(c, '[data-card][aria-current="true"]')!.dataset.card).toBe(indexed.Encounter.Name);
    await fireEvent.click(q(c, '[data-panel="map"] [data-map-line="pack"] button')!);
    await vi.waitFor(() => expect(q(c, '[data-map-line-shown]')).toBeNull());
  });

  it('ranking starts on its button with progress and a stop, and "Preview on board" adds a second change column', async () => {
    const [boss, two] = await Promise.all(['boss', 'two-hit'].map(fixture));
    const ranking = JSON.parse(await readFile(`${FIXTURES}/ranking.json`, 'utf8')) as result.RankingPlain;
    const names: Record<string, string> = { boss: boss.Encounter.Name, 'two-hit': two.Encounter.Name };
    const previews = ranking.Previews!.map((p) => ({ ...p, Rows: p.Rows!.map((r) => ({ ...r, Encounter: names[r.Encounter] ?? r.Encounter })) }));
    const { c, asked } = await mountResults([boss, two], { ranking: { ...ranking, Previews: previews } });
    await fireEvent.click(tabNamed(c, /Ranking/));
    await fireEvent.click(q(c, '[data-ranking-start]')!);
    await vi.waitFor(() => expect(q(c, '[data-ranking-progress]')!.dataset.done).toBe('1'));
    expect(q(c, '[data-ranking-stop]')).not.toBeNull();
    await vi.waitFor(() => expect(q(c, '[data-ranking-start]')).not.toBeNull());
    expect(asked.rank[0].Run).toMatch(/^ttk-/);
    const whatIf = ranking.Rows![0].WhatIf;
    await fireEvent.click(q(c, `[data-preview="${whatIf}"]`)!);
    await fireEvent.click(tabNamed(c, /Compare/));
    await vi.waitFor(() => expect(q(c, '[data-head="preview"]')).not.toBeNull());
    expect(asked.preview[0].Encounters).toEqual([boss.Encounter.Name, two.Encounter.Name]);
    const cells = [...c.querySelectorAll<HTMLElement>('[data-col="preview"]')].map((x) => x.dataset.previewChange);
    expect(cells).toEqual([String(previews[0].Rows[0].ChangeSeconds), String(previews[0].Rows[1].ChangeSeconds)]);
  });

  it('the quick picks say which stock fights wait for game data before a click', async () => {
    const { c } = await mountResults(await Promise.all(['boss', 'two-hit'].map(fixture)), { waits: [{ ID: 'uber-elder-uber', Waits: ['MapDeviceRecipes'] }] });
    await vi.waitFor(() => expect(q(c, '[data-quick-pick="Uber Elder"]')!.hasAttribute('disabled')).toBe(true));
    expect(q(c, '[data-quick-pick="Tier 16 rare"]')!.hasAttribute('disabled')).toBe(false);
  });
});

describe('the run phases on screen (section 7.11)', () => {
  // a worker whose run reports phase 1 and then waits until the test lets it finish
  const phased = async () => {
    const r = await fixture('boss');
    let build = 'b';
    const fp = () => ({ ...fingerprintOf(r.Encounter.Name), Build: build });
    const runs: { finish: () => void; sampled: (done: number) => void; cancelled: boolean; run: string }[] = [];
    const client = {
      setBuild: () => Promise.resolve({ ...boardOf([r]), Build: build, Rows: boardOf([r]).Rows!.map((x) => ({ ...x, Fingerprint: fp() })) }),
      run: (_saved, req, onUpdate) =>
        new Promise<RunUpdate>((resolve) => {
          const f = fp();
          const averaged = { ...r, Fingerprint: f, Median: undefined, Sampled: undefined, Status: { ...r.Status, Phases: ['averaged'] } } as result.ResultPlain;
          onUpdate?.({
            run: req.Run,
            progress: { Run: req.Run, Phase: 'sampled', StatesVisited: 1, SamplesDone: 0, SamplesTotal: 200 },
            phases: 1,
            done: false,
            result: averaged,
            summary: summaryOf(r, f)
          });
          const entry = {
            cancelled: false,
            run: req.Run,
            sampled: (done: number) =>
              onUpdate?.({
                run: req.Run,
                progress: { Run: req.Run, Phase: 'sampled', StatesVisited: 1, SamplesDone: done, SamplesTotal: 200 },
                phases: 1,
                done: false
              }),
            finish: () =>
              resolve({
                run: req.Run,
                progress: { Run: req.Run, Phase: 'holds', StatesVisited: 1, SamplesDone: 200, SamplesTotal: 200 },
                phases: 5,
                done: true,
                result: { ...r, Fingerprint: f },
                summary: summaryOf(r, f)
              })
          };
          runs.push(entry);
        }),
      cancel: (run: string) => {
        const e = runs.find((x) => x.run === run);
        if (e) e.cancelled = true;
        return Promise.resolve();
      },
      trace: () => Promise.resolve(undefined),
      stockEnemies: () => Promise.resolve({ Enemies: [], Waits: [] }),
      monsterMods: () => Promise.resolve({ Mods: [], Waits: [] })
    } as Partial<TtkClient> as TtkClient;
    const store = new RunStore({
      client: () => client,
      exportBuild: () => Promise.resolve(build),
      history: () => Promise.resolve(undefined),
      buildId: () => undefined,
      startJob: () => ({
        id: 'j',
        phase: function () {
          return this;
        },
        progress: function () {
          return this;
        },
        end: () => {}
      })
    });
    const view = render(AppTtk, { props: { store, editor: noEdits, release: () => {}, viewport: WIDE } });
    return { c: view.container, store, runs, r, edit: (b: string) => ((build = b), store.buildChanged()) };
  };

  it('shows the averaged fight dimmed and labelled between phase 1 and phase 2, then the median fight', async () => {
    const { c, runs } = await phased();
    await vi.waitFor(() => expect(q(c, '[data-timeline]')?.dataset.fight).toBe('averaged'));
    expect(q(c, '[data-timeline]')!.dataset.dimmed).toBe('true');
    await fireEvent.focus(q(c, '[data-caption] button')!);
    await vi.waitFor(() => expect(document.querySelector('[data-dimmed-note]')!.textContent).toContain('averaged fight'));
    expect(q(c, '[data-card]')!.dataset.state).toBe('running');
    expect(q(c, 'section[data-headline]')!.dataset.headline).toBe('boss');
    runs[0].finish();
    await vi.waitFor(() => expect(q(c, '[data-timeline]')!.dataset.fight).toBe('sampled'));
    expect(q(c, '[data-timeline]')!.dataset.dimmed).toBeUndefined();
    expect(q(c, '[data-card]')!.dataset.state).toBe('fresh');
  });

  it('a build edit cancels the running run, and keeps the previous result on screen, dimmed, until the new one lands', async () => {
    const { c, runs, edit, r } = await phased();
    await vi.waitFor(() => expect(runs).toHaveLength(1));
    runs[0].finish();
    await vi.waitFor(() => expect(q(c, '[data-card]')!.dataset.state).toBe('fresh'));
    edit('b2');
    await vi.waitFor(() => expect(runs).toHaveLength(2));
    edit('b3');
    await vi.waitFor(() => expect(runs).toHaveLength(3));
    expect(runs[1].cancelled, 'a build edit cancels the run under way').toBe(true);
    // the new run's phase 1 has landed: the averaged fight of the new build, dimmed while its sampled fights run
    expect(q(c, '[data-timeline]')!.dataset.dimmed).toBe('true');
    expect(Number(q(c, 'section[data-headline]')!.dataset.ttk)).toBe(r.Averaged!.DeadSeconds);
    runs[2].finish();
    await vi.waitFor(() => expect(q(c, '[data-timeline]')!.dataset.dimmed).toBeUndefined());
  });

  it('a build edit partway through the sampled fights cancels the run there, and a late answer from it changes nothing', async () => {
    const { c, runs, edit, r } = await phased();
    await vi.waitFor(() => expect(runs).toHaveLength(1));
    runs[0].sampled(80);
    const chip = () => q(c, '[data-card]')!;
    await vi.waitFor(() => expect(chip().dataset.state).toBe('running'));
    expect(q(c, 'section[data-headline]')!.dataset.headline).toBe('boss');
    edit('b2');
    await vi.waitFor(() => expect(runs).toHaveLength(2));
    expect(runs[0].cancelled, 'the edit cancels the run in its sampled phase').toBe(true);
    // the cancelled run's late answer is not taken: the row stays on the new run
    runs[0].finish();
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(chip().dataset.state).toBe('running');
    expect(q(c, '[data-timeline]')!.dataset.dimmed).toBe('true');
    runs[1].finish();
    await vi.waitFor(() => expect(chip().dataset.state).toBe('fresh'));
    expect(Number(q(c, 'section[data-headline]')!.dataset.ttk)).toBe(r.Averaged!.DeadSeconds);
  });

  it('a result goes stale, kept and dimmed, while another page is open and the build changes', async () => {
    const { c, runs, store, edit } = await phased();
    await vi.waitFor(() => expect(runs).toHaveLength(1));
    runs[0].finish();
    await vi.waitFor(() => expect(q(c, '[data-card]')!.dataset.state).toBe('fresh'));
    store.setActive(false);
    edit('b2');
    store.setActive(true);
    await vi.waitFor(() => expect(runs).toHaveLength(2));
    expect(q(c, 'section[data-headline]')!.dataset.headline).toBe('boss');
    store.setActive(false);
    await vi.waitFor(() => expect(runs[1].cancelled, 'leaving the page cancels its run').toBe(true));
  });
});
