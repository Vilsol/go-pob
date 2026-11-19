package enemy

import (
	"math"
	"sort"
)

// Two readings of a MonsterTypes defence percent disagree, so armour, evasion and accuracy are
// ranges. The increase reading (poedb's: the level's DefaultMonsterStats column times one plus the
// type percent) and the multiplier reading (Path of Building's minion export: the level value times
// the type percent; its armour level value is rebuilt from MonsterDamageReductionImprovement
// because it distrusts the DefaultMonsterStats column). Neither is checked in game.

// ArmourAtLevel is the armour level value rebuilt from GameConstants MonsterDamageReductionImprovement.
func ArmourAtLevel(level int, growth float64) float64 {
	return math.Floor(float64(10+2*level) * math.Pow(1+growth, float64(level)))
}

// Armour is the monster's armour under both readings.
func Armour(level LevelStats, typePercent int, growth float64) Range {
	return Between(increased(level.Armour, typePercent), multiplied(ArmourAtLevel(level.Level, growth), typePercent))
}

// Evasion is the monster's evasion rating under both readings.
func Evasion(level LevelStats, typePercent int) Range {
	return Between(increased(level.Evasion, typePercent), multiplied(float64(level.Evasion), typePercent))
}

// Accuracy is the monster's accuracy rating under both readings.
func Accuracy(level LevelStats, typePercent int) Range {
	return Between(increased(level.Accuracy, typePercent), multiplied(float64(level.Accuracy), typePercent))
}

func increased(levelValue, typePercent int) float64 {
	return math.Round(float64(levelValue) * (1 + float64(typePercent)/100))
}

func multiplied(levelValue float64, typePercent int) float64 {
	return math.Round(levelValue * float64(typePercent) / 100)
}

// LevelValue is one row of a per-level table that carries no interpolation flag.
type LevelValue struct {
	Level int
	Value float64
}

// PerLevel reads a flagless per-level table at level. Low and high are the step reading (the
// highest row the level meets, Path of Building's rule for such stats) and the linear reading
// between the surrounding rows; which one the game uses is untested.
func PerLevel(rows []LevelValue, level int) Range {
	if len(rows) == 0 {
		return Range{}
	}
	sorted := append([]LevelValue(nil), rows...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Level < sorted[j].Level })
	i := sort.Search(len(sorted), func(i int) bool { return sorted[i].Level > level }) - 1
	if i < 0 {
		return Exact(sorted[0].Value)
	}
	step := sorted[i].Value
	if i == len(sorted)-1 || sorted[i].Level == level {
		return Exact(step)
	}
	lo, hi := sorted[i], sorted[i+1]
	linear := lo.Value + (hi.Value-lo.Value)*float64(level-lo.Level)/float64(hi.Level-lo.Level)
	return Between(step, linear)
}
