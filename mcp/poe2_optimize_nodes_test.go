package mcp

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	exposition2 "github.com/Vilsol/go-pob/wasm2/exposition"
)

// tree2Ref is the PoE2 tree as the app draws it, read for the reference: each node's type, ascendancy, attribute flag
// and links both ways.
type tree2Ref struct {
	nodes map[int]tree2RefNode
	links map[int][]int
}

type tree2RefNode struct {
	ID          int    `json:"id"`
	Type        string `json:"type"`
	Ascendancy  string `json:"ascendancy"`
	IsAttribute bool   `json:"isAttribute"`
	Connections []struct {
		ID int `json:"id"`
	} `json:"connections"`
}

func loadTree2Ref(t *testing.T, version string) tree2Ref {
	t.Helper()
	doc, err := exposition2.PassiveTreeJSON(version)
	if err != nil {
		t.Fatal(err)
	}
	var tj struct {
		Nodes []tree2RefNode `json:"nodes"`
	}
	if err := json.Unmarshal([]byte(doc), &tj); err != nil {
		t.Fatal(err)
	}
	ref := tree2Ref{nodes: map[int]tree2RefNode{}, links: map[int][]int{}}
	for _, n := range tj.Nodes {
		ref.nodes[n.ID] = n
	}
	for _, n := range tj.Nodes {
		for _, c := range n.Connections {
			if _, ok := ref.nodes[c.ID]; ok && c.ID != n.ID {
				ref.links[n.ID] = append(ref.links[n.ID], c.ID)
				ref.links[c.ID] = append(ref.links[c.ID], n.ID)
			}
		}
	}
	return ref
}

func (r tree2Ref) start(id int) bool {
	return r.nodes[id].Type == "ClassStart" || r.nodes[id].Type == "AscendClassStart"
}

// reach is the allocated nodes connected to an allocated start through allocated nodes.
func (r tree2Ref) reach(alloc map[int]bool) map[int]bool {
	seen := map[int]bool{}
	var queue []int
	for id := range alloc {
		if r.start(id) {
			seen[id] = true
			queue = append(queue, id)
		}
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, o := range r.links[id] {
			if alloc[o] && !seen[o] {
				seen[o] = true
				queue = append(queue, o)
			}
		}
	}
	return seen
}

// cut is what removing x takes away: x and every node it alone connects to a start.
func (r tree2Ref) cut(alloc map[int]bool, x int) []int {
	rest := map[int]bool{}
	for id := range alloc {
		if id != x {
			rest[id] = true
		}
	}
	seen := r.reach(rest)
	out := []int{x}
	for id := range rest {
		if !seen[id] {
			out = append(out, id)
		}
	}
	return out
}

// deadEndTop is where a removal "with the path that leads only to it" deallocates: walking from x towards the start
// while one allocated node outside the cut leads on, it is no start nor ascendancy node, and the cut stays within 5
// passive points.
func (r tree2Ref) deadEndTop(alloc map[int]bool, x int) int {
	top, cut := x, r.cut(alloc, x)
	for {
		var out []int
		for _, o := range r.links[top] {
			if alloc[o] && !slices.Contains(cut, o) && !slices.Contains(out, o) {
				out = append(out, o)
			}
		}
		if len(out) != 1 || r.start(out[0]) || r.nodes[out[0]].Ascendancy != "" {
			return top
		}
		next := r.cut(alloc, out[0])
		points := 0
		for _, id := range next {
			if r.nodes[id].Ascendancy == "" {
				points++
			}
		}
		if points > 5 {
			return top
		}
		top, cut = out[0], next
	}
}

// spec2Ref is the allocation an export saves, read from its XML.
type spec2Ref struct {
	alloc         map[int]bool
	ws1, ws2      []int
	attrs         map[int]string
	version, xml_ string
}

var (
	specTagRe = regexp.MustCompile(`<Spec [^>]*>`)
	attrRe    = regexp.MustCompile(`(\w+)="([^"]*)"`)
	wsRe      = regexp.MustCompile(`<WeaponSet([12]) nodes="([^"]*)"`)
	overRe    = regexp.MustCompile(`<AttributeOverride [^>]*>`)
)

