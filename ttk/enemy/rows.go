// Package enemy models the enemies a time-to-kill run is fought against: their life pool, energy
// shield and defences as functions of game-data rows, the stock enemy list, and the encounters a
// build saves. Path of Building has no counterpart; nothing here is ported.
package enemy

// LevelStats is one DefaultMonsterStats row.
type LevelStats struct {
	Level            int
	Life             int // MonsterLife
	Armour           int
	Evasion          int
	Accuracy         int
	AilmentThreshold int
}

// MapScaling is one MonsterMapDifficulty row.
type MapScaling struct {
	Level       int // MapLevel
	LifePercent int // LifePercentIncrease, stat map_hidden_monster_life_+%_final
}

// MapBossScaling is one MonsterMapBossDifficulty row.
type MapBossScaling struct {
	Level                   int // MapLevel
	LifePercent             int // BossLifePercentIncrease, stat map_hidden_monster_life_+%_final
	AilmentThresholdPercent int // BossAilmentPercentDecrease, stat ailment_threshold_pluspercent_final_for_map_boss
}

// Resistances are a MonsterResistances row's Merciless columns.
type Resistances struct {
	Fire      int `json:"fire"`
	Cold      int `json:"cold"`
	Lightning int `json:"lightning"`
	Chaos     int `json:"chaos"`
}

// MonsterType is one MonsterTypes row with its resistances resolved.
type MonsterType struct {
	ID           string
	Armour       int // percent of the level's armour
	Evasion      int // percent of the level's evasion
	Accuracy     int // percent of the level's accuracy
	EnergyShield int // percent of the base life, before EnergyShieldRatioOfLife
	Resistances  Resistances
}

// Variety is one MonsterVarieties row with its type resolved.
type Variety struct {
	ID             string
	Name           string
	LifeMultiplier int // percent
	Type           MonsterType
}

// Rarity is a monster's rarity.
type Rarity int

const (
	Normal Rarity = iota
	Magic
	Rare
	Unique
)

var rarityNames = [...]string{"normal", "magic", "rare", "unique"}

func (r Rarity) String() string {
	if r < Normal || r > Unique {
		return "normal"
	}
	return rarityNames[r]
}

// ParseRarity reads the name String writes; anything else is Normal.
func ParseRarity(s string) Rarity {
	for i, n := range rarityNames {
		if n == s {
			return Rarity(i)
		}
	}
	return Normal
}

// rarityLifeMods are the Mods rows the engine applies by rarity; each carries monster_life_+%_final_from_rarity.
var rarityLifeMods = map[Rarity]string{Magic: "MonsterMagic2", Rare: "MonsterRare2", Unique: "MonsterUnique2"}

const (
	statRarityLife       = "monster_life_+%_final_from_rarity"
	constantESRatio      = "EnergyShieldRatioOfLife"
	constantArmourGrowth = "MonsterDamageReductionImprovement"
)

// Tables holds the rows this package reads from the published game data.
type Tables struct {
	Levels  []LevelStats // Levels[i].Level == i+1
	Map     map[int]MapScaling
	MapBoss map[int]MapBossScaling

	// RarityLifePercent is monster_life_+%_final_from_rarity on each rarity's mod.
	RarityLifePercent map[Rarity]int
	// EnergyShieldRatio is GameConstants EnergyShieldRatioOfLife, as a fraction.
	EnergyShieldRatio float64
	// ArmourGrowth is GameConstants MonsterDamageReductionImprovement, as a fraction.
	ArmourGrowth float64

	Varieties map[string]Variety // by MonsterVarieties.Id
	// ModStats is each monster-relevant Mods row's stats by Mods.Id.
	ModStats map[string][]ModStat

	// varietyRows and modRows are MonsterVarieties.Id and Mods.Id by row, for the tables that key them by row.
	varietyRows []string
	modRows     []string
	ailment     ailmentThresholds
}

// ModStat is one stat of a Mods row.
type ModStat struct {
	ID    string
	Value int // Min; the monster mods read here have Min == Max
}

// Level is the DefaultMonsterStats row of level, clamped to the table.
func (t *Tables) Level(level int) LevelStats {
	if len(t.Levels) == 0 {
		return LevelStats{Level: level}
	}
	return t.Levels[min(max(level, 1), len(t.Levels))-1]
}
