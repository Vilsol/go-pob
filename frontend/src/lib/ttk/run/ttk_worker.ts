import '$lib/console_hook';
import * as Comlink from 'comlink';
import { useEngine } from '$lib/go/wasm_engine';
import { fetchWasm } from '$lib/activity/read_body';
import { initializeCrystalline, config, raw } from '$lib/types';
import { configureStorage } from '$lib/go/storage_config';
import { initializeStorage } from '$lib/go/storage_init';
import { TtkCore } from './core';

export type BootReport = { ms: number; fetchMs: number; bytes: number; memoryMB: number };

const silent = { phase: () => {}, bytes: () => {}, fetched: () => {} };

let memory: WebAssembly.Memory | undefined;

// its own wasm instance and game data, so a run never waits on the calculation worker or blocks an edit there
class TtkWorker extends TtkCore {
  async boot(url: string, fallback: string, gameData?: string): Promise<BootReport> {
    const start = performance.now();
    const wasm = await fetchWasm(url, fallback, 'the time-to-kill engine', silent);
    const fetchMs = performance.now() - start;
    await useEngine('go');
    const go = new Go();
    if (gameData) go.env = { POE_VERSION: gameData };
    const { instance } = await WebAssembly.instantiate(wasm, go.importObject);
    void go.run(instance);
    memory = (instance.exports.mem ?? instance.exports.memory) as WebAssembly.Memory;
    (globalThis as { __pobWasmMemory?: unknown }).__pobWasmMemory = memory;
    initializeCrystalline();
    config.InitLogging(false);
    await configureStorage();
    await initializeStorage(true);
    const data = await raw.InitializeAll(raw.GameDataVersion(), () => Promise.resolve());
    if (!data.ok) throw data.error;
    const report = { ms: performance.now() - start, fetchMs, bytes: wasm.byteLength, memoryMB: this.memoryMB() };
    (globalThis as { __pobTtkBoot?: BootReport }).__pobTtkBoot = report;
    return report;
  }

  memoryMB() {
    return (memory?.buffer.byteLength ?? 0) / 2 ** 20;
  }
}

Comlink.expose(new TtkWorker());

export type TtkWorkerType = TtkWorker;
