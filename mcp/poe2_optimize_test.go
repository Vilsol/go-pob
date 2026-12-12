package mcp

import (
	"fmt"
	"strings"
	"testing"
)

// choiceOf is a result row's choice for a slot.
func choiceOf(row map[string]any, slot string) any {
	for _, c := range row["choices"].([]any) {
		if m := c.(map[string]any); m["slot"] == slot {
			return m["choice"]
		}
	}
	return nil
}

// checkRows compares every stat each row's delta reports with get_stats on the build the reference edits make for the
// row's choices, and the first row's objective with the best of every state.
func checkRows(t *testing.T, s *Server, h string, res map[string]any, objective string, edit func(row map[string]any), best float64) {
	t.Helper()
	list := rows(res)
	if len(list) < 3 {
		t.Fatalf("%d rows: %v", len(list), res)
	}
	for _, row := range list {
		var keys []string
		after := map[string]float64{}
		for _, d := range row["delta"].([]any) {
			m := d.(map[string]any)
			keys = append(keys, m["stat"].(string))
			after[m["stat"].(string)] = m["after"].(float64)
		}
		edit(row)
		got := stats2(t, s, h, keys...)
		call(t, s, "revert_build", map[string]any{"handle": h, "to_revision": res["revision"]})
		for _, k := range keys {
			if got[k] != after[k] {
				t.Errorf("%v: %s optimize %v, edits %v", row["choices"], k, after[k], got[k])
			}
		}
	}
	for _, d := range list[0]["delta"].([]any) {
		if m := d.(map[string]any); m["stat"] == objective && m["after"].(float64) != best {
			t.Errorf("rank 1 %s %v, best of every state %v", objective, m["after"], best)
		}
	}
}

// TestPoE2OptimizeItemsMatchEditItems scores every combination of two item slots on a PoE2 build; each row's numbers
// are those edit_items and get_stats give for its choices, rank 1 is the best state, and apply commits it.
func TestPoE2OptimizeItemsMatchEditItems(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	amulets := []string{"Astramentis, Stellar Amulet", "Choir of the Storm, Jade Amulet"}
	rings := []string{"Blackheart, Iron Ring"}
	args := map[string]any{"handle": h, "top": 5, "objective": map[string]any{"stat": mainDPS}, "slots": []any{
		map[string]any{"kind": "item", "slot": "Amulet", "uniques": amulets},
		map[string]any{"kind": "item", "slot": "Ring 1", "uniques": rings},
	}}
	res := call(t, s, "optimize", args)
	space := res["space"].(map[string]any)
	if res["game"] != "poe2" || space["method"] != "exhaustive" || space["size"] != float64(6) || res["proven_optimal"] != true {
		t.Fatalf("game %v space %v proven %v", res["game"], space, res["proven_optimal"])
	}
	equip := func(amulet, ring string) {
		var o []any
		if amulet != "" {
			o = append(o, map[string]any{"op": "equip_unique", "name": amulet, "slot": "Amulet"})
		}
		if ring != "" {
			o = append(o, map[string]any{"op": "equip_unique", "name": ring, "slot": "Ring 1"})
		}
		if len(o) > 0 {
			call(t, s, "edit_items", map[string]any{"handle": h, "ops": o})
		}
	}
	best := -1.0
	for _, a := range append([]string{""}, amulets...) {
		for _, r := range append([]string{""}, rings...) {
			equip(a, r)
			best = max(best, stats2(t, s, h, mainDPS)[mainDPS])
			call(t, s, "revert_build", map[string]any{"handle": h, "to_revision": 0})
		}
	}
	unique := func(c any) string {
		if strings.HasPrefix(c.(string), "(current)") {
			return ""
		}
		return c.(string)
	}
	checkRows(t, s, h, res, mainDPS, func(row map[string]any) {
		equip(unique(choiceOf(row, "Amulet")), unique(choiceOf(row, "Ring 1")))
	}, best)
	args["apply"] = true
	if applied := call(t, s, "optimize", args); applied["applied"] == nil || stats2(t, s, h, mainDPS)[mainDPS] != best {
		t.Fatalf("apply: %v, MainDPS %v, best %v", applied["applied"], stats2(t, s, h, mainDPS)[mainDPS], best)
	}
}

