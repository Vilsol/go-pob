import { writable, type Readable } from 'svelte/store';
import type { api, enemy, result } from '$lib/types';
import type { UndoView } from '$lib/go/undo';
import { startJob as activityJob, type JobHandle } from '$lib/activity/jobs';
import type { TtkClient } from './client';
import type { RunUpdate } from './core';
import { baselineLabel, changeOf, statusCounts, statusSentence, stepsBetween, undoPosition, type Change, type StatusCounts, type UndoPosition } from './change';

// a result's key: the build state without its encounters, the encounter, the data and the engine (section 7.11)
export const fingerprintKey = (f: result.FingerprintPlain) => [f.Build, f.Encounter, f.Enemy, f.Data, f.Engine].join('|');

// the same encounter at any build state: what a baseline is matched on
export const encounterKey = (f: result.FingerprintPlain) => [f.Encounter, f.Enemy, f.Data, f.Engine].join('|');

// the five phases of a run, as the activity indicator names them
export const PHASE_LABELS: Record<result.Phase, string> = {
  averaged: 'Averaged run',
  sampled: 'Sampled fights',
  split: 'Cause split',
  ranged: 'Ranged inputs',
  holds: 'If this were gone'
};

export type RowState = 'fresh' | 'running' | 'queued' | 'stale' | 'failed' | 'not-killed' | 'idle';

export type BoardRow = {
  // the encounter's name, unique in its list; '' for the unsaved row
  key: string;
  index: number;
  saved: boolean;
  encounter: enemy.Encounter;
  request: result.Encounter;
  summary: result.EncounterSummaryPlain;
  fingerprint: result.FingerprintPlain;
  seed: number;
  state: RowState;
  phase?: result.Phase;
  progress?: result.ProgressPlain;
  // the result shown: this fingerprint's, or the last one, dimmed, until the new one lands
  result?: result.ResultPlain;
  current?: result.SummaryPlain;
  dimmed: boolean;
  reason?: string;
  baseline?: result.SummaryPlain;
  change?: Change;
  // the run behind the result shown; its traces, seeds and holds are asked of it
  run?: string;
};

// a ranking for one board row, started and stopped from the Ranking tab; live while the worker keeps it, so its
// estimated rows can still be run on the timeline
export type RankingView = { key: string; running: boolean; ranking?: result.RankingPlain; error?: string; queued?: number; live?: boolean };
// one ranked what-if run against every saved encounter ("Preview on board"), by the row's id; estimate says the
// ranking's own figure for it was an estimate, while the preview is a run
export type PreviewView = { whatIf: string; label: string; estimate: boolean; running: boolean; preview?: result.BoardPreviewPlain; error?: string };

export type Baseline = { build: string; label: string; pinned: boolean };

export type TtkView = {
  active: boolean;
  autoRun: boolean;
  selected?: string;
  build?: string;
  configSet: number;
  configSetTitle: string;
  sets: api.ConfigSetEncountersPlain[];
  rows: BoardRow[];
  // undefined: "no earlier run to compare"
  baseline?: Baseline;
  status?: StatusCounts & { sentence: string };
  // the build states with a settled result, newest first, for picking a baseline
  choices: { build: string; label: string }[];
  error?: string;
  ranking?: RankingView;
  preview?: PreviewView;
};

export type WindowAsk = { StartSeconds: number; EndSeconds: number; Columns: number };

export type KeyValue = { getItem(key: string): string | null; setItem(key: string, value: string): void; removeItem(key: string): void };

export type StoreDeps = {
  client: () => TtkClient | Promise<TtkClient>;
  // the open build as an import code; undefined with no build open
  exportBuild: () => Promise<string | undefined> | undefined;
  history: () => Promise<UndoView | undefined> | undefined;
  // names the open build for the pinned baseline in browser storage
  buildId: () => string | undefined;
  storage?: () => KeyValue | undefined;
  startJob?: typeof activityJob;
  debounceMs?: number;
  samples?: number;
  capSeconds?: number;
  columns?: number;
};

