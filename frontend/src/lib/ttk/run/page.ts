import { get } from 'svelte/store';
import { buildOpens, currentBuild, currentBuildPath, outputs, UITick } from '$lib/global';
import { syncWrap } from '$lib/go/worker';
import { RunStore } from './store';
import { encounterEditor, ENCOUNTERS_SOURCE, type EncounterAccess, type EncounterEditor } from './encounters';
import type { TtkClient } from './client';

// the worker starts with the page's first run, never at app start
export const pageClient = (): Promise<TtkClient> => import('./client').then((m) => m.ttkClient());

export const pageEncounters: EncounterAccess = {
  read: (configSet) => get(currentBuild)?.EncounterList(configSet),
  write: (configSet, line) => get(currentBuild)?.SetEncounterList(configSet, line),
  tick: (action) => UITick(ENCOUNTERS_SOURCE, action)
};

let store: RunStore | undefined;
let editor: EncounterEditor | undefined;

// one store for the app's life: its cache and baselines outlive a visit to another page; every calculation is a build
// edit to it, and an opened build starts its baselines afresh
export const ttkStore = () => {
  if (store) return store;
  const s = new RunStore({
    client: pageClient,
    exportBuild: () => (get(currentBuild) ? syncWrap?.ExportCode() : undefined),
    history: () => syncWrap?.GetUndoHistoryWhenRecorded(),
    buildId: () => currentBuildPath.current,
    storage: () => localStorage
  });
  outputs.subscribe(() => s.buildChanged());
  buildOpens.subscribe(() => s.buildOpened());
  store = s;
  return s;
};

export const ttkEditor = () => (editor ??= encounterEditor(pageClient, pageEncounters));

// leaving the page: the worker goes after a while unless the page is opened again
export const releasePageClient = () => import('./client').then((m) => m.releaseTtk());
