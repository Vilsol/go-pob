package mcp

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	exposition2 "github.com/Vilsol/go-pob/wasm2/exposition"
)

func auditOf2(t *testing.T, s *Server, h string) []map[string]any {
	t.Helper()
	res := call(t, s, "get_build", map[string]any{"handle": h, "section": "warnings"})
	list := res["audit"].([]any)
	out := make([]map[string]any, 0, len(list))
	for _, f := range list {
		out = append(out, f.(map[string]any))
	}
	return out
}

func findingsOf(list []map[string]any, kind string) []map[string]any {
	var out []map[string]any
	for _, f := range list {
		if f["kind"] == kind {
			out = append(out, f)
		}
	}
	return out
}

func auditAdded(res map[string]any, sub string) []string {
	var out []string
	for _, w := range res["warnings_added"].([]any) {
		if strings.Contains(w.(string), sub) {
			out = append(out, w.(string))
		}
	}
	return out
}

func newBuild2(t *testing.T, s *Server, level int) string {
	t.Helper()
	return call(t, s, "new_build", map[string]any{"class": "Huntress", "level": level, "game": "poe2"})["handle"].(string)
}

func TestPoE2AuditLineageSupportOnTwoSkills(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	res := call(t, s, "edit_skills", map[string]any{"handle": h, "ops": []any{
		map[string]any{"op": "add_gem", "group": 1, "gem": "Elemental Penetration"},
		map[string]any{"op": "add_group", "gems": []string{"Fireball", "Elemental Penetration"}},
	}})
	if lines := auditAdded(res, "Elemental Penetration"); len(lines) != 0 {
		t.Fatalf("a support on two skills is flagged; PoB sets no limit on it: %v", lines)
	}
	res = call(t, s, "edit_skills", map[string]any{"handle": h, "ops": []any{
		map[string]any{"op": "add_gem", "group": 1, "gem": "Uhtred's Omen"},
		map[string]any{"op": "add_gem", "group": 2, "gem": "Uhtred's Omen"},
	}})
	lines := auditAdded(res, "You have too many Uhtred's Omen lineage support gems allocated. Max allowed is 1. Locations: ")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "error: ") {
		t.Fatalf("warnings_added: %v", res["warnings_added"])
	}
	if f := findingsOf(auditOf2(t, s, h), "lineage_supports"); len(f) != 1 || f[0]["severity"] != "error" {
		t.Fatalf("audit: %v", f)
	}
	call(t, s, "edit_skills", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "disable_group", "group": 2}}})
	if f := findingsOf(auditOf2(t, s, h), "lineage_supports"); len(f) != 0 {
		t.Fatalf("a disabled group still counts: %v", f)
	}
}

func TestPoE2AuditQuestRewardsAboveLevel(t *testing.T) {
	s := testServer2(t)
	h := newBuild2(t, s, 14)
	quests := findingsOf(auditOf2(t, s, h), "quest_reward")
	var spirit, early bool
	for _, f := range quests {
		m := f["message"].(string)
		if f["severity"] != "warning" || !strings.Contains(m, "counted at character level 14") {
			t.Fatalf("quest finding: %v", f)
		}
		spirit = spirit || strings.Contains(m, "Kriar Village (Lythara, area level 61: +40 to Spirit)")
		early = early || strings.Contains(m, "Clearfell") || strings.Contains(m, "Freythorn")
	}
	if !spirit || early {
		t.Fatalf("quest findings at level 14 (Kriar Village %v, an area at or below 14 %v): %v", spirit, early, quests)
	}
	res := call(t, s, "edit_build", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "set_config", "var": "questInterlude 3Kriar VillageLythara", "value": false}}})
	removed, _ := json.Marshal(res["warnings_removed"])
	if !strings.Contains(string(removed), "Kriar Village") {
		t.Fatalf("turning the reward off does not remove its finding: %s", removed)
	}
}

func TestPoE2AuditPassivesAboveLevel(t *testing.T) {
	s := testServer2(t)
	h := newBuild2(t, s, 1)
	found := call(t, s, "search_data", map[string]any{"handle": h, "kind": "node", "query": "projectile damage", "limit": 20})
	var id float64
	for _, r := range found["results"].([]any) {
		if pc, ok := r.(map[string]any)["path_cost"].(float64); ok && pc >= 3 {
			id = r.(map[string]any)["id"].(float64)
			break
		}
	}
	if id == 0 {
		t.Fatal("no node three or more points away")
	}
	res := call(t, s, "edit_tree", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "allocate", "node": id}}})
	if lines := auditAdded(res, "passive points allocated"); len(lines) != 1 || !strings.HasPrefix(lines[0], "warning: ") {
		t.Fatalf("warnings_added: %v", res["warnings_added"])
	}
	if pt := res["points"].(map[string]any); pt["allowed_at_level"].(float64) != 2 || pt["used"].(float64) < 3 {
		t.Fatalf("points at level 1: %v", pt)
	}
	res = call(t, s, "edit_build", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "set_level", "level": 30}}})
	if removed, _ := json.Marshal(res["warnings_removed"]); !strings.Contains(string(removed), "passive points allocated") {
		t.Fatalf("level 30 keeps the points warning: %s", removed)
	}
}

