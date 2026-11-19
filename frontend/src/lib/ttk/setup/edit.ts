import type { enemy } from '$lib/types';

// the values an encounter can override on its enemy, as enemy.Custom stores them
export type CustomKey = 'Life' | 'EnergyShield' | 'AilmentThreshold' | 'Armour' | 'Evasion' | 'Fire' | 'Cold' | 'Lightning' | 'Chaos';
const RESISTANCES = ['Fire', 'Cold', 'Lightning', 'Chaos'] as const;
type Resistance = (typeof RESISTANCES)[number];
const isResistance = (k: CustomKey): k is Resistance => (RESISTANCES as readonly string[]).includes(k);

// one derived value of the chosen enemy, with where it comes from; a range where the game data leaves it open
export type DerivedValue = { Key: CustomKey; Label: string; Low: number; High: number; Unit: '' | '%'; Source: string; Unchecked: boolean };
export type DerivedPhase = { Label: string; FromFraction: number; ToFraction: number; ImmuneSeconds: number; Source: string; Unchecked: boolean };
// what the enemy model derives for an encounter's enemy: pool, defences and phases, each with its source
export type EnemyDerived = { Name: string; Values: DerivedValue[]; Phases: DerivedPhase[] };

export const customValue = (e: enemy.Enemy, key: CustomKey): number | undefined => {
  const c = e.Custom;
  if (!c) return undefined;
  return isResistance(key) ? c.Resistances?.[key] : c[key];
};

export const isForked = (e: enemy.Enemy) => {
  const c = e.Custom;
  return !!c && (c.Life ?? c.EnergyShield ?? c.AilmentThreshold ?? c.Armour ?? c.Evasion ?? c.Resistances) !== undefined;
};

export const isFullyCustom = (e: enemy.Enemy) => e.Stock === '' && !!e.Custom;

// editing a derived value forks the stock enemy into a custom one; resistances are stored as a set, so the others
// keep the values the enemy model derived
export const withCustom = (enc: enemy.Encounter, key: CustomKey, value: number, derived: EnemyDerived | undefined): enemy.Encounter => {
  const c: enemy.Custom = enc.Enemy.Custom ?? { Name: derived?.Name ?? enc.Name };
  const stock = (k: Resistance) => derived?.Values.find((v) => v.Key === k)?.Low ?? 0;
  const next: enemy.Custom = isResistance(key)
    ? {
        ...c,
        Resistances: { ...(c.Resistances ?? { Fire: stock('Fire'), Cold: stock('Cold'), Lightning: stock('Lightning'), Chaos: stock('Chaos') }), [key]: value }
      }
    : { ...c, [key]: value };
  return { ...enc, Enemy: { ...enc.Enemy, Custom: next } };
};

export const resetToStock = (enc: enemy.Encounter): enemy.Encounter => ({ ...enc, Enemy: { ...enc.Enemy, Custom: undefined } });

export const pickStock = (enc: enemy.Encounter, entry: enemy.StockEntryPlain): enemy.Encounter => ({
  ...enc,
  Enemy: {
    Stock: entry.ID,
    Variety: '',
    Level: entry.Kind === 'monster' ? enc.Enemy.Level || 83 : entry.Level,
    Rarity: entry.Kind === 'monster' ? enc.Enemy.Rarity || 'rare' : ''
  }
});

export const pickCustom = (enc: enemy.Encounter): enemy.Encounter => ({
  ...enc,
  Enemy: { Stock: '', Variety: '', Level: enc.Enemy.Level || 83, Rarity: '', Custom: { Name: 'Custom enemy' } }
});

export const withSettings = (enc: enemy.Encounter, s: Partial<enemy.Settings>): enemy.Encounter => ({ ...enc, Settings: { ...enc.Settings, ...s } });

export const withEnemy = (enc: enemy.Encounter, e: Partial<enemy.Enemy>): enemy.Encounter => ({ ...enc, Enemy: { ...enc.Enemy, ...e } });

export const withMods = (enc: enemy.Encounter, mods: string[]): enemy.Encounter => ({ ...enc, Mods: mods });

// the picker's groups (section 7.10), in its order
export const STOCK_GROUPS: { kind: enemy.Kind | 'custom'; label: string }[] = [
  { kind: 'uber', label: 'Uber fights' },
  { kind: 'pinnacle', label: 'Pinnacle bosses' },
  { kind: 'map-boss', label: 'Map bosses' },
  { kind: 'monster', label: 'Monsters by area level and rarity' },
  { kind: 'custom', label: 'Custom' }
];

export const RARITIES = ['normal', 'magic', 'rare', 'unique'] as const;
