package mcp

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Vilsol/go-pob/builds"
	"github.com/Vilsol/go-pob/pob"
)

func testServer2(t *testing.T) *Server {
	t.Helper()
	s := testServer(t)
	if err := s.LoadPoE2Data(); err != nil {
		t.Fatal(err)
	}
	return s
}

func poe2Fixture(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("testdata", "poe2_sorceress_spark.xml"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func importPoE2(t *testing.T, s *Server) string {
	t.Helper()
	res := call(t, s, "import_build", map[string]any{"source": poe2Fixture(t)})
	if sum := res["summary"].(map[string]any); sum["game"] != "poe2" {
		t.Fatalf("summary does not say poe2: %v", sum)
	}
	return res["handle"].(string)
}

func stats2(t *testing.T, s *Server, h string, keys ...string) map[string]float64 {
	t.Helper()
	args := map[string]any{"handle": h}
	if len(keys) > 0 {
		args["stats"] = keys
	}
	res := call(t, s, "get_stats", args)
	out := map[string]float64{}
	for k, v := range res["stats"].(map[string]any) {
		out[k] = v.(float64)
	}
	return out
}

func delta2Of(res map[string]any, stat string) (float64, float64, bool) {
	rows, _ := res["delta"].([]any)
	for _, r := range rows {
		m := r.(map[string]any)
		if m["stat"] == stat {
			return m["before"].(float64), m["after"].(float64), true
		}
	}
	return 0, 0, false
}

func errCode(t *testing.T, s *Server, name string, args any) ErrorCode {
	t.Helper()
	return callErr(t, s, name, args).Code
}

// The values are PoB-PoE2's for the fixture (wasm2/exposition's TestFixtureBuildMatchesPoB), from every import form.
func TestPoE2ImportMatchesPoB(t *testing.T) {
	s := testServer2(t)
	raw, err := os.ReadFile(poe2Fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	code, err := pob.CompressEncode(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"Life": 683, "Mana": 231, "Spirit": 100, "Armour": 928, "FireResist": -15, "AverageHit": 17.4, "TotalDPS": 24.9}
	for _, src := range []string{poe2Fixture(t), string(raw), code} {
		res := call(t, s, "import_build", map[string]any{"source": src})
		h := res["handle"].(string)
		sum := res["summary"].(map[string]any)
		if sum["class"] != "Sorceress" || sum["level"].(float64) != 40 || res["versions"].(map[string]any)["game"] != "poe2" {
			t.Fatalf("%s: summary %v versions %v", res["source_kind"], sum, res["versions"])
		}
		got := stats2(t, s, h, "Life", "Mana", "Spirit", "Armour", "FireResist", "AverageHit", "TotalDPS")
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s %s: PoB-PoE2 %v, MCP %v", res["source_kind"], k, v, got[k])
			}
		}
	}
}

// A PoE1-only session never starts the PoE2 load; the first PoE2 call starts it and answers DATA_LOADING.
func TestPoE2DataLoadsOnFirstPoE2Call(t *testing.T) {
	s := testServer(t)
	h := importFixture(t, s)
	call(t, s, "get_stats", map[string]any{"handle": h})
	call(t, s, "search_data", map[string]any{"kind": "gem", "query": "fireball"})
	if s.poe2Data.started.Load() {
		t.Fatal("a PoE1-only session started the PoE2 data load")
	}
	if c := errCode(t, s, "new_build", map[string]any{"game": "poe2", "class": "Witch"}); c != CodeDataLoading {
		t.Fatalf("first PoE2 call: %s, want DATA_LOADING", c)
	}
	deadline := time.Now().Add(2 * time.Minute)
	for !s.poe2Data.ready.Load() {
		if time.Now().After(deadline) {
			t.Fatal("PoE2 data did not load")
		}
		time.Sleep(50 * time.Millisecond)
	}
	res := call(t, s, "new_build", map[string]any{"game": "poe2", "class": "Witch", "ascendancy": "Infernalist", "level": 70})
	sum := res["summary"].(map[string]any)
	if sum["class"] != "Witch" || sum["ascendancy"] != "Infernalist" || sum["level"].(float64) != 70 || sum["game"] != "poe2" {
		t.Fatalf("new_build game=poe2: %v", sum)
	}
}

func TestPoE2NewBuildByAscendancyName(t *testing.T) {
	s := testServer2(t)
	res := call(t, s, "new_build", map[string]any{"game": "poe2", "class": "Stormweaver"})
	sum := res["summary"].(map[string]any)
	if sum["class"] != "Sorceress" || sum["ascendancy"] != "Stormweaver" || sum["level"].(float64) != 90 {
		t.Fatalf("summary %v", sum)
	}
	if c := errCode(t, s, "new_build", map[string]any{"game": "poe2", "class": "Marauder"}); c != CodeInvalidValue {
		t.Fatalf("a PoE1 class on PoE2: %s", c)
	}
	if c := errCode(t, s, "new_build", map[string]any{"game": "poe3", "class": "Witch"}); c != CodeInvalidValue {
		t.Fatalf("an unknown game: %s", c)
	}
}

// Import, export and import again give the same stats; the export is a PoB-PoE2 save.
func TestPoE2ExportRoundTrip(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	call(t, s, "edit_skills", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "set_gem_level", "group": 1, "gem": "Spark", "level": 12}}})
	want := stats2(t, s, h)
	res := call(t, s, "export_build", map[string]any{"handle": h, "format": "both", "accept_warnings": "the fixture's body armour is above its level"})
	xml := res["xml"].(string)
	if builds.DetectGame([]byte(xml)) != builds.GamePoE2 || !strings.Contains(xml, `<PlayerStat stat="Life" value="683"`) {
		t.Fatalf("export is not a PoB-PoE2 save with its stats: %.300s", xml)
	}
	for _, src := range []string{xml, res["code"].(string)} {
		again := call(t, s, "import_build", map[string]any{"source": src})["handle"].(string)
		got := stats2(t, s, again)
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s after the round trip: %v, before %v", k, got[k], v)
			}
		}
	}
}

