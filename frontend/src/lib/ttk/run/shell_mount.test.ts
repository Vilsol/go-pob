// @vitest-environment jsdom

import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { cleanup, render } from '@testing-library/svelte';
import { readFile } from 'node:fs/promises';
import type { api, result } from '$lib/types';
import type { TtkClient } from './client';
import type { RunUpdate } from './core';
import type { EncounterEditor } from './encounters';

vi.mock('$lib/go/worker', () => ({ syncWrap: undefined, syncWorker: undefined }));

const { RunStore } = await import('./store');
const AppTtk = (await import('../AppTtk.svelte')).default;

afterEach(cleanup);
const pageErrors: string[] = [];
beforeAll(() => {
  window.addEventListener('error', (e) => pageErrors.push(e.error ? String(e.error) : e.message));
});
afterEach(() => {
  expect(pageErrors.splice(0, pageErrors.length), 'the mounted page threw').toEqual([]);
});

const FIXTURES = `${import.meta.dirname}/../../../../../ttk/result/testdata`;

const fixture = async (name: string) => JSON.parse(await readFile(`${FIXTURES}/${name}.json`, 'utf8')) as result.ResultPlain;

const fingerprint: result.FingerprintPlain = { Build: 'b', Encounter: 'e', Enemy: 'x', Data: 'd', Engine: 'fixtures' };

const boardOf = (r: result.ResultPlain): api.BoardPlain =>
  ({
    Build: 'b',
    ConfigSet: 1,
    ConfigSetTitle: 'Default',
    Sets: [{ ID: 1, Title: 'Default', Names: [r.Encounter.Name] }],
    Error: '',
    Rows: [
      {
        Saved: true,
        Encounter: {
          Name: r.Encounter.Name,
          Enemy: { Stock: 'fixture', Variety: '', Level: 0, Rarity: '' },
          Settings: { Start: '', ActionDelay: 0, ReactionTime: 0, Count: 0, TargetsPerAction: 0 }
        },
        Request: {
          Name: r.Encounter.Name,
          Kind: r.Encounter.Kind,
          Enemy: { ID: 'fixture', AreaLevel: 0 },
          Start: 'cold',
          ActionDelaySeconds: 0,
          ReactionSeconds: 0
        },
        Summary: r.Encounter,
        Fingerprint: fingerprint,
        Seed: 1
      }
    ]
  }) as unknown as api.BoardPlain;

// a client that answers every run with one recorded result, stamped with the row's fingerprint
const replaying = (r: result.ResultPlain): TtkClient =>
  ({
    setBuild: () => Promise.resolve(boardOf(r)),
    run: (_saved, req) =>
      Promise.resolve<RunUpdate>({
        run: req.Run,
        progress: { Run: req.Run, Phase: 'holds', StatesVisited: 1, SamplesDone: 0, SamplesTotal: 0 },
        phases: 5,
        done: true,
        result: { ...r, Fingerprint: fingerprint },
        summary: {
          Fingerprint: fingerprint,
          Outcome: r.Status.Outcome,
          DeadSeconds: r.Averaged?.DeadSeconds ?? 0,
          LethalSeconds: r.Averaged?.LethalSeconds ?? 0
        } as result.SummaryPlain
      }),
    cancel: () => Promise.resolve()
  }) as Partial<TtkClient> as TtkClient;

const noEdits = {} as EncounterEditor;

const mount = (r: result.ResultPlain) => {
  const store = new RunStore({
    client: () => replaying(r),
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
  return render(AppTtk, { props: { store, editor: noEdits, release: () => {} } });
};

const headline = async (view: ReturnType<typeof mount>) => {
  await vi.waitFor(() => expect(view.container.querySelector('[data-headline]')).not.toBeNull());
  return view.container.querySelector<HTMLElement>('[data-headline]')!.dataset;
};

describe('the time-to-kill shell, from the fixtures', () => {
  it('leads a boss fight with its time to kill and time to lethal', async () => {
    const r = await fixture('boss');
    const d = await headline(mount(r));
    expect(d.headline).toBe('boss');
    expect(Number(d.ttk)).toBe(r.Averaged!.DeadSeconds);
    expect(Number(d.ttl)).toBe(r.Averaged!.LethalSeconds);
  });

  it('leads a short kill with its hits and one-shot chance', async () => {
    const r = await fixture('two-hit');
    const d = await headline(mount(r));
    expect(d.headline).toBe('hits');
    expect(Number(d.hits)).toBe(r.Hits.ExpectedHits);
    expect(Number(d.oneShot)).toBe(r.Hits.OneShotFraction);
  });

  it('gives a four-minute kill a figure instead of the strip', async () => {
    const r = await fixture('four-minute');
    const d = await headline(mount(r));
    expect(d.headline).toBe('long');
    expect(Number(d.ttk)).toBeGreaterThan(200);
  });

  it('shows a ranged result with the range of its inputs', async () => {
    const r = await fixture('ranged');
    const d = await headline(mount(r));
    expect(d.headline).toBe('ranged');
    expect(Number(d.rangeLow)).toBe(r.Ranged!.AllLow.DeadSeconds);
    expect(Number(d.rangeHigh)).toBe(r.Ranged!.AllHigh.DeadSeconds);
  });

  it('leads a pack with kills per second', async () => {
    const r = await fixture('pack');
    const d = await headline(mount(r));
    expect(d.headline).toBe('pack');
    expect(Number(d.kps)).toBe(r.Pack!.KillsPerSecond);
  });

  it('says a fight was not killed within the cap, and marks the row', async () => {
    const r = await fixture('not-killed');
    const view = mount(r);
    const d = await headline(view);
    expect(d.headline).toBe('not-killed');
    expect(Number(d.cap)).toBe(r.Status.CapSeconds);
    expect(view.container.querySelector<HTMLElement>('[data-row]')!.dataset.state).toBe('not-killed');
  });
});