type Cached = { result: result.ResultPlain; summary?: result.SummaryPlain; full: boolean; run?: string };
type Settled = { build: string; position?: UndoPosition; seq: number; summaries: Map<string, result.SummaryPlain> };
type Pinned = { build: string; label: string; summaries: Record<string, result.SummaryPlain> };
type Running = { key: string; run: string; fingerprint: string; job: JobHandle; full: boolean; phase?: result.Phase };

export const SETUP_DEBOUNCE_MS = 600;
export const CACHE_SIZE = 64;
const AUTO_RUN_KEY = 'ttk:autoRun';
export const pinKey = (build: string) => `ttk:baseline:${build}`;

const failedOrNot = (r: result.ResultPlain | undefined): RowState | undefined =>
  r?.Status.Outcome === 'failed' ? 'failed' : r?.Status.Outcome === 'not-killed' ? 'not-killed' : undefined;

// the run store of section 7.11: fingerprints, staleness, the queue, phases, cancel, the cache and the baseline
export class RunStore {
  private readonly out = writable<TtkView>({ active: false, autoRun: true, configSet: 1, configSetTitle: 'Default', sets: [], rows: [], choices: [] });
  readonly view: Readable<TtkView> = { subscribe: this.out.subscribe };

  private active = false;
  private autoRun = true;
  private selected?: string;
  private board?: api.BoardPlain;
  private rows: BoardRow[] = [];
  private buildFp?: string;
  private history?: UndoView;
  private error?: string;

  private cache = new Map<string, Cached>();
  private settled = new Map<string, Settled>();
  private settleSeq = 0;
  private picked?: string;
  private pinned?: Pinned;

  private queue: string[] = [];
  private running?: Running;
  // each row's finished runs by build: the current one, and the baseline's while it is the baseline, so a window can
  // carry the baseline's ghosts
  private kept = new Map<string, Map<string, string>>();
  private timers = new Map<string, ReturnType<typeof setTimeout>>();
  private runSeq = 0;

  private syncing?: Promise<void>;
  private again = false;
  private dirty = true;
  private arriving = false;
  private ranking?: RankingView;
  private rankSeq = 0;
  private previewing?: PreviewView;
  // rows shown below a map index's table: they get the full run a selected row gets
  private shown = new Set<string>();

  constructor(private readonly deps: StoreDeps) {
    this.autoRun = this.read(AUTO_RUN_KEY) !== 'false';
    this.emit();
  }

  private store(): KeyValue | undefined {
    try {
      return this.deps.storage?.();
    } catch {
      return undefined;
    }
  }

  private read(key: string): string | null {
    try {
      return this.store()?.getItem(key) ?? null;
    } catch {
      return null;
    }
  }

  private write(key: string, value: string | undefined) {
    try {
      const s = this.store();
      if (value === undefined) s?.removeItem(key);
      else s?.setItem(key, value);
    } catch {
      // storage refused (private window, quota): the pin lasts for this session only
    }
  }

  // the page opened (true) or another page did (false); nothing runs while another page is open
  setActive(on: boolean) {
    if (on === this.active) return;
    this.active = on;
    if (!on) {
      this.cancelAll();
      this.emit();
      return;
    }
    this.arriving = true;
    void this.sync();
  }

  // any build edit; while another page is open it only marks the results stale for the return
  buildChanged() {
    this.dirty = true;
    if (this.active) void this.sync();
  }

  // another build opened: its baselines are its own
  buildOpened() {
    this.settled.clear();
    this.picked = undefined;
    this.pinned = this.loadPin();
    this.buildChanged();
  }

  select(key: string) {
    this.selected = key;
    const row = this.rows.find((r) => r.key === key);
    if (row && this.active && this.needsRun(row, true) && !this.runningInFull(key)) {
      this.queue = [key, ...this.queue.filter((k) => k !== key)];
      this.pump();
    }
    this.emit();
  }

  // a map line's encounter shown below the map's table, run in full like a selected row, without selecting it
  show(key: string) {
    this.shown.add(key);
    const row = this.rows.find((r) => r.key === key);
    if (row && this.active && this.needsRun(row, true) && !this.runningInFull(key)) {
      this.queue = [key, ...this.queue.filter((k) => k !== key)];
      this.pump();
    }
    this.emit();
  }

