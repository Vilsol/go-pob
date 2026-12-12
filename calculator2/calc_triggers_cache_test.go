package calculator2

import (
	"os"
	"testing"

	"github.com/Vilsol/go-pob/pob2"
)

// calcs.buildActiveSkill sets fullEnv.buildBreakdown = false (Calcs.lua:483): the nested pass of a CALCS calculation
// builds no breakdown, while the CALCS pass that asked for it does.
func TestBuildActiveSkillBuildsNoBreakdown(t *testing.T) {
	raw, err := os.ReadFile("testdata/main_group_other_weapon_set.xml")
	if err != nil {
		t.Fatal(err)
	}
	build, err := pob2.ParseBuild(raw)
	if err != nil {
		t.Fatal(err)
	}
	tree := loadTestTree(t)
	main, err := BuildOutput(build, Options{Tree: tree, Items: NewItemsTab(build, tree, nil)})
	if err != nil {
		t.Fatal(err)
	}
	calcs := BuildCalcsOutput(main, BuildOutputUsed(main))
	if calcs.Player.Breakdown == nil {
		t.Fatal("the CALCS pass has no breakdown")
	}
	scope := newTriggerScope()
	skill := calcs.Player.MainSkill
	buildActiveSkill(calcs, scope, "CALCS", skill, "", nil)
	cached := scope.cachedData[cacheSkillUUID(skill, calcs)]
	if cached == nil {
		t.Fatal("buildActiveSkill cached nothing")
	}
	if cached.Env == calcs || cached.Env.Player.Breakdown != nil {
		t.Errorf("the nested pass built a breakdown")
	}
}
