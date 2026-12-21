package mcp

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	exposition2 "github.com/Vilsol/go-pob/wasm2/exposition"
)

func attributeNodesOf(t *testing.T, res map[string]any) map[string][]int {
	t.Helper()
	out := map[string][]int{}
	m, _ := res["attribute_nodes"].(map[string]any)
	for a, ids := range m {
		for _, id := range ids.([]any) {
			out[a] = append(out[a], int(id.(float64)))
		}
	}
	return out
}

// TestPoE2AttributeNodesTakeTheAttributeAsked: allocate takes an attribute for the node and the attribute nodes on its
// path, set_attribute switches allocated ones, and each +5 lands on the attribute asked for.
func TestPoE2AttributeNodesTakeTheAttributeAsked(t *testing.T) {
	s := testServer2(t)
	h := call(t, s, "new_build", map[string]any{"game": "poe2", "class": "Sorceress"})["handle"].(string)
	base := stats2(t, s, h, "Str", "Dex", "Int")
	res := call(t, s, "edit_tree", map[string]any{"handle": h, "ops": ops(map[string]any{"op": "allocate", "node": 1433, "attribute": "Dexterity"})})
	took := attributeNodesOf(t, res)
	dex := took["Dexterity"]
	if len(took) != 1 || len(dex) < 2 || !slices.Contains(dex, 1433) {
		t.Fatalf("attribute_nodes = %v, want every new attribute node on Dexterity", took)
	}
	got := stats2(t, s, h, "Str", "Dex", "Int")
	if got["Str"] != base["Str"] || got["Dex"] != base["Dex"]+5*float64(len(dex)) {
		t.Fatalf("Str %v -> %v, Dex %v -> %v for %d Dexterity nodes", base["Str"], got["Str"], base["Dex"], got["Dex"], len(dex))
	}
	tree := call(t, s, "get_build", map[string]any{"handle": h, "section": "tree"})
	if shown := attributeNodesOf(t, tree); !slices.Equal(shown["Dexterity"], dex) || len(shown) != 1 {
		t.Fatalf("get_build attribute_nodes = %v, want Dexterity %v", shown, dex)
	}

	sw := []any{dex[0], dex[1]}
	res = call(t, s, "edit_tree", map[string]any{"handle": h, "ops": ops(map[string]any{"op": "set_attribute", "node": sw, "attribute": "int"})})
	if took := attributeNodesOf(t, res); len(took) != 1 || len(took["Intelligence"]) != 2 {
		t.Fatalf("set_attribute attribute_nodes = %v", took)
	}
	after := stats2(t, s, h, "Str", "Dex", "Int")
	if after["Int"] != got["Int"]+10 || after["Dex"] != got["Dex"]-10 {
		t.Fatalf("set_attribute: Int %v -> %v, Dex %v -> %v", got["Int"], after["Int"], got["Dex"], after["Dex"])
	}

	e := callErr(t, s, "edit_tree", map[string]any{"handle": h, "ops": ops(map[string]any{"op": "set_attribute", "node": 4739, "attribute": "Strength"})})
	if e.Code != CodeInvalidArgument || !strings.Contains(e.Message, "not an attribute node") {
		t.Fatalf("set_attribute on a small node: %s %s", e.Code, e.Message)
	}
	if e := callErr(t, s, "edit_tree", map[string]any{"handle": h, "ops": ops(map[string]any{"op": "allocate", "node": 1433, "attribute": "Luck"})}); e.Code != CodeInvalidArgument {
		t.Fatalf("unknown attribute: %s %s", e.Code, e.Message)
	}

	h2 := call(t, s, "new_build", map[string]any{"game": "poe2", "class": "Sorceress"})["handle"].(string)
	res = call(t, s, "edit_tree", map[string]any{"handle": h2, "ops": ops(map[string]any{"op": "allocate", "node": 1433})})
	if took := attributeNodesOf(t, res); len(took) != 1 || len(took["Strength"]) != len(dex) {
		t.Fatalf("default attribute_nodes = %v, want %d on Strength", took, len(dex))
	}
}