  setAutoRun(on: boolean) {
    this.autoRun = on;
    this.write(AUTO_RUN_KEY, on ? undefined : 'false');
    if (on && this.active) this.queueAll();
    this.emit();
  }

  runAll() {
    if (this.active) this.queueAll();
    this.emit();
  }

  run(key: string) {
    if (!this.active) return;
    this.queue = [key, ...this.queue.filter((k) => k !== key)];
    this.pump();
    this.emit();
  }

  // a baseline from the build states with a settled result; undefined goes back to the default
  pick(build: string | undefined) {
    this.picked = build;
    this.emit();
  }

  pin() {
    const base = this.baseline();
    const id = this.deps.buildId();
    if (!base) return;
    const s = this.settled.get(base.build);
    const summaries = s ? Object.fromEntries(s.summaries) : (this.pinned?.summaries ?? {});
    this.pinned = { build: base.build, label: base.label, summaries };
    if (id) this.write(pinKey(id), JSON.stringify(this.pinned));
    this.emit();
  }

  unpin() {
    this.pinned = undefined;
    const id = this.deps.buildId();
    if (id) this.write(pinKey(id), undefined);
    this.emit();
  }

  resultOf(key: string): result.ResultPlain | undefined {
    return this.rows.find((r) => r.key === key)?.result;
  }

  private runOf(key: string) {
    return this.rows.find((r) => r.key === key)?.run;
  }

  // a row's run at build is kept until a newer one of the same build replaces it, or the build is neither the
  // newest one run nor the baseline's
  private keep(key: string, build: string, run: string) {
    const runs = this.kept.get(key) ?? new Map<string, string>();
    this.kept.set(key, runs);
    const replaced = runs.get(build);
    if (replaced && replaced !== run) this.cancelRun(replaced);
    runs.delete(build);
    runs.set(build, run);
    const base = this.baseline()?.build;
    for (const [b, id] of runs) {
      if (b === build || b === base) continue;
      runs.delete(b);
      this.cancelRun(id);
    }
  }

  // the baseline's run of a row, while the worker keeps it
  private baselineRunOf(key: string): string | undefined {
    const base = this.baseline()?.build;
    const run = base === undefined ? undefined : this.kept.get(key)?.get(base);
    return run !== this.runOf(key) ? run : undefined;
  }

  // a window of one fight of a row's run, at the plot's width, with the baseline run's ghosts when the worker keeps
  // it; undefined when the run is gone
  async trace(key: string, fight: Omit<result.FightRef, 'Run'>, w: WindowAsk): Promise<result.WindowPlain | undefined> {
    const run = this.runOf(key);
    if (!run) return undefined;
    const q = { Fight: { ...fight, Run: run }, ...w };
    const base = this.baselineRunOf(key);
    const c = await this.deps.client();
    return base ? c.traceAgainst(q, base) : c.trace(q);
  }

  // the same window of the baseline run's averaged fight, for the bars' ghosts in a brushed window
  async traceBaseline(key: string, w: WindowAsk): Promise<result.WindowPlain | undefined> {
    const base = this.baselineRunOf(key);
    if (!base) return undefined;
    return (await this.deps.client()).trace({ Fight: { Run: base, Kind: 'averaged', Seed: 0, Ranged: '', Bound: '' }, ...w });
  }

  // one sampled fight of a row's run, re-run from its seed
  async seed(key: string, seed: number, columns: number): Promise<result.FightPlain | undefined> {
    const run = this.runOf(key);
    if (!run) return undefined;
    return (await this.deps.client()).seed({ Run: run, Seed: seed, Columns: columns });
  }

  // "if this were gone": a re-run of a row's averaged fight with one cause held at its Config value
  async hold(key: string, cause: string): Promise<result.HoldPlain | undefined> {
    const run = this.runOf(key);
    if (!run) return undefined;
    return (await this.deps.client()).hold({ Run: run, Cause: cause });
  }

  // the setup's pickers: the stock enemies and the monster mods the engine knows
  async catalogues(): Promise<{ stock: api.StockCataloguePlain; mods: api.ModCataloguePlain }> {
    const c = await this.deps.client();
    const [stock, mods] = await Promise.all([c.stockEnemies(), c.monsterMods()]);
    return { stock, mods };
  }

