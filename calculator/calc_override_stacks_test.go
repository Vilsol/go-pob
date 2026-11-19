package calculator

import (
	"math"
	"slices"
	"testing"

	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/utils"
)

// TestPerHitWitherFigures: CalcPerform.lua:2790-2796 sets one stack's effect to floor(6 * (1 + WitherEffect / 100))
// and :847-851 give the enemy that much ChaosDamageTaken per Withered stack, up to 15 stacks.
func TestPerHitWitherFigures(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0015-occultist-vaal-caustic-arrow.xml"))
	if _, ok := m.Base().Player.Output["WitherEffectStack"]; ok {
		t.Fatal("WitherEffectStack is emitted without the override")
	}
	out := m.Calc(&CalcOverride{PerHitOutputs: true}).Player.Output
	effect := out["WitherEffectStack"]
	if effect <= 0 {
		t.Fatalf("REFUSING: WitherEffectStack %v; the test needs a skill that withers", effect)
	}
	if want := math.Floor(6 * (1 + m.Base().ModDB.Sum(mod.TypeIncrease, nil, "WitherEffect")/100)); effect != want {
		t.Errorf("WitherEffectStack %v, want floor(6 * (1 + WitherEffect / 100)) = %v", effect, want)
	}
	if out["WitheredStackMax"] != 15 {
		t.Errorf("WitheredStackMax %v, want 15", out["WitheredStackMax"])
	}
	taken := func(o *CalcOverride) float64 {
		return m.Calc(o).EnemyModDB.Sum(mod.TypeIncrease, nil, "ChaosDamageTaken")
	}
	none := taken(&CalcOverride{ZeroCounts: []string{"multiplierWitheredStackCount"}})
	for _, stacks := range []float64{3, out["WitheredStackMax"] + 5} {
		got := taken(&CalcOverride{ConfigInputs: []pob.Input{{Name: "multiplierWitheredStackCount", Number: utils.Ptr(stacks)}}}) - none
		if want := min(stacks, out["WitheredStackMax"]) * effect; got != want {
			t.Errorf("%v stacks add %v ChaosDamageTaken, want min(stacks, WitheredStackMax) * WitherEffectStack = %v", stacks, got, want)
		}
	}
}

// TestPerHitStageFigures: CalcActiveSkill.lua:664-673 take the stage limit from Multiplier:<Skill>MaxStages and give
// the skill min(limit, stage count) as Multiplier:<Skill>Stage, the count being the gem's own or the limit.
func TestPerHitStageFigures(t *testing.T) {
	t.Parallel()
	build := parseCorpusBuild(t, "0075-elementalist-winter-orb.xml")
	const group, gem = 2, 0
	if build.Skills.SkillSets[build.ActiveSkillSetIndex()].Skills[group].Gems[gem].NameSpec != "Winter Orb" {
		t.Fatal("REFUSING: socket group 3 is not Winter Orb")
	}
	stage := func(env *Environment, name string) float64 {
		return env.Player.MainSkill.SkillModList.Sum(mod.TypeBase, env.Player.MainSkill.SkillCfg, "Multiplier:WinterOrb"+name)
	}
	m := GetMiscCalculator(build)
	if _, ok := m.Base().Player.Output["StagesMax"]; ok {
		t.Fatal("StagesMax is emitted without the override")
	}
	env := m.Calc(&CalcOverride{PerHitOutputs: true})
	out := env.Player.Output
	if limit := stage(env, "MaxStages"); limit <= 1 || out["StagesMax"] != limit {
		t.Fatalf("StagesMax %v, Multiplier:WinterOrbMaxStages %v", out["StagesMax"], limit)
	}
	if out["StageCount"] != stage(env, "Stage") {
		t.Errorf("StageCount %v, Multiplier:WinterOrbStage %v", out["StageCount"], stage(env, "Stage"))
	}
	two := m.Calc(&CalcOverride{PerHitOutputs: true, GemStages: []GemStage{{SocketGroup: group, Gem: gem, Stages: 2}}})
	if two.Player.Output["StageCount"] != 2 || stage(two, "Stage") != 2 {
		t.Errorf("two stages asserted: StageCount %v, Multiplier:WinterOrbStage %v", two.Player.Output["StageCount"], stage(two, "Stage"))
	}

	full := *build
	full.Skills.SkillSets = slices.Clone(build.Skills.SkillSets)
	set := &full.Skills.SkillSets[full.ActiveSkillSetIndex()]
	set.Skills = slices.Clone(set.Skills)
	set.Skills[group].IncludeInFullDPS = utils.Ptr(true)
	fo := GetMiscCalculator(&full).Calc(&CalcOverride{PerHitOutputs: true}).Player.Output
	if fo["FullDPS0StagesMax"] != out["StagesMax"] || fo["FullDPS0StageCount"] != out["StageCount"] {
		t.Errorf("FullDPS0StagesMax %v, FullDPS0StageCount %v; main skill %v, %v", fo["FullDPS0StagesMax"], fo["FullDPS0StageCount"], out["StagesMax"], out["StageCount"])
	}
}

// TestOverrideBleedStacks: CalcOffence.lua:4499-4508 take the bleed count from Config or the hit rate and give
// BleedStackPotential = stacks / max; :4532-4540 place the strongest bleed at (stacks - (max - 1) / 2) / (stacks + 1)
// of its range when the potential is above 1, else at 50%; :4635-4644 scale BaseBleedDPS by min(stacks, max).
func TestOverrideBleedStacks(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0167-slayer-cyclone.xml"))
	base := m.Base().Player.Output
	maxStacks := base["BleedStacksMax"]
	if base["BleedDPS"] <= 0 || maxStacks <= 0 {
		t.Fatalf("REFUSING: BleedDPS %v, BleedStacksMax %v; the test needs bleeds", base["BleedDPS"], maxStacks)
	}
	if base["BleedStacks"] == 3 {
		t.Fatal("REFUSING: the computed count is already 3")
	}
	hand := map[float64]float64{}
	for _, stacks := range []float64{0, 0.5, 1, 3} {
		env := m.Calc(&CalcOverride{BleedStacks: utils.Ptr(stacks)})
		out := env.Player.Output
		hand[stacks] = env.Player.OutputTable[OutTableMainHand]["BaseBleedDPS"]
		potential := stacks / maxStacks
		roll := 50.0
		if potential > 1 {
			roll = (stacks - (maxStacks-1)/2) / (stacks + 1) * 100
		}
		if out["BleedStacks"] != stacks || out["BleedStackPotential"] != potential || out["BleedRollAverage"] != roll {
			t.Errorf("%v bleeds: BleedStacks %v, BleedStackPotential %v, BleedRollAverage %v; want %v, %v, %v", stacks, out["BleedStacks"], out["BleedStackPotential"], out["BleedRollAverage"], stacks, potential, roll)
		}
	}
	if maxStacks != 1 || hand[1] <= 0 || hand[0] != 0 || !near(hand[0.5], hand[1]/2) {
		t.Errorf("main hand BaseBleedDPS %v at 0, 0.5 and 1 bleeds (max %v), want 0, half of the last, and a positive last", hand, maxStacks)
	}
	if m.Base().Player.Output["BleedStacks"] != base["BleedStacks"] {
		t.Fatal("base moved")
	}
}
