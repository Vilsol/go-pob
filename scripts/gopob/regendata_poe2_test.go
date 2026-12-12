package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob-data/poe2/pobdata"

	"github.com/Vilsol/go-pob/data/poe2"
)

func TestPoE2AssetVersionIsTheDataVersion(t *testing.T) {
	if p2eAssetVersion != poe2.DataVersion {
		t.Fatalf("the published item tables are written for %s, but data/poe2 reads %s", p2eAssetVersion, poe2.DataVersion)
	}
}

func TestRegenDataGameFlag(t *testing.T) {
	for _, tc := range []struct {
		argv []string
		game string
		ok   bool
	}{
		{[]string{"--game", "poe2", "--check"}, "poe2", true},
		{[]string{"--game", "poe1"}, "poe1", true},
		{[]string{}, "", true},
		{[]string{"--game", "poe3"}, "", false},
		{[]string{"--game"}, "", false},
	} {
		t.Run(strings.Join(tc.argv, " "), func(t *testing.T) {
			var stderr strings.Builder
			defer rdStderrForTest(&stderr)()
			r := &rdRun{}
			if _, ok := rdParseArgs(r, tc.argv, ""); ok != tc.ok || r.game != tc.game {
				t.Fatalf("regen-data %v: ok %v game %q, want ok %v game %q", tc.argv, ok, r.game, tc.ok, tc.game)
			}
		})
	}
}

func TestPoE2GeneratorsAreOwnedAndClassified(t *testing.T) {
	poe1 := map[string]bool{}
	for _, g := range rdGenerators {
		poe1[g.name], poe1[g.out] = true, true
	}
	if len(rdGeneratorsPoE2) == 0 {
		t.Fatal("no PoE2 generators")
	}
	for _, g := range rdGeneratorsPoE2 {
		if poe1[g.name] || poe1[g.out] {
			t.Errorf("%s (%s) collides with a PoE1 generator", g.name, g.out)
		}
		if !strings.HasPrefix(g.out, "data/poe2/") {
			t.Errorf("%s writes %s, outside the PoE2 data package", g.name, g.out)
		}
		switch g.source {
		case rdGameDataFromPoB, rdPoBAuthored:
		case rdGameData:
			if g.lua != "" || g.dump == "" {
				t.Errorf("%s is game data from go-pob-data but has lua %q, dump %q", g.name, g.lua, g.dump)
			}
		case rdGameDataOverlay:
			if g.lua == "" || g.dump == "" {
				t.Errorf("%s overlays go-pob-data on a lua dumper but has lua %q, dump %q", g.name, g.lua, g.dump)
			}
		default:
			t.Errorf("%s is not classified as game data or a PoB-authored table read from the PoE2 pin", g.name)
		}
	}
}

