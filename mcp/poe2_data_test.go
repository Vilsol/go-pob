package mcp

import (
	"slices"
	"strings"
	"testing"
)

func searchRow(t *testing.T, res map[string]any, name string) map[string]any {
	t.Helper()
	for _, r := range res["results"].([]any) {
		if row := r.(map[string]any); row["name"] == name {
			return row
		}
	}
	t.Fatalf("no %s row in %v", name, res["results"])
	return nil
}

// Fireball's levelRequirement per level in PoB-PoE2's act_int.lua: level 8 needs 26, level 9 31, level 20 90.
func TestPoE2GemSearchLevelRequirement(t *testing.T) {
	s := testServer2(t)
	for _, c := range []struct {
		args       map[string]any
		level, req float64
	}{
		{map[string]any{"kind": "gem", "game": "poe2", "query": "fireball"}, 20, 90},
		{map[string]any{"kind": "gem", "game": "poe2", "query": "fireball", "max_level_req": 30}, 8, 26},
		{map[string]any{"kind": "gem", "game": "poe2", "query": "fireball", "max_level_req": 31}, 9, 31},
	} {
		res := call(t, s, "search_data", c.args)
		row := searchRow(t, res, "Fireball")
		if row["gem_level"] != c.level || row["level_req"] != c.req || row["max_level"] != float64(20) || row["tier"] != float64(3) {
			t.Errorf("%v: row %v, want gem_level %v level_req %v max_level 20 tier 3", c.args, row, c.level, c.req)
		}
		if basis, _ := res["gem_level_basis"].(string); basis == "" {
			t.Errorf("%v: no gem_level_basis", c.args)
		}
	}
}

// Muster is a support gem: kind=gem finds nothing and says kind=support does.
func TestGemSearchPointsAtOtherKind(t *testing.T) {
	s := testServer2(t)
	res := call(t, s, "search_data", map[string]any{"kind": "gem", "game": "poe2", "query": "muster"})
	if hint, _ := res["hint"].(string); res["total"] != float64(0) || !strings.Contains(hint, "kind=support") {
		t.Errorf("kind=gem muster: %v", res)
	}
	searchRow(t, call(t, s, "search_data", map[string]any{"kind": "support", "game": "poe2", "query": "muster"}), "Muster")
	res = call(t, s, "search_data", map[string]any{"kind": "gem", "query": "multistrike"})
	if hint, _ := res["hint"].(string); !strings.Contains(hint, "kind=support") {
		t.Errorf("PoE1 kind=gem multistrike: %v", res)
	}
	res = call(t, s, "search_data", map[string]any{"kind": "gem", "game": "poe2", "query": "zzqx"})
	if hint, _ := res["hint"].(string); strings.Contains(hint, "kind=support") {
		t.Errorf("a query nothing matches names the other kind: %v", res)
	}
}

// PoB-PoE2's point display max is 99 + the quest rewards' 24 passive points + ExtraPoints, at every level.
func TestPoE2PointsNamed(t *testing.T) {
	s := testServer2(t)
	for _, level := range []int{10, 90} {
		res := call(t, s, "new_build", map[string]any{"class": "Sorceress", "game": "poe2", "level": level})
		pts := res["summary"].(map[string]any)["points"].(map[string]any)
		if pts["max"] != float64(123) || pts["max_from_levels"] != float64(99) || pts["max_from_quests"] != float64(24) || pts["extra_points"] != float64(0) {
			t.Errorf("level %d: points %v", level, pts)
		}
		if note, _ := pts["note"].(string); !strings.Contains(note, "every character level") {
			t.Errorf("level %d: note %q", level, note)
		}
		if ws, _ := pts["weapon_set_used"].([]any); len(ws) != 2 {
			t.Errorf("level %d: weapon_set_used %v", level, pts["weapon_set_used"])
		}
	}
}

func TestRequirementWarningNamesItem(t *testing.T) {
	s := testServer2(t)
	for _, c := range []struct {
		build map[string]any
		want  string
	}{
		{map[string]any{"class": "Sorceress", "game": "poe2", "level": 10}, "You do not meet the Strength requirement of Kaom's Heart, Conqueror Plate"},
		{map[string]any{"class": "Witch", "level": 10}, "You do not meet the Strength requirement of Kaom's Heart, Glorious Plate"},
	} {
		h := call(t, s, "new_build", c.build)["handle"].(string)
		res := call(t, s, "edit_items", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "equip_unique", "slot": "Body Armour", "name": "Kaom's Heart"}}})
		added, _ := res["warnings_added"].([]any)
		if !slices.Contains(added, any(c.want)) {
			t.Errorf("%v: warnings_added %v, want %q", c.build["class"], added, c.want)
		}
	}
}

func TestPoE2EditsOtherWeaponSet(t *testing.T) {
	s := testServer2(t)
	h := call(t, s, "new_build", map[string]any{"class": "Warrior", "game": "poe2", "level": 90})["handle"].(string)
	call(t, s, "edit_items", map[string]any{"handle": h, "ops": []any{
		map[string]any{"op": "craft", "base": "Wooden Club", "slot": "Weapon 1"},
		map[string]any{"op": "craft", "base": "Smithing Hammer", "slot": "Weapon 1 Swap"},
	}})
	slots := map[string]string{}
	for _, it := range call(t, s, "get_build", map[string]any{"handle": h, "section": "items"})["items"].([]any) {
		m := it.(map[string]any)
		slots[m["slot"].(string)] = m["base"].(string)
	}
	if slots["Weapon 1"] != "Wooden Club" {
		t.Errorf("weapon set 1 is not the active set after editing set 2: %v", slots)
	}
	b := call(t, s, "export_build", map[string]any{"handle": h, "format": "xml"})
	if xml, _ := b["xml"].(string); !strings.Contains(xml, `name="Weapon 1 Swap"`) {
		t.Errorf("no Weapon 1 Swap slot in the export")
	}
	e := callErr(t, s, "edit_items", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "unequip", "slot": "Weapon 1 Set 3"}}})
	if e.Code != CodeInvalidSlot || !strings.Contains(e.Message, "weapon set 3") {
		t.Errorf("set 3 on a two-set build: %v", e)
	}
}

func TestPoE1EditTreeRefusesAttribute(t *testing.T) {
	s := testServer2(t)
	h := call(t, s, "new_build", map[string]any{"class": "Marauder", "level": 10})["handle"].(string)
	e := callErr(t, s, "edit_tree", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "allocate", "node": "Heart of the Warrior", "attribute": "Dexterity"}}})
	if e.Code != CodeInvalidArgument || !strings.Contains(e.Message, "attribute") {
		t.Errorf("PoE1 allocate with attribute: %v", e)
	}
}