// TestPoE2ImportSaysWhichPassivesItsTreeLacks: a spec allocated on 0_5 and labelled 1_0 imports with a warning that
// counts the passives Load drops and names the tree that keeps them; under its own label it imports clean.
func TestPoE2ImportSaysWhichPassivesItsTreeLacks(t *testing.T) {
	s := testServer2(t)
	cur, err := exposition2.TreeNodes("1_0")
	if err != nil {
		t.Fatal(err)
	}
	onNew := map[int]bool{}
	for _, n := range cur {
		onNew[n.ID] = true
	}
	h := importPoE2(t, s)
	old := tree2Nodes("0_5")
	allocated := false
	for _, n := range old.list {
		if onNew[n.ID] || n.kind() != "small" && n.kind() != "notable" {
			continue
		}
		if _, e := callRaw(t, s, "edit_tree", map[string]any{"handle": h, "ops": ops(map[string]any{"op": "allocate", "node": n.ID})}); e == nil {
			allocated = true
			break
		}
	}
	if !allocated {
		t.Fatal("no node the 1_0 tree lacks is reachable on the fixture's 0_5 tree; the check has nothing to see")
	}
	xml := string(s.handles[h].revs[s.handles[h].cur].xml)
	if !strings.Contains(xml, `treeVersion="0_5"`) {
		t.Fatalf("the edited fixture is not on 0_5")
	}

	clean := call(t, s, "import_build", map[string]any{"source": xml})
	if clean["dropped_passives"] != nil {
		t.Fatalf("the spec on its own tree reports dropped passives: %v", clean["dropped_passives"])
	}
	res := call(t, s, "import_build", map[string]any{"source": strings.Replace(xml, `treeVersion="0_5"`, `treeVersion="1_0"`, 1)})
	rows, _ := res["dropped_passives"].([]any)
	if len(rows) != 1 {
		t.Fatalf("dropped_passives = %v", res["dropped_passives"])
	}
	row := rows[0].(map[string]any)
	used := call(t, s, "get_build", map[string]any{"handle": h})["points"].(map[string]any)["used"].(float64)
	kept := res["summary"].(map[string]any)["points"].(map[string]any)["used"].(float64)
	if row["not_on_tree"].(float64) < 1 || row["fits_tree"] != "0_5" || row["dropped"].(float64) < used-kept {
		t.Fatalf("dropped_passives row = %v; %v passives on 0_5, %v kept on 1_0", row, used, kept)
	}
	if w, _ := res["import_warnings"].([]any); len(w) != 1 || !strings.Contains(w[0].(string), "convert_tree") {
		t.Fatalf("import_warnings = %v", res["import_warnings"])
	}
	conv := call(t, s, "import_build", map[string]any{"source": xml, "convert_tree": true})
	if c, _ := conv["conversion"].(map[string]any); c == nil || c["dropped"].(float64) < 1 || c["from"] != "0_5" {
		t.Fatalf("convert_tree conversion = %v", conv["conversion"])
	}
}