func TestPoE2DataEmitRefuses(t *testing.T) {
	for _, tc := range []struct {
		name, table, body, want string
	}{
		{"unknown field", "bases", `[{"name":"A","type":"Ring","tags":["ring"],"newField":1}]`, "newField"},
		{"present zero quality", "bases", `[{"name":"A","type":"Ring","quality":0}]`, "quality = 0"},
		{"empty implicit", "bases", `[{"name":"A","type":"Ring","implicit":""}]`, `implicit = ""`},
		{"unsorted", "bases", `[{"name":"B","type":"Ring"},{"name":"A","type":"Ring"}]`, "not sorted"},
		{"empty", "gems", `[]`, "no gems"},
		{"empty legion", "legion", `[]`, "no legion nodes"},
		{"legion unknown field", "legion", `[{"id":"a","dn":"A","sa":1}]`, "sa"},
		{"legion no id", "legion", `[{"dn":"A"}]`, "no id"},
		{"gem id gap", "gems", `[{"id":"g","additionalGrantedEffectId2":"x"}]`, "gap"},
		{"item mods too few", "item-mods", `[{"category":"Item","id":"A","lines":["x"],"statOrder":[1]}]`, "did not load"},
		{"exclusive mods too few", "item-mods-exclusive", `[{"id":"A","lines":["x"],"statOrder":[1]}]`, "did not load"},
		{"mod scalability too few", "mod-scalability", `[{"line":"#","entries":[{"isScalable":true}]}]`, "did not load"},
		{"keyed bases unsorted", "bases", `[{"id":"b","name":"A","type":"Ring"},{"id":"a","name":"B","type":"Ring"}]`, "not sorted by id"},
		{"keyed base without id", "bases", `[{"id":"a","name":"A","type":"Ring"},{"name":"B","type":"Ring"}]`, "has no id"},
		{"renamed bases unsorted", "renamed-bases", `[{"old":"B","new":"X"},{"old":"A","new":"Y"}]`, "not sorted"},
		{"renamed bases empty", "renamed-bases", `[]`, "holds no renamed bases"},
		{"rune unsorted slot", "runes", `[{"rune":"R","slot":"b"},{"rune":"R","slot":"a"}]`, "not sorted"},
		{"constants string", "constants", `{"misc":{"a":"x"}}`, "holds 1 tables"},
		{"constants pair shape", "constants", `{"misc":{"a":1},"gameConstants":{"a":1},"characterConstants":{"a":1},"monsterConstants":{"a":1},"playerMinionIntrinsicStats":{"a":1},"monsterEvasionTable":[1],"monsterAccuracyTable":[1],"monsterLifeTable":[1],"monsterAllyLifeTable":[1],"monsterDamageTable":[1],"monsterAllyDamageTable":[1],"monsterArmourTable":[1],"monsterAilmentThresholdTable":[1],"monsterPoiseThresholdTable":[1],"monsterLeechResistanceTable":[1],"inevitableCritDamageBonusPerReroll":1,"minionLevelTable":[1],"goldRespecPrices":[1],"hollowPalmAddedPhys":[[1,2,3]],"totemLifeMult":{"1":1}}`, "not 2"},
		{"constants totem key", "constants", `{"misc":{"a":1},"gameConstants":{"a":1},"characterConstants":{"a":1},"monsterConstants":{"a":1},"playerMinionIntrinsicStats":{"a":1},"monsterEvasionTable":[1],"monsterAccuracyTable":[1],"monsterLifeTable":[1],"monsterAllyLifeTable":[1],"monsterDamageTable":[1],"monsterAllyDamageTable":[1],"monsterArmourTable":[1],"monsterAilmentThresholdTable":[1],"monsterPoiseThresholdTable":[1],"monsterLeechResistanceTable":[1],"inevitableCritDamageBonusPerReroll":1,"minionLevelTable":[1],"goldRespecPrices":[1],"hollowPalmAddedPhys":[[1,2]],"totemLifeMult":{"x":1}}`, "not a skill totem id"},
		{"constants scalar shape", "constants", `{"misc":{"a":1},"gameConstants":{"a":1},"characterConstants":{"a":1},"monsterConstants":{"a":1},"playerMinionIntrinsicStats":{"a":1},"monsterEvasionTable":[1],"monsterAccuracyTable":[1],"monsterLifeTable":[1],"monsterAllyLifeTable":[1],"monsterDamageTable":[1],"monsterAllyDamageTable":[1],"monsterArmourTable":[1],"monsterAilmentThresholdTable":[1],"monsterPoiseThresholdTable":[1],"monsterLeechResistanceTable":[1],"inevitableCritDamageBonusPerReroll":[1],"minionLevelTable":[1],"goldRespecPrices":[1],"hollowPalmAddedPhys":[[1,2]],"totemLifeMult":{"1":1}}`, "is not a number"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			switch tc.table {
			case "bases":
				_, _, err = p2eBases([]byte(tc.body))
			case "renamed-bases":
				_, err = p2eRenamedBases([]byte(tc.body))
			case "gems":
				_, err = p2eGems([]byte(tc.body))
			case "runes":
				_, err = p2eRunes([]byte(tc.body))
			case "constants":
				_, err = p2eConstants([]byte(tc.body))
			case "legion":
				_, err = p2eLegion([]byte(tc.body))
			case "item-mods":
				_, _, err = p2eItemMods([]byte(tc.body))
			case "mod-scalability":
				_, _, err = p2eModScalability([]byte(tc.body))
			case "item-mods-exclusive":
				_, _, err = p2eItemModsExclusive([]byte(tc.body))
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an error containing %q", err, tc.want)
			}
		})
	}
}

// TestPoE2DataEmitBoundary is the companion: a present non-zero and an absent field both emit.
func TestPoE2DataEmitBoundary(t *testing.T) {
	_, asset, err := p2eBases([]byte(`[{"name":"A","type":"Ring","quality":20,"armour":{"Evasion":30}},{"name":"B","type":"Ring"}]`))
	if err != nil {
		t.Fatal(err)
	}
	want := []pobdata.ItemBase{
		{Name: "A", Type: "Ring", Quality: 20, Armour: &pobdata.BaseArmour{Evasion: 30}},
		{Name: "B", Type: "Ring"},
	}
	encoded, err := pobdata.Encode(want)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(asset.encoded, encoded) {
		t.Errorf("the asset does not hold %+v", want)
	}
	if asset.path != pobdata.AssetPath(pobdata.ItemBasesTable, encoded) {
		t.Errorf("the asset is at %s, not named by its contents", asset.path)
	}
}
