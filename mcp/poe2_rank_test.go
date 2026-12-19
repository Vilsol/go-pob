package mcp

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"

	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/data/tree2"
	"github.com/Vilsol/go-pob/storage"
	exposition2 "github.com/Vilsol/go-pob/wasm2/exposition"
)

// appFixture is one of the PoE2 app's own test builds.
func appFixture(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "wasm2", "exposition", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func importApp(t *testing.T, s *Server, name string) string {
	t.Helper()
	return call(t, s, "import_build", map[string]any{"source": appFixture(t, name)})["handle"].(string)
}

type olderTree struct {
	Version  string         `json:"version"`
	From     string         `json:"from"`
	Renumber map[string]int `json:"renumber"`
	Remove   []int          `json:"remove"`
}

// useOlderTree registers the app's fixture tree: the From tree with nodes renumbered and removed, so a spec saved
// on it holds a node the latest tree lacks.
func useOlderTree(t *testing.T) olderTree {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "wasm2", "exposition", "testdata", "tree_0_4_fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fx olderTree
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatal(err)
	}
	compressed, err := assetcache.AssetLoaderWrapper{Storage: storage.Get()}.Get(tree2.DataURL(fx.From))
	if err != nil {
		t.Skipf("the PoE2 tree is not cached: %v", err)
	}
	base, err := io.ReadAll(brotli.NewReader(bytes.NewReader(compressed)))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(base, &doc); err != nil {
		t.Fatal(err)
	}
	nodes := doc["nodes"].(map[string]any)
	removed := map[float64]bool{}
	for _, id := range fx.Remove {
		removed[float64(id)] = true
		delete(nodes, strconv.Itoa(id))
	}
	renumber := map[float64]float64{}
	for from, to := range fx.Renumber {
		id, _ := strconv.Atoi(from)
		renumber[float64(id)] = float64(to)
		n := nodes[from].(map[string]any)
		n["skill"] = float64(to)
		delete(nodes, from)
		nodes[strconv.Itoa(to)] = n
	}
	moveIDs := func(list []any, id func(any) float64, set func(i int, to float64)) []any {
		kept := list[:0]
		for _, v := range list {
			n := id(v)
			if removed[n] {
				continue
			}
			kept = append(kept, v)
			if to, ok := renumber[n]; ok {
				set(len(kept)-1, to)
			}
		}
		return kept
	}
	for _, v := range nodes {
		n, ok := v.(map[string]any)
		if !ok {
			continue
		}
		if conns, ok := n["connections"].([]any); ok {
			n["connections"] = moveIDs(conns, func(c any) float64 { return c.(map[string]any)["id"].(float64) },
				func(i int, to float64) { conns[i].(map[string]any)["id"] = to })
		}
	}
	for _, g := range doc["groups"].([]any) {
		group, ok := g.(map[string]any)
		if !ok {
			continue
		}
		if ids, ok := group["nodes"].([]any); ok {
			group["nodes"] = moveIDs(ids, func(v any) float64 { return v.(float64) }, func(i int, to float64) { ids[i] = to })
		}
	}
	patched, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	restore, err := exposition2.RegisterTree(fx.Version, patched)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		restore()
		tree2IndexMu.Lock()
		delete(tree2Indexes, fx.Version)
		tree2IndexMu.Unlock()
	})
	return fx
}

var specNodesAttr = regexp.MustCompile(`nodes="([^"]*)"`)

// onOlderTree is the build file with its spec moved onto the older tree.
func onOlderTree(t *testing.T, path string, fx olderTree) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	xml := strings.Replace(string(raw), `treeVersion="`+fx.From+`"`, `treeVersion="`+fx.Version+`"`, 1)
	m := specNodesAttr.FindStringSubmatch(xml)
	if m == nil || xml == string(raw) {
		t.Fatal("the spec was not moved")
	}
	ids := strings.Split(m[1], ",")
	for i, id := range ids {
		if to, ok := fx.Renumber[id]; ok {
			ids[i] = strconv.Itoa(to)
		}
	}
	return strings.Replace(xml, `nodes="`+m[1]+`"`, `nodes="`+strings.Join(ids, ",")+`"`, 1)
}

