package mcp

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/data/poe2"
	exposition2 "github.com/Vilsol/go-pob/wasm2/exposition"
)

// TestPoE2EveryUniqueNameResolvesToItself: a unique's full item-database name, as rank and scan rows give it, names that
// unique even where its title starts another unique's ("Guiding Palm" and "Guiding Palm of the Mind").
func TestPoE2EveryUniqueNameResolvesToItself(t *testing.T) {
	testServer2(t)
	names := uniqueNames2()
	if !slices.ContainsFunc(names, func(n string) bool { return strings.HasPrefix(n, "Guiding Palm, ") }) {
		t.Fatal("the item database lacks the unique whose title prefixes others")
	}
	for _, n := range names {
		if got, e := resolveUnique2(n); e != nil || got != n {
			t.Errorf("%q resolves to %q (%v)", n, got, e)
		}
	}
}

func gemIDNamed(t *testing.T, name string) string {
	t.Helper()
	for _, g := range poe2.Gems {
		if g.Name == name {
			return g.ID
		}
	}
	t.Fatalf("no gem %q", name)
	return ""
}

// TestPoE2SupportCopyFlags: a support on another enabled group is a copy, a gem of its family is flagged in the group
// and on other groups, and disabled groups and gems do not count.
func TestPoE2SupportCopyFlags(t *testing.T) {
	testServer2(t)
	one, two := gemIDNamed(t, "Rapid Attacks I"), gemIDNamed(t, "Rapid Attacks II")
	gem := func(id string, on bool) exposition2.SkillGemView {
		return exposition2.SkillGemView{ID: id, Name: gemData2()[id].Name, Support: true, Enabled: on}
	}
	groups := []exposition2.SkillGroupView{
		{Label: "A", Enabled: true, Gems: []exposition2.SkillGemView{gem(two, true)}},
		{Label: "B", Enabled: true, Gems: []exposition2.SkillGemView{gem(one, true)}},
		{Label: "C", Enabled: false, Gems: []exposition2.SkillGemView{gem(one, true)}},
		{Label: "D", Enabled: true, Gems: []exposition2.SkillGemView{gem(one, false)}},
	}
	got := copyFlags2(one, 1, groups)
	if len(got) != 2 || !strings.HasPrefix(got[0], "family: Rapid Attacks II in this group") || !strings.HasPrefix(got[1], "copy: already on group 2 (B)") {
		t.Fatalf("Rapid Attacks I for group 1: %q", got)
	}
	if got := copyFlags2(two, 3, groups); len(got) != 2 || !strings.HasPrefix(got[0], "copy: already on group 1") || !strings.HasPrefix(got[1], "family: Rapid Attacks I on group 2") {
		t.Fatalf("Rapid Attacks II for group 3: %q", got)
	}
}

func outputs2(level int, out map[string]float64) *poe2Calc {
	o := &exposition2.Outputs{Output: out, Level: level, ReqItemNames: map[string]string{"ReqDexItem": "Lightning Spear"}}
	return &poe2Calc{out: o}
}

// TestPoE2AilmentAndRequirementFlags: a change that stops a Shock the config forces is flagged, one that keeps it or a
// forced condition of another ailment is not; a requirement is flagged only when the change breaks it.
func TestPoE2AilmentAndRequirementFlags(t *testing.T) {
	testServer2(t)
	base := outputs2(90, map[string]float64{"ShockChance": 50, "IgniteChance": 10, "Dex": 160, "ReqDex": 150})
	stops := outputs2(90, map[string]float64{"ShockChance": 0, "IgniteChance": 10, "Dex": 140, "ReqDex": 150})
	keeps := outputs2(90, map[string]float64{"ShockChance": 20, "IgniteChance": 10, "Dex": 150, "ReqDex": 150})
	if got := ailmentFlags2(base, stops, []string{"conditionEnemyShocked"}); len(got) != 1 || !strings.Contains(got[0], "conditionEnemyShocked") {
		t.Fatalf("Shock stopped while forced: %q", got)
	}
	if got := ailmentFlags2(base, keeps, []string{"conditionEnemyShocked"}); len(got) != 0 {
		t.Fatalf("Shock kept: %q", got)
	}
	if got := ailmentFlags2(base, stops, []string{"conditionEnemyIgnited"}); len(got) != 0 {
		t.Fatalf("Ignite forced, Shock stopped: %q", got)
	}
	if got := brokenRequirements2(base, stops); len(got) != 1 || !strings.Contains(got[0], "Dexterity requirement of Lightning Spear") {
		t.Fatalf("Dexterity broken: %q", got)
	}
	if got := brokenRequirements2(base, keeps); len(got) != 0 {
		t.Fatalf("Dexterity met exactly: %q", got)
	}
	if got := brokenRequirements2(stops, stops); len(got) != 0 {
		t.Fatalf("a requirement already unmet is not the change's: %q", got)
	}
}

