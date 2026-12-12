package calculator2

import "testing"

// Item.lua 3009-3026: "Trigger Lightning Bolt Skill on Critical Hit" swaps the gem the item's "Grants Skill"
// line resolves to (LightningBoltPlayer) for the unique's own triggered version.
func TestItemGrantsTriggeredSkillVariant(t *testing.T) {
	raw := "Rarity: UNIQUE\nChoir of the Storm\nJade Amulet\nImplicits: 2\nGrants Skill: Level 20 Lightning Bolt\n+12 to Dexterity\n" +
		"+75% to Lightning Resistance\nCritical Hits Ignore Enemy Monster Lightning Resistance\nTrigger Lightning Bolt Skill on Critical Hit"
	item := ParseItem(raw, ItemModSource(WithParser(ParseMod)))
	if len(item.GrantedSkill) != 1 {
		t.Fatalf("granted skills %+v, PoB-PoE2 one", item.GrantedSkill)
	}
	if got := item.GrantedSkill[0].SkillID; got != "UniqueBreachLightningBoltPlayer" {
		t.Errorf("granted skill %q, PoB-PoE2 UniqueBreachLightningBoltPlayer", got)
	}
}

// Data.lua 1044: a unique's triggered version shares the gem's name but never takes its base-name entry.
func TestGemByBaseNameSkipsUniqueTriggered(t *testing.T) {
	gem := gemByBaseName("Lightning Bolt")
	if gem == nil || gem.UniqueTriggered || gem.GrantedEffectID != "LightningBoltPlayer" {
		t.Errorf("gemForBaseName[lightning bolt] = %+v, PoB-PoE2 the LightningBoltPlayer gem", gem)
	}
}
