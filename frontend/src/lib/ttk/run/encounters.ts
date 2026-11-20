import type { api, enemy } from '$lib/types';
import type { TtkClient } from './client';
import type { EncounterOp } from './core';

// the open build's encounter lists, per config set (0: the active one), and the undo-recorded write that follows an edit
export type EncounterAccess = {
  read(configSet: number): Promise<string | undefined> | undefined;
  write(configSet: number, line: string): Promise<boolean | undefined> | undefined;
  tick(action: string): void;
};

export const ENCOUNTERS_SOURCE = 'TtkEncounters';

export type EncounterEditor = {
  create(encounter: enemy.Encounter): Promise<api.EditPlain>;
  update(index: number, encounter: enemy.Encounter): Promise<api.EditPlain>;
  remove(index: number): Promise<api.EditPlain>;
  move(from: number, to: number): Promise<api.EditPlain>;
  // all of a set's encounters, or those named, into the active set
  copyFrom(configSet: number, names?: string[]): Promise<api.EditPlain>;
  // the active set's encounters named, into another set
  copyTo(configSet: number, names: string[]): Promise<api.EditPlain>;
  // a map index over the list's first pack, rare and boss, adding those it lacks
  addStandardMap(): Promise<api.EditPlain>;
};

// each edit reads the active set's list from the build, applies one operation in the time-to-kill worker and writes the
// line back; edits run one after another, so two quick ones never read the same list
export const encounterEditor = (client: () => TtkClient | Promise<TtkClient>, build: EncounterAccess): EncounterEditor => {
  let chain: Promise<unknown> = Promise.resolve();
  const apply = (op: (line: string) => EncounterOp | Promise<EncounterOp>, configSet = 0): Promise<api.EditPlain> => {
    const next = chain.then(async () => {
      const line = (await build.read(configSet)) ?? '';
      const edit = await (await client()).edit(await op(line));
      if (!(await build.write(configSet, edit.Line))) throw new Error('the build has no active config set to save encounters in');
      build.tick(edit.Action);
      return edit;
    });
    chain = next.catch(() => {});
    return next;
  };
  return {
    create: (encounter) => apply((line) => ({ op: 'create', line, encounter })),
    update: (index, encounter) => apply((line) => ({ op: 'update', line, index, encounter })),
    remove: (index) => apply((line) => ({ op: 'delete', line, index })),
    move: (from, to) => apply((line) => ({ op: 'move', line, from, to })),
    copyFrom: (configSet, names) => apply(async (to) => ({ op: 'copy', from: (await build.read(configSet)) ?? '', to, names })),
    copyTo: (configSet, names) => apply(async (to) => ({ op: 'copy', from: (await build.read(0)) ?? '', to, names }), configSet),
    addStandardMap: () => apply((line) => ({ op: 'map', line }))
  };
};

const encounter = (Name: string, e: Partial<enemy.Enemy>, s: Partial<enemy.Settings> = {}): enemy.Encounter => ({
  Name,
  Enemy: { Stock: '', Variety: '', Level: 0, Rarity: '', ...e },
  Settings: { Start: '', ActionDelay: 0, ReactionTime: 0, Count: 0, TargetsPerAction: 0, ...s }
});

// a quick pick adds its encounter, or with map the standard map index; waits says why a run would refuse it
export type QuickPick = { label: string; encounter: enemy.Encounter; map?: boolean; waits?: string };

// the empty board's quick picks (section 7.3)
export const QUICK_PICKS: QuickPick[] = [
  { label: 'Uber Elder', encounter: encounter('Uber Elder', { Stock: 'uber-elder-uber' }) },
  { label: 'Uber Shaper', encounter: encounter('Uber Shaper', { Stock: 'shaper-uber' }) },
  { label: 'Tier 16 map boss', encounter: encounter('Tier 16 map boss', { Stock: 'monster', Level: 83, Rarity: 'unique', MapBoss: true }) },
  { label: 'Tier 16 rare', encounter: encounter('Tier 16 rare', { Stock: 'monster', Level: 83, Rarity: 'rare' }) },
  { label: 'Tier 16 pack', encounter: encounter('Tier 16 pack', { Stock: 'monster', Level: 83, Rarity: 'normal' }, { Count: 8, TargetsPerAction: 3 }) },
  { label: 'Standard map', encounter: encounter('Standard map', {}), map: true },
  { label: 'Custom', encounter: encounter('Custom enemy', { Level: 83, Custom: { Name: 'Custom enemy' } }) }
];

// the quick picks with the stock fights that wait for unpublished game data marked, so the board says so before a click
export const quickPicks = (waits: readonly api.StockWaitsPlain[] | undefined): QuickPick[] =>
  QUICK_PICKS.map((p) => {
    const w = waits?.find((x) => x.ID === p.encounter.Enemy.Stock);
    return w ? { ...p, waits: `Waits for game data not published yet: ${(w.Waits ?? []).join('; ')}` } : p;
  });