func idList(s string) []int {
	var out []int
	for _, f := range strings.Split(s, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(f)); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func readSpec2(t *testing.T, xml string) spec2Ref {
	t.Helper()
	tag := specTagRe.FindString(xml)
	if tag == "" {
		t.Fatalf("no Spec in the export")
	}
	sp := spec2Ref{alloc: map[int]bool{}, attrs: map[int]string{}, xml_: xml}
	for _, m := range attrRe.FindAllStringSubmatch(tag, -1) {
		switch m[1] {
		case "nodes":
			for _, id := range idList(m[2]) {
				sp.alloc[id] = true
			}
		case "treeVersion":
			sp.version = m[2]
		}
	}
	for _, m := range wsRe.FindAllStringSubmatch(xml, -1) {
		if m[1] == "1" {
			sp.ws1 = idList(m[2])
		} else {
			sp.ws2 = idList(m[2])
		}
	}
	if tag := overRe.FindString(xml); tag != "" {
		for _, m := range attrRe.FindAllStringSubmatch(tag, -1) {
			for _, id := range idList(m[2]) {
				sp.attrs[id] = strings.TrimSuffix(m[1], "Nodes")
			}
		}
	}
	return sp
}

// legal2 lists what makes an exported tree one the game does not allow: a node not connected to a start, an
// attribute node without a chosen attribute, a pool over its maximum, an ascendancy node of another ascendancy.
func legal2(r tree2Ref, sp spec2Ref, maxPassive, maxWeaponSet int, ascendancy string) []string {
	var bad []string
	reach := r.reach(sp.alloc)
	passive, asc := 0, 0
	for _, id := range slices.Sorted(func(yield func(int) bool) {
		for id := range sp.alloc {
			if !yield(id) {
				return
			}
		}
	}) {
		n, ok := r.nodes[id]
		switch {
		case !ok:
			bad = append(bad, fmt.Sprintf("%d is not on the tree", id))
			continue
		case !reach[id]:
			bad = append(bad, fmt.Sprintf("%d is not connected to a start", id))
		case n.IsAttribute && sp.attrs[id] == "":
			bad = append(bad, fmt.Sprintf("attribute node %d has no attribute", id))
		}
		switch {
		case r.start(id):
		case n.Ascendancy != "":
			asc++
			if n.Ascendancy != ascendancy {
				bad = append(bad, fmt.Sprintf("%d belongs to %s, not %q", id, n.Ascendancy, ascendancy))
			}
		default:
			passive++
		}
	}
	if p := passive - min(len(sp.ws1), len(sp.ws2)); p > maxPassive {
		bad = append(bad, fmt.Sprintf("%d passive points, at most %d", p, maxPassive))
	}
	if asc > 8 {
		bad = append(bad, fmt.Sprintf("%d ascendancy points, at most 8", asc))
	}
	if len(sp.ws1) > maxWeaponSet || len(sp.ws2) > maxWeaponSet {
		bad = append(bad, fmt.Sprintf("weapon set points %d and %d, at most %d", len(sp.ws1), len(sp.ws2), maxWeaponSet))
	}
	return bad
}

func export2(t *testing.T, s *Server, h string) spec2Ref {
	t.Helper()
	return readSpec2(t, call(t, s, "export_build", map[string]any{"handle": h, "format": "xml", "accept_warnings": "the fixture's body armour is above its level"})["xml"].(string))
}

var labelIDRe = regexp.MustCompile(`\((\d+)\)`)

func labelID(label string) int {
	m := labelIDRe.FindStringSubmatch(label)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// treeOps2Ref is the edit_tree ops the reference makes for removals then adds: a removal of an allocated node
// deallocates it, or the top of its dead end when branch; an add allocates the node.
func treeOps2Ref(r tree2Ref, alloc map[int]bool, removes []int, branch []bool, adds []int) []any {
	sim := map[int]bool{}
	for id := range alloc {
		sim[id] = true
	}
	var o []any
	for i, x := range removes {
		if !sim[x] {
			continue
		}
		if branch[i] {
			x = r.deadEndTop(sim, x)
		}
		for _, id := range r.cut(sim, x) {
			delete(sim, id)
		}
		o = append(o, map[string]any{"op": "deallocate", "node": x})
	}
	for _, a := range adds {
		o = append(o, map[string]any{"op": "allocate", "node": a})
	}
	return o
}

func usedPoints2(t *testing.T, s *Server, h string) float64 {
	t.Helper()
	return points(call(t, s, "get_build", map[string]any{"handle": h, "section": "tree"}))["used"].(float64)
}

// TestPoE2OptimizeNodesMatchEditTree scores every subset of three passives to add (one reached through attribute nodes
// only, one through a path the other's covers) and of three removals (one the dead end that ends at Pure Energy) under
// points_added <= 0. The reference makes each state with edit_tree, reads it with get_stats, and checks the exported
// tree with its own walk over the tree's links: rank 1 is the best feasible state, every row's numbers, removed nodes
// and attribute choices are those of its edits, every such tree is legal, and apply commits a legal tree that exports
// and imports again unchanged.
func TestPoE2OptimizeNodesMatchEditTree(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	call(t, s, "edit_tree", map[string]any{"handle": h, "ops": []any{
		map[string]any{"op": "allocate", "node": 2254}, map[string]any{"op": "allocate", "node": 4739}}})
	// the edited build as a revision 0, which every reference edit reverts to
	h = call(t, s, "import_build", map[string]any{"source": export2(t, s, h).xml_})["handle"].(string)
	base := call(t, s, "get_build", map[string]any{"handle": h, "section": "tree"})
	rev := base["revision"]
	pts := points(base)
	maxPassive, maxSet, baseUsed := int(pts["max"].(float64)), int(pts["weapon_set_max"].(float64)), pts["used"].(float64)
	start := export2(t, s, h)
	ref := loadTree2Ref(t, start.version)
	if bad := legal2(ref, start, maxPassive, maxSet, ""); len(bad) > 0 {
		t.Fatalf("the base tree is not legal: %v", bad)
	}

	adds := []int{51184, 47555, 858}
	removes := []int{2254, 29695, 2254}
	branch := []bool{false, false, true}
	args := map[string]any{"handle": h, "top": 5, "objective": map[string]any{"stat": "Life"},
		"slots":       []any{map[string]any{"kind": "nodes", "candidates": []string{"Raw Power", "47555", "858"}, "remove": []string{"2254", "29695"}}},
		"constraints": []any{map[string]any{"stat": "points_added", "op": "<=", "value": 0}}}
	res := call(t, s, "optimize", args)
	space := res["space"].(map[string]any)
	if res["game"] != "poe2" || space["method"] != "exhaustive" || space["size"] != float64(64) || res["proven_optimal"] != true {
		t.Fatalf("game %v space %v proven %v", res["game"], space, res["proven_optimal"])
	}

	apply := func(o []any) {
		if len(o) > 0 {
			call(t, s, "edit_tree", map[string]any{"handle": h, "ops": o})
		}
	}
	best := -1.0
	for am := range 1 << len(adds) {
		for rm := range 1 << len(removes) {
			var a, r []int
			var b []bool
			for i := range adds {
				if am&(1<<i) != 0 {
					a = append(a, adds[i])
				}
			}
			for i := range removes {
				if rm&(1<<i) != 0 {
					r, b = append(r, removes[i]), append(b, branch[i])
				}
			}
			apply(treeOps2Ref(ref, start.alloc, r, b, a))
			if usedPoints2(t, s, h) <= baseUsed {
				best = max(best, stats2(t, s, h, "Life")["Life"])
			}
			call(t, s, "revert_build", map[string]any{"handle": h, "to_revision": rev})
		}
	}

	list := rows(res)
	if len(list) < 3 || list[0]["feasible"] != true {
		t.Fatalf("%d rows: %v", len(list), list)
	}
	for _, row := range list {
		choice := choiceOf(row, "nodes").(map[string]any)
		var a, r []int
		var b []bool
		for _, l := range choice["add"].([]any) {
			a = append(a, labelID(l.(string)))
		}
		for _, l := range choice["remove"].([]any) {
			r, b = append(r, labelID(l.(string))), append(b, strings.Contains(l.(string), "with the path"))
		}
		var keys []string
		after := map[string]float64{}
		for _, d := range row["delta"].([]any) {
			m := d.(map[string]any)
			keys = append(keys, m["stat"].(string))
			after[m["stat"].(string)] = m["after"].(float64)
		}
		apply(treeOps2Ref(ref, start.alloc, r, b, a))
		got := stats2(t, s, h, keys...)
		for _, k := range keys {
			if k != pointsAddedKey && got[k] != after[k] {
				t.Errorf("%v: %s optimize %v, edit_tree %v", choice, k, after[k], got[k])
			}
		}
		if added := usedPoints2(t, s, h) - baseUsed; added != row["points_added"].(float64) {
			t.Errorf("%v: points_added optimize %v, edit_tree %v", choice, row["points_added"], added)
		}
		sp := export2(t, s, h)
		if bad := legal2(ref, sp, maxPassive, maxSet, ""); len(bad) > 0 {
			t.Errorf("%v builds a tree the game does not allow: %v", choice, bad)
		}
		var removed, attrs []string
		for _, id := range slices.Sorted(func(yield func(int) bool) {
			for id := range start.alloc {
				if !yield(id) {
					return
				}
			}
		}) {
			if !sp.alloc[id] {
				removed = append(removed, strconv.Itoa(id))
			}
		}
		for id, attr := range sp.attrs {
			if sp.alloc[id] && start.attrs[id] != attr {
				attrs = append(attrs, strconv.Itoa(id)+":"+attr)
			}
		}
		var saidRemoved, saidAttrs []string
		for _, l := range nonNilAny(choice["removed_nodes"]) {
			saidRemoved = append(saidRemoved, strconv.Itoa(labelID(l.(string))))
		}
		for _, l := range nonNilAny(choice["attributes"]) {
			name := strings.ToLower(l.(string)[strings.LastIndex(l.(string), ": ")+2:])
			saidAttrs = append(saidAttrs, strconv.Itoa(labelID(l.(string)))+":"+name[:3])
		}
		slices.Sort(attrs)
		slices.Sort(saidAttrs)
		if fmt.Sprint(removed) != fmt.Sprint(saidRemoved) || fmt.Sprint(attrs) != fmt.Sprint(saidAttrs) {
			t.Errorf("%v: removed %v attributes %v; edit_tree removed %v attributes %v", choice, saidRemoved, saidAttrs, removed, attrs)
		}
		call(t, s, "revert_build", map[string]any{"handle": h, "to_revision": rev})
	}
	if deltaAfter(list[0], "Life") != best {
		t.Errorf("rank 1 Life %v, best feasible state %v", deltaAfter(list[0], "Life"), best)
	}

	args["apply"] = true
	applied := call(t, s, "optimize", args)
	if applied["applied"] == nil || stats2(t, s, h, "Life")["Life"] != best {
		t.Fatalf("apply: %v, Life %v, best %v", applied["applied"], stats2(t, s, h, "Life")["Life"], best)
	}
	want := stats2(t, s, h)
	sp := export2(t, s, h)
	if bad := legal2(ref, sp, maxPassive, maxSet, ""); len(bad) > 0 {
		t.Fatalf("the applied tree is not legal: %v", bad)
	}
	again := call(t, s, "import_build", map[string]any{"source": sp.xml_})["handle"].(string)
	if fmt.Sprint(export2(t, s, again).alloc) != fmt.Sprint(sp.alloc) {
		t.Errorf("the tree does not import again unchanged")
	}
	got := stats2(t, s, again)
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s after export and import: %v, applied %v", k, got[k], v)
		}
	}
}

