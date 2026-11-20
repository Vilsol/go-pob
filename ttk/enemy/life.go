package enemy

import "math"

// LifeScalingPercents are the percentages that sum into one map_hidden_monster_life_+%_final.
// MonsterMapDifficulty and MonsterMapBossDifficulty both carry that stat, so their rows add; a
// per-level AdditionalLifeScaling table is assumed to add into the same sum.
type LifeScalingPercents struct {
	Map        int     // MonsterMapDifficulty.LifePercentIncrease
	MapBoss    int     // MonsterMapBossDifficulty.BossLifePercentIncrease
	Additional float64 // the MoreLife column of the table additional_life_scaling_index selects
}

func (p LifeScalingPercents) total() float64 { return float64(p.Map+p.MapBoss) + p.Additional }

// BaseLife is DefaultMonsterStats.MonsterLife at the monster's level times
// MonsterVarieties.LifeMultiplier, with no rarity or area scaling.
func BaseLife(levelLife, lifeMultiplier int) float64 {
	return float64(levelLife) * float64(lifeMultiplier) / 100
}

// Life is the monster's maximum life before monster, map and atlas modifiers: the base life times
// the rarity mod's final multiplier times one final multiplier from the summed scaling rows,
// rounded to the nearest whole point.
func Life(base float64, rarityLifePercent int, scaling LifeScalingPercents) float64 {
	return math.Round(base * lifeFactor(rarityLifePercent, scaling))
}

func lifeFactor(rarityLifePercent int, scaling LifeScalingPercents) float64 {
	return (1 + float64(rarityLifePercent)/100) * (1 + scaling.total()/100)
}

// EnergyShield is the base life times MonsterTypes.EnergyShield percent times
// GameConstants EnergyShieldRatioOfLife. No rarity or area scaling applies: the scaling stats name
// life only, and the one life-and-energy-shield stat is set by nothing.
func EnergyShield(base float64, typeEnergyShieldPercent int, ratio float64) float64 {
	return math.Round(base * float64(typeEnergyShieldPercent) / 100 * ratio)
}

// AilmentThreshold is DefaultMonsterStats.AilmentThreshold at the level times
// MonsterVarieties.AilmentThreshold percent, scaled like life, then by the map boss row's
// BossAilmentPercentDecrease when that row applies.
func AilmentThreshold(levelThreshold, varietyPercent, rarityLifePercent int, scaling LifeScalingPercents, mapBossAilmentPercent int) float64 {
	v := float64(levelThreshold) * float64(varietyPercent) / 100 * lifeFactor(rarityLifePercent, scaling)
	return math.Round(v * (1 + float64(mapBossAilmentPercent)/100))
}
