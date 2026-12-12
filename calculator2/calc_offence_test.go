package calculator2

import (
	"math"
	"os"
	"testing"

	"github.com/MarvinJWendt/testza"

	"github.com/Vilsol/go-pob/data/tree2"
	"github.com/Vilsol/go-pob/pob2"
)

func offenceFixtureEnv(t *testing.T, path string) *Environment {
	t.Helper()
	raw, err := os.ReadFile(path)
	testza.AssertNoError(t, err)
	build, err := pob2.ParseBuild(raw)
	testza.AssertNoError(t, err)
	tree := loadTestTree(t)
	env, err := BuildOutput(build, Options{Tree: tree, Items: NewItemsTab(build, tree, nil)})
	testza.AssertNoError(t, err)
	return env
}

// The expected values are PoB-PoE2's output for the same files, loaded headless. offence_setup.xml is
// a level 13, 20% quality Spark with Fork under "20% increased Area of Effect", "30% increased Skill
// Effect Duration", "15% increased Mana Cost of Skills", "Projectiles Pierce an additional Target" and
// "+1 to Limit for Traps".
func TestOffenceSetupFixture(t *testing.T) {
	env := offenceFixtureEnv(t, "testdata/offence_setup.xml")
	testza.AssertEqual(t, "Spark", env.Player.MainSkill.ActiveEffect.GrantedEffect.Name)
	assertPoE2Outputs(t, env, map[string]float64{
		"ActiveMineLimit": 0, "ActiveTrapLimit": 0, "ArmourBreakPerHit": 0,
		"Chain": 0, "ChainMax": 0, "ChainMaxString": 0, "ChainRemaining": 0,
		"Duration": 2.607, "DurationMod": 1.3,
		"ForkCountMax": 1, "ForkCountString": 1, "ForkRemaining": 1, "ForkedCount": 0,
		"LifeCost": 0, "ManaCost": 33, "ManaCostRaw": 34.155, "ManaCostPayablePool": 183, "RageCost": 0,
		"PierceCount": 1, "PierceCountString": 1, "PiercedCount": 0,
		"ProjectileCount": 7, "ProjectileSpeedMod": 1.3, "TwoAdditionalProjectiles": 0,
		"SplitCount": 0, "SplitCountString": 0, "TerrainChain": 0,
		"Repeats": 1, "TotemDuration": 0, "TotemDurationMod": 1,
	})
}

// skill_modlist.xml is TestBuildActiveSkillModListFixture's Falling Thunder.
func TestOffenceSetupAreaFixture(t *testing.T) {
	env := offenceFixtureEnv(t, "testdata/skill_modlist.xml")
	assertPoE2Outputs(t, env, map[string]float64{
		"ActiveMineLimit": 0, "ActiveTrapLimit": 0,
		"AreaOfEffectMod": 1, "AreaOfEffectRadius": 40, "AreaOfEffectRadiusMetres": 4,
		"DurationMod": 1, "ManaCost": 78, "ManaCostRaw": 78, "ManaCostPayablePool": 183,
		"Repeats": 1, "TotemDuration": 0, "TotemDurationMod": 1,
	})
}

// The hit half of the same Spark: 50% enemy lightning resistance halves the stored hit.
func TestOffenceHitFixture(t *testing.T) {
	env := offenceFixtureEnv(t, "testdata/offence_setup.xml")
	assertPoE2Outputs(t, env, map[string]float64{
		"TotalDPS": 38.15, "CombinedDPS": 38.15, "AverageHit": 26.705, "AverageDamage": 26.705,
		"Speed": 1.4285714285714, "CastRate": 1.4285714285714, "Time": 0.7,
		"CritChance": 9, "PreEffectiveCritChance": 9, "CritMultiplier": 2, "CritEffect": 1.09,
		"HitChance": 100, "AccuracyHitChance": 100, "Accuracy": 246, "DpsMultiplier": 1,
		"LightningMinBase": 5, "LightningMaxBase": 93, "LightningSummedMinBase": 5, "LightningSummedMaxBase": 93,
		"LightningHitAverage": 24.5, "LightningCritAverage": 49, "LightningStoredCombinedAvg": 53.41,
		"LightningStoredHitMax": 93, "TotalMin": 2.5, "TotalMax": 46.5,
		"ScaledDamageEffect": 1, "allMult": 1, "CullMultiplier": 1, "TotalDotDPS": 0,
	})
}

