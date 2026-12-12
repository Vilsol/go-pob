// @vitest-environment jsdom

import { describe, expect, it, beforeAll, afterEach, vi } from 'vitest';
import { render, fireEvent, cleanup } from '@testing-library/svelte';
import { readFile } from 'node:fs/promises';
import { existsSync } from 'node:fs';
import { resolve } from 'node:path';
import type { Poe2Calc } from '$lib/go/sync_worker2';
import type { Tree2 } from '$lib/components/skill-tree/scene2';

afterEach(cleanup);
afterEach(() => vi.restoreAllMocks());

if (!HTMLDialogElement.prototype.showModal) {
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  HTMLDialogElement.prototype.close = function () {
    this.open = false;
  };
}

const pageErrors: string[] = [];
beforeAll(() => {
  window.addEventListener('error', (e) => pageErrors.push(e.error ? String(e.error) : e.message));
});
afterEach(() => {
  const seen = pageErrors.splice(0, pageErrors.length);
  expect(seen, 'the mounted page threw').toEqual([]);
});

const WASM2 = resolve(process.cwd(), 'static/go-pob2.wasm');
const FIXTURES = resolve(process.cwd(), '../wasm2/exposition/testdata');

const { worker2Instance } = await import('$lib/go/sync_worker2');
const poe2Worker = vi.fn(() => Promise.resolve(worker2Instance));
vi.mock('$lib/go/worker2', () => ({ poe2Worker }));
// the PoE2 worker caches game data through zenfs, which the harness stubs; a Map stands in for the calls it makes
vi.mock('@zenfs/core', () => {
  const files = new Map<string, Uint8Array>();
  return {
    configure: () => Promise.resolve(undefined),
    fs: {
      promises: {
        exists: (path: string) => Promise.resolve(files.has(path)),
        readFile: (path: string) => (files.has(path) ? Promise.resolve(files.get(path)!) : Promise.reject(new Error(`ENOENT: ${path}`))),
        writeFile: (path: string, value: Uint8Array) => {
          files.set(path, new Uint8Array(value));
          return Promise.resolve();
        },
        readdir: (dir: string) => Promise.resolve([...files.keys()].filter((k) => k.startsWith(`${dir}/`)).map((k) => k.slice(dir.length + 1))),
        rm: (path: string) => {
          for (const k of [...files.keys()]) if (k === path || k.startsWith(`${path}/`)) files.delete(k);
          return Promise.resolve();
        }
      }
    }
  };
});
// the PoE1 worker is not part of a PoE2 build's page
vi.mock('$lib/go/worker', () => ({ syncWrap: undefined, syncWorker: undefined }));
// jsdom has no WebGL; the tree page only needs a renderer to hand its state to
// jsdom has no WebGL; the mock keeps the tree each renderer was made for, which is the tree the page draws
const drawn: Tree2[] = [];
vi.mock('$lib/components/skill-tree/gl_renderer2', () => ({
  createTree2Renderer: (_canvas: unknown, scene: { tree: Tree2 }) => {
    drawn.push(scene.tree);
    return { kind: 'canvas', setView: () => {}, setState: () => {}, destroy: () => {} };
  }
}));

const { poe2Build } = await import('$lib/global');
const AppTree2 = (await import('./AppTree2.svelte')).default;
const { tinyTree } = await import('$lib/components/skill-tree/tree2_fixture');

const fixture = (name: string) => readFile(resolve(FIXTURES, name), 'utf8');

beforeAll(async () => {
  if (!existsSync(WASM2)) throw new Error(`REFUSING: the PoE2 wasm module is missing — run \`mise run build-go2\`\n  missing: ${WASM2}`);
  // Go's fetch passes jsdom's AbortSignal, which node's fetch refuses, and reads a streamed body as
  // node's Uint8Array, which is not jsdom's; a whole-body response avoids both
  const nodeFetch = globalThis.fetch;
  vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
    const res = await nodeFetch(input, { ...init, signal: undefined });
    const body = await res.arrayBuffer();
    return {
      ok: res.ok,
      status: res.status,
      statusText: res.statusText,
      headers: res.headers,
      url: res.url,
      redirected: res.redirected,
      body: undefined,
      arrayBuffer: () => Promise.resolve(body)
    };
  });
  const wasm = await readFile(WASM2);
  // a typed array: jsdom's ArrayBuffer is another realm's, which boot's instanceof check would refuse
  await worker2Instance.boot(new Uint8Array(wasm) as unknown as ArrayBuffer);
}, 120_000);

