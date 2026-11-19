import type { result } from '$lib/types';

// why a state the engine lists as not simulated is not, by the first part of its id; the engine's own label carries
// the rest (a flask's reason, a monster mod nothing reads)
export const WHY: Record<string, string> = {
  charges: "Path of Building models no source that gains charges during a fight, so they stay at Config's value instead of building up from a cold start.",
  stages: "Path of Building gives most skills no rate at which stages are gained, so they stay at Config's value.",
  stacks: "Path of Building models no rate at which wither or rage is gained, so they stay at Config's value.",
  buffs: "Path of Building's calc has no duration and refresh model for these buffs, so they stay at Config's value.",
  averaged: 'The calc folds these into an average over their uptime and exposes no schedule for them, so the fight uses the average.',
  'folded-averaged': "Its schedule on the timeline did not reproduce the calc's own average, so the fight keeps the average.",
  recently: "Turning it on and off changes nothing in this build's calc, so it stays at Config's value.",
  ailments: 'The stack count mods read is the calc’s, as Config gives it.'
};

const AVERAGED = new Set(['averaged', 'folded-averaged', 'rotation']);

export type NotSimulated = { state: result.OwnedStatePlain; averaged: boolean; why?: string };

const head = (id: string) => id.split(':')[0];

export const notSimulated = (owned: readonly result.OwnedStatePlain[]): NotSimulated[] =>
  owned.filter((o) => !o.Simulated).map((o) => ({ state: o, averaged: AVERAGED.has(head(o.ID)) || /averag/i.test(o.ConfigValue), why: WHY[head(o.ID)] }));