// offence_ailments.xml is the level 13, 20% quality Spark under "Gain 10% of Damage as Extra Physical
// Damage", "Gain 10% of Damage as Extra Fire Damage", "25% chance to Poison on Hit" and "20% chance to
// inflict Bleeding on Hit", against an enemy with no armour: ignite, bleed, poison, shock and heavy
// stun buildup from one hit.
func TestOffenceAilmentsFixture(t *testing.T) {
	env := offenceFixtureEnv(t, "testdata/offence_ailments.xml")
	assertPoE2Outputs(t, env, map[string]float64{
		"EnemyAilmentThreshold": 71303, "chillMinimumThreshold": 713.03, "ChillChanceOnHit": 0,
		"BleedChance": 20, "BleedChancePerHit": 20, "BleedDPS": 2.3514953368924, "BleedDamage": 18.811962695139, "BleedDuration": 8, "BleedPhysicalMin": 1, "BleedPhysicalMax": 9, "BleedRollAverage": 69.565217391304, "BleedStackPotential": 2.2857142857143, "BleedStacksMax": 1, "BleedEffMult": 1, "BleedMagnitudeEffect": 1,
		"PoisonChance": 25, "PoisonDPS": 1.2850192004651, "PoisonDamage": 5.1400768018605, "PoisonDuration": 4, "PoisonStackPotential": 1.4285714285714, "PoisonPhysicalMax": 9,
		"IgniteChanceOnHit": 0.017344491616261, "IgniteChanceOnCrit": 0.018746957150671, "IgniteChance": 0.017470713514358, "IgniteDPS": 0.00068421213063995, "IgniteDamage": 0.0034210606531998, "IgniteDuration": 5, "IgniteEffMult": 0.5, "IgniteFireMin": 1, "IgniteFireMax": 9, "IgniteStackPotential": 0.0012479081081684,
		"ShockChanceOnHit": 0.0085901013982581, "ShockChanceOnCrit": 0.017180202796516, "ShockChance": 0.0093632105241014, "ShockDuration": 8, "ShockEffectMod": 1, "ShockLightningMin": 2.5, "ShockLightningMax": 46.5,
		"HeavyStunBuildupAvg": 0.00022901995220435, "HeavyStunFireMin": 1, "HeavyStunFireMax": 2.5, "HeavyStunLightningMin": 5, "HeavyStunLightningMax": 24.5, "HeavyStunPhysicalMin": 1.5, "HeavyStunPhysicalMax": 7.5, "FreezeBuildupAvg": 0, "PinBuildupAvg": 0, "ElectrocuteBuildupAvg": 0,
		"EnemyStunDuration": 0.35, "EnemyStunThresholdMod": 1,
		"TotalDot": 0, "TotalDotInstance": 0, "TotalDotDPS": 3.6371987494882, "WithBleedDPS": 52.180066765464, "WithIgniteDPS": 49.829255640702, "WithPoisonDPS": 51.113590629037,
		"TotalDPS": 49.828571428571, "CombinedDPS": 53.46577017806, "ManaPerSecondCost": 38.571428571429,
	})

	// PoB-PoE2's activeSkill.dotCfg, dot<Type>Cfg and <ailment>Cfg flags and keywordFlags.
	skill := env.Player.MainSkill
	for name, want := range map[string][2]uint64{
		"dot": {24, 131200}, "Physical": {24, 16908416}, "Fire": {24, 134348928}, "Cold": {24, 67240064},
		"Lightning": {24, 33685632}, "Chaos": {24, 268566656},
		"igniteCfg": {2056, 143261824}, "bleedCfg": {2056, 21627008}, "poisonCfg": {2056, 271188096},
	} {
		cfg := skill.DotTypeCfg[name]
		switch name {
		case "dot":
			cfg = skill.DotCfg
		case "igniteCfg", "bleedCfg", "poisonCfg":
			cfg = skill.AilmentCfg[name]
		}
		if cfg == nil {
			t.Errorf("%s cfg: PoB-PoE2 %v, ours nil", name, want)
			continue
		}
		if got := [2]uint64{uint64(cfg.Flags.Get()), uint64(cfg.KeywordFlags.Get())}; got != want { //nolint:gosec // flag bits are non-negative
			t.Errorf("%s cfg flags/keywordFlags: PoB-PoE2 %v, ours %v", name, want, got)
		}
	}
}

