import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { get } from 'svelte/store';
import type { api, result } from '$lib/types';
import type { UndoView } from '$lib/go/undo';
import type { JobHandle } from '$lib/activity/jobs';
import type { TtkClient } from './client';
import type { RunUpdate } from './core';
import { RunStore, PHASE_LABELS, pinKey, SETUP_DEBOUNCE_MS, type KeyValue, type StoreDeps } from './store';

type Fp = result.FingerprintPlain;

const fp = (build: string, enc: string): Fp => ({ Build: build, Encounter: enc, Enemy: `enemy-${enc}`, Data: 'data', Engine: 'engine' });

const row = (name: string, build: string, enc = name): api.BoardEncounterPlain =>
  ({
    Saved: true,
    Encounter: {
      Name: name,
      Enemy: { Stock: 'uber-elder-uber', Variety: '', Level: 0, Rarity: '' },
      Settings: { Start: '', ActionDelay: 0, ReactionTime: 0, Count: 0, TargetsPerAction: 0 }
    },
    Request: { Name: name, Kind: 'boss', Enemy: { ID: 'uber-elder-uber', AreaLevel: 0 }, Start: 'cold', ActionDelaySeconds: 0, ReactionSeconds: 0 },
    Summary: { Name: name, Kind: 'boss', AreaLevel: 85, Start: 'cold', MonsterMods: 0 },
    Fingerprint: fp(build, enc),
    Seed: 7
  }) as unknown as api.BoardEncounterPlain;

const board = (build: string, names: (string | [string, string])[]): api.BoardPlain =>
  ({
    Build: build,
    ConfigSet: 1,
    ConfigSetTitle: 'Default',
    Sets: [],
    Rows: names.map((n) => (typeof n === 'string' ? row(n, build) : row(n[0], build, n[1]))),
    Error: ''
  }) as unknown as api.BoardPlain;

type Outcome = { dead?: number; outcome?: result.Outcome; reason?: string; exact?: boolean; hits?: number; range?: number };

const summary = (f: Fp, o: Outcome): result.SummaryPlain =>
  ({
    Fingerprint: f,
    Outcome: o.outcome ?? 'killed',
    DeadSeconds: o.dead ?? 10,
    LethalSeconds: o.dead ?? 10,
    RangeLowSeconds: o.dead ?? 10,
    RangeHighSeconds: (o.dead ?? 10) + (o.range ?? 0),
    SamplingErrorSeconds: 0,
    Exact: o.exact ?? false,
    ExpectedHits: o.hits ?? 10,
    OneShotFraction: 0
  }) as unknown as result.SummaryPlain;

const outcome = (f: Fp, o: Outcome, phases: result.Phase[] = ['averaged']): result.ResultPlain =>
  ({
    Schema: 1,
    Fingerprint: f,
    Status: { Outcome: o.outcome ?? 'killed', Reason: o.reason ?? '', Phases: phases, CapSeconds: 600 }
  }) as unknown as result.ResultPlain;

const progress = (run: string, phase: result.Phase, done = 0, total = 0): result.ProgressPlain => ({
  Run: run,
  Phase: phase,
  StatesVisited: 3,
  SamplesDone: done,
  SamplesTotal: total
});

type Call = { saved: string; req: result.RunRequest; onUpdate?: (u: RunUpdate) => void; resolve: (u: RunUpdate) => void; reject: (e: Error) => void };

class FakeClient {
  boards = new Map<string, api.BoardPlain>();
  calls: Call[] = [];
  cancelled: string[] = [];
  setBuilds = 0;

  client: TtkClient = {
    setBuild: (code) => {
      this.setBuilds++;
      return Promise.resolve(this.boards.get(code)!);
    },
    run: (saved, req, onUpdate) =>
      new Promise<RunUpdate>((resolve, reject) => {
        this.calls.push({ saved: saved.Name, req, onUpdate, resolve, reject });
      }),
    cancel: (run) => {
      this.cancelled.push(run);
      const c = this.calls.find((x) => x.req.Run === run);
      c?.resolve({ run, progress: progress(run, 'averaged'), phases: 0, done: true, cancelled: true });
      return Promise.resolve();
    }
  } as TtkClient;