// TestPoE2OptimizeSupportsAndGemMatchEditSkills scores every pick of one support from two current ones and two
// candidates, by every level and quality of the active gem; each row's numbers are those edit_skills and get_stats give
// for its choices: a candidate set in the first freed support's place, a support left unpicked removed.
func TestPoE2OptimizeSupportsAndGemMatchEditSkills(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	call(t, s, "edit_skills", map[string]any{"handle": h, "ops": ops(
		map[string]any{"op": "add_gem", "group": 1, "gem": "Lightning Attunement"},
		map[string]any{"op": "add_gem", "group": 1, "gem": "Arcane Surge"})})
	current := []string{"Lightning Attunement", "Arcane Surge"}
	args := map[string]any{"handle": h, "top": 5, "objective": map[string]any{"stat": mainDPS}, "slots": []any{
		map[string]any{"kind": "supports", "k": 1, "candidates": []string{"Cold Attunement", "Elemental Penetration"}},
		map[string]any{"kind": "gem", "gem": "Spark", "levels": []int{10, 20}, "qualities": []int{0, 20}},
	}}
	res := call(t, s, "optimize", args)
	space := res["space"].(map[string]any)
	if space["method"] != "exhaustive" || space["size"].(float64) < 12 || res["proven_optimal"] != true {
		t.Fatalf("space %v proven %v", space, res["proven_optimal"])
	}
	edit := func(pick string, level, quality int) {
		var o []any
		switch pick {
		case current[0]:
			o = append(o, map[string]any{"op": "remove_gem", "group": 1, "gem": current[1]})
		case current[1]:
			o = append(o, map[string]any{"op": "remove_gem", "group": 1, "gem": current[0]})
		default:
			o = append(o, map[string]any{"op": "set_gems", "group": 1, "gems": []string{"Spark", pick, current[1]}},
				map[string]any{"op": "remove_gem", "group": 1, "gem": current[1]})
		}
		if level > 0 {
			o = append(o, map[string]any{"op": "set_gem_level", "group": 1, "gem": "Spark", "level": level, "quality": quality})
		}
		call(t, s, "edit_skills", map[string]any{"handle": h, "ops": o})
	}
	best := -1.0
	for _, pick := range append(current, "Cold Attunement", "Elemental Penetration") {
		for _, l := range []int{0, 10, 20} {
			for _, q := range []int{0, 20} {
				edit(pick, l, q)
				best = max(best, stats2(t, s, h, mainDPS)[mainDPS])
				call(t, s, "revert_build", map[string]any{"handle": h, "to_revision": res["revision"]})
			}
		}
	}
	checkRows(t, s, h, res, mainDPS, func(row map[string]any) {
		var level, quality int
		if _, err := fmt.Sscanf(choiceOf(row, "gem g1 Spark").(string), "Spark level %d quality %d", &level, &quality); err != nil {
			t.Fatal(err)
		}
		edit(choiceOf(row, "supports g1").([]any)[0].(string), level, quality)
	}, best)
	args["apply"] = true
	if applied := call(t, s, "optimize", args); applied["applied"] == nil || stats2(t, s, h, mainDPS)[mainDPS] != best {
		t.Fatalf("apply: %v, MainDPS %v, best %v", applied["applied"], stats2(t, s, h, mainDPS)[mainDPS], best)
	}
}

// TestPoE2OptimizeRefusesWhatItCannotSearch: passives without their paths, prices and corrupted gems answer the named
// error.
func TestPoE2OptimizeRefusesWhatItCannotSearch(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	obj := map[string]any{"stat": mainDPS}
	for name, args := range map[string]map[string]any{
		"nodes":     {"handle": h, "objective": obj, "slots": []any{map[string]any{"kind": "nodes", "candidates": []string{"51184"}, "path": false}}},
		"BuildCost": {"handle": h, "objective": map[string]any{"stat": "BuildCost", "goal": "minimize"}, "slots": []any{map[string]any{"kind": "item", "slot": "Amulet", "uniques": []string{"Astramentis, Stellar Amulet"}}}},
		"corrupted": {"handle": h, "objective": obj, "slots": []any{map[string]any{"kind": "gem", "gem": "Spark", "corrupted": true}}},
	} {
		if e := callErr(t, s, "optimize", args); e.Code != CodeUnsupportedForPoE2 || e.Game != "poe2" {
			t.Errorf("%s: %s %s", name, e.Code, e.Message)
		}
	}
	e := callErr(t, s, "optimize", map[string]any{"handle": h, "objective": obj, "slots": []any{map[string]any{"kind": "item", "slot": "Ring 1", "uniques": []string{"Astramentis, Stellar Amulet"}}}})
	if e.Code != CodeInvalidSlot || len(e.ValidSlots) == 0 || e.SlotIndex == nil {
		t.Errorf("amulet in a ring slot: %s %v", e.Code, e.ValidSlots)
	}
}