//pob2:block:src/Data/Skills/other.lua:21384
func TestPreDamageExplodeSource(t *testing.T) {
	item := &Item{ID: 3, Name: "Foo"}
	item.modSourceName = "Item:3:Foo"
	itemSkill := preDamageSkill{&ActiveSkill{ActiveEffect: &GemEffect{SrcInstance: &GemInstance{ExplodeSource: item}}}}
	modSource, ok, _ := itemSkill.ExplodeSource()
	testza.AssertTrue(t, ok)
	testza.AssertEqual(t, "Item:3:Foo", modSource)

	nodeSkill := preDamageSkill{&ActiveSkill{ActiveEffect: &GemEffect{SrcInstance: &GemInstance{ExplodeSource: &tree2.SpecNode{Node: &tree2.Node{ID: 4271}}}}}}
	_, ok, id := nodeSkill.ExplodeSource()
	testza.AssertFalse(t, ok)
	testza.AssertEqual(t, "4271", id)
}

// CalcOffence.lua 1565-1567: a minion skill's limit is the main skill's ActiveMinionLimit. The expected
// value is PoB-PoE2's for the same file, loaded headless: a level 18 Unearth.
func TestOffenceActiveMinionLimit(t *testing.T) {
	raw, err := os.ReadFile("testdata/unearth_minion_limit.xml")
	if err != nil {
		t.Fatal(err)
	}
	build, err := pob2.ParseBuild(raw)
	if err != nil {
		t.Fatal(err)
	}
	tree := loadTestTree(t)
	env, err := BuildOutput(build, Options{Tree: tree, Items: NewItemsTab(build, tree, nil)})
	if err != nil {
		t.Fatal(err)
	}
	testza.AssertEqual(t, 18.0, env.Player.Output["ActiveUnearthBoneConstructLimit"])
	testza.AssertEqual(t, 18.0, env.Player.Output["ActiveMinionLimit"])
}

// The expected values are PoB-PoE2's for the same file, loaded headless: with both hands empty,
// Facebreaker's own damage replaces the unarmed damage of a One Hand Mace attack.
func TestOffenceFacebreakerItemDamageFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/facebreaker_unarmed_mace.xml")
	testza.AssertNoError(t, err)
	build, err := pob2.ParseBuild(raw)
	testza.AssertNoError(t, err)
	tree := loadTestTree(t)
	env, err := BuildOutput(build, Options{Tree: tree, Items: NewItemsTab(build, tree, nil)})
	testza.AssertNoError(t, err)
	for stat, want := range map[string]float64{"TotalDPS": 7.03085625, "AverageDamage": 4.261125, "PhysicalStoredCombinedAvg": 25.825, "Speed": 1.65} {
		if got := env.Player.Output[stat]; math.Abs(got-want) > 1e-6*math.Max(1, want) {
			t.Errorf("%s: PoB-PoE2 %v, ours %v", stat, want, got)
		}
	}
}

// The expected values are PoB-PoE2's for the same file, loaded headless: Doomfletch's gain of each
// element carries no tags PoB reads, so every element gains the bow's full physical damage.
func TestOffenceDoomfletchGainEachElementFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/doomfletch_gain_each_element.xml")
	testza.AssertNoError(t, err)
	build, err := pob2.ParseBuild(raw)
	testza.AssertNoError(t, err)
	tree := loadTestTree(t)
	env, err := BuildOutput(build, Options{Tree: tree, Items: NewItemsTab(build, tree, nil)})
	testza.AssertNoError(t, err)
	for stat, want := range map[string]float64{"TotalDPS": 116.25807, "AverageDamage": 96.881725, "LightningStoredCombinedAvg": 76.2195, "FireStoredCombinedAvg": 76.2195, "PhysicalStoredCombinedAvg": 66.368} {
		if got := env.Player.Output[stat]; math.Abs(got-want) > 1e-6*math.Max(1, want) {
			t.Errorf("%s: PoB-PoE2 %v, ours %v", stat, want, got)
		}
	}
}

// The expected values are PoB-PoE2's for the same file, loaded headless: Bloodbarrier's two-line grant
// is read from its ModCache row, whose skill stats set Corrupted Blood's damage and duration.
func TestOffenceBloodbarrierCachedSkillStatsFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/bloodbarrier_corrupted_blood.xml")
	testza.AssertNoError(t, err)
	build, err := pob2.ParseBuild(raw)
	testza.AssertNoError(t, err)
	tree := loadTestTree(t)
	env, err := BuildOutput(build, Options{Tree: tree, Items: NewItemsTab(build, tree, nil)})
	testza.AssertNoError(t, err)
	for stat, want := range map[string]float64{"CorruptingBloodDPS": 413, "Duration": 5.016, "TotalDotDPS": 413, "CombinedDPS": 413} {
		if got := env.Player.Output[stat]; math.Abs(got-want) > 1e-6*math.Max(1, want) {
			t.Errorf("%s: PoB-PoE2 %v, ours %v", stat, want, got)
		}
	}
}