func TestPoE2EditTreeAndRevert(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	found := call(t, s, "search_data", map[string]any{"handle": h, "kind": "node", "query": "spell damage", "limit": 50})
	var id float64
	cost := math.Inf(1)
	for _, r := range found["results"].([]any) {
		m := r.(map[string]any)
		st, _ := json.Marshal(m["stats"])
		pc, ok := m["path_cost"].(float64)
		if ok && pc < cost && strings.Contains(string(st), "increased Spell Damage") && !strings.Contains(string(st), "while") {
			id, cost = m["id"].(float64), pc
		}
	}
	if id == 0 {
		t.Fatal("no reachable spell damage node")
	}
	base := stats2(t, s, h)["MainDPS"]
	dry := call(t, s, "edit_tree", map[string]any{"handle": h, "dry_run": true, "ops": []any{map[string]any{"op": "allocate", "node": id}}})
	if b, a, ok := delta2Of(dry, "MainDPS"); !ok || b != base || a <= b {
		t.Fatalf("dry run MainDPS %v -> %v (ok %v), base %v: %v", b, a, ok, base, dry)
	}
	if dry["revision"].(float64) != 0 || stats2(t, s, h)["MainDPS"] != base {
		t.Fatal("a dry run changed the build")
	}
	res := call(t, s, "edit_tree", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "allocate", "node": id}}})
	if _, a, _ := delta2Of(res, "MainDPS"); a <= base || res["revision"].(float64) != 1 {
		t.Fatalf("allocate: %v", res)
	}
	tree := call(t, s, "get_build", map[string]any{"handle": h, "section": "tree"})
	if tree["small_node_count"].(float64) != cost {
		t.Fatalf("tree holds %v small nodes, the path cost %v", tree["small_node_count"], cost)
	}
	cmp := call(t, s, "compare_builds", map[string]any{"a": h + "@0", "b": h})
	if added := cmp["structure"].(map[string]any)["nodes_added"].([]any); !slices.Contains(added, any("Spell Damage")) {
		t.Fatalf("compare does not list the node: %v", cmp["structure"])
	}
	call(t, s, "revert_build", map[string]any{"handle": h, "to_revision": 0})
	if got := stats2(t, s, h)["MainDPS"]; got != base {
		t.Fatalf("revert: MainDPS %v, want %v", got, base)
	}
	if c := errCode(t, s, "edit_tree", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "set_mastery", "node": id}}}); c != CodeUnsupportedForPoE2 {
		t.Fatalf("set_mastery: %s", c)
	}
}

