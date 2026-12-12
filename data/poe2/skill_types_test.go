package poe2

import "testing"

// Global.lua's 1.0 renames: each new name shares the value of the old one.
func TestSetSkillTypeTakesBothNamesOfARenamedType(t *testing.T) {
	renamed := [][2]string{
		{"Damage", "Hit"},
		{"RequiresShield", "ShieldSkill"},
		{"MeleeSingleTarget", "Strike"},
		{"Triggers", "TriggersOtherSkill"},
		{"Trapped", "TriggeredByTrap"},
	}
	for _, pair := range renamed {
		for i, name := range pair {
			set := map[string]bool{}
			SetSkillType(set, name)
			other := pair[1-i]
			if !set[name] || !set[other] || len(set) != 2 {
				t.Errorf("SetSkillType(%q) = %v, want {%s %s}", name, set, name, other)
			}
		}
	}

	set := map[string]bool{}
	SetSkillType(set, "Spell")
	if !set["Spell"] || len(set) != 1 {
		t.Errorf("SetSkillType(Spell) = %v, want {Spell}", set)
	}
}