  // the Ranking tab's start: one ranking at a time, for the selected row's run
  rank(key: string) {
    const run = this.runOf(key);
    if (!run || this.ranking?.running) return;
    const token = ++this.rankSeq;
    this.ranking = { key, running: true };
    this.emit();
    this.stepRanking(token, (c, on) => c.rank({ Run: run, Categories: [] }, on));
  }

  // estimated rows of a finished ranking run on the timeline: the ones named by id, or every one
  simulateRows(ids: string[] | 'all') {
    const r = this.ranking;
    const run = r && this.runOf(r.key);
    if (!r?.live || r.running || !run) return;
    const token = ++this.rankSeq;
    this.ranking = { ...r, running: true, error: undefined };
    this.emit();
    const req: api.RankSimulate = ids === 'all' ? { Run: run, IDs: [], Everything: true } : { Run: run, IDs: ids, Everything: false };
    this.stepRanking(token, (c, on) => c.rankSimulate(req, on));
  }

  private stepRanking(token: number, go: (c: TtkClient, on: (s: api.RankStepPlain) => void) => Promise<api.RankStepPlain>) {
    const set = (patch: Partial<RankingView>) => {
      if (token !== this.rankSeq || !this.ranking) return;
      this.ranking = { ...this.ranking, ...patch };
      this.emit();
    };
    Promise.resolve(this.deps.client())
      .then((c) => go(c, (step) => step.Ranking && set({ ranking: step.Ranking, queued: step.Queued })))
      .then(
        (step) => set({ running: false, live: !!step.Ranking, queued: 0, ...(step.Ranking ? { ranking: step.Ranking } : {}) }),
        (e: unknown) => set({ running: false, live: false, error: e instanceof Error ? e.message : String(e) })
      );
  }

  stopRank() {
    const r = this.ranking;
    if (!r?.running) return;
    const run = this.runOf(r.key);
    this.rankSeq++;
    this.ranking = { ...r, running: false, live: false };
    if (run)
      void Promise.resolve(this.deps.client()).then(
        (c) => c.cancelRank(run),
        () => {}
      );
    this.emit();
  }

  // "Preview on board": one ranked what-if against every saved encounter, by its row's id
  preview(whatIf: string) {
    const row = this.ranking?.ranking?.Rows?.find((x) => (x.ID || x.WhatIf) === whatIf);
    const p: PreviewView = { whatIf, label: row?.WhatIf ?? whatIf, estimate: !!row?.Estimate, running: true };
    this.previewing = p;
    this.emit();
    const names = this.rows.filter((r) => r.saved).map((r) => r.encounter.Name);
    Promise.resolve(this.deps.client())
      .then((c) => c.preview({ WhatIf: whatIf, Encounters: names }))
      .then(
        (preview) => this.previewDone(p, { preview }),
        (e: unknown) => this.previewDone(p, { error: e instanceof Error ? e.message : String(e) })
      );
  }

  private previewDone(p: PreviewView, patch: Partial<PreviewView>) {
    if (this.previewing !== p) return;
    this.previewing = { ...p, ...patch, running: false };
    this.emit();
  }

  private loadPin(): Pinned | undefined {
    const id = this.deps.buildId();
    const text = id ? this.read(pinKey(id)) : null;
    if (!text) return undefined;
    try {
      const p = JSON.parse(text) as Pinned;
      return typeof p.build === 'string' && typeof p.label === 'string' && typeof p.summaries === 'object' ? p : undefined;
    } catch {
      return undefined;
    }
  }

  private sync(): Promise<void> {
    if (this.syncing) {
      this.again = true;
      return this.syncing;
    }
    this.syncing = (async () => {
      do {
        this.again = false;
        await this.syncOnce();
      } while (this.again && this.active);
    })().finally(() => {
      this.syncing = undefined;
    });
    return this.syncing;
  }

