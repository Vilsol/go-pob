import type { EnemyDerived } from './edit';

// a sample of what the enemy model derives, in the shape the setup reads; the numbers are invented
export const SAMPLE_DERIVED: EnemyDerived = {
  Name: 'Uber Elder',
  Values: [
    { Key: 'Life', Label: 'Life', Low: 96_400_000, High: 111_800_000, Unit: '', Source: 'MonsterVarieties and the life table', Unchecked: true },
    { Key: 'EnergyShield', Label: 'Energy shield', Low: 0, High: 0, Unit: '', Source: 'MonsterVarieties', Unchecked: false },
    { Key: 'Armour', Label: 'Armour', Low: 41_000, High: 41_000, Unit: '', Source: 'DefaultMonsterStats', Unchecked: false },
    { Key: 'Evasion', Label: 'Evasion', Low: 5_100, High: 5_100, Unit: '', Source: 'DefaultMonsterStats', Unchecked: false },
    { Key: 'AilmentThreshold', Label: 'Ailment threshold', Low: 2_900_000, High: 3_300_000, Unit: '', Source: 'MonsterVarieties', Unchecked: true },
    { Key: 'Fire', Label: 'Fire resistance', Low: 50, High: 50, Unit: '%', Source: 'MonsterResistances', Unchecked: false },
    { Key: 'Cold', Label: 'Cold resistance', Low: 50, High: 50, Unit: '%', Source: 'MonsterResistances', Unchecked: false },
    { Key: 'Lightning', Label: 'Lightning resistance', Low: 50, High: 50, Unit: '%', Source: 'MonsterResistances', Unchecked: false },
    { Key: 'Chaos', Label: 'Chaos resistance', Low: 30, High: 30, Unit: '%', Source: 'MonsterResistances', Unchecked: false }
  ],
  Phases: [
    { Label: 'Phase 1', FromFraction: 1, ToFraction: 0.5, ImmuneSeconds: 0, Source: 'boss sheet', Unchecked: false },
    { Label: 'Phase 2', FromFraction: 0.5, ToFraction: 0, ImmuneSeconds: 2, Source: 'boss sheet', Unchecked: true }
  ]
};
