import type { result } from '$lib/types';

const AVERAGED = new Set(['averaged', 'folded-averaged', 'rotation']);

// the engine's reason travels with each state it does not simulate
export type NotSimulated = { state: result.OwnedStatePlain; averaged: boolean; why?: string };

const head = (id: string) => id.split(':')[0];

export const notSimulated = (owned: readonly result.OwnedStatePlain[]): NotSimulated[] =>
  owned.filter((o) => !o.Simulated).map((o) => ({ state: o, averaged: AVERAGED.has(head(o.ID)) || /averag/i.test(o.ConfigValue), why: o.Why || undefined }));
