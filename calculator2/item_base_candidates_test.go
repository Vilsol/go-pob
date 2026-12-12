package calculator2

import (
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/data/poe2"
)

// Studded Boots is two bases in 1.0 (level 28, Evasion 102; level 54, Evasion 186). PoB-PoE2 resolves a pasted
// item from its reported level: on the corpus build carrying this item its Boots slot holds 253 Evasion.
func TestSameNameBaseResolvesFromReportedLevel(t *testing.T) {
	item := ParseItem("Rarity: RARE\nRune Sole\nStudded Boots\nEvasion: 253\nItem Level: 65\nQuality: 0\nLevelReq: 54\nImplicits: 0\n"+
		"36% increased Evasion Rating\n+72 to maximum Life", ItemModSource(WithParser(ParseMod)))
	if got := poe2.BaseID(item.Base); got != "Metadata/Items/Armours/Boots/FourBootsDex4Cruel" {
		t.Errorf("base %q, PoB-PoE2 Metadata/Items/Armours/Boots/FourBootsDex4Cruel", got)
	}
	if got := item.ArmourData["Evasion"]; got != 253 {
		t.Errorf("Evasion %v, PoB-PoE2 253", got)
	}
}

// Runeforged Gladiatorial Helm is a level 59 and a level 80 base; PoB-PoE2 shows this helmet with 326 Armour and
// 302 Evasion, the level 80 base's.
func TestSameNameRuneforgedBaseResolvesFromReportedLevel(t *testing.T) {
	item := ParseItem("Rarity: RARE\nBehemoth Brow\nRuneforged Gladiatorial Helm\nArmour: 326\nEvasion: 302\nItem Level: 82\nQuality: 30\n"+
		"LevelReq: 80\nImplicits: 0\n41% increased Armour and Evasion\n{desecrated}+92 to Armour\n{desecrated}+87 to Evasion Rating",
		ItemModSource(WithParser(ParseMod)))
	if got := poe2.BaseID(item.Base); got != "Metadata/Items/Armours/Helmets/FourHelmetStrDex6EndgameVerisium" {
		t.Errorf("base %q, PoB-PoE2 Metadata/Items/Armours/Helmets/FourHelmetStrDex6EndgameVerisium", got)
	}
	if item.ArmourData["Armour"] != 326 || item.ArmourData["Evasion"] != 302 {
		t.Errorf("Armour %v Evasion %v, PoB-PoE2 326 and 302", item.ArmourData["Armour"], item.ArmourData["Evasion"])
	}
}

// A pre-1.0 name resolves to its renamed base, and BuildRaw saves the chosen base of a shared name as its id, so the
// item keeps that base with no level to resolve it from.
func TestRenamedBaseNameAndBaseTypeIDRoundTrip(t *testing.T) {
	item := ParseItem("Rarity: RARE\nRune Sole\nSteeltoe Boots\nItem Level: 65\nLevelReq: 54\nImplicits: 0\n+72 to maximum Life",
		ItemModSource(WithParser(ParseMod)))
	if item.BaseName != "Studded Boots" {
		t.Fatalf("base name %q, PoB-PoE2 Studded Boots", item.BaseName)
	}
	raw := item.BuildRaw()
	if !strings.Contains(raw, "\nBase Type Id: Metadata/Items/Armours/Boots/FourBootsDex4Cruel\n") {
		t.Fatalf("BuildRaw writes no Base Type Id line:\n%s", raw)
	}
	again := ParseItem(strings.Replace(raw, "LevelReq: 54\n", "", 1), ItemModSource(WithParser(ParseMod)))
	if got := poe2.BaseID(again.Base); got != "Metadata/Items/Armours/Boots/FourBootsDex4Cruel" {
		t.Errorf("reparsed base %q, want the saved Metadata/Items/Armours/Boots/FourBootsDex4Cruel", got)
	}
}

// Runemastered Torment Club is five bases told apart by their implicit; the item's implicit picks the base.
func TestSameNameBaseResolvesFromImplicit(t *testing.T) {
	item := ParseItem("Rarity: UNIQUE\nMjolner\nRunemastered Torment Club\nItem Level: 80\nQuality: 20\nLevelReq: 65\nImplicits: 1\n"+
		"53% increased Lightning Damage\n310% increased Physical Damage", ItemModSource(WithParser(ParseMod)))
	if got := poe2.BaseID(item.Base); got != "Metadata/Items/Weapons/OneHandWeapons/OneHandMaces/FourOneHandMace13VerisiumUnique4" {
		t.Errorf("base %q, the one whose implicit is (40-60)%% increased Lightning Damage", got)
	}
}