  private async syncOnce() {
    try {
      if (this.pinned === undefined && this.dirty) this.pinned = this.loadPin();
      this.dirty = false;
      const code = await this.deps.exportBuild();
      if (!code) {
        this.cancelAll();
        this.board = undefined;
        this.rows = [];
        this.buildFp = undefined;
        this.emit();
        return;
      }
      const client = await this.deps.client();
      const [board, history] = await Promise.all([client.setBuild(code), this.deps.history()]);
      this.history = history;
      this.error = undefined;
      this.apply(board);
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      this.emit();
    }
  }

  private apply(board: api.BoardPlain) {
    const buildChanged = this.buildFp !== undefined && board.Build !== this.buildFp;
    const arriving = this.arriving || this.buildFp === undefined;
    this.arriving = false;
    const before = new Map(this.rows.map((r) => [r.key, r]));
    this.board = board;
    this.buildFp = board.Build;
    if (buildChanged) this.cancelAll();

    const edited: string[] = [];
    this.rows = (board.Rows ?? []).map((b, index): BoardRow => {
      const key = b.Saved ? b.Encounter.Name : '';
      const prev = before.get(key);
      const fp = fingerprintKey(b.Fingerprint);
      if (!buildChanged && !arriving && (!prev || fingerprintKey(prev.fingerprint) !== fp)) edited.push(key);
      const cached = this.cache.get(fp);
      return {
        key,
        index,
        saved: b.Saved,
        encounter: b.Encounter,
        request: b.Request,
        summary: b.Summary,
        fingerprint: b.Fingerprint,
        seed: b.Seed,
        state: 'idle',
        result: cached?.result ?? prev?.result,
        current: cached ? cached.summary : prev?.current,
        run: cached ? cached.run : prev?.run,
        dimmed: false
      };
    });

    const run = this.running;
    if (run) {
      const row = this.rows.find((r) => r.key === run.key);
      if (!row || fingerprintKey(row.fingerprint) !== run.fingerprint) this.cancelRunning();
    }
    if (this.selected === undefined || !this.rows.some((r) => r.key === this.selected)) this.selected = this.rows[0]?.key;

    if (this.active) {
      for (const key of edited) this.debounce(key);
      if (arriving || buildChanged) this.queueArrival(edited);
    }
    this.emit();
    this.pump();
  }

  private needsRun(row: BoardRow, full: boolean) {
    const cached = this.cache.get(fingerprintKey(row.fingerprint));
    return !cached || (full && !cached.full && !failedOrNot(cached.result));
  }

  private full(key: string) {
    return key === this.selected || this.shown.has(key);
  }

  private wanted(row: BoardRow) {
    return this.needsRun(row, this.full(row.key));
  }

  // on arrival and after a build edit: the selected encounter first, then the rest in board order when auto-run is on
  private queueArrival(skip: string[] = []) {
    const order = [...this.rows.filter((r) => r.key === this.selected), ...this.rows.filter((r) => r.key !== this.selected)];
    const take = this.autoRun ? order : order.slice(0, 1);
    this.queue = take.filter((r) => !skip.includes(r.key) && this.wanted(r)).map((r) => r.key);
  }

  private queueAll() {
    const keep = new Set(this.queue);
    const order = [...this.rows.filter((r) => r.key === this.selected), ...this.rows.filter((r) => r.key !== this.selected)];
    for (const r of order) if (!keep.has(r.key) && this.wanted(r) && !this.timers.has(r.key)) this.queue.push(r.key);
    this.pump();
  }

  // a setup edit re-runs that one encounter once its edits have stopped for the debounce
  private debounce(key: string) {
    clearTimeout(this.timers.get(key));
    this.queue = this.queue.filter((k) => k !== key);
    this.timers.set(
      key,
      setTimeout(() => {
        this.timers.delete(key);
        if (!this.active) return;
        this.queue = [key, ...this.queue.filter((k) => k !== key)];
        this.pump();
        this.emit();
      }, this.deps.debounceMs ?? SETUP_DEBOUNCE_MS)
    );
  }

  private cancelRunning() {
    const run = this.running;
    if (!run) return;
    this.running = undefined;
    run.job.end('cancelled');
    this.cancelRun(run.run);
  }

