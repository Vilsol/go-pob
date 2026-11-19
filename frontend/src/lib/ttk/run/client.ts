import * as Comlink from 'comlink';
import { assets } from '$app/paths';
import type { api, enemy, result } from '$lib/types';
import { forwardWorkerLog, log } from '$lib/app_log';
import { WASM_FALLBACK, WASM_FILE } from '$lib/go/wasm_file';
import type { EncounterOp, RunUpdate, TtkCore } from './core';
import type { BootReport, TtkWorkerType } from './ttk_worker';
import TtkWorker from './ttk_worker?worker';

type Async<T> = Promise<Awaited<T>>;

// what the page asks of the time-to-kill worker; the store and the encounter editor take it, so tests hand them a fake
export type TtkClient = {
  setBuild(code: string): Async<api.BoardPlain>;
  run(saved: enemy.Encounter, req: result.RunRequest, onUpdate?: (u: RunUpdate) => void): Promise<RunUpdate>;
  cancel(run: string): Async<void>;
  trace(q: result.TraceQuery): Async<result.WindowPlain | undefined>;
  traceAgainst(q: result.TraceQuery, baseline: string): Async<result.WindowPlain | undefined>;
  seed(req: result.SeedRequest): Async<result.FightPlain | undefined>;
  hold(req: result.HoldRequest): Async<result.HoldPlain | undefined>;
  rank(req: result.RankRequest, onUpdate?: (s: api.RankStepPlain) => void): Promise<api.RankStepPlain>;
  cancelRank(run: string): Async<void>;
  rankSimulate(req: api.RankSimulate, onUpdate?: (s: api.RankStepPlain) => void): Promise<api.RankStepPlain>;
  preview(req: result.PreviewRequest): Async<result.BoardPreviewPlain | undefined>;
  stockEnemies(): Async<api.StockCataloguePlain>;
  monsterMods(): Async<api.ModCataloguePlain>;
  encounters(line: string): Async<enemy.Encounter[]>;
  edit(op: EncounterOp): Async<api.EditPlain>;
};

// a core in this process, for tests that boot the wasm themselves
export const localClient = (core: TtkCore): TtkClient => ({
  setBuild: (code) => Promise.resolve(core.setBuild(code)),
  run: (saved, req, onUpdate) => core.run(saved, req, onUpdate),
  cancel: (run) => Promise.resolve(core.cancel(run)),
  trace: (q) => Promise.resolve(core.trace(q)),
  traceAgainst: (q, baseline) => Promise.resolve(core.traceAgainst(q, baseline)),
  seed: (req) => Promise.resolve(core.seed(req)),
  hold: (req) => Promise.resolve(core.hold(req)),
  rank: (req, onUpdate) => core.rank(req, onUpdate),
  cancelRank: (run) => Promise.resolve(core.cancelRank(run)),
  rankSimulate: (req, onUpdate) => core.rankSimulate(req, onUpdate),
  preview: (req) => Promise.resolve(core.preview(req)),
  stockEnemies: () => Promise.resolve(core.stockEnemies()),
  monsterMods: () => Promise.resolve(core.monsterMods()),
  encounters: (line) => Promise.resolve(core.encounters(line)),
  edit: (op) => Promise.resolve(core.edit(op))
});

export const TTK_IDLE_MS = 5 * 60_000;

type Connection = { worker: Worker; remote: Comlink.Remote<TtkWorkerType>; ready: Promise<BootReport>; client: TtkClient };

let connection: Connection | undefined;
let idle: ReturnType<typeof setTimeout> | undefined;

const assetUrl = (path: string) => new URL(assets + path, location.href).href;

const connect = (): Connection => {
  const worker = new TtkWorker({ name: 'ttk' });
  forwardWorkerLog(worker);
  const remote = Comlink.wrap<TtkWorkerType>(worker);
  const ready = remote.boot(assetUrl(WASM_FILE), assetUrl(WASM_FALLBACK), (globalThis as { __pobGameData?: string }).__pobGameData);
  void ready.then(
    (r) =>
      log(
        'info',
        'ttk',
        `time-to-kill worker booted in ${Math.round(r.ms)} ms (download ${Math.round(r.fetchMs)} ms, ${Math.round(r.bytes / 2 ** 20)} MB of wasm, ${Math.round(r.memoryMB)} MB of memory)`
      ),
    () => {}
  );
  const after =
    <A extends unknown[], R>(f: (...a: A) => Promise<R>) =>
    async (...a: A): Promise<R> => {
      await ready;
      return f(...a);
    };
  const client: TtkClient = {
    setBuild: after((code) => remote.setBuild(code)),
    run: after((saved, req, onUpdate) => remote.run(saved, req, onUpdate && Comlink.proxy(onUpdate))),
    cancel: after((run) => remote.cancel(run)),
    trace: after((q) => remote.trace(q)),
    traceAgainst: after((q, baseline) => remote.traceAgainst(q, baseline)),
    seed: after((req) => remote.seed(req)),
    hold: after((req) => remote.hold(req)),
    rank: after((req, onUpdate) => remote.rank(req, onUpdate && Comlink.proxy(onUpdate))),
    cancelRank: after((run) => remote.cancelRank(run)),
    rankSimulate: after((req, onUpdate) => remote.rankSimulate(req, onUpdate && Comlink.proxy(onUpdate))),
    preview: after((req) => remote.preview(req)),
    stockEnemies: after(() => remote.stockEnemies()),
    monsterMods: after(() => remote.monsterMods()),
    encounters: after((line) => remote.encounters(line)),
    edit: after((op) => remote.edit(op))
  };
  return { worker, remote, ready, client };
};

// the page's one time-to-kill worker, started on first use; release lets it go once the page has been left a while
export const ttkClient = (): TtkClient => {
  clearTimeout(idle);
  idle = undefined;
  connection ??= connect();
  return connection.client;
};

export const ttkBoot = () => connection?.ready;

export const releaseTtk = () => {
  clearTimeout(idle);
  idle = setTimeout(() => {
    connection?.worker.terminate();
    connection = undefined;
  }, TTK_IDLE_MS);
};

export const ttkMemoryMB = () => connection?.remote.memoryMB();
