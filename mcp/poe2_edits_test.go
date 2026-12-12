package mcp

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func mainSkill2Name(t *testing.T, s *Server, h string) string {
	t.Helper()
	sum := call(t, s, "get_build", map[string]any{"handle": h, "section": "summary"})
	ms, _ := sum["main_skill"].(map[string]any)
	name, _ := ms["name"].(string)
	return name
}

func groupNumber2(t *testing.T, s *Server, h, label string) int {
	t.Helper()
	for _, cursor := range []string{"g0", "g5", "g10", "g15"} {
		res := call(t, s, "get_build", map[string]any{"handle": h, "section": "skills", "cursor": cursor})
		for _, g := range res["groups"].([]any) {
			if m := g.(map[string]any); m["label"] == label {
				return int(m["group"].(float64))
			}
		}
		if res["next_cursor"] == nil {
			break
		}
	}
	t.Fatalf("no socket group %q", label)
	return 0
}

func opList2(o ...map[string]any) []any {
	out := make([]any, len(o))
	for i, v := range o {
		out[i] = v
	}
	return out
}

func renumbered(res map[string]any) map[string][2]int {
	out := map[string][2]int{}
	sg, _ := res["socket_groups"].(map[string]any)
	rows, _ := sg["renumbered"].([]any)
	for _, r := range rows {
		m := r.(map[string]any)
		out[m["label"].(string)] = [2]int{int(m["from"].(float64)), int(m["to"].(float64))}
	}
	return out
}

// A passive and an item that grant a skill add a group at the end and, removed, renumber the groups after theirs;
// the main group follows its group through the edit and every calculation after it, and the result says who moved.
func TestPoE2SocketGroupsFollowGrantedSkills(t *testing.T) {
	s := testServer2(t)
	h := call(t, s, "new_build", map[string]any{"game": "poe2", "class": "Gemling Legionnaire", "level": 90})["handle"].(string)

	res := call(t, s, "edit_tree", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "allocate", "node": 11641})})
	if sg, _ := res["socket_groups"].(map[string]any); sg["added"] == nil {
		t.Fatalf("allocating a node that grants a skill reports no added group: %v", res["socket_groups"])
	}
	call(t, s, "edit_skills", map[string]any{"handle": h, "ops": opList2(
		map[string]any{"op": "add_group", "gems": []string{"Berserk"}},
		map[string]any{"op": "add_group", "gems": []string{"Spark"}},
	)})
	spark := groupNumber2(t, s, h, "Spark")
	call(t, s, "edit_skills", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "set_main", "group": spark})})
	if got := mainSkill2Name(t, s, h); got != "Spark" {
		t.Fatalf("set_main %d: main skill %q", spark, got)
	}

	res = call(t, s, "edit_tree", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "deallocate", "node": 11641})})
	if got := renumbered(res)["Spark"]; got != [2]int{spark, spark - 1} {
		t.Fatalf("deallocate: Spark renumbered %v, want %d -> %d: %v", got, spark, spark-1, res["socket_groups"])
	}
	for _, lvl := range []int{91, 90} {
		call(t, s, "edit_build", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "set_level", "level": lvl})})
		if got := mainSkill2Name(t, s, h); got != "Spark" {
			t.Fatalf("after the node's group left and set_level %d: main skill %q, want Spark", lvl, got)
		}
	}

	call(t, s, "edit_items", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "equip_unique", "name": "Sacred Flame", "slot": "Weapon 1"})})
	call(t, s, "edit_skills", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "add_group", "gems": []string{"Fireball"}})})
	fireball := groupNumber2(t, s, h, "Fireball")
	call(t, s, "edit_skills", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "set_main", "group": fireball})})
	res = call(t, s, "edit_items", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "unequip", "slot": "Weapon 1"})})
	if got := renumbered(res)["Fireball"]; got != [2]int{fireball, fireball - 1} {
		t.Fatalf("unequip: Fireball renumbered %v, want %d -> %d: %v", got, fireball, fireball-1, res["socket_groups"])
	}
	for _, lvl := range []int{91, 90} {
		call(t, s, "edit_build", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "set_level", "level": lvl})})
		if got := mainSkill2Name(t, s, h); got != "Fireball" {
			t.Fatalf("after the item's group left and set_level %d: main skill %q, want Fireball", lvl, got)
		}
	}
	call(t, s, "edit_skills", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "set_main", "group": groupNumber2(t, s, h, "Spark")})})
	if got := mainSkill2Name(t, s, h); got != "Spark" {
		t.Fatalf("set_main on Spark's new number: main skill %q", got)
	}
}

