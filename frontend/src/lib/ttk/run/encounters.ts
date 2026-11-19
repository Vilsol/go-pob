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
};

// each edit reads the active set's list from the build, applies one operation in the time-to-kill worker and writes the
// line back; edits run one after another, so two quick ones never read the same list
export const encounterEditor = (client: () => TtkClient | Promise<TtkClient>, build: EncounterAccess): EncounterEditor => {
  let chain: Promise<unknown> = Promise.resolve();
  const apply = (op: (line: string) => EncounterOp | Promise<EncounterOp>): Promise<api.EditPlain> => {
    const next = chain.then(async () => {
      const line = (await build.read(0)) ?? '';
      const edit = await (await client()).edit(await op(line));
      if (!(await build.write(0, edit.Line))) throw new Error('the build has no active config set to save encounters in');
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
    copyFrom: (configSet, names) => apply(async (to) => ({ op: 'copy', from: (await build.read(configSet)) ?? '', to, names }))
  };
};

const encounter = (Name: string, e: Partial<enemy.Enemy>): enemy.Encounter => ({
  Name,
  Enemy: { Stock: '', Variety: '', Level: 0, Rarity: '', ...e },
  Settings: { Start: '', ActionDelay: 0, ReactionTime: 0, Count: 0, TargetsPerAction: 0 }
});

// the empty board's quick picks (section 7.3)
export const QUICK_PICKS: { label: string; encounter: enemy.Encounter }[] = [
  { label: 'Uber Elder', encounter: encounter('Uber Elder', { Stock: 'uber-elder-uber' }) },
  { label: 'Uber Shaper', encounter: encounter('Uber Shaper', { Stock: 'shaper-uber' }) },
  { label: 'Tier 16 map boss', encounter: encounter('Tier 16 map boss', { Stock: 'monster', Level: 83, Rarity: 'unique', MapBoss: true }) },
  { label: 'Tier 16 rare', encounter: encounter('Tier 16 rare', { Stock: 'monster', Level: 83, Rarity: 'rare' }) },
  { label: 'Custom', encounter: encounter('Custom enemy', { Level: 83, Custom: { Name: 'Custom enemy' } }) }
];