  // the worker forgets a cancelled run: a result still shown from it keeps no run to ask windows, seeds or holds of
  private cancelRun(id: string) {
    for (const r of this.rows) if (r.run === id) r.run = undefined;
    for (const c of this.cache.values()) if (c.run === id) c.run = undefined;
    void Promise.resolve(this.deps.client())
      .then((c) => c.cancel(id))
      .catch(() => {});
  }

  // any build edit, and leaving the page, cancels queued and running work
  private cancelAll() {
    this.queue = [];
    for (const t of this.timers.values()) clearTimeout(t);
    this.timers.clear();
    this.cancelRunning();
  }

  private pump() {
    if (!this.active || this.running) return;
    while (this.queue.length) {
      const key = this.queue.shift()!;
      const row = this.rows.find((r) => r.key === key);
      if (row && this.wanted(row)) {
        this.start(row);
        return;
      }
    }
  }

  // a row already running in full needs no second run; queued behind itself it would show queued once it lands
  private runningInFull(key: string) {
    return this.running?.key === key && this.running.full;
  }

  private start(row: BoardRow) {
    // a run started before its setup edit's debounce ends is that edit's run: the timer would queue it again behind itself
    clearTimeout(this.timers.get(row.key));
    this.timers.delete(row.key);
    const full = this.full(row.key);
    const run = `ttk-${++this.runSeq}`;
    const job = (this.deps.startJob ?? activityJob)('ttk', `TTK / TTL: ${row.encounter.Name}`).phase(PHASE_LABELS.averaged);
    this.running = { key: row.key, run, fingerprint: fingerprintKey(row.fingerprint), job, full, phase: 'averaged' };
    const req: result.RunRequest = {
      Run: run,
      Encounter: row.request,
      Mode: full ? 'full' : 'averaged',
      Seed: row.seed,
      Samples: this.deps.samples ?? 200,
      CapSeconds: this.deps.capSeconds ?? 600,
      Columns: this.deps.columns ?? 512
    };
    this.emit();
    Promise.resolve(this.deps.client())
      .then((c) => c.run(row.encounter, req, (u) => this.update(u)))
      .then(
        (u) => this.finish(u),
        (e: unknown) => this.fail(run, e)
      );
  }

  private update(u: RunUpdate) {
    const run = this.running;
    if (!run || run.run !== u.run) return;
    const row = this.rows.find((r) => r.key === run.key);
    if (!row) return;
    row.progress = u.progress;
    if (u.progress.Phase !== run.phase) {
      run.phase = u.progress.Phase;
      run.job.phase(PHASE_LABELS[u.progress.Phase] ?? u.progress.Phase);
    }
    if (u.progress.SamplesTotal > 0 && u.progress.Phase === 'sampled') run.job.progress(u.progress.SamplesDone, u.progress.SamplesTotal);
    if (u.result) {
      row.result = u.result;
      row.current = u.summary;
      row.run = u.run;
    }
    this.emit();
  }

  private finish(u: RunUpdate) {
    const run = this.running;
    if (!run || run.run !== u.run) return;
    this.running = undefined;
    if (u.cancelled || !u.result) {
      run.job.end('cancelled');
      this.emit();
      this.pump();
      return;
    }
    const outcome = u.result.Status.Outcome;
    this.remember(run.fingerprint, { result: u.result, summary: u.summary, full: run.full, run: run.run });
    if (u.summary && outcome !== 'failed' && outcome !== 'cancelled') this.settle(u.result.Fingerprint, u.summary);
    this.keep(run.key, u.result.Fingerprint.Build, run.run);
    run.job.end(outcome === 'failed' ? 'error' : 'ok', outcome === 'failed' ? u.result.Status.Reason : undefined);
    const row = this.rows.find((r) => r.key === run.key && fingerprintKey(r.fingerprint) === run.fingerprint);
    if (row) {
      row.result = u.result;
      row.current = u.summary;
      row.run = run.run;
    }
    this.emit();
    this.pump();
  }