func TestPoE2EditSkillsAndRevert(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	base := stats2(t, s, h)["MainDPS"]
	res := call(t, s, "edit_skills", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "add_gem", "group": 1, "gem": "Elemental Penetration"}}})
	if b, a, ok := delta2Of(res, "MainDPS"); !ok || b != base || a <= b {
		t.Fatalf("add_gem: %v", res)
	}
	groups := call(t, s, "get_build", map[string]any{"handle": h, "section": "skills"})["groups"].([]any)
	if gems := groups[0].(map[string]any)["gems"].([]any); len(gems) != 2 || gems[1].(map[string]any)["name"] != "Elemental Penetration" {
		t.Fatalf("group after add_gem: %v", groups[0])
	}
	call(t, s, "revert_build", map[string]any{"handle": h})
	if got := stats2(t, s, h)["MainDPS"]; got != base {
		t.Fatalf("revert: MainDPS %v, want %v", got, base)
	}
}

func TestPoE2EditItemsAndRevert(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	base := stats2(t, s, h)
	res := call(t, s, "edit_items", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "unequip", "slot": "Body Armour"}}})
	if b, a, ok := delta2Of(res, "Armour"); !ok || b != base["Armour"] || a != 0 {
		t.Fatalf("unequip: %v", res)
	}
	found := call(t, s, "search_data", map[string]any{"game": "poe2", "kind": "unique", "slot": "Body Armour", "limit": 1})
	name := found["results"].([]any)[0].(map[string]any)["name"].(string)
	dry := call(t, s, "edit_items", map[string]any{"handle": h, "dry_run": true, "ops": []any{map[string]any{"op": "equip_unique", "name": name, "slot": "Body Armour"}}})
	if applied, _ := json.Marshal(dry["applied"]); !strings.Contains(string(applied), name) || len(dry["delta"].([]any)) == 0 {
		t.Fatalf("equip_unique %s: %v", name, dry)
	}
	call(t, s, "revert_build", map[string]any{"handle": h})
	if got := stats2(t, s, h); got["Armour"] != base["Armour"] || got["Life"] != base["Life"] {
		t.Fatalf("revert: %v, want %v", got, base)
	}
	if c := errCode(t, s, "edit_items", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "craft", "base": "Vaal Cuirass", "affixes": []string{"life"}}}}); c != CodeUnsupportedForPoE2 {
		t.Fatalf("craft with affixes: %s", c)
	}
}

func TestPoE2EditBuildAndRevert(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	res := call(t, s, "edit_build", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "set_config", "var": "resistancePenalty", "value": 0}}})
	if b, a, ok := delta2Of(res, "FireResist"); !ok || b != -15 || a != 45 {
		t.Fatalf("resistance penalty 0: %v", res)
	}
	if c := errCode(t, s, "edit_build", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "set_bandit", "bandit": "Alira"}}}); c != CodeUnsupportedForPoE2 {
		t.Fatalf("set_bandit: %s", c)
	}
	call(t, s, "revert_build", map[string]any{"handle": h})
	if got := stats2(t, s, h, "FireResist")["FireResist"]; got != -15 {
		t.Fatalf("revert: FireResist %v", got)
	}
}

