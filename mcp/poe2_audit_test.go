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
		if pc, ok := r.(map[string]any)["path_cost"].(float64); ok && pc >= 2 {
			id = r.(map[string]any)["id"].(float64)
			break
		}
	}
	if id == 0 {
		t.Fatal("no node two or more points away")
	}
	res := call(t, s, "edit_tree", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "allocate", "node": id}}})
	if lines := auditAdded(res, "passive points allocated"); len(lines) != 1 || !strings.HasPrefix(lines[0], "warning: ") {
		t.Fatalf("warnings_added: %v", res["warnings_added"])
	}
	if pt := res["points"].(map[string]any); pt["allowed_at_level"].(float64) != 0 || pt["used"].(float64) < 2 {
		t.Fatalf("points at level 1: %v", pt)
	}
	res = call(t, s, "edit_build", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "set_level", "level": 30}}})
	if removed, _ := json.Marshal(res["warnings_removed"]); !strings.Contains(string(removed), "passive points allocated") {
		t.Fatalf("level 30 keeps the points error: %s", removed)
	}
}

// allowedAtLevel2 is the most passives whose estimate (Build.lua:1040-1043, replayed here) stays at the level.
func TestPoE2AllowedAtLevelInvertsTheEstimate(t *testing.T) {
	acts := acts2()
	estimate := func(used, extra int) int {
		for act := 1; ; act++ {
			level := min(max(used+1-acts[act-1].questPoints-extra, acts[act-1].level), 100)
			if act == len(acts) || level <= acts[act].level {
				return level
			}
		}
	}
	for _, extra := range []int{0, 3} {
		for level := 1; level < 100; level++ {
			n := allowedAtLevel2(level, extra)
			if estimate(n, extra) > level || estimate(n+1, extra) <= level {
				t.Fatalf("level %d extra %d: allowed %d estimates %d, one more %d", level, extra, n, estimate(n, extra), estimate(n+1, extra))
			}
		}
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
	fixed := strings.Replace(magicRingTwoSuffixes, "+10 to Strength", "Adds 1 to 12 Lightning damage to Attacks", 1)
	res = call(t, s, "edit_items", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "equip_text", "slot": "Ring 1", "text": fixed}}})
	if removed, _ := json.Marshal(res["warnings_removed"]); !strings.Contains(string(removed), "suffixes") {
		t.Fatalf("a prefix and a suffix still flagged: %s", removed)
	}
}

func TestPoE2AuditManaRunsDry(t *testing.T) {
	p := &poe2Calc{out: &exposition2.Outputs{Output: map[string]float64{
		"ManaPerSecondCost": 20, "ManaRegenRecovery": 6, "ManaLeechGainRate": 4, "ManaUnreserved": 100,
	}}}
	f := manaFindings(p)
	if len(f) != 1 || f[0].Severity != sevWarning || !strings.Contains(f[0].Message, "100 unreserved mana lasts 10.0 s") {
		t.Fatalf("mana finding: %v", f)
	}
	p.out.Output["ManaLeechGainRate"] = 14
	if f := manaFindings(p); len(f) != 0 {
		t.Fatalf("recovery above cost still flagged: %v", f)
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