  last() {
    return this.calls.at(-1)!;
  }

  // finishes a call with its fingerprint's result
  finish(call: Call, f: Fp, o: Outcome = {}) {
    call.resolve({ run: call.req.Run, progress: progress(call.req.Run, 'averaged'), phases: 1, done: true, result: outcome(f, o), summary: summary(f, o) });
  }
}

class MemoryStorage implements KeyValue {
  data = new Map<string, string>();
  getItem(k: string) {
    return this.data.get(k) ?? null;
  }
  setItem(k: string, v: string) {
    this.data.set(k, v);
  }
  removeItem(k: string) {
    this.data.delete(k);
  }
}

type JobLog = { label: string; phases: string[]; progress: [number, number | undefined][]; end?: string; error?: string };

const setup = (opts: Partial<StoreDeps> = {}) => {
  const fake = new FakeClient();
  let code = 'b1';
  let history: UndoView = { steps: [], undone: 0, max: 50 };
  const storage = new MemoryStorage();
  const jobs: JobLog[] = [];
  const startJob = (_kind: string, label: string) => {
    const log: JobLog = { label, phases: [], progress: [] };
    jobs.push(log);
    const handle: JobHandle = {
      id: label,
      phase: (n) => (log.phases.push(n), handle),
      progress: (d, t) => (log.progress.push([d, t]), handle),
      end: (r = 'ok', e) => {
        log.end = r;
        log.error = e instanceof Error ? e.message : (e as string | undefined);
      }
    };
    return handle;
  };
  const store = new RunStore({
    client: () => fake.client,
    exportBuild: () => Promise.resolve(code),
    history: () => Promise.resolve(history),
    buildId: () => 'my-build',
    storage: () => storage,
    startJob,
    ...opts
  });
  const view = () => get(store.view);
  const rows = () => view().rows;
  return {
    fake,
    store,
    view,
    rows,
    storage,
    jobs,
    setCode: (c: string) => (code = c),
    setHistory: (h: UndoView) => (history = h)
  };
};