const moriorWithRunes = `Rarity: UNIQUE
Morior Invictus
Grand Regalia
Quality: 20
Sockets: S S S S S
Rune: Soul Core of Tacati
Rune: Soul Core of Tacati
Rune: Soul Core of Tacati
Rune: Soul Core of Tacati
Rune: Soul Core of Tacati
Implicits: 0
352% increased Armour, Evasion and Energy Shield
+50 to maximum Life per Socket filled
10% increased Global Armour, Evasion and Energy Shield per Socket filled
+14 to Spirit per Socket filled`

const plainRareArmour = `Rarity: RARE
Doom Shell
Grand Regalia
Item Level: 80
+80 to maximum Life
+30% to Fire Resistance`

// equip_text over an item with runes gives the new item only what its own text says: the same stats as equipping
// it into the empty slot.
func TestPoE2EquipTextCarriesOnlyItsOwnRunes(t *testing.T) {
	s := testServer2(t)
	want := func() map[string]float64 {
		h := importPoE2(t, s)
		call(t, s, "edit_items", map[string]any{"handle": h, "ops": opList2(
			map[string]any{"op": "unequip", "slot": "Body Armour"},
			map[string]any{"op": "equip_text", "text": plainRareArmour, "slot": "Body Armour"},
		)})
		return stats2(t, s, h)
	}()

	h := importPoE2(t, s)
	base := stats2(t, s, h, "ChaosResist")["ChaosResist"]
	call(t, s, "edit_items", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "equip_text", "text": moriorWithRunes, "slot": "Body Armour"})})
	if got := stats2(t, s, h, "ChaosResist")["ChaosResist"]; got <= base {
		t.Fatalf("control: Morior Invictus's Tacati runes give no Chaos Resistance (%v, without %v)", got, base)
	}
	call(t, s, "edit_items", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "equip_text", "text": plainRareArmour, "slot": "Body Armour"})})
	got := stats2(t, s, h)
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %v over Morior Invictus, %v in the empty slot", k, got[k], v)
		}
	}
	items := call(t, s, "get_build", map[string]any{"handle": h, "section": "items"})
	b, _ := json.Marshal(items["items"])
	if strings.Contains(string(b), "Bonded") {
		t.Errorf("the rare picked up a rune's Bonded mod: %s", b)
	}
}

// The slots edit_items lists for a jewel are the ones it accepts, the tree's jewel sockets included.
func TestPoE2JewelSocketsListedAreAccepted(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	call(t, s, "edit_tree", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "allocate", "node": 7960})})
	jewel := "Rarity: RARE\nGlow Spark\nSapphire\nItem Level: 80\n+30% to Cold Resistance"
	e := callErr(t, s, "edit_items", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "equip_text", "text": jewel, "slot": "Ring 1"})})
	if e.Code != CodeInvalidSlot || !slices.Contains(e.ValidSlots, "Jewel 7960") {
		t.Fatalf("a jewel in Ring 1: %s, valid slots %v", e.Code, e.ValidSlots)
	}
	for _, slot := range e.ValidSlots {
		res := call(t, s, "edit_items", map[string]any{"handle": h, "dry_run": true, "ops": opList2(map[string]any{"op": "equip_text", "text": jewel, "slot": slot})})
		if applied, _ := json.Marshal(res["applied"]); !strings.Contains(string(applied), "in "+slot) {
			t.Fatalf("listed slot %s: %v", slot, res)
		}
	}
	base := stats2(t, s, h, "ColdResist")["ColdResist"]
	res := call(t, s, "edit_items", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "equip_text", "text": jewel, "slot": "Jewel 7960"})})
	if _, a, ok := delta2Of(res, "ColdResist"); !ok || a != base+30 {
		t.Fatalf("the jewel in Jewel 7960: ColdResist %v -> %v: %v", base, a, res["delta"])
	}
	res = call(t, s, "edit_items", map[string]any{"handle": h, "ops": opList2(map[string]any{"op": "unequip", "slot": "Jewel 7960"})})
	if _, a, ok := delta2Of(res, "ColdResist"); !ok || a != base {
		t.Fatalf("unequip Jewel 7960: ColdResist -> %v, want %v: %v", a, base, res["delta"])
	}
}

// A batch over the ops limit is refused whole, and the refusal says how to send it.
func TestOpsLimitRefusalSaysHowToSplit(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	batch := make([]any, 13)
	for i := range batch {
		batch[i] = map[string]any{"op": "set_main", "group": 1}
	}
	e := callErr(t, s, "edit_skills", map[string]any{"handle": h, "ops": batch})
	if e.Code != CodeInvalidArgument || !strings.Contains(e.Message, "none was applied") || !strings.Contains(e.Message, "first 10, then the other 3") {
		t.Fatalf("13 ops: %s %q", e.Code, e.Message)
	}
}