// TreeTab.lua:163-181, 565, 588-626, PassiveSpec.lua:45-47 (PoB-PoE2): a spec is drawn on the tree it was saved with, and
// a spec on an older tree offers Convert to the latest
describe("the PoE2 tree page on a spec's own tree version", () => {
  beforeAll(() => {
    globalThis.ResizeObserver ??= class {
      observe() {}
      unobserve() {}
      disconnect() {}
    };
  });

  const versions = {
    options: [
      { value: '0_4', label: '0_4' },
      { value: '0_5', label: '0_5' }
    ],
    latest: '0_5'
  };
  const treeOf = (version: string): Tree2 => {
    const t = tinyTree();
    t.nodes[0] = { ...t.nodes[0], name: `only on ${version}` };
    return { ...t, version, artBase: `https://data.pob.gg/data/${version.replace('_', '.')}` };
  };

  it('a spec on an older tree is drawn on that tree and converts on request', async () => {
    const opened = await worker2Instance.Open(await fixture('sorceress_spark.xml'));
    const older = { ...opened, treeSpecs: { ...opened.treeSpecs!, version: '0_4' } } as Poe2Calc;
    vi.spyOn(worker2Instance, 'TreeVersionOptions').mockReturnValue(versions);
    const treeData = vi.spyOn(worker2Instance, 'TreeData').mockImplementation((v) => Promise.resolve(treeOf(v ?? '')));
    const convert = vi.spyOn(worker2Instance, 'ConvertTreeSpec').mockResolvedValue({ msg: '', calc: opened });
    drawn.length = 0;
    poe2Build.set(older);
    const page = render(AppTree2);
    await vi.waitFor(() => page.getByRole('img', { name: 'Passive skill tree' }), { timeout: 60_000 });
    expect(treeData).toHaveBeenCalledWith('0_4');
    await vi.waitFor(() => expect(drawn.at(-1)?.version).toBe('0_4'));
    expect(drawn.at(-1)?.nodes[0].name).toBe('only on 0_4');
    expect((page.getByRole('combobox', { name: 'Version' }) as HTMLSelectElement).value).toBe('0_4');
    const offer = page.getByRole('status', { name: 'Convert older tree' });
    expect(offer.textContent).toContain('This is an older tree version');

    await fireEvent.click(page.getByRole('button', { name: 'Convert to 0_5' }));
    expect(convert).toHaveBeenCalledWith('0_5', false);
    await vi.waitFor(() => expect(drawn.at(-1)?.version).toBe('0_5'), { timeout: 10_000 });
    expect(treeData).toHaveBeenCalledWith('0_5');
    expect(page.queryByRole('status', { name: 'Convert older tree' })).toBeNull();
  }, 120_000);

  it('a spec on the latest tree offers no Convert, and with one tree version the selector stays as it was', async () => {
    const opened = await worker2Instance.Open(await fixture('sorceress_spark.xml'));
    expect(opened.treeSpecs?.version).toBe('0_5');
    vi.spyOn(worker2Instance, 'TreeVersionOptions').mockReturnValue({ options: [{ value: '0_5', label: '0_5' }], latest: '0_5' });
    const treeData = vi.spyOn(worker2Instance, 'TreeData').mockImplementation((v) => Promise.resolve(treeOf(v ?? '')));
    poe2Build.set(opened);
    const page = render(AppTree2);
    await vi.waitFor(() => page.getByRole('img', { name: 'Passive skill tree' }), { timeout: 60_000 });
    expect(treeData.mock.calls).toEqual([['0_5']]);
    expect(page.queryByRole('status', { name: 'Convert older tree' })).toBeNull();
    const select = page.getByRole('combobox', { name: 'Version' }) as HTMLSelectElement;
    expect([...select.options].map((o) => o.value)).toEqual(['0_5']);
    expect(select.disabled).toBe(true);
  }, 120_000);
});