const flush = () => vi.advanceTimersByTimeAsync(0);

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe('the run store', () => {
  it('runs the selected encounter first and in full, then the rest of the board in order, averaged', async () => {
    const t = setup();
    t.fake.boards.set('b1', board('b1', ['A', 'B', 'C']));
    t.store.setActive(true);
    await flush();
    t.store.select('B');
    await flush();
    expect(t.fake.calls.map((c) => [c.saved, c.req.Mode])).toEqual([['A', 'full']]);
    t.fake.finish(t.fake.last(), fp('b1', 'A'));
    await flush();
    expect(t.fake.calls.map((c) => [c.saved, c.req.Mode])).toEqual([
      ['A', 'full'],
      ['B', 'full']
    ]);
    t.fake.finish(t.fake.last(), fp('b1', 'B'));
    await flush();
    expect(t.fake.last().saved).toBe('C');
    expect(t.fake.last().req.Mode).toBe('averaged');
    expect(t.fake.last().req.Seed).toBe(7);
    t.fake.finish(t.fake.last(), fp('b1', 'C'));
    await flush();
    expect(t.rows().map((r) => r.state)).toEqual(['fresh', 'fresh', 'fresh']);

    t.fake.boards.set('b2', board('b2', ['A', 'B', 'C']));
    t.setCode('b2');
    t.store.buildChanged();
    await flush();
    expect(t.fake.last().saved).toBe('B');
    expect(t.fake.last().req.Mode).toBe('full');
    expect(t.rows().map((r) => r.state)).toEqual(['queued', 'running', 'queued']);
  });

  it('with auto-run off runs only the selected encounter until Run all', async () => {
    const t = setup();
    t.store.setAutoRun(false);
    expect(t.storage.data.get('ttk:autoRun')).toBe('false');
    t.fake.boards.set('b1', board('b1', ['A', 'B']));
    t.store.setActive(true);
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'A'));
    await flush();
    expect(t.fake.calls.length).toBe(1);
    expect(t.rows().map((r) => r.state)).toEqual(['fresh', 'idle']);
    t.store.runAll();
    await flush();
    expect(t.fake.calls.map((c) => c.saved)).toEqual(['A', 'B']);
  });

  it('runs nothing while another page is open; on return the edited build shows the old result dimmed until the new one lands', async () => {
    const t = setup();
    t.fake.boards.set('b1', board('b1', ['A']));
    t.store.setActive(true);
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'A'), { dead: 9 });
    await flush();

    t.store.setActive(false);
    t.fake.boards.set('b2', board('b2', ['A']));
    t.setCode('b2');
    const syncsBefore = t.fake.setBuilds;
    t.store.buildChanged();
    await flush();
    expect(t.fake.setBuilds).toBe(syncsBefore);
    expect(t.fake.calls.length).toBe(1);

    t.store.setActive(true);
    await flush();
    const [a] = t.rows();
    expect(a.state).toBe('running');
    expect(a.dimmed).toBe(true);
    expect(a.result?.Fingerprint.Build).toBe('b1');

    t.fake.last().onUpdate!({
      run: t.fake.last().req.Run,
      progress: progress(t.fake.last().req.Run, 'averaged'),
      phases: 1,
      done: false,
      result: outcome(fp('b2', 'A'), { dead: 8 }),
      summary: summary(fp('b2', 'A'), { dead: 8 })
    });
    await flush();
    expect(t.rows()[0].dimmed).toBe(false);
    expect(t.rows()[0].state).toBe('running');
  });

  it('cancels queued and running work on any build edit', async () => {
    const t = setup();
    t.fake.boards.set('b1', board('b1', ['A', 'B', 'C']));
    t.store.setActive(true);
    await flush();
    const running = t.fake.last().req.Run;
    expect(t.rows().map((r) => r.state)).toEqual(['running', 'queued', 'queued']);

    t.fake.boards.set('b2', board('b2', ['A', 'B', 'C']));
    t.setCode('b2');
    t.store.buildChanged();
    await flush();
    expect(t.fake.cancelled).toEqual([running]);
    expect(t.jobs[0].end).toBe('cancelled');
    expect(t.fake.calls.map((c) => [c.saved, c.req.Encounter.Name])).toEqual([
      ['A', 'A'],
      ['A', 'A']
    ]);
    expect(t.rows().map((r) => r.fingerprint.Build)).toEqual(['b2', 'b2', 'b2']);
  });

  it('drops a pending setup edit on a build edit', async () => {
    const t = setup();
    t.store.setAutoRun(false);
    t.fake.boards.set('b1', board('b1', ['A', 'B']));
    t.store.setActive(true);
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'A'));
    await flush();
    t.store.runAll();
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'B'));
    await flush();

    t.fake.boards.set('e1', board('b1', ['A', ['B', 'B-warm']]));
    t.setCode('e1');
    t.store.buildChanged();
    await flush();
    t.fake.boards.set('b2', board('b2', ['A', ['B', 'B-warm']]));
    t.setCode('b2');
    t.store.buildChanged();
    await flush();
    t.fake.finish(t.fake.last(), fp('b2', 'A'));
    await vi.advanceTimersByTimeAsync(SETUP_DEBOUNCE_MS * 2);
    expect(t.fake.calls.map((c) => c.saved)).toEqual(['A', 'B', 'A']);
  });

  it('runs a setup edit again 600 ms after its last change, and only that encounter', async () => {
    const t = setup();
    t.fake.boards.set('b1', board('b1', ['A', 'B']));
    t.store.setActive(true);
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'A'));
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'B'));
    await flush();
    expect(t.fake.calls.length).toBe(2);

    t.fake.boards.set('e1', board('b1', ['A', ['B', 'B-warm']]));
    t.setCode('e1');
    t.store.buildChanged();
    await flush();
    await vi.advanceTimersByTimeAsync(SETUP_DEBOUNCE_MS - 200);
    t.fake.boards.set('e2', board('b1', ['A', ['B', 'B-warm-delay']]));
    t.setCode('e2');
    t.store.buildChanged();
    await flush();
    expect(t.rows()[1].state).toBe('queued');
    await vi.advanceTimersByTimeAsync(SETUP_DEBOUNCE_MS - 1);
    expect(t.fake.calls.length).toBe(2);
    await vi.advanceTimersByTimeAsync(1);
    expect(t.fake.calls.length).toBe(3);
    expect(t.fake.last().saved).toBe('B');
    expect(t.rows()[0].state).toBe('fresh');
  });

  it('runs a newly added encounter like a setup edit', async () => {
    const t = setup();
    t.fake.boards.set('b1', board('b1', ['A']));
    t.store.setActive(true);
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'A'));
    await flush();
    t.fake.boards.set('added', board('b1', ['A', 'B']));
    t.setCode('added');
    t.store.buildChanged();
    await flush();
    expect(t.rows().map((r) => r.state)).toEqual(['fresh', 'queued']);
    await vi.advanceTimersByTimeAsync(SETUP_DEBOUNCE_MS);
    expect(t.fake.calls.map((c) => c.saved)).toEqual(['A', 'B']);
  });

  it('an added encounter selected before its debounce ends is fresh once its run lands, not left queued', async () => {
    const t = setup();
    t.fake.boards.set('b1', board('b1', ['A']));
    t.store.setActive(true);
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'A'));
    await flush();
    t.fake.boards.set('added', board('b1', ['A', 'B']));
    t.setCode('added');
    t.store.buildChanged();
    await flush();
    t.store.select('B');
    await flush();
    expect(t.fake.last().saved).toBe('B');
    // the debounce's time passes while B runs
    await vi.advanceTimersByTimeAsync(SETUP_DEBOUNCE_MS);
    expect(t.rows()[1].state).toBe('running');
    t.fake.finish(t.fake.last(), fp('b1', 'B'));
    await flush();
    expect(t.fake.calls.map((c) => c.saved)).toEqual(['A', 'B']);
    expect(t.rows().map((r) => r.state)).toEqual(['fresh', 'fresh']);
  });

  it('selecting an encounter already running in full queues no second run, and it is fresh once that run lands', async () => {
    const t = setup();
    t.fake.boards.set('b1', board('b1', ['A']));
    t.store.setActive(true);
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'A'));
    await flush();
    t.fake.boards.set('added', board('b1', ['A', 'B']));
    t.setCode('added');
    t.store.buildChanged();
    await flush();
    t.store.select('B');
    await vi.advanceTimersByTimeAsync(SETUP_DEBOUNCE_MS);
    t.store.select('B');
    await flush();
    expect(t.rows()[1].state).toBe('running');
    t.fake.finish(t.fake.last(), fp('b1', 'B'));
    await flush();
    expect(t.fake.calls.map((c) => c.saved)).toEqual(['A', 'B']);
    expect(t.rows().map((r) => r.state)).toEqual(['fresh', 'fresh']);
  });

  it('shows a cached result at once when undo returns to its build state', async () => {
    const t = setup();
    t.fake.boards.set('b1', board('b1', ['A']));
    t.fake.boards.set('b2', board('b2', ['A']));
    t.store.setActive(true);
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'A'), { dead: 9 });
    await flush();
    t.setCode('b2');
    t.store.buildChanged();
    await flush();
    t.fake.finish(t.fake.last(), fp('b2', 'A'), { dead: 7 });
    await flush();

    t.setCode('b1');
    t.store.buildChanged();
    await flush();
    expect(t.fake.calls.length).toBe(2);
    expect(t.rows()[0].state).toBe('fresh');
    expect(t.rows()[0].current?.DeadSeconds).toBe(9);
  });

  it('reports one job per run through its phases in the activity indicator', async () => {
    const t = setup();
    t.fake.boards.set('b1', board('b1', ['A']));
    t.store.setActive(true);
    await flush();
    const c = t.fake.last();
    for (const phase of ['averaged', 'sampled', 'split', 'ranged', 'holds'] as result.Phase[]) {
      c.onUpdate!({
        run: c.req.Run,
        progress: progress(c.req.Run, phase, phase === 'sampled' ? 50 : 0, phase === 'sampled' ? 200 : 0),
        phases: 1,
        done: false
      });
    }
    t.fake.finish(c, fp('b1', 'A'));
    await flush();
    expect(t.jobs).toHaveLength(1);
    expect(t.jobs[0].label).toBe('TTK / TTL: A');
    expect(t.jobs[0].phases).toEqual(Object.values(PHASE_LABELS));
    expect(t.jobs[0].progress).toEqual([[50, 200]]);
    expect(t.jobs[0].end).toBe('ok');
  });

  it('compares with the last settled result at a different build state, labelled with the undo steps between', async () => {
    const t = setup();
    t.fake.boards.set('b1', board('b1', ['A', 'B']));
    t.fake.boards.set('b2', board('b2', ['A', 'B']));
    t.store.setActive(true);
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'A'), { dead: 20 });
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'B'), { dead: 5, range: 2 });
    await flush();
    expect(t.view().baseline).toBeUndefined();
    expect(t.view().status).toBeUndefined();

    t.setCode('b2');
    t.setHistory({ steps: [{ action: 'Equip Mageblood', page: 'Items', at: 100 }], undone: 0, max: 50 });
    t.store.buildChanged();
    await flush();
    t.fake.finish(t.fake.last(), fp('b2', 'A'), { dead: 15 });
    await flush();
    t.fake.finish(t.fake.last(), fp('b2', 'B'), { dead: 6, range: 2 });
    await flush();

    const v = t.view();
    expect(v.baseline).toEqual({ build: 'b1', label: '1 edit ago: Equip Mageblood', pinned: false });
    expect(v.rows[0].change).toEqual({ form: 'time', seconds: -5, fraction: -0.25, better: true });
    expect(v.rows[1].change).toEqual({ form: 'inside', seconds: 1 });
    expect(v.status?.sentence).toBe("Since '1 edit ago: Equip Mageblood': 1 faster, 1 inside its range, 0 slower. Biggest: A -5.0 s.");
    expect(v.choices.map((c) => c.build)).toEqual(['b1']);
  });

  it('keeps a pinned baseline in browser storage per build, and survives storage that throws', async () => {
    const t = setup();
    t.fake.boards.set('b1', board('b1', ['A']));
    t.fake.boards.set('b2', board('b2', ['A']));
    t.store.setActive(true);
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'A'), { dead: 20 });
    await flush();
    t.setCode('b2');
    t.store.buildChanged();
    await flush();
    t.fake.finish(t.fake.last(), fp('b2', 'A'), { dead: 10 });
    await flush();
    t.store.pin();
    const saved = JSON.parse(t.storage.data.get(pinKey('my-build'))!) as { build: string };
    expect(saved.build).toBe('b1');

    const again = setup({ storage: () => t.storage });
    again.fake.boards.set('b2', board('b2', ['A']));
    again.setCode('b2');
    again.store.buildOpened();
    again.store.setActive(true);
    await flush();
    again.fake.finish(again.fake.last(), fp('b2', 'A'), { dead: 10 });
    await flush();
    expect(again.view().baseline?.pinned).toBe(true);
    expect(again.view().rows[0].change).toMatchObject({ form: 'time', seconds: -10 });

    const throwing: KeyValue = {
      getItem: () => {
        throw new Error('denied');
      },
      setItem: () => {
        throw new Error('denied');
      },
      removeItem: () => {
        throw new Error('denied');
      }
    };
    const broken = setup({ storage: () => throwing });
    broken.fake.boards.set('b1', board('b1', ['A']));
    broken.store.setAutoRun(false);
    broken.store.setActive(true);
    await flush();
    expect(() => broken.store.pin()).not.toThrow();
    expect(() => broken.store.unpin()).not.toThrow();
    expect(broken.view().rows).toHaveLength(1);
  });

  it('shows a failed run with its reason and a fight never killed as not killed', async () => {
    const t = setup();
    t.fake.boards.set('b1', board('b1', ['A', 'B', 'C']));
    t.store.setActive(true);
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'A'), { outcome: 'failed', reason: 'no engine' });
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'B'), { outcome: 'not-killed' });
    await flush();
    t.fake.last().reject(new Error('worker crashed'));
    await flush();
    expect(t.rows().map((r) => [r.state, r.reason])).toEqual([
      ['failed', 'no engine'],
      ['not-killed', undefined],
      ['failed', 'worker crashed']
    ]);
    expect(t.jobs.map((j) => j.end)).toEqual(['error', 'ok', 'error']);
  });

  it('runs a row in full once it is selected after an averaged run', async () => {
    const t = setup();
    t.fake.boards.set('b1', board('b1', ['A', 'B']));
    t.store.setActive(true);
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'A'));
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'B'));
    await flush();
    expect(t.fake.last().req.Mode).toBe('averaged');
    t.store.select('B');
    await flush();
    expect(t.fake.calls.length).toBe(3);
    expect(t.fake.last().req.Mode).toBe('full');
  });

  it('cancels its run when the page is left', async () => {
    const t = setup();
    t.fake.boards.set('b1', board('b1', ['A', 'B']));
    t.store.setActive(true);
    await flush();
    const run = t.fake.last().req.Run;
    t.store.setActive(false);
    await flush();
    expect(t.fake.cancelled).toEqual([run]);
    expect(t.fake.calls.length).toBe(1);
  });

  it("asks a row's own run for its windows, seeds and holds, and none once the row has no run", async () => {
    const t = setup();
    const asked: unknown[] = [];
    Object.assign(t.fake.client, {
      trace: (q: result.TraceQuery) => (asked.push(['trace', q]), Promise.resolve(undefined)),
      seed: (q: result.SeedRequest) => (asked.push(['seed', q]), Promise.resolve(undefined)),
      hold: (q: result.HoldRequest) => (asked.push(['hold', q]), Promise.resolve(undefined))
    });
    t.fake.boards.set('b1', board('b1', ['A', 'B']));
    t.store.setActive(true);
    await flush();
    expect(await t.store.trace('A', { Kind: 'averaged', Seed: 0, Ranged: '', Bound: '' }, { StartSeconds: 0, EndSeconds: 1, Columns: 9 })).toBeUndefined();
    expect(asked).toEqual([]);
    const run = t.fake.last().req.Run;
    t.fake.finish(t.fake.last(), fp('b1', 'A'));
    await flush();
    expect(t.rows()[0].run).toBe(run);
    await t.store.trace('A', { Kind: 'sampled', Seed: 3, Ranged: '', Bound: '' }, { StartSeconds: 1, EndSeconds: 2, Columns: 9 });
    await t.store.seed('A', 5, 100);
    await t.store.hold('A', 'flask:1');
    expect(asked).toEqual([
      ['trace', { Fight: { Run: run, Kind: 'sampled', Seed: 3, Ranged: '', Bound: '' }, StartSeconds: 1, EndSeconds: 2, Columns: 9 }],
      ['seed', { Run: run, Seed: 5, Columns: 100 }],
      ['hold', { Run: run, Cause: 'flask:1' }]
    ]);
  });

  it('asks no window of a run a build edit cancelled after its first phase showed', async () => {
    const t = setup();
    // the worker forgets a cancelled run, as the engine does
    const asked: string[] = [];
    Object.assign(t.fake.client, {
      trace: (q: result.TraceQuery) => {
        asked.push(q.Fight.Run);
        return t.fake.cancelled.includes(q.Fight.Run) ? Promise.reject(new Error(`no such run "${q.Fight.Run}"`)) : Promise.resolve(undefined);
      }
    });
    t.fake.boards.set('b1', board('b1', ['A']));
    t.store.setActive(true);
    await flush();
    const call = t.fake.last();
    const run = call.req.Run;
    call.onUpdate!({
      run,
      progress: progress(run, 'sampled', 10, 200),
      phases: 1,
      done: false,
      result: outcome(fp('b1', 'A'), {}),
      summary: summary(fp('b1', 'A'), {})
    });
    await flush();
    expect(t.rows()[0].run).toBe(run);

    t.fake.boards.set('b2', board('b2', ['A']));
    t.setCode('b2');
    t.store.buildChanged();
    await flush();
    expect(t.fake.cancelled).toEqual([run]);
    // the first phase stays on screen, dimmed, while the new run goes; its windows are no longer asked of the old run
    expect(t.rows()[0].result).toBeDefined();
    await expect(
      t.store.trace('A', { Kind: 'averaged', Seed: 0, Ranged: '', Bound: '' }, { StartSeconds: 0, EndSeconds: 1, Columns: 9 })
    ).resolves.toBeUndefined();
    expect(asked).toEqual([]);
  });

  it("ranks the selected row's run with progress, stops it, and reports an engine that cannot rank", async () => {
    const t = setup();
    let step: ((s: api.RankStepPlain) => void) | undefined;
    let end: ((s: api.RankStepPlain) => void) | undefined;
    const cancelled: string[] = [];
    Object.assign(t.fake.client, {
      rank: (_q: result.RankRequest, on: (s: api.RankStepPlain) => void) => ((step = on), new Promise((r) => (end = r))),
      cancelRank: (run: string) => (cancelled.push(run), Promise.resolve())
    });
    t.fake.boards.set('b1', board('b1', ['A']));
    t.store.setActive(true);
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'A'));
    await flush();
    t.store.rank('A');
    await flush();
    expect(t.view().ranking).toEqual({ key: 'A', running: true });
    const partial = { Rows: [] } as unknown as result.RankingPlain;
    step!({ Done: false, Ranking: partial, Queued: 0, Simulated: 0 });
    expect(t.view().ranking?.ranking).toBe(partial);
    t.store.stopRank();
    await flush();
    expect(cancelled).toEqual([t.rows()[0].run]);
    end!({ Done: true, Queued: 0, Simulated: 0 });
    await flush();
    expect(t.view().ranking).toEqual({ key: 'A', running: false, ranking: partial, queued: 0, live: false });

    Object.assign(t.fake.client, { rank: () => Promise.reject(new Error('ranking is not in this version of the engine yet')) });
    t.store.rank('A');
    await flush();
    expect(t.view().ranking).toEqual({ key: 'A', running: false, live: false, error: 'ranking is not in this version of the engine yet' });
  });

  it("keeps the baseline's run so a window carries its ghosts, and lets it go once it is no longer the baseline", async () => {
    const t = setup();
    const asked: [string, string | undefined][] = [];
    Object.assign(t.fake.client, {
      trace: (q: result.TraceQuery) => (asked.push([q.Fight.Run, undefined]), Promise.resolve(undefined)),
      traceAgainst: (q: result.TraceQuery, base: string) => (asked.push([q.Fight.Run, base]), Promise.resolve(undefined))
    });
    const at = async (build: string) => {
      t.fake.boards.set(build, board(build, ['A']));
      t.setCode(build);
      if (build === 'b1') t.store.setActive(true);
      else t.store.buildChanged();
      await flush();
      const call = t.fake.last();
      t.fake.finish(call, fp(build, 'A'));
      await flush();
      return call.req.Run;
    };
    const w = { StartSeconds: 1, EndSeconds: 2, Columns: 8 };
    const fight = { Kind: 'averaged' as const, Seed: 0, Ranged: '', Bound: '' as const };
    const first = await at('b1');
    await t.store.trace('A', fight, w);
    expect(await t.store.traceBaseline('A', w)).toBeUndefined();
    const second = await at('b2');
    expect(t.fake.cancelled, 'the baseline run stays').toEqual([]);
    await t.store.trace('A', fight, w);
    await t.store.traceBaseline('A', w);
    const third = await at('b3');
    expect(t.fake.cancelled, 'the run that is no longer the baseline goes').toEqual([first]);
    await t.store.trace('A', fight, w);
    expect(asked).toEqual([
      [first, undefined],
      [second, first],
      [first, undefined],
      [third, second]
    ]);
  });

  it("runs a finished ranking's estimated rows on request, and previews a row by its id with its label and kind", async () => {
    const t = setup();
    const simulated: api.RankSimulate[] = [];
    const previewed: result.PreviewRequest[] = [];
    const ranking = {
      Rows: [
        { ID: 'node:1', WhatIf: 'Twin', Estimate: false },
        { ID: 'node:2', WhatIf: 'Twin', Estimate: true }
      ]
    } as unknown as result.RankingPlain;
    Object.assign(t.fake.client, {
      rank: () => Promise.resolve({ Done: true, Ranking: ranking, Queued: 0, Simulated: 1 }),
      rankSimulate: (q: api.RankSimulate, on: (s: api.RankStepPlain) => void) => (
        simulated.push(q),
        on({ Done: false, Ranking: ranking, Queued: 1, Simulated: 1 }),
        Promise.resolve({ Done: true, Ranking: ranking, Queued: 0, Simulated: 2 })
      ),
      preview: (q: result.PreviewRequest) => (previewed.push(q), Promise.resolve({ WhatIf: 'Twin', Rows: [] }))
    });
    t.fake.boards.set('b1', board('b1', ['A']));
    t.store.setActive(true);
    await flush();
    t.fake.finish(t.fake.last(), fp('b1', 'A'));
    await flush();
    t.store.simulateRows(['node:2']);
    expect(simulated, 'nothing to run before a ranking').toEqual([]);
    t.store.rank('A');
    await flush();
    expect(t.view().ranking).toMatchObject({ running: false, live: true, ranking });
    const run = t.rows()[0].run!;
    t.store.simulateRows(['node:2']);
    await flush();
    t.store.simulateRows('all');
    await flush();
    expect(simulated).toEqual([
      { Run: run, IDs: ['node:2'], Everything: false },
      { Run: run, IDs: [], Everything: true }
    ]);
    expect(t.view().ranking).toMatchObject({ running: false, live: true, queued: 0 });

    t.store.preview('node:2');
    await flush();
    expect(previewed[0].WhatIf).toBe('node:2');
    expect(t.view().preview).toMatchObject({ whatIf: 'node:2', label: 'Twin', estimate: true, running: false });
  });

  it('keeps a run the worker refused as a failed result of its fingerprint, through the next build sync', async () => {
    const t = setup();
    t.fake.boards.set('b1', board('b1', ['A']));
    t.store.setActive(true);
    await flush();
    t.fake.last().reject(new Error('no fixture'));
    await flush();
    expect(t.rows()[0].state).toBe('failed');
    t.fake.boards.set('b1', board('b1', ['A', 'B']));
    t.store.buildChanged();
    await flush();
    expect(t.rows().map((r) => r.key)).toEqual(['A', 'B']);
    expect(t.rows()[0]).toMatchObject({ state: 'failed', reason: 'no fixture', dimmed: false });
  });
});