// The furthest a character of the 1.0 ladder is above one passive per level, by level, against every quest at level 14.
func TestPoE2AllowedAtLevel(t *testing.T) {
	for _, c := range []struct{ level, above int }{{19, 4}, {29, 10}, {39, 12}, {49, 16}, {51, 18}, {56, 24}, {95, 25}, {98, 26}} {
		if n := allowedAtLevel2(c.level, 0); n < c.level-1+c.above {
			t.Errorf("level %d allows %d; real characters hold %d", c.level, n, c.level-1+c.above)
		}
	}
	if n := allowedAtLevel2(14, 0); n != 13+4 {
		t.Errorf("level 14 allows %d, want its 13 and the two quests within ten levels", n)
	}
	if n := allowedAtLevel2(100, 3); n != 99+24+2+3 {
		t.Errorf("level 100 with 3 extra allows %d", n)
	}
}

const magicRingTwoSuffixes = `Rarity: MAGIC
Iron Ring of the Brute
Iron Ring
Item Level: 14
Implicits: 1
Adds 1 to 4 Physical Damage to Attacks
+12% to Cold Resistance
+10 to Strength`

// Each line alone is a prefix; a hybrid suffix also carries the first, with an attribute line this spear lacks.
const magicSpearTwoPrefixes = `Rarity: MAGIC
Hunting Spear of Shocks
Item Level: 14
LevelReq: 10
Implicits: 1
20% chance to Maim on Hit
55% increased Physical Damage
Adds 1 to 16 Lightning Damage`

const highFlask = `Rarity: MAGIC
Transcendent Life Flask
Transcendent Life Flask
Implicits: 0`

func TestPoE2AuditItems(t *testing.T) {
	s := testServer2(t)
	h := newBuild2(t, s, 14)
	res := call(t, s, "edit_items", map[string]any{"handle": h, "ops": []any{
		map[string]any{"op": "equip_text", "slot": "Ring 1", "text": magicRingTwoSuffixes},
		map[string]any{"op": "equip_text", "slot": "Flask 1", "text": highFlask},
	}})
	if lines := auditAdded(res, "has 2 suffixes (at most 1)"); len(lines) != 1 || !strings.HasPrefix(lines[0], "error: ") {
		t.Fatalf("affix count: %v", res["warnings_added"])
	}
	if lines := auditAdded(res, "Transcendent Life Flask in Flask 1 requires level"); len(lines) != 1 {
		t.Fatalf("level requirement: %v", res["warnings_added"])
	}
	res = call(t, s, "edit_items", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "equip_text", "slot": "Weapon 1", "text": magicSpearTwoPrefixes}}})
	if lines := auditAdded(res, "has 2 prefixes (at most 1)"); len(lines) != 1 || !strings.HasPrefix(lines[0], "error: ") {
		t.Fatalf("two prefixes, one of them also half of a hybrid suffix: %v", res["warnings_added"])
	}
	fixed := strings.Replace(magicRingTwoSuffixes, "+10 to Strength", "Adds 1 to 12 Lightning damage to Attacks", 1)
	res = call(t, s, "edit_items", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "equip_text", "slot": "Ring 1", "text": fixed}}})
	if removed, _ := json.Marshal(res["warnings_removed"]); !strings.Contains(string(removed), "suffixes") {
		t.Fatalf("a prefix and a suffix still flagged: %s", removed)
	}
}

const rareBelt = `Rarity: RARE
Test Lash
Heavy Belt
Item Level: 80
LevelReq: 63
Implicits: 0
{fractured}30% increased Charm Charges gained
+150 to maximum Life
+25% to Lightning Resistance
+15% to Chaos Resistance
12 to 20 Physical Thorns damage
{desecrated}Life Flasks gain 0.12 charges per Second`

// Each three defence lines are one affix; read line by line they are more than three prefixes.
const rareVestments = `Rarity: RARE
Test Shell
Mail Vestments
Item Level: 22
Implicits: 0
{fractured}+21 to Armour
{fractured}+7 to maximum Energy Shield
{fractured}24% increased Armour and Energy Shield
+19 to Armour
+14 to maximum Energy Shield
+10% to Fire Resistance
+50 to Stun Threshold
2 to 4 Physical Thorns damage`

