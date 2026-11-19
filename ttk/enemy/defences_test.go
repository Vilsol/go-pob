package enemy

import (
	"math"
	"testing"

	"github.com/Vilsol/go-pob/data"
)

// poedbDefences are poedb.tw's computed values for unique monsters on 3.30, read from the monster
// pages named in source. ailmentPercent is the variety's AilmentThreshold column as poedb shows it,
// standing in for the column go-pob-data does not publish yet.
var poedbDefences = []struct {
	variety        string
	level          int
	ailmentPercent int
	ailment        float64
	energyShield   float64 // poedb leaves EnergyShieldRatioOfLife out
	armour         float64
	evasion        float64
	accuracy       float64 // 0: not shown
	source         string
}{
	{"TheShaperBoss", 84, 504, 6_957_767, 137_407, 99_834, 10_800, 0, "https://poedb.tw/us/The_Shaper"},
	{"TheShaperBossStandalone", 68, 504, 442_453, 51_761, 28_790, 6_303, 0, "https://poedb.tw/us/The_Shaper"},
	{"MapBanditLeaderKraityn", 73, 280, 608_360, 0, 53_326, 8_450, 774, "https://poedb.tw/us/Master_of_the_Blade"},
	{"MapBanditLeaderKraitynStandalone", 68, 280, 245_807, 0, 35_988, 7_109, 638, "https://poedb.tw/us/Master_of_the_Blade"},
	{"MapBanditLeaderKraitynPantheon", 68, 600, 526_729, 0, 35_988, 7_109, 638, "https://poedb.tw/us/Master_of_the_Blade"},
	{"CleansingBoss", 84, 301, 4_155_333, 116_295, 99_834, 12_180, 1_076, "https://poedb.tw/us/The_Searing_Exarch"},
	{"CleansingBossGauntlet", 68, 301, 264_243, 43_808, 28_790, 7_109, 580, "https://poedb.tw/us/The_Searing_Exarch"},
	{"TheElder", 83, 504, 6_002_899, 5_698_668, 92_477, 10_454, 1_036, "https://poedb.tw/us/The_Elder"},
	{"TheElderStandalone_", 68, 504, 442_453, 2_279_244, 28_790, 6_303, 580, "https://poedb.tw/us/The_Elder"},
}

type fixedThresholds map[string]int

func (f fixedThresholds) AilmentThreshold(id string) (int, bool) { v, ok := f[id]; return v, ok }

func TestDefencesReproducePublishedValues(t *testing.T) {
	tb := tables(t)
	thresholds := fixedThresholds{}
	for _, c := range poedbDefences {
		thresholds[c.variety] = c.ailmentPercent
	}
	src := Sources{AilmentThresholds: thresholds}
	for _, c := range poedbDefences {
		t.Run(c.variety, func(t *testing.T) {
			got := tb.Resolve(Spec{VarietyID: c.variety, Level: c.level, Rarity: Unique, InMap: true, MapBoss: true}, src)
			if !got.AilmentThreshold.IsExact() || got.AilmentThreshold.Low != c.ailment {
				t.Errorf("ailment threshold %v, %s publishes %.0f", got.AilmentThreshold, c.source, c.ailment)
			}
			if want := c.energyShield * tb.EnergyShieldRatio; c.energyShield > 0 && math.Abs(got.EnergyShield-want) > 1 {
				t.Errorf("energy shield %.0f, %s publishes %.0f, times EnergyShieldRatioOfLife %.2f is %.1f", got.EnergyShield, c.source, c.energyShield, tb.EnergyShieldRatio, want)
			}
			if got.Armour.High != c.armour {
				t.Errorf("armour %v, %s publishes %.0f", got.Armour, c.source, c.armour)
			}
			if got.Evasion.High != c.evasion {
				t.Errorf("evasion %v, %s publishes %.0f", got.Evasion, c.source, c.evasion)
			}
			if c.accuracy > 0 && got.Accuracy.High != c.accuracy {
				t.Errorf("accuracy %v, %s publishes %.0f", got.Accuracy, c.source, c.accuracy)
			}
		})
	}
}

func TestEnergyShieldRatioIsTheGameConstant(t *testing.T) {
	if got := tables(t).EnergyShieldRatio; got != 0.40 {
		t.Errorf("EnergyShieldRatioOfLife %.4f, want 0.40", got)
	}
}

// The multiplier reading's armour level value is the one Path of Building rebuilds from
// MonsterDamageReductionImprovement; go-pob's generated table holds PoB's.
func TestArmourAtLevelMatchesRebuiltTable(t *testing.T) {
	tb := tables(t)
	for level := 1; level < len(data.MonsterArmourTable); level++ {
		if got := ArmourAtLevel(level, tb.ArmourGrowth); got != data.MonsterArmourTable[level] {
			t.Errorf("level %d: %.0f, want %.0f", level, got, data.MonsterArmourTable[level])
		}
	}
}

func TestMissingAilmentThresholdWaits(t *testing.T) {
	got := tables(t).Resolve(Spec{VarietyID: "TheShaperBoss", Level: 84, Rarity: Unique, InMap: true, MapBoss: true}, Sources{})
	if got.AilmentThreshold != (Range{}) || len(got.Waits) != 1 || got.Waits[0] != WaitsAilmentThreshold {
		t.Errorf("ailment threshold %v waits %v, want none and %q", got.AilmentThreshold, got.Waits, WaitsAilmentThreshold)
	}
}

func TestResistancesAreTheMercilessColumns(t *testing.T) {
	tb := tables(t)
	for id, want := range map[string]Resistances{
		"TheShaperBoss":                {50, 50, 50, 30},
		"MapBanditLeaderKraityn":       {40, 40, 40, 25},
		"OriathanCitizenZombieFemale1": {0, 40, 0, 0},
	} {
		if got := tb.Varieties[id].Type.Resistances; got != want {
			t.Errorf("%s: %+v, want %+v", id, got, want)
		}
	}
}