func anyIDs(list []any) []int {
	out := make([]int, 0, len(list))
	for _, v := range list {
		out = append(out, int(v.(float64)))
	}
	return out
}

// A build on an older tree is listed, searched, edited and ranked on that tree, as the PoE2 app opens it.
func TestPoE2BuildKeepsItsOwnTree(t *testing.T) {
	s := testServer2(t)
	fx := useOlderTree(t)
	moved := fx.Renumber["4739"]
	xml := onOlderTree(t, appFixture(t, "sorceress_items.xml"), fx)
	res := call(t, s, "import_build", map[string]any{"source": xml})
	h := res["handle"].(string)
	if v := res["versions"].(map[string]any); v["tree"] != fx.Version || v["game_data"] == nil {
		t.Fatalf("versions %v, want tree %s", v, fx.Version)
	}
	tree := call(t, s, "get_build", map[string]any{"handle": h, "section": "tree", "detail": true})
	if tree["tree_version"] != fx.Version || !slices.Contains(anyIDs(tree["node_ids"].([]any)), moved) {
		t.Fatalf("tree section on %v lists %v, want node %d", tree["tree_version"], tree["node_ids"], moved)
	}
	var name string
	for _, n := range func() []exposition2.TreeNode { l, _ := exposition2.TreeNodes(fx.From); return l }() {
		if n.ID == 4739 {
			name = n.Name
		}
	}
	found := call(t, s, "search_data", map[string]any{"handle": h, "kind": "node", "query": name, "limit": 25})
	hit := false
	for _, r := range found["results"].([]any) {
		if int(r.(map[string]any)["id"].(float64)) == moved {
			hit = true
		}
	}
	if !hit {
		t.Fatalf("search for %q on the build does not find node %d: %v", name, moved, found["results"])
	}
	edit := call(t, s, "edit_tree", map[string]any{"handle": h, "dry_run": true, "ops": []any{map[string]any{"op": "deallocate", "node": moved}}})
	if applied := edit["applied"].([]any); len(applied) != 1 || !strings.Contains(applied[0].(string), strconv.Itoa(moved)) || strings.Contains(applied[0].(string), "not allocated") {
		t.Fatalf("deallocate on the build's tree: %v", applied)
	}
	rank := call(t, s, "rank_candidates", map[string]any{"handle": h, "kind": "remove_nodes", "stat": "Life", "limit": 25})
	if !slices.ContainsFunc(rank["results"].([]any), func(r any) bool { return int(r.(map[string]any)["id"].(float64)) == moved }) {
		t.Fatalf("remove_nodes does not rank node %d: %v", moved, rank["results"])
	}
	conv := call(t, s, "import_build", map[string]any{"source": xml, "convert_tree": true})
	if v := conv["versions"].(map[string]any); v["tree"] != tree2.LatestTreeVersion || v["build_tree"] != fx.Version {
		t.Fatalf("convert_tree:true gave versions %v", v)
	}
}

// within is a rounded delta's agreement: both sides went through round().
func within(a, b float64) bool {
	return math.Abs(a-b) <= math.Max(1, 1e-3*math.Abs(b))
}

func dryDelta2(t *testing.T, s *Server, tool, h, stat string, ops ...map[string]any) (float64, bool) {
	t.Helper()
	list := make([]any, len(ops))
	for i, o := range ops {
		list[i] = o
	}
	res := call(t, s, tool, map[string]any{"handle": h, "dry_run": true, "watch": []string{stat}, "ops": list})
	b, a, ok := delta2Of(res, stat)
	if !ok {
		if u, _ := res["unchanged"].(map[string]any); u != nil {
			if _, same := u[stat]; same {
				return 0, true
			}
		}
		return 0, false
	}
	return a - b, true
}

func rows2(t *testing.T, res map[string]any, least int) []map[string]any {
	t.Helper()
	list := res["results"].([]any)
	out := make([]map[string]any, 0, len(list))
	for _, r := range list {
		out = append(out, r.(map[string]any))
	}
	if len(out) < least {
		t.Fatalf("%d rows, want at least %d: %v", len(out), least, res)
	}
	return out
}

