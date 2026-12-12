package calculator2

import (
	"testing"

	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/moddb"
)

// TestCalcSkillCooldownStoredUsesKeepsAddedCooldown: CalcOffence.lua:431 returns
// `skillData.cooldown and nil or addedCooldown`, which is addedCooldown whether or not the skill has a base cooldown.
func TestCalcSkillCooldownStoredUsesKeepsAddedCooldown(t *testing.T) {
	skillModList := moddb.NewModList()
	skillModList.AddMod(MOD("CooldownRecovery", mod.TypeBase, 0.5))
	for _, skillData := range []map[string]any{
		{"cooldown": 4.0, "storedUses": 3.0},
		{"storedUses": 3.0},
	} {
		cooldown, rounded, added, hasAdded, _, unrounded := calcSkillCooldownUnrounded(skillModList, nil, skillData)
		base, _ := sdNum(skillData, "cooldown")
		if cooldown != base+0.5 || unrounded != cooldown || rounded {
			t.Errorf("%v: cooldown %v unrounded %v rounded %v, want %v, %v, false", skillData, cooldown, unrounded, rounded, base+0.5, base+0.5)
		}
		if !hasAdded || added != 0.5 {
			t.Errorf("%v: added cooldown %v (present %v), want 0.5", skillData, added, hasAdded)
		}
	}
}