func TestPoE2AuditRareAffixes(t *testing.T) {
	s := testServer2(t)
	h := newBuild2(t, s, 70)
	equip := func(slot, text string) map[string]any {
		return call(t, s, "edit_items", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "equip_text", "slot": slot, "text": text}}})
	}
	for slot, text := range map[string]string{"Belt": rareBelt, "Body Armour": rareVestments} {
		if lines := auditAdded(equip(slot, text), "(at most 3)"); len(lines) != 0 {
			t.Errorf("%s: %v", slot, lines)
		}
	}
	prefixes := strings.Replace(rareBelt, "+15% to Chaos Resistance", "+60 to Armour", 1)
	if lines := auditAdded(equip("Belt", prefixes), "has 4 prefixes (at most 3)"); len(lines) != 1 {
		t.Fatalf("four prefixes: %v", lines)
	}
	equip("Belt", rareBelt)
	four := strings.Replace(rareBelt, "+150 to maximum Life", "+20% to Cold Resistance", 1)
	if lines := auditAdded(equip("Belt", four), "has 4 suffixes (at most 3)"); len(lines) != 1 || !strings.HasPrefix(lines[0], "error: ") {
		t.Fatalf("four suffixes: %v", lines)
	}
}

func TestPoE2AuditItemLevelFromText(t *testing.T) {
	s := testServer2(t)
	h := newBuild2(t, s, 60)
	res := call(t, s, "edit_items", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "equip_text", "slot": "Belt", "text": rareBelt}}})
	if lines := auditAdded(res, "Heavy Belt in Belt requires level 63"); len(lines) != 1 || !strings.HasPrefix(lines[0], "warning: ") {
		t.Fatalf("a requirement above the base's: %v", res["warnings_added"])
	}
}

func TestPoE2ManaUse(t *testing.T) {
	p := &poe2Calc{out: &exposition2.Outputs{Output: map[string]float64{
		"ManaPerSecondCost": 20, "ManaRegenRecovery": 6, "ManaLeechGainRate": 4, "ManaUnreserved": 100,
	}}}
	if m := manaUse2(p); m == nil || m["lasts_seconds"] != 10.0 || m["cost_per_second"] != 20.0 {
		t.Fatalf("mana use: %v", m)
	}
	p.out.Output["ManaLeechGainRate"] = 14
	if m := manaUse2(p); m != nil {
		t.Fatalf("recovery above cost still listed: %v", m)
	}
}

func TestPoE2UnreadConfigOnImport(t *testing.T) {
	s := testServer2(t)
	raw, err := os.ReadFile(poe2Fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	xml := strings.Replace(string(raw), `<ConfigSet id="1" title="Default">`, `<ConfigSet id="1" title="Default">
			<Input name="questTattoo1UsedMaster" string="Tattoo1_2Used"/>`, 1)
	res := call(t, s, "import_build", map[string]any{"source": xml})
	if u, _ := json.Marshal(res["unread_config"]); string(u) != `["questTattoo1UsedMaster"]` {
		t.Fatalf("unread_config: %s (%v)", u, res["import_warnings"])
	}
	h := res["handle"].(string)
	call(t, s, "edit_build", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "unset_config", "var": "questTattoo1UsedMaster"}}})
	if f := findingsOf(auditOf2(t, s, h), "config_unread"); len(f) != 0 {
		t.Fatalf("unset_config left it: %v", f)
	}
}

func TestPoE2ExportRefusesAuditErrors(t *testing.T) {
	s := testServer2(t)
	h := newBuild2(t, s, 14)
	call(t, s, "edit_items", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "equip_text", "slot": "Flask 1", "text": highFlask}}})
	e := callErr(t, s, "export_build", map[string]any{"handle": h, "format": "xml"})
	if e.Code != CodeAuditErrors || len(e.Candidates) != 1 {
		t.Fatalf("export: %v %s %v", e.Code, e.Message, e.Candidates)
	}
	res := call(t, s, "export_build", map[string]any{"handle": h, "format": "xml", "accept_warnings": "a leveling plan, the flask comes later"})
	xml := res["xml"].(string)
	if !strings.Contains(xml, "Exported with audit errors accepted: a leveling plan, the flask comes later") || !strings.Contains(xml, "Transcendent Life Flask in Flask 1 requires level") {
		t.Fatal("the reason and the error are not in the exported notes")
	}
	if notes := call(t, s, "get_build", map[string]any{"handle": h, "section": "notes"})["notes"]; notes != "" {
		t.Fatalf("export changed the handle's notes: %q", notes)
	}
}