// TestPoE2RankSupportsScoreTheirGroup: a group that is not the main one is scored with it as the main skill, each row
// what adding the support changes once set_main makes it main; OffenceDefence on uniques names the stats that rank.
func TestPoE2RankSupportsScoreTheirGroup(t *testing.T) {
	s := testServer2(t)
	h := importApp(t, s, "sorceress_items.xml")
	call(t, s, "edit_skills", map[string]any{"handle": h, "ops": []any{map[string]any{"op": "add_group", "gems": []string{"Fireball"}}}})
	fb := groupNumber2(t, s, h, "Fireball")
	res := call(t, s, "rank_candidates", map[string]any{"handle": h, "kind": "supports", "group": fb, "limit": 3})
	if res["scored_as_main"] == nil {
		t.Fatalf("no scored_as_main: %v", res)
	}
	fork := call(t, s, "new_build", map[string]any{"from_handle": h})["handle"].(string)
	call(t, s, "edit_skills", map[string]any{"handle": fork, "ops": []any{map[string]any{"op": "set_main", "group": fb}}})
	gained := 0
	for _, r := range rows2(t, res, 2) {
		got, ok := dryDelta2(t, s, "edit_skills", fork, "MainDPS", map[string]any{"op": "add_gem", "group": fb, "gem": r["name"]})
		if !ok || !within(r["gain_added"].(float64), got) {
			t.Errorf("%v: gain_added %v, edit_skills after set_main %v", r["name"], r["gain_added"], got)
		}
		if r["gain_added"].(float64) > 0 {
			gained++
		}
	}
	if gained == 0 {
		t.Fatalf("no support gains on group %d: %v", fb, res["results"])
	}
	e := callErr(t, s, "rank_candidates", map[string]any{"handle": h, "kind": "uniques", "slot": "Amulet", "stat": "OffenceDefence"})
	if e == nil || e.Code != CodeUnsupportedForPoE2 || !slices.Contains(e.Valid, "Life") || slices.Contains(e.Valid, "") {
		t.Fatalf("uniques by OffenceDefence: %+v", e)
	}
}

// TestPoE2RemoveNodesTogether: together is the shown rows removed at once, as deallocating each with edit_tree leaves
// the build.
func TestPoE2RemoveNodesTogether(t *testing.T) {
	s := testServer2(t)
	h := importApp(t, s, "sorceress_items.xml")
	res := call(t, s, "rank_candidates", map[string]any{"handle": h, "kind": "remove_nodes", "stat": "Life", "limit": 3, "node_types": []string{"attribute"}})
	tog, _ := res["together"].(map[string]any)
	if tog == nil {
		t.Fatalf("no together: %v", res)
	}
	ids := anyIDs(tog["ids"].([]any))
	if len(ids) != len(rows2(t, res, 2)) {
		t.Fatalf("together ids %v for %d rows", ids, len(res["results"].([]any)))
	}
	fork := call(t, s, "new_build", map[string]any{"from_handle": h})["handle"].(string)
	before := stats2(t, s, fork, "Life")["Life"]
	tree := func() map[string]any {
		return points(call(t, s, "get_build", map[string]any{"handle": fork, "section": "tree"}))
	}
	pointsBefore := tree()
	for _, id := range ids {
		hd, _ := s.get(fork)
		p, _ := hd.calc2At(hd.cur)
		if allocSet(p)[id] {
			call(t, s, "edit_tree", map[string]any{"handle": fork, "ops": []any{map[string]any{"op": "deallocate", "node": id}}})
		}
	}
	if got := before - stats2(t, s, fork, "Life")["Life"]; !within(tog["loss"].(float64), got) {
		t.Fatalf("together loss %v, edit_tree %v", tog["loss"], got)
	}
	pointsAfter := tree()
	asc, _ := tog["ascendancy_points_freed"].(float64)
	freed := pointsBefore["used"].(float64) - pointsAfter["used"].(float64)
	ascFreed := pointsBefore["ascendancy_used"].(float64) - pointsAfter["ascendancy_used"].(float64)
	if tog["points_freed"].(float64) != freed || asc != ascFreed || freed+ascFreed < 2 {
		t.Fatalf("together frees %v and %v ascendancy points, edit_tree %v and %v", tog["points_freed"], asc, freed, ascFreed)
	}
	if c := errCode(t, s, "rank_candidates", map[string]any{"handle": h, "kind": "nodes", "keep_requirements": true}); c != CodeInvalidArgument {
		t.Fatalf("keep_requirements on nodes: %s", c)
	}
}

