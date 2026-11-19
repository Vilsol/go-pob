package calculator

import (
	"testing"

	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/utils"
)

// TestOverrideConfigInputsAssertCharges: CalcPerform.lua:1020-1055 sets PowerCharges to the
// PowerCharges override when UsePowerCharges is on, and leaves it at the minimum otherwise.
func TestOverrideConfigInputsAssertCharges(t *testing.T) {
	t.Parallel()
	build := parseCorpusBuild(t, "0280-elementalist-fireball.xml")
	build.RemoveConfigOption("usePowerCharges")
	build.RemoveConfigOption("overridePowerCharges")
	m := GetMiscCalculator(build)
	base := m.Base().Player.Output
	if base["PowerChargesMax"] < 2 || base["PowerChargesMin"] != 0 || base["PowerCharges"] != 0 {
		t.Fatalf("REFUSING: charges %v (min %v, max %v); the test needs none in use and room for two",
			base["PowerCharges"], base["PowerChargesMin"], base["PowerChargesMax"])
	}

	two := m.Calc(&CalcOverride{ConfigInputs: []pob.Input{
		{Name: "usePowerCharges", Boolean: utils.Ptr(true)},
		{Name: "overridePowerCharges", Number: utils.Ptr(2.0)},
	}}).Player.Output
	if two["PowerCharges"] != 2 {
		t.Fatalf("PowerCharges %v, want the asserted 2", two["PowerCharges"])
	}

	build.SetConfigOption(pob.Input{Name: "usePowerCharges", Boolean: utils.Ptr(true)})
	with := GetMiscCalculator(build)
	if with.Base().Player.Output["PowerCharges"] != base["PowerChargesMax"] {
		t.Fatalf("REFUSING: saved usePowerCharges gives %v charges, want the maximum", with.Base().Player.Output["PowerCharges"])
	}
	removed := with.Calc(&CalcOverride{ConfigInputs: []pob.Input{{Name: "usePowerCharges"}}}).Player.Output
	if removed["PowerCharges"] != 0 {
		t.Fatalf("PowerCharges %v with the saved input removed, want 0", removed["PowerCharges"])
	}
}

// TestOverrideSlotActiveDropsFlask: CalcSetup.lua:1062-1065 adds a flask slot's item to env.flasks
// only when the slot is active.
func TestOverrideSlotActiveDropsFlask(t *testing.T) {
	t.Parallel()
	build := parseCorpusBuild(t, "0011-saboteur-cyclone.xml")
	m := GetMiscCalculator(build)
	set := build.Items.ItemSets[activeItemSetIndex(build.Items)]
	var slot string
	for _, s := range set.Slots {
		if s.Active && s.ItemID != 0 && len(s.Name) > 6 && s.Name[:6] == "Flask " {
			slot = s.Name
			break
		}
	}
	if slot == "" {
		t.Fatal("REFUSING: no active flask slot")
	}
	before := len(m.Base().Flasks)
	after := len(m.Calc(&CalcOverride{SlotActive: map[string]bool{slot: false}}).Flasks)
	if after != before-1 {
		t.Fatalf("active flasks %d -> %d with %s off, want one fewer", before, after, slot)
	}
	if again := len(m.Base().Flasks); again != before {
		t.Fatalf("base active flasks moved %d -> %d", before, again)
	}
}

// TestOverrideGemStagesAssertStageCount: CalcActiveSkill.lua:664-673 sets Multiplier:<Skill>Stage to
// min(limit, max(stageCount, 1 + MinimumStage)) from the gem's stage count.
func TestOverrideGemStagesAssertStageCount(t *testing.T) {
	t.Parallel()
	build := parseCorpusBuild(t, "0075-elementalist-winter-orb.xml")
	m := GetMiscCalculator(build)
	skill := m.Base().Player.MainSkill
	name := stageMultiplierName(skill.ActiveEffect.GrantedEffect)
	limit := skill.SkillData.StagesMax
	minStage := 1 + skill.SkillModList.Sum(mod.TypeBase, skill.SkillCfg, "Multiplier:"+name+"MinimumStage")
	const stages = 3
	if name == "" || limit <= stages || minStage >= stages {
		t.Fatalf("REFUSING: %q limit %v, minimum %v; the test needs %d stages to show", name, limit, minStage, stages)
	}

	group := build.Build.MainSocketGroup - 1
	gems := build.Skills.SkillSets[build.ActiveSkillSetIndex()].Skills[group].Gems
	override := &CalcOverride{}
	for i := range gems {
		override.GemStages = append(override.GemStages, GemStage{SocketGroup: group, Gem: i, Stages: stages})
	}
	got := m.Calc(override).Player.MainSkill
	if v := got.SkillModList.Sum(mod.TypeBase, got.SkillCfg, "Multiplier:"+name+"Stage"); v != stages {
		t.Fatalf("Multiplier:%sStage %v, want the asserted %d", name, v, stages)
	}
	if v := skill.SkillModList.Sum(mod.TypeBase, skill.SkillCfg, "Multiplier:"+name+"Stage"); v == stages {
		t.Fatalf("REFUSING: the saved stage count is already %d", stages)
	}
}