// TestPoE2TreeKeepsPassivesAllocatedInARadius: the Oracle's Entwined Realities lets passives in a radius of an allocated
// keystone be held unconnected. Import counts none of them as dropped, and a copied tree keeps them.
func TestPoE2TreeKeepsPassivesAllocatedInARadius(t *testing.T) {
	const keystone, entwined, inRadius = 14540, 32905, 8881 // Unwavering Stance, Entwined Realities, Unforgiving
	s := testServer2(t)
	h := call(t, s, "new_build", map[string]any{"game": "poe2", "class": "Druid", "ascendancy": "Oracle", "level": 95})["handle"].(string)
	for _, id := range []int{keystone, entwined, inRadius} {
		call(t, s, "edit_tree", map[string]any{"handle": h, "ops": ops(map[string]any{"op": "allocate", "node": id})})
	}
	xml := string(s.handles[h].revs[s.handles[h].cur].xml)
	res := call(t, s, "import_build", map[string]any{"source": xml})
	if res["dropped_passives"] != nil {
		t.Errorf("dropped_passives = %v", res["dropped_passives"])
	}

	const socket = 63132
	j := call(t, s, "new_build", map[string]any{"game": "poe2", "class": "Mercenary", "level": 95})["handle"].(string)
	call(t, s, "edit_tree", map[string]any{"handle": j, "ops": ops(map[string]any{"op": "allocate", "node": socket})})
	call(t, s, "edit_items", map[string]any{"handle": j, "ops": ops(map[string]any{"op": "equip_text", "slot": fmt.Sprintf("Jewel %d", socket), "text": fromNothing})})
	call(t, s, "edit_tree", map[string]any{"handle": j, "ops": ops(map[string]any{"op": "allocate", "node": inRadius})})
	jewelled := string(s.handles[j].revs[s.handles[j].cur].xml)
	if res := call(t, s, "import_build", map[string]any{"source": jewelled}); res["dropped_passives"] != nil {
		t.Errorf("a jewel's radius: dropped_passives = %v", res["dropped_passives"])
	}
	jc, err := exposition2.ParseBuild(jewelled)
	if err != nil {
		t.Fatal(err)
	}
	if err := recalc(jc); err != nil {
		t.Fatal(err)
	}
	if specs, err := exposition2.SpecAllocations(jc, ""); err != nil || !slices.Contains(specs[0], inRadius) || !unconnected(t, specs[0], inRadius) {
		t.Fatalf("the passive in the jewel's radius is connected or not held; the test has nothing to see (%v)", err)
	}

	c, err := exposition2.ParseBuild(xml)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.CopyTreeSpec(1, "copy"); err != nil {
		t.Fatal(err)
	}
	specs, err := exposition2.SpecAllocations(c, "")
	if err != nil || len(specs) != 2 {
		t.Fatalf("specs: %v %v", specs, err)
	}
	if !slices.Contains(specs[0], inRadius) || !slices.Equal(specs[0], specs[1]) {
		t.Fatalf("the copy holds %d of %d passives", len(specs[1]), len(specs[0]))
	}
	if !unconnected(t, specs[0], inRadius) {
		t.Fatal("the passive in the radius is connected; the test has nothing to see")
	}
}

const fromNothing = `Rarity: UNIQUE
From Nothing
Diamond
Radius: Small
Implicits: 0
Passives in Radius of Unwavering Stance can be Allocated without being connected to your tree`

// unconnected is whether none of id's neighbours on the 1_0 tree is allocated.
func unconnected(t *testing.T, alloc []int, id int) bool {
	t.Helper()
	nodes, err := exposition2.TreeNodes("1_0")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range nodes {
		if n.ID == id {
			return !slices.ContainsFunc(n.Linked, func(l int) bool { return slices.Contains(alloc, l) })
		}
	}
	return false
}

var handleShape = regexp.MustCompile(`^b[a-z2-9]{5}$`)

// TestHandlesCannotBeGuessed: handles are random, a numbered guess fails with a clear error, and new_build
// from_handle says what it copied, in both games.
func TestHandlesCannotBeGuessed(t *testing.T) {
	s := testServer2(t)
	a := importFixture(t, s)
	b := importPoE2(t, s)
	for _, h := range []string{a, b} {
		if !handleShape.MatchString(h) {
			t.Fatalf("handle %q is not b and five letters or digits", h)
		}
	}
	if a == b {
		t.Fatal("two builds share a handle")
	}
	for _, guess := range []string{"b1", "b2", "b3"} {
		e := callErr(t, s, "get_stats", map[string]any{"handle": guess})
		if e.Code != CodeUnknownHandle || !strings.Contains(e.Message, "not numbered") {
			t.Fatalf("guess %s: %s %s", guess, e.Code, e.Message)
		}
	}
	for _, src := range []string{a, b} {
		res := call(t, s, "new_build", map[string]any{"from_handle": src})
		from, _ := res["copied_from"].(map[string]any)
		if from["handle"] != src || from["revision"] != float64(0) || from["source"] == "" || res["handle"] == src {
			t.Fatalf("from_handle %s: copied_from = %v, handle %v", src, from, res["handle"])
		}
	}
}