// startLinks2 are the allocated passives linked to the class start, which optimize offers as plain removals only, the
// passive points the build uses once edit_tree has deallocated each with what depends on it, and three unallocated
// passives next to the tree.
func startLinks2(t *testing.T, s *Server, h string) ([]string, int, []string) {
	t.Helper()
	hd, _ := s.get(h)
	p, _ := hd.calc2At(hd.cur)
	alloc := allocSet(p)
	ref := loadTree2Ref(t, treeVersion2(p.c))
	idx := tree2Nodes(treeVersion2(p.c))
	fork := call(t, s, "new_build", map[string]any{"from_handle": h})["handle"].(string)
	var out, adds []string
	for _, id := range slices.Sorted(maps.Keys(idx.byID)) {
		if m := idx.byID[id]; len(adds) < 3 && !alloc[id] && m.Ascendancy == "" && m.kind() != "start" && slices.ContainsFunc(ref.links[id], func(o int) bool { return alloc[o] }) {
			adds = append(adds, strconv.Itoa(id))
		}
	}
	for _, id := range slices.Sorted(maps.Keys(alloc)) {
		if m := idx.byID[id]; m.Ascendancy != "" || m.kind() == "start" || !slices.ContainsFunc(ref.links[id], func(o int) bool { return alloc[o] && ref.start(o) }) {
			continue
		}
		out = append(out, strconv.Itoa(id))
		fd, _ := s.get(fork)
		if fp, _ := fd.calc2At(fd.cur); allocSet(fp)[id] {
			call(t, s, "edit_tree", map[string]any{"handle": fork, "ops": []any{map[string]any{"op": "deallocate", "node": id}}})
		}
	}
	if len(out) == 0 {
		t.Fatal("no allocated passive is linked to the start")
	}
	return out, int(usedPoints2(t, s, fork)), adds
}

// TestOptimizeStoppedEarlyKeepsAFeasibleSet: a start over a points constraint that only every listed removal meets
// still returns that set when the budget stops the search after two calculations, and says the result is partial; a constraint no set meets
// is refused at once, naming it.
func TestOptimizeStoppedEarlyKeepsAFeasibleSet(t *testing.T) {
	s := testServer2(t)
	h := importApp(t, s, "sorceress_items.xml")
	remove, floor, adds := startLinks2(t, s, h)
	opt := func(limit, budget int) map[string]any {
		return map[string]any{"handle": h, "budget": budget, "objective": map[string]any{"stat": "Life"},
			"constraints": []any{map[string]any{"stat": pointsTotalKey, "op": "<=", "value": limit}},
			"slots":       []any{map[string]any{"kind": "nodes", "candidates": adds, "remove": remove}}}
	}
	res := call(t, s, "optimize", opt(floor, 2))
	if res["stopped"] != "budget" || res["partial"] == nil {
		t.Fatalf("stopped %v partial %v", res["stopped"], res["partial"])
	}
	top := rows(res)[0]
	if top["feasible"] != true {
		t.Fatalf("rank 1 is not feasible: %v", top)
	}
	e := callErr(t, s, "optimize", opt(floor-1, 2))
	if e == nil || e.Reason != "infeasible" || !strings.Contains(e.Message, pointsTotalKey) {
		t.Fatalf("a constraint no set meets: %+v", e)
	}
}