  private fail(runId: string, e: unknown) {
    const run = this.running;
    if (!run || run.run !== runId) return;
    this.running = undefined;
    const reason = e instanceof Error ? e.message : String(e);
    const fingerprint = this.rows.find((r) => r.key === run.key && fingerprintKey(r.fingerprint) === run.fingerprint)?.fingerprint;
    const failed = { Schema: 0, Fingerprint: fingerprint, Status: { Outcome: 'failed', Reason: reason, CapSeconds: 0 } } as unknown as result.ResultPlain;
    this.remember(run.fingerprint, { result: failed, full: true });
    run.job.end('error', reason);
    this.emit();
    this.pump();
  }

  private remember(fp: string, c: Cached) {
    this.cache.delete(fp);
    this.cache.set(fp, c);
    while (this.cache.size > CACHE_SIZE) this.cache.delete(this.cache.keys().next().value!);
  }

  private settle(f: result.FingerprintPlain, summary: result.SummaryPlain) {
    let s = this.settled.get(f.Build);
    if (!s) {
      s = { build: f.Build, position: f.Build === this.buildFp ? undoPosition(this.history) : undefined, seq: 0, summaries: new Map() };
      this.settled.set(f.Build, s);
    }
    s.seq = ++this.settleSeq;
    s.summaries.set(encounterKey(f), summary);
  }

  private label(build: string) {
    const s = this.settled.get(build);
    return baselineLabel(s?.position === undefined ? undefined : stepsBetween(this.history, s.position));
  }

  // the pinned one, the picked one, or the last settled result at a different build state
  private baseline(): (Baseline & { summaries: (key: string) => result.SummaryPlain | undefined }) | undefined {
    if (this.pinned) {
      const p = this.pinned;
      return { build: p.build, label: p.label, pinned: true, summaries: (k) => p.summaries[k] };
    }
    const pick = this.picked ? this.settled.get(this.picked) : undefined;
    const others = [...this.settled.values()].filter((s) => s.build !== this.buildFp).sort((a, b) => b.seq - a.seq);
    const s = pick ?? others[0];
    if (!s) return undefined;
    return { build: s.build, label: this.label(s.build), pinned: false, summaries: (k) => s.summaries.get(k) };
  }

  private stateOf(row: BoardRow): RowState {
    if (this.running?.key === row.key) return 'running';
    if (this.queue.includes(row.key) || this.timers.has(row.key)) return 'queued';
    const cached = this.cache.get(fingerprintKey(row.fingerprint));
    if (cached) return failedOrNot(cached.result) ?? 'fresh';
    return row.result ? 'stale' : 'idle';
  }

  private emit() {
    const base = this.baseline();
    const rows = this.rows.map((r): BoardRow => {
      const fp = fingerprintKey(r.fingerprint);
      const cached = this.cache.get(fp);
      const state = this.stateOf(r);
      const baseline = base?.build === r.fingerprint.Build ? undefined : base?.summaries(encounterKey(r.fingerprint));
      const fresh = r.result !== undefined && fingerprintKey(r.result.Fingerprint) === fp;
      return {
        ...r,
        state,
        dimmed: r.result !== undefined && !fresh,
        reason: cached?.result.Status.Outcome === 'failed' ? cached.result.Status.Reason : undefined,
        baseline,
        change: fresh ? changeOf(r.current, baseline) : undefined
      };
    });
    const counts = base ? statusCounts(rows.map((r) => ({ name: r.encounter.Name, change: r.change }))) : undefined;
    const b = this.board;
    this.out.set({
      active: this.active,
      autoRun: this.autoRun,
      selected: this.selected,
      build: this.buildFp,
      configSet: b?.ConfigSet ?? 1,
      configSetTitle: b?.ConfigSetTitle ?? 'Default',
      sets: [...(b?.Sets ?? [])],
      rows,
      baseline: base && { build: base.build, label: base.label, pinned: base.pinned },
      status: counts && base ? { ...counts, sentence: statusSentence(base.label, counts) } : undefined,
      choices: [...this.settled.values()]
        .filter((s) => s.build !== this.buildFp)
        .sort((a, c) => c.seq - a.seq)
        .map((s) => ({ build: s.build, label: this.label(s.build) })),
      error: this.error ?? (b?.Error || undefined),
      ranking: this.ranking,
      preview: this.previewing
    });
  }
}