// Each node row's gain is what allocating it with edit_tree changes, and its points the nodes that allocation adds.
func TestPoE2RankNodesMatchEditTree(t *testing.T) {
	s := testServer2(t)
	h := importApp(t, s, "sorceress_items.xml")
	for _, stat := range []string{"MainDPS", "Life"} {
		res := call(t, s, "rank_candidates", map[string]any{"handle": h, "kind": "nodes", "stat": stat})
		if res["game"] != "poe2" || res["points"] == nil {
			t.Fatalf("result lacks game or points: %v", res)
		}
		list := rows2(t, res, 2)
		for i, r := range list {
			if i > 0 && r["per_point"].(float64) > list[i-1]["per_point"].(float64) {
				t.Fatalf("%s: rows not sorted by per_point", stat)
			}
			id := int(r["id"].(float64))
			got, ok := dryDelta2(t, s, "edit_tree", h, stat, map[string]any{"op": "allocate", "node": id})
			if !ok || !within(r["gain"].(float64), got) {
				t.Errorf("%s node %d %s: gain %v, edit_tree %v", stat, id, r["name"], r["gain"], got)
			}
			path := anyIDs(r["path"].([]any))
			if len(path) != int(r["points"].(float64)) || path[len(path)-1] != id {
				t.Errorf("%s node %d: path %v, points %v", stat, id, path, r["points"])
			}
		}
	}
	if res := call(t, s, "rank_candidates", map[string]any{"handle": h, "kind": "nodes", "worst_case": true, "limit": 2}); res["worst_case"] == nil {
		t.Fatalf("worst_case: %v", res)
	}
}

// Ascendancy rows rank only while ascendancy points remain, each graded by allocating it with edit_tree.
func TestPoE2RankAscendancyNodes(t *testing.T) {
	s := testServer2(t)
	h := importApp(t, s, "sorceress_items.xml")
	call(t, s, "edit_tree", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "set_ascendancy", "ascendancy": "Stormweaver"}}})
	res := call(t, s, "rank_candidates", map[string]any{"handle": h, "kind": "nodes", "node_types": []string{"ascendancy"}})
	pts := res["points"].(map[string]any)
	free := int(pts["ascendancy_max"].(float64) - pts["ascendancy_used"].(float64))
	for _, r := range rows2(t, res, 1) {
		if r["type"] != "ascendancy" || int(r["ascendancy_points"].(float64)) > free {
			t.Fatalf("row %v with %d ascendancy points free", r, free)
		}
		got, ok := dryDelta2(t, s, "edit_tree", h, "MainDPS", map[string]any{"op": "allocate", "node": int(r["id"].(float64))})
		if !ok || !within(r["gain"].(float64), got) {
			t.Errorf("node %v: gain %v, edit_tree %v", r["name"], r["gain"], got)
		}
	}
}

// Each removal's loss is what deallocating it with edit_tree loses.
func TestPoE2RankRemoveNodesMatchEditTree(t *testing.T) {
	s := testServer2(t)
	h := importApp(t, s, "sorceress_items.xml")
	res := call(t, s, "rank_candidates", map[string]any{"handle": h, "kind": "remove_nodes", "stat": "Life", "limit": 25})
	for _, r := range rows2(t, res, 5) {
		got, ok := dryDelta2(t, s, "edit_tree", h, "Life", map[string]any{"op": "deallocate", "node": int(r["id"].(float64))})
		if !ok || !within(r["loss"].(float64), -got) {
			t.Errorf("node %v: loss %v, edit_tree %v", r["name"], r["loss"], got)
		}
	}
	dps := stats2(t, s, h, "MainDPS")["MainDPS"]
	kept := call(t, s, "rank_candidates", map[string]any{"handle": h, "kind": "remove_nodes", "stat": "Life", "limit": 25,
		"keep": []any{map[string]any{"stat": "MainDPS", "op": ">=", "value": 0.85, "relative": true}}})
	for _, r := range rows2(t, kept, 1) {
		if after := r["after"].(map[string]any)["MainDPS"].(float64); after < 0.85*dps-0.1 {
			t.Errorf("keep MainDPS >= 0.85 kept %v with MainDPS %v of %v", r["name"], after, dps)
		}
	}
	if kept["dropped"].(float64) == 0 {
		t.Fatalf("keep dropped nothing: %v", kept)
	}
}

