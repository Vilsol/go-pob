package raw

import (
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/builds"
)

// TestOldSaveTransfiguredGemGainsVariantID: a save from before 3.23 names a transfigured gem by its skillId
// alone. PoB resolves it to the variant whose grantedEffectId is that skillId (SkillsTab.lua:473-480) and
// writes the variantId on the next save, so go-pob fills it in on load.
func TestOldSaveTransfiguredGemGainsVariantID(t *testing.T) {
	build, err := builds.ParseBuildStr(`<PathOfBuilding>
	<Build level="1" targetVersion="3_0" className="Witch"/>
	<Tree activeSpec="1"><Spec treeVersion="3_18"/></Tree>
	<Skills activeSkillSet="1"><SkillSet id="1"><Skill enabled="true">
		<Gem gemId="Metadata/Items/Gems/SkillGemFrostblink" skillId="FrostblinkAltX" nameSpec="Frostblink of Wintry Blast" level="20"/>
		<Gem gemId="Metadata/Items/Gems/SkillGemFrostblink" skillId="Frostblink" nameSpec="Frostblink" level="20"/>
		<Gem gemId="Metadata/Items/Gems/SkillGemFireball" skillId="FrostblinkAltX" nameSpec="Fireball" level="20"/>
		<Gem gemId="Metadata/Items/Gems/SkillGemRighteousFire" skillId="RighteousFireAltX" variantId="RighteousFireAltX" nameSpec="Righteous Fire of Arcane Devotion" level="20"/>
	</Skill></SkillSet></Skills>
</PathOfBuilding>`)
	if err != nil {
		t.Fatal(err)
	}
	gems := build.Skills.SkillSets[0].Skills[0].Gems
	variant := func(i int) string {
		if gems[i].VariantID == nil {
			return "<nil>"
		}
		return *gems[i].VariantID
	}
	for i, want := range []string{"FrostblinkAltX", "<nil>", "<nil>", "RighteousFireAltX"} {
		if got := variant(i); got != want {
			t.Errorf("gem %d (%s): variantId %s, want %s", i+1, gems[i].NameSpec, got, want)
		}
	}

	saved, err := builds.SerializeBuild(build)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(saved), `variantId="FrostblinkAltX"`) {
		t.Error("the resave of an old Frostblink of Wintry Blast carries no variantId")
	}
}