func nonNilAny(v any) []any {
	l, _ := v.([]any)
	return l
}

// deltaAfter is a row's value of stat after its choices, from its delta.
func deltaAfter(row map[string]any, stat string) float64 {
	for _, d := range row["delta"].([]any) {
		if m := d.(map[string]any); m["stat"] == stat {
			return m["after"].(float64)
		}
	}
	return -1
}

// fillPool allocates, with edit_tree, the unallocated nodes of one pool with the longest path that still fits until no
// more fits.
func fillPool(t *testing.T, s *Server, h string, asc bool) {
	t.Helper()
	hd, _ := s.get(h)
	for range 40 {
		p, _ := hd.calc2At(hd.cur)
		q, st := points2(p), p.treeState()
		free := q.Max - q.Used
		if asc {
			free = q.AscMax - q.AscUsed
		}
		alloc := allocSet(p)
		best, bestLen := 0, 0
		for _, n := range tree2Nodes(treeVersion2(p.c)).list {
			if alloc[n.ID] || n.kind() == "start" || (n.Ascendancy != "") != asc || (asc && n.Ascendancy != st.AscendClassBaseName) {
				continue
			}
			if l := len(p.c.HoverNode(n.ID, 0).Path); l > bestLen && l <= free {
				best, bestLen = n.ID, l
			}
		}
		if best == 0 {
			return
		}
		call(t, s, "edit_tree", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "allocate", "node": best}}})
	}
}

