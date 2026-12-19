package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

// worstRows indexes a worst_case block's turned_off rows by config var or mark name.
func worstRows(t *testing.T, w map[string]any) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	for _, r := range w["turned_off"].([]any) {
		row := r.(map[string]any)
		k, _ := row["config"].(string)
		if m, ok := row["mark"].(string); ok {
			k = m
		}
		out[k] = row
	}
	return out
}

func TestPoE2WorstCaseTurnsOffConditionsAndConsumedMarks(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	call(t, s, "edit_skills", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "add_group", "gems": []string{"Sniper's Mark"}}}})
	call(t, s, "edit_build", map[string]any{"handle": h, "ops": []any{
		map[string]any{"op": "set_config", "var": "conditionEnemyShocked", "value": true},
		map[string]any{"op": "set_config", "var": "useFrenzyCharges", "value": true},
	}})
	res := call(t, s, "get_stats", map[string]any{"handle": h})
	w := res["worst_case"].(map[string]any)
	rows := worstRows(t, w)
	mark, ok := rows["Sniper's Mark"]
	if !ok || mark["share_pct"].(float64) <= 0 {
		t.Fatalf("Sniper's Mark is not turned off with a share: %v", w)
	}
	if _, ok := rows["conditionEnemyShocked"]; !ok {
		t.Fatalf("a forced condition is not turned off: %v", w)
	}
	if w["MainDPS"].(float64) >= w["configured_MainDPS"].(float64) {
		t.Fatalf("worst MainDPS is not below the configured one: %v", w)
	}
	charges, _ := json.Marshal(w["charges"])
	if !strings.Contains(string(charges), "useFrenzyCharges") || !strings.Contains(string(charges), "Sniper's Mark") {
		t.Fatalf("frenzy charges' source: %s", charges)
	}
}

func TestPoE2RankWorstCase(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	call(t, s, "edit_build", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "set_config", "var": "conditionEnemyShocked", "value": true}}})
	res := call(t, s, "rank_candidates", map[string]any{"handle": h, "kind": "supports", "worst_case": true, "limit": 3})
	w := res["worst_case"].(map[string]any)
	if off, _ := json.Marshal(w["turned_off_config"]); string(off) != `["conditionEnemyShocked"]` {
		t.Fatalf("turned_off_config: %s", off)
	}
	if w["base_worst"].(float64) >= res["base"].(float64) {
		t.Fatalf("base_worst %v is not below base %v", w["base_worst"], res["base"])
	}
	for _, r := range res["results"].([]any) {
		if _, ok := r.(map[string]any)["worst_gain"]; !ok {
			t.Fatalf("a row has no worst_gain: %v", r)
		}
	}
}

func TestPoE2AuditSupportFamilyInOneGroup(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	res := call(t, s, "edit_skills", map[string]any{"handle": h, "ops": []any{
		map[string]any{"op": "add_gem", "group": 1, "gem": "Rapid Casting I"},
		map[string]any{"op": "add_gem", "group": 1, "gem": "Rapid Casting II"},
	}})
	lines := auditAdded(res, "Rapid Casting I on group 1")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "warning: ") || !strings.Contains(lines[0], "applies only Rapid Casting II") {
		t.Fatalf("support family: %v", res["warnings_added"])
	}
}

const rareRingFourPrefixes = `Rarity: RARE
Test Loop
Gold Ring
Item Level: 80
Implicits: 0
30% increased Cold Damage
30% increased Spell Damage
Adds 3 to 10 Physical Damage to Attacks
30% increased Fire Damage
+30% to Cold Resistance
{crafted}+20% to Fire Resistance`

func TestPoE2AuditRareAffixCount(t *testing.T) {
	s := testServer2(t)
	h := newBuild2(t, s, 90)
	res := call(t, s, "edit_items", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "equip_text", "slot": "Ring 1", "text": rareRingFourPrefixes}}})
	lines := auditAdded(res, "has 4 prefixes (at most 3)")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "error: ") || !strings.Contains(lines[0], "1 crafted line(s) not counted") {
		t.Fatalf("rare affix count: %v", res["warnings_added"])
	}
	three := strings.Replace(rareRingFourPrefixes, "30% increased Fire Damage\n", "", 1)
	res = call(t, s, "edit_items", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "equip_text", "slot": "Ring 1", "text": three}}})
	if removed, _ := json.Marshal(res["warnings_removed"]); !strings.Contains(string(removed), "prefixes") {
		t.Fatalf("three prefixes still flagged: %s", removed)
	}
}

func TestPoE2SearchAffixTiers(t *testing.T) {
	s := testServer2(t)
	res := call(t, s, "search_data", map[string]any{"game": "poe2", "kind": "affix", "base": "Gold Ring", "query": "Lightning Resistance"})
	var found map[string]any
	for _, r := range res["results"].([]any) {
		if row := r.(map[string]any); row["label"] == "+#% to Lightning Resistance" {
			found = row
		}
	}
	if found == nil || found["type"] != "Suffix" {
		t.Fatalf("no lightning resistance suffix: %v", res["results"])
	}
	tiers := found["tiers"].([]any)
	last := 1e9
	for i, tr := range tiers {
		row := tr.(map[string]any)
		if int(row["tier"].(float64)) != i+1 || row["level"].(float64) >= last {
			t.Fatalf("tiers are not 1.. by falling level: %v", tiers)
		}
		last = row["level"].(float64)
	}
}

func TestPoE2UsageConditionFlag(t *testing.T) {
	var id string
	for _, g := range gemList2() {
		if g.Name == "Hit and Run" {
			id = g.ID
		}
	}
	f := usageFlags2(id)
	if len(f) != 1 || !strings.Contains(f[0], "moved a certain distance") {
		t.Fatalf("Hit and Run: %v", f)
	}
	for _, g := range gemList2() {
		if g.Name == "Rapid Casting I" && len(usageFlags2(g.ID)) != 0 {
			t.Fatal("Rapid Casting I flagged")
		}
	}
}

func TestPoE2CustomModsAreMarked(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	before := stats2(t, s, h, "Armour")["Armour"]
	res := call(t, s, "edit_build", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "set_config", "var": "customMods", "value": "+1000 to Armour"}}})
	if lines := auditAdded(res, "custom modifiers apply (+1000 to Armour)"); len(lines) != 1 || !strings.Contains(lines[0], "TotalEHP") {
		t.Fatalf("custom modifiers: %v", res["warnings_added"])
	}
	if after := stats2(t, s, h, "Armour")["Armour"]; after < before+1000 {
		t.Fatalf("Armour %v -> %v: the custom line does not apply", before, after)
	}
	res = call(t, s, "edit_build", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "unset_config", "var": "customMods"}}})
	if removed, _ := json.Marshal(res["warnings_removed"]); !strings.Contains(string(removed), "custom modifiers") {
		t.Fatalf("unset left the finding: %s", removed)
	}
}