// Each support row's gain is what edit_skills changes adding it, and its swap what replacing swaps_out with it changes.
func TestPoE2RankSupportsMatchEditSkills(t *testing.T) {
	s := testServer2(t)
	h := importApp(t, s, "sorceress_items.xml")
	group := int(call(t, s, "get_build", map[string]any{"handle": h})["main_skill"].(map[string]any)["group"].(float64))
	call(t, s, "edit_skills", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "add_gem", "group": group, "gem": "Elemental Penetration"}}})
	res := call(t, s, "rank_candidates", map[string]any{"handle": h, "kind": "supports", "limit": 5})
	swaps := 0
	for _, r := range rows2(t, res, 3) {
		got, ok := dryDelta2(t, s, "edit_skills", h, "MainDPS", map[string]any{"op": "add_gem", "group": group, "gem": r["name"]})
		if !ok || !within(r["gain_added"].(float64), got) {
			t.Errorf("%v: gain_added %v, edit_skills %v", r["name"], r["gain_added"], got)
		}
		if out, ok := r["swaps_out"].(string); ok {
			swaps++
			got, ok := dryDelta2(t, s, "edit_skills", h, "MainDPS", map[string]any{"op": "remove_gem", "group": group, "gem": out},
				map[string]any{"op": "add_gem", "group": group, "gem": r["name"]})
			if !ok || !within(r["gain_swapped"].(float64), got) {
				t.Errorf("%v for %s: gain_swapped %v, edit_skills %v", r["name"], out, r["gain_swapped"], got)
			}
		}
	}
	if swaps == 0 {
		t.Fatal("no row swaps out the group's support")
	}
}

// Each unique row's gain is what equipping it with edit_items changes; scan_build ranks the same rows per slot.
func TestPoE2RankUniquesMatchEditItems(t *testing.T) {
	s := testServer2(t)
	h := importApp(t, s, "sorceress_items.xml")
	res := call(t, s, "rank_candidates", map[string]any{"handle": h, "kind": "uniques", "slot": "Amulet", "stat": "Life", "limit": 4})
	for _, r := range rows2(t, res, 2) {
		got, ok := dryDelta2(t, s, "edit_items", h, "Life", map[string]any{"op": "equip_unique", "name": r["name"], "slot": "Amulet"})
		if !ok || !within(r["gain"].(float64), got) {
			t.Errorf("%v: gain %v, edit_items %v", r["name"], r["gain"], got)
		}
	}
	scan := call(t, s, "scan_build", map[string]any{"handle": h, "stat": "Life", "slots": []string{"Amulet", "Ring 1"}})
	list := rows2(t, scan, 1)
	first := list[0]
	applied := call(t, s, "scan_build", map[string]any{"handle": h, "apply": first["id"], "dry_run": true, "watch": []string{"Life"}})
	b, a, ok := delta2Of(applied, "Life")
	if !ok || !within(first["gain"].(float64), a-b) {
		t.Fatalf("scan row %v: gain %v, apply %v", first["id"], first["gain"], a-b)
	}
	if c := errCode(t, s, "scan_build", map[string]any{"handle": h, "parts": []string{"gems"}}); c != CodeUnsupportedForPoE2 {
		t.Fatalf("parts=gems: %s", c)
	}
}

func TestPoE2RankOutputBudget(t *testing.T) {
	s := testServer2(t)
	h := importApp(t, s, "sorceress_items.xml")
	for _, kind := range []string{"nodes", "remove_nodes", "supports"} {
		assertSize(t, s, "rank_candidates", map[string]any{"handle": h, "kind": kind}, capRank)
	}
}