// rowWith is the result row whose nodes choice adds and removes exactly these labels' ids.
func rowWith(t *testing.T, res map[string]any, add, remove []int) map[string]any {
	t.Helper()
	for _, row := range rows(res) {
		choice := choiceOf(row, "nodes").(map[string]any)
		var a, r []int
		for _, l := range choice["add"].([]any) {
			a = append(a, labelID(l.(string)))
		}
		for _, l := range nonNilAny(choice["remove"]) {
			r = append(r, labelID(l.(string)))
		}
		if fmt.Sprint(a) == fmt.Sprint(nonNilInts(add)) && fmt.Sprint(r) == fmt.Sprint(nonNilInts(remove)) {
			return row
		}
	}
	t.Fatalf("no row adds %v and removes %v: %v", add, remove, res["results"])
	return nil
}

func nonNilInts(l []int) []int {
	if l == nil {
		return []int{}
	}
	return l
}

func checked(row map[string]any, stat string) bool {
	for _, c := range nonNilAny(row["constraints"]) {
		if m := c.(map[string]any); m["stat"] == stat && m["ok"] == false {
			return true
		}
	}
	return false
}

// TestPoE2OptimizeNodesKeepEachPoolWithinItsMaximum: at full passive and ascendancy points, an add past a pool's
// maximum is infeasible, an ascendancy point freed does not pay for a passive, and passive points freed do.
func TestPoE2OptimizeNodesKeepEachPoolWithinItsMaximum(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	call(t, s, "edit_tree", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "set_ascendancy", "ascendancy": "Stormweaver"}}})
	fillPool(t, s, h, false)
	fillPool(t, s, h, true)
	hd, _ := s.get(h)
	p, _ := hd.calc2At(hd.cur)
	q, st := points2(p), p.treeState()
	alloc := allocSet(p)
	idx := tree2Nodes(treeVersion2(p.c))
	var mainAdd, ascAdd, ascRemove, mainRemove, need int
	for _, n := range idx.list {
		l := len(p.c.HoverNode(n.ID, 0).Path)
		switch {
		case alloc[n.ID] || n.kind() == "start":
		case mainAdd == 0 && n.kind() == "notable" && l > q.Max-q.Used && l <= 4:
			mainAdd, need = n.ID, l-(q.Max-q.Used)
		case ascAdd == 0 && n.Ascendancy == st.AscendClassBaseName && l > q.AscMax-q.AscUsed:
			ascAdd = n.ID
		}
	}
	ref := loadTree2Ref(t, treeVersion2(p.c))
	for id := range alloc {
		n := idx.byID[id]
		if n.Ascendancy != "" && n.kind() != "start" && (ascRemove == 0 || id < ascRemove) {
			ascRemove = id
		}
		if c := len(ref.cut(alloc, id)); n.Ascendancy == "" && n.kind() != "start" && slices.ContainsFunc(ref.links[id], ref.start) && c >= need && (mainRemove == 0 || id < mainRemove) {
			mainRemove = id
		}
	}
	if mainAdd == 0 || ascAdd == 0 || ascRemove == 0 || mainRemove == 0 {
		t.Fatalf("no fixture nodes: points %+v, add %d %d, remove %d %d", q, mainAdd, ascAdd, ascRemove, mainRemove)
	}
	opt := func(add, remove int) map[string]any {
		slot := map[string]any{"kind": "nodes", "candidates": []string{strconv.Itoa(add)}}
		if remove != 0 {
			slot["remove"] = []string{strconv.Itoa(remove)}
		}
		return call(t, s, "optimize", map[string]any{"handle": h, "top": 5, "objective": map[string]any{"stat": "Life"}, "slots": []any{slot}})
	}
	if row := rowWith(t, opt(mainAdd, 0), []int{mainAdd}, nil); row["feasible"] != false || !checked(row, pointsTotalKey) {
		t.Errorf("a passive past the maximum: %v", row)
	}
	if row := rowWith(t, opt(ascAdd, 0), []int{ascAdd}, nil); row["feasible"] != false || !checked(row, ascKey) {
		t.Errorf("an ascendancy node past the maximum: %v", row)
	}
	if row := rowWith(t, opt(mainAdd, ascRemove), []int{mainAdd}, []int{ascRemove}); row["feasible"] != false || !checked(row, pointsTotalKey) {
		t.Errorf("an ascendancy point paying for a passive: %v", row)
	}
	row := rowWith(t, opt(mainAdd, mainRemove), []int{mainAdd}, []int{mainRemove})
	if row["feasible"] != true {
		t.Fatalf("passive points freed do not pay for a passive: %v", row)
	}
	call(t, s, "edit_tree", map[string]any{"handle": h, "ops": treeOps2Ref(ref, alloc, []int{mainRemove}, []bool{false}, []int{mainAdd})})
	if bad := legal2(ref, export2(t, s, h), q.Max, q.WeaponSetMax, st.AscendClassBaseName); len(bad) > 0 {
		t.Errorf("the swap builds a tree the game does not allow: %v", bad)
	}
}

