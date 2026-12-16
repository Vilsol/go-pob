package exposition

import (
	"testing"

	"github.com/Vilsol/go-pob/data/raw"
)

// TestDefaultGemSkillIDIsGrantedEffect pins the skillId PoB's loader matches against
// (SkillsTab.lua:472-479): a gem saved with any other skillId loads without gemData in PoB.
func TestDefaultGemSkillIDIsGrantedEffect(t *testing.T) {
	if len(raw.Gems) == 0 {
		t.Fatal("raw.Gems is empty")
	}
	bad := 0
	for id, row := range raw.Gems {
		if got := DefaultGem(id, row.Name, id, 20, 0).SkillID; got != row.GrantedEffectID {
			if bad < 5 {
				t.Errorf("DefaultGem(%q).SkillID = %q, PoB's grantedEffectId is %q", id, got, row.GrantedEffectID)
			}
			bad++
		}
	}
	if bad > 0 {
		t.Errorf("%d of %d gems carry a skillId PoB cannot match", bad, len(raw.Gems))
	}
}

// TestDefaultGemTransfiguredCarriesVariant pins how a transfigured gem picked from the list is saved:
// PoB writes the gameId of the gem it transfigures, its variantId, and the variant's granted effect.
func TestDefaultGemTransfiguredCarriesVariant(t *testing.T) {
	if len(raw.GemVariants) == 0 {
		t.Fatal("raw.GemVariants is empty")
	}
	bad := 0
	for id, row := range raw.GemVariants {
		g := DefaultGem(id, row.Name, id, 20, 0)
		if g.GemID != raw.GemGameIDForGrantedEffectID[id] || g.SkillID != row.GrantedEffectID || g.VariantID == nil || *g.VariantID != id {
			if bad < 5 {
				t.Errorf("DefaultGem(%q) = gemId %q skillId %q variantId %v", id, g.GemID, g.SkillID, g.VariantID)
			}
			bad++
		}
	}
	if bad > 0 {
		t.Errorf("%d of %d transfigured gems are saved unlike PoB", bad, len(raw.GemVariants))
	}
	if g := DefaultGem("Metadata/Items/Gems/SkillGemRighteousFire", "Righteous Fire", "Metadata/Items/Gems/SkillGemRighteousFire", 20, 0); g.VariantID != nil {
		t.Errorf("Righteous Fire carries variantId %q", *g.VariantID)
	}
}