func TestPoE2SearchData(t *testing.T) {
	s := testServer2(t)
	first := func(args map[string]any, key string) any {
		res := call(t, s, "search_data", args)
		rows := res["results"].([]any)
		if len(rows) == 0 || res["game"] != "poe2" {
			t.Fatalf("search_data %v: %v", args, res)
		}
		return rows[0].(map[string]any)[key]
	}
	if n := first(map[string]any{"game": "poe2", "kind": "gem", "query": "spark"}, "name"); n != "Spark" {
		t.Fatalf("gem spark: %v", n)
	}
	if n := first(map[string]any{"game": "poe2", "kind": "stat", "query": "spirit"}, "key"); n != "Spirit" {
		t.Fatalf("stat spirit: %v", n)
	}
	if n := first(map[string]any{"game": "poe2", "kind": "base", "query": "vaal cuirass"}, "name"); n != "Vaal Cuirass" {
		t.Fatalf("base: %v", n)
	}
	if n := first(map[string]any{"game": "poe2", "kind": "config", "query": "resistance penalty"}, "var"); n != "resistancePenalty" {
		t.Fatalf("config: %v", n)
	}
	first(map[string]any{"game": "poe2", "kind": "keystone"}, "name")
	if c := errCode(t, s, "search_data", map[string]any{"game": "poe2", "kind": "mastery"}); c != CodeUnsupportedForPoE2 {
		t.Fatalf("mastery: %s", c)
	}
}

// Every tool PoE2 builds do not support answers the one named error, never PoE1 behaviour.
func TestPoE2UnsupportedAnswerNamedError(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	p1 := importFixture(t, s)
	for name, args := range map[string]map[string]any{
		"rank_candidates": {"handle": h, "kind": "supports", "stat": "OffenceDefence"},
		"optimize":        {"handle": h, "objective": map[string]any{"stat": "Life"}, "slots": []any{map[string]any{"kind": "nodes", "candidates": []string{"51184"}, "path": false}}},
		"scan_build":      {"handle": h, "parts": []string{"affixes"}},
		"get_build":       {"handle": h, "section": "sockets"},
		"compare_builds":  {"a": h, "b": p1},
	} {
		e := callErr(t, s, name, args)
		if e.Code != CodeUnsupportedForPoE2 || e.Game != "poe2" || e.Unsupported == "" {
			t.Errorf("%s: %s %s", name, e.Code, e.Message)
		}
	}
}

func TestPoE2OutputBudgets(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	for _, sec := range sections2 {
		assertSize(t, s, "get_build", map[string]any{"handle": h, "section": sec}, capSection)
	}
	assertSize(t, s, "get_stats", map[string]any{"handle": h}, capStats)
	assertSize(t, s, "search_data", map[string]any{"game": "poe2", "kind": "unique"}, capSearch)
	assertSize(t, s, "edit_skills", map[string]any{"handle": h, "dry_run": true, "ops": []any{map[string]any{"op": "add_gem", "group": 1, "gem": "Elemental Penetration"}}}, capWrite)
	list := call(t, s, "get_build", map[string]any{})["handles"].([]any)
	if row := list[0].(map[string]any); row["game"] != "poe2" || row["class"] != "Sorceress" {
		t.Fatalf("handle list row: %v", row)
	}
}

func TestToolDescriptionsSayWhatWorksForPoE2(t *testing.T) {
	for _, d := range tools() {
		if !strings.Contains(d.desc, "PoE2") && !strings.Contains(d.desc, "Path of Exile 2") && !strings.HasSuffix(d.desc, "PoE1 only.") && d.name != "revert_build" && d.name != "export_build" {
			t.Errorf("%s does not say what works for PoE2", d.name)
		}
	}
	if !strings.Contains(serverInstructions, "Path of Exile 1 and 2") {
		t.Errorf("instructions do not name both games: %s", serverInstructions)
	}
}