// TestPoE2OptimizeNodesAndSupportsTogether scores every pair of a passive set and a support on one optimize; rank 1 is
// the best of every state edit_tree and edit_skills make, and every row's numbers are those of its edits.
func TestPoE2OptimizeNodesAndSupportsTogether(t *testing.T) {
	s := testServer2(t)
	h := importPoE2(t, s)
	supports := []string{"Cold Attunement", "Elemental Penetration"}
	args := map[string]any{"handle": h, "top": 5, "objective": map[string]any{"stat": mainDPS}, "slots": []any{
		map[string]any{"kind": "nodes", "candidates": []string{"51184", "22419"}},
		map[string]any{"kind": "supports", "k": 1, "candidates": supports},
	}}
	res := call(t, s, "optimize", args)
	if space := res["space"].(map[string]any); space["method"] != "exhaustive" || space["size"] != float64(8) || res["proven_optimal"] != true {
		t.Fatalf("space %v proven %v", space, res["proven_optimal"])
	}
	edit := func(adds []int, support string) {
		o := make([]any, 0, len(adds))
		for _, a := range adds {
			o = append(o, map[string]any{"op": "allocate", "node": a})
		}
		if len(o) > 0 {
			call(t, s, "edit_tree", map[string]any{"handle": h, "ops": o})
		}
		call(t, s, "edit_skills", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "add_gem", "group": 1, "gem": support}}})
	}
	best := -1.0
	for _, adds := range [][]int{nil, {51184}, {22419}, {51184, 22419}} {
		for _, sup := range supports {
			edit(adds, sup)
			best = max(best, stats2(t, s, h, mainDPS)[mainDPS])
			call(t, s, "revert_build", map[string]any{"handle": h, "to_revision": res["revision"]})
		}
	}
	checkRows(t, s, h, res, mainDPS, func(row map[string]any) {
		picked := choiceOf(row, "nodes").(map[string]any)["add"].([]any)
		adds := make([]int, 0, len(picked))
		for _, l := range picked {
			adds = append(adds, labelID(l.(string)))
		}
		edit(adds, choiceOf(row, "supports g1").([]any)[0].(string))
	}, best)
	args["apply"] = true
	if applied := call(t, s, "optimize", args); applied["applied"] == nil || stats2(t, s, h, mainDPS)[mainDPS] != best {
		t.Fatalf("apply: %v, MainDPS %v, best %v", applied["applied"], stats2(t, s, h, mainDPS)[mainDPS], best)
	}
}
