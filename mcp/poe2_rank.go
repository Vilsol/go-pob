package mcp

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Vilsol/go-pob/calculator2"
	"github.com/Vilsol/go-pob/data/poe2"
	exposition2 "github.com/Vilsol/go-pob/wasm2/exposition"
)

// rank2 ranks candidates on a PoE2 build: each one is applied to a fresh copy of the current revision with the edit
// edit_tree, edit_skills or edit_items makes, and calculated by the PoE2 calculator.
type rank2 struct {
	in       rankIn
	key      string
	combined bool
	watch    []string
	xml      []byte
	base     *poe2Calc
	baseRoom map[string]float64
	start    time.Time
	deadline time.Time
	// skipped names the candidates a ranking left out because their name resolves to several items
	skipped []string
}

func (s *Server) rankCandidates2(args json.RawMessage) (any, *ToolError) {
	var in rankIn
	if e := decode(args, schemaRankCandidates, &in); e != nil {
		return nil, e
	}
	h, e := s.get(in.Handle)
	if e != nil {
		return nil, e
	}
	base, e := h.calc2At(h.cur)
	if e != nil {
		return nil, e
	}
	key := in.Stat
	if key == "" {
		key = mainDPS
	}
	combined := norm(key) == norm("OffenceDefence") || norm(key) == norm("Offence/Defence")
	if in.WorstCase && combined {
		return nil, invalidArg("worst_case scores one stat; pass a stat other than OffenceDefence.", []string{"stat"})
	}
	if combined && in.Kind != "nodes" {
		return nil, offDefRefusal2("rank_candidates", in.Kind)
	}
	if !combined && !base.known(key) {
		return nil, unknownStat2(key)
	}
	if in.KeepRequirements && in.Kind != "remove_nodes" {
		return nil, invalidArg("keep_requirements applies only to kind=remove_nodes.", nil)
	}
	xml := h.revs[h.cur].xml
	asMain := ""
	if in.Kind == "supports" && in.Group != 0 && in.Group != base.out.MainSocketGroup {
		if xml, base, e = asMainGroup2(xml, in.Group); e != nil {
			return nil, e
		}
		asMain = fmt.Sprintf("group %d is scored as the main skill, as edit_skills set_main %d makes it: base, base_stats and every row read its skill", in.Group, in.Group)
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 8
	}
	limit = min(limit, 25)
	if len(in.Keep) > 0 && in.Kind != "remove_nodes" {
		return nil, invalidArg("keep applies only to kind=remove_nodes.", nil)
	}
	extra := slices.Clone(in.Watch)
	for i, c := range in.Keep {
		if !base.known(c.Stat) {
			e := unknownStat2(c.Stat)
			e.Hint = fmt.Sprintf("keep[%d]: use a stat key from search_data kind=stat game=poe2.", i)
			return nil, e
		}
		if c.Op != ">=" && c.Op != "<=" {
			return nil, invalidArg(fmt.Sprintf("keep[%d].op must be >= or <=.", i), []string{">=", "<="})
		}
		extra = append(extra, c.Stat)
	}
	watch := []string{"Life", "TotalEHP"}
	if !combined && !slices.Contains(watch, key) {
		watch = append([]string{key}, watch...)
	}
	var unknown []string
	for _, w := range extra {
		if !base.known(w) {
			unknown = append(unknown, w)
		} else if !slices.Contains(watch, w) {
			watch = append(watch, w)
		}
	}
	r := &rank2{in: in, key: key, combined: combined, watch: watch, xml: xml, base: base, baseRoom: headroom2(base), start: time.Now()}
	r.deadline = r.start.Add(rankBudget)
	res := map[string]any{"handle": h.id, "revision": h.cur, "game": "poe2", "stat": key, "base_stats": statsOf2(base, watch), "base_headroom": r.baseRoom}
	if len(unknown) > 0 {
		res["unknown_watch"] = unknown
	}
	if asMain != "" {
		res["scored_as_main"] = asMain
	}
	if !combined {
		res["base"] = round(base.value(key))
	}
	var rows []map[string]any
	var considered int
	partial := false
	switch in.Kind {
	case "nodes":
		rows, considered, partial, e = r.nodes(limit)
		res["points"] = points2(base)
		res["hint"] = "Allocate with edit_tree op=allocate node=<id>; re-rank after each pick (gains interact). Attribute nodes are graded as Strength, edit_tree's default; pass attribute to allocate to choose another."
	case "remove_nodes":
		var dropped int
		rows, considered, dropped, partial, e = r.removeNodes()
		if len(in.Keep) > 0 || in.KeepRequirements {
			res["dropped"] = dropped
		}
		res["hint"] = "Remove with edit_tree op=deallocate node=<id>. Each row's loss is its removal alone; together is the shown rows removed at once."
	case "supports":
		rows, considered, partial, e = r.supports(limit)
		res["hint"] = "Apply with edit_skills op=add_gem, or op=set_gems for a swap."
		res["tier_note"] = supportTierNote
	case "uniques":
		rows, considered, partial, e = r.uniques()
		res["hint"] = "Equip with edit_items op=equip_unique name=<name> slot=<slot>."
	default:
		return nil, invalidArg(fmt.Sprintf("Unknown kind %q.", in.Kind), []string{"nodes", "remove_nodes", "supports", "uniques"})
	}
	if e != nil {
		return nil, e
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	if in.WorstCase {
		if in.Kind == "nodes" || in.Kind == "remove_nodes" {
			op := map[bool]string{true: "allocate", false: "deallocate"}[in.Kind == "nodes"]
			for _, row := range rows {
				id := row["id"].(int)
				row[apply2Key] = func(ec *edit2Ctx) *ToolError {
					return applyTreeOp2(ec, treeOp{Op: op, Node: json.RawMessage(strconv.Itoa(id))})
				}
			}
		}
		info, cut, e := r.worstScore2(rows)
		if e != nil {
			return nil, e
		}
		res["worst_case"] = info
		partial = partial || cut
	}
	for _, row := range rows {
		delete(row, apply2Key)
	}
	if in.Kind == "remove_nodes" && len(rows) > 1 {
		tog, cut, e := r.together(rows)
		if e != nil {
			return nil, e
		}
		partial = partial || cut
		if tog != nil {
			res["together"] = tog
		}
	}
	if len(r.skipped) > 0 {
		res["skipped"] = r.skipped
	}
	res["results"] = toAny(nonNil(rows))
	res["considered"] = considered
	res["elapsed_ms"] = time.Since(r.start).Milliseconds()
	if partial {
		res["partial"] = true
	}
	budget := capRank
	if in.Limit > 8 {
		budget = capRank * 3
	}
	fitBudget(res, "results", budget, rankMoreHint(in.Kind, in.Limit))
	return res, nil
}

func unknownStat2(key string) *ToolError {
	e := errf(CodeUnknownStat, "No stat key %q.", key)
	e.DidYouMean = suggest(key, statKeys2(), 5)
	e.Hint = "search_data kind=stat game=poe2 lists the PoE2 stat keys."
	return e
}

// offDefRefusal2 refuses stat=OffenceDefence outside kind=nodes and names the stats that rank the kind. For items it is
// Path of Building's own choice: the power stat list marks Offence/Defence ignoreForItems (Data.lua:133), and the item
// list's sort skips such stats (ItemDBControl.lua:219).
func offDefRefusal2(tool, kind string) *ToolError {
	stats := []string{mainDPS}
	for _, p := range calculator2.PowerStatList {
		if p.Stat != "" && !p.IgnoreForItems {
			stats = append(stats, p.Stat)
		}
	}
	what := tool + " stat=OffenceDefence"
	if tool == "rank_candidates" {
		what += " kind=" + kind
	}
	e := errf(CodeUnsupportedForPoE2, "%s does not work on Path of Exile 2 builds.", what)
	if kind == "uniques" {
		e.Message = what + ": Path of Building-PoE2 does not rank items by Offence/Defence (its power stat list marks it ignoreForItems)."
	}
	e.Game, e.Unsupported, e.Valid = "poe2", what, stats
	e.Hint = "Rank by one of valid or any stat key search_data kind=stat game=poe2 lists; rank_candidates kind=nodes ranks by OffenceDefence."
	return e
}

// asMainGroup2 is the build with group as its main socket group, as edit_skills set_main makes it, saved and calculated
// afresh: a support ranking for a group that is not the main one reads that group's skill.
func asMainGroup2(xml []byte, group int) ([]byte, *poe2Calc, *ToolError) {
	w, err := calc2(xml)
	if err != nil {
		return nil, nil, errf(CodeInternal, "snapshot does not calculate: %v", err)
	}
	groups, err := w.c.SkillGroups()
	if err != nil {
		return nil, nil, errf(CodeInternal, "skill groups: %v", err)
	}
	if group < 1 || group > len(groups) {
		e := errf(CodeInvalidValue, "There is no socket group %d.", group)
		e.Allowed = []any{fmt.Sprintf("1-%d", len(groups))}
		return nil, nil, e
	}
	w.c.SetMainSocketGroup(group)
	text, err := w.c.Serialize()
	if err != nil {
		return nil, nil, errf(CodeInternal, "the build does not serialize: %v", err)
	}
	p, err := calc2([]byte(text))
	if err != nil {
		return nil, nil, errf(CodeInternal, "the build does not calculate: %v", err)
	}
	return []byte(text), p, nil
}

func statsOf2(p *poe2Calc, keys []string) map[string]float64 {
	out := make(map[string]float64, len(keys))
	for _, k := range keys {
		if v, ok := p.stat(k); ok {
			out[k] = round(v)
		}
	}
	return out
}

// headroom2 is each resistance's margin over its cap, as headroom reads it for PoE1.
func headroom2(p *poe2Calc) map[string]float64 {
	out := make(map[string]float64, len(resistElems))
	for _, el := range resistElems {
		out[el] = round(p.value(el+"ResistOverCap") - p.value("Missing"+el+"Resist"))
	}
	return out
}

// val is the ranked stat read so that more is better: a power stat PoB negates (damage taken) is negated.
func (r *rank2) val(p *poe2Calc) float64 {
	v := p.value(r.key)
	for _, s := range calculator2.PowerStatList {
		if s.Stat == r.key && s.Negate {
			return -v
		}
	}
	return v
}

func (r *rank2) gainRow(row map[string]any, field string, gain float64) {
	row[field] = round(gain)
	if b := r.base.value(r.key); b != 0 && field == "gain" {
		row["gain_pct"] = round(gain / math.Abs(b) * 100)
	}
}

func (r *rank2) snap(row map[string]any, after *poe2Calc) {
	row["after"] = statsOf2(after, r.watch)
	if room := headroom2(after); !maps.Equal(room, r.baseRoom) {
		row["headroom"] = room
	}
}

func (r *rank2) overBudget() bool {
	return time.Now().After(r.deadline)
}

// try2 calculates a fresh copy of the revision with one candidate applied by the edit ops' own code.
func (r *rank2) try2(apply func(ec *edit2Ctx) *ToolError) (*poe2Calc, *ToolError) {
	return tryOn2(r.xml, apply)
}

func tryOn2(xml []byte, apply func(ec *edit2Ctx) *ToolError) (*poe2Calc, *ToolError) {
	w, err := calc2(xml)
	if err != nil {
		return nil, errf(CodeInternal, "snapshot does not calculate: %v", err)
	}
	ec := &edit2Ctx{c: w.c, out: w.out}
	if e := apply(ec); e != nil {
		return nil, e
	}
	return &poe2Calc{c: ec.c, out: ec.out}, nil
}

func (r *rank2) allocate(id int) (*poe2Calc, *ToolError) {
	return r.try2(func(ec *edit2Ctx) *ToolError {
		return applyTreeOp2(ec, treeOp{Op: "allocate", Node: json.RawMessage(strconv.Itoa(id))})
	})
}

func (r *rank2) wantType(t string) bool {
	return len(r.in.NodeTypes) == 0 || slices.Contains(r.in.NodeTypes, t)
}

func allocSet(p *poe2Calc) map[int]bool {
	out := map[int]bool{}
	if st := p.treeState(); st != nil {
		for _, id := range st.Alloc {
			out[id] = true
		}
	}
	return out
}

// nodes shortlists unallocated passives by the app's node power (CalcsTab:PowerBuilder, the tree's heat map) of their
// whole path, then grades the shortlist by allocating each as edit_tree does: gain is that allocation's change and
// per_point that over the nodes it adds. Ascendancy nodes, which the power report leaves out, are graded the same way
// while the build has ascendancy points for their path. OffenceDefence rows keep the node's own heat map power.
func (r *rank2) nodes(limit int) ([]map[string]any, int, bool, *ToolError) {
	maxPoints := 5
	if r.in.MaxPoints != nil {
		maxPoints = max(*r.in.MaxPoints, 1)
	}
	stat := r.key
	switch {
	case r.combined:
		stat = ""
	case r.key == mainDPS:
		stat = "CombinedDPS"
	}
	var listed []string
	found := false
	for _, p := range exposition2.PowerStats() {
		if p.Stat != "" {
			listed = append(listed, p.Stat)
		}
		found = found || p.Stat == stat
	}
	if !found {
		return nil, 0, false, poe2Unsupported("rank_candidates kind=nodes stat="+r.key, "PoE2 node ranking takes MainDPS, OffenceDefence or a stat of the tree's power list: "+strings.Join(listed, ", ")+".")
	}
	w, err := calc2(r.xml)
	if err != nil {
		return nil, 0, false, errf(CodeInternal, "snapshot does not calculate: %v", err)
	}
	prog, err := w.c.StartNodePower(stat, maxPoints)
	partial := false
	for err == nil && !prog.Finished {
		if r.overBudget() {
			partial = true
			break
		}
		prog, err = w.c.StepNodePower(8)
	}
	if err != nil {
		return nil, 0, false, errf(CodeInternal, "node power failed: %v", err)
	}
	idx := tree2Nodes(treeVersion2(w.c))
	alloc := allocSet(w)
	pts := points2(w)
	var rows []map[string]any
	considered := 0
	if !r.combined {
		report, err := w.c.NodePowerReport()
		if err != nil {
			return nil, 0, false, errf(CodeInternal, "node power failed: %v", err)
		}
		considered = len(report)
		for _, rr := range report {
			if rr.Allocated || rr.PathDist > maxPoints {
				continue
			}
			t := idx.byID[rr.ID].kind()
			if !r.wantType(t) {
				continue
			}
			gain := rr.PathPower * float64(rr.PathDist)
			if gain <= 0 {
				continue
			}
			row := map[string]any{"id": rr.ID, "name": rr.Name, "type": t, "points": rr.PathDist, "per_point": round(rr.PathPower)}
			r.gainRow(row, "gain", gain)
			rows = append(rows, row)
		}
	} else {
		view, err := w.c.NodePower()
		if err != nil {
			return nil, 0, false, errf(CodeInternal, "node power failed: %v", err)
		}
		considered = len(view.IDs)
		for i, id := range view.IDs {
			t := idx.byID[id].kind()
			dist := view.Distance[i]
			if alloc[id] || dist < 1 || dist > maxPoints || !slices.Contains([]string{"small", "attribute", "notable", "keystone"}, t) || !r.wantType(t) {
				continue
			}
			off, def := 100*view.Offence[i], 100*view.Defence[i]
			gain := off + def
			if gain <= 0 {
				continue
			}
			rows = append(rows, map[string]any{"id": id, "name": idx.byID[id].Name, "type": t, "gain": round(gain), "points": dist,
				"per_point": round(gain / float64(dist)), "offence_pct": round(off), "defence_pct": round(def)})
		}
	}
	st := w.treeState()
	if !r.combined && r.wantType("ascendancy") && st != nil && st.AscendClassBaseName != "" && pts.AscUsed < pts.AscMax {
		for _, n := range idx.list {
			if n.Ascendancy != st.AscendClassBaseName || n.kind() != "ascendancy" || alloc[n.ID] {
				continue
			}
			path := w.c.HoverNode(n.ID, 0).Path
			if len(path) == 0 || len(path) > maxPoints || pts.AscUsed+len(path) > pts.AscMax {
				continue
			}
			if r.overBudget() {
				partial = true
				break
			}
			considered++
			after, e := r.allocate(n.ID)
			if e != nil {
				return nil, 0, false, e
			}
			gain := r.val(after) - r.val(r.base)
			if round(gain) <= 0 {
				continue
			}
			row := map[string]any{"id": n.ID, "name": n.Name, "type": "ascendancy", "ascendancy_points": len(path), "per_point": round(gain / float64(len(path)))}
			r.gainRow(row, "gain", gain)
			row["path"] = pathTo(path, n.ID)
			r.snap(row, after)
			rows = append(rows, row)
		}
	}
	byPerPoint := func() {
		sort.SliceStable(rows, func(i, j int) bool { return rows[i]["per_point"].(float64) > rows[j]["per_point"].(float64) })
	}
	byPerPoint()
	// the heat map's path power counts a path's attribute nodes as nothing; the shortlist is graded by allocating it
	shortlist := limit
	if !r.combined {
		shortlist = 3 * limit
	}
	free := pts.Max - pts.Used
	var graded []map[string]any
	for _, row := range rows {
		if _, done := row["after"]; done {
			graded = append(graded, row)
			continue
		}
		if len(graded) >= shortlist {
			continue
		}
		if r.overBudget() {
			partial = true
			break
		}
		id := row["id"].(int)
		after, e := r.allocate(id)
		if e != nil {
			return nil, 0, false, e
		}
		if !r.combined {
			n := len(allocSet(after)) - len(alloc)
			gain := r.val(after) - r.val(r.base)
			if round(gain) <= 0 || n < 1 {
				continue
			}
			row["points"], row["per_point"] = n, round(gain/float64(n))
			r.gainRow(row, "gain", gain)
		}
		if path := w.c.HoverNode(id, 0).Path; len(path) > 0 {
			row["path"] = pathTo(path, id)
		}
		if n := row["points"].(int); n > free {
			row["flags"] = []string{fmt.Sprintf("points: the path takes %d passive points; %d are free", n, max(free, 0))}
		}
		r.snap(row, after)
		graded = append(graded, row)
	}
	rows = graded
	byPerPoint()
	return rows, considered, partial, nil
}

// pathTo is a hover path ordered from the allocated tree to the node.
func pathTo(path []int, id int) []int {
	p := slices.Clone(path)
	if len(p) > 0 && p[0] == id {
		slices.Reverse(p)
	}
	return p
}

// removeNodes ranks allocated nodes by the stat lost per point freed when each is removed with the nodes that depend on
// it, as edit_tree op=deallocate removes them; points freed count passive, ascendancy and weapon set points apart.
func (r *rank2) removeNodes() ([]map[string]any, int, int, bool, *ToolError) {
	st := r.base.treeState()
	if st == nil {
		return nil, 0, 0, false, nil
	}
	idx := tree2Nodes(treeVersion2(r.base.c))
	weaponSet := map[int]int{}
	for i := 0; i+1 < len(st.AllocMode); i += 2 {
		weaponSet[st.AllocMode[i]] = st.AllocMode[i+1]
	}
	targets := make([]float64, len(r.in.Keep))
	for i, c := range r.in.Keep {
		targets[i] = c.Value
		if c.Relative {
			targets[i] = c.Value * r.base.value(c.Stat)
		}
	}
	before := allocSet(r.base)
	var rows []map[string]any
	considered, dropped := 0, 0
	partial := false
	for _, id := range st.Alloc {
		n, ok := idx.byID[id]
		if !ok || n.kind() == "start" || !r.wantType(n.kind()) {
			continue
		}
		if r.overBudget() {
			partial = true
			break
		}
		after, e := r.try2(func(ec *edit2Ctx) *ToolError {
			return applyTreeOp2(ec, treeOp{Op: "deallocate", Node: json.RawMessage(strconv.Itoa(id))})
		})
		if e != nil {
			return nil, 0, 0, false, e
		}
		considered++
		kept := true
		for i, c := range r.in.Keep {
			if a := after.value(c.Stat); (c.Op == ">=" && a < targets[i]) || (c.Op == "<=" && a > targets[i]) {
				kept = false
			}
		}
		broken := brokenRequirements2(r.base, after)
		if !kept || (r.in.KeepRequirements && len(broken) > 0) {
			dropped++
			continue
		}
		freed, asc, sets := freedPoints2(idx, weaponSet, before, allocSet(after))
		loss := r.val(r.base) - r.val(after)
		per := loss / float64(max(freed, 1))
		row := map[string]any{"id": id, "name": n.Name, "type": n.kind(), "loss": round(loss), "points_freed": freed}
		if asc > 0 {
			row["ascendancy_points_freed"] = asc
		}
		if sets > 0 {
			row["weapon_set_points_freed"] = sets
		}
		if freed == 0 && asc+sets > 0 {
			per = loss / float64(asc+sets)
		}
		row["loss_per_point"] = round(per)
		if len(broken) > 0 {
			row["flags"] = broken
		}
		r.snap(row, after)
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if len(r.in.Keep) > 0 && rows[i]["points_freed"] != rows[j]["points_freed"] {
			return rows[i]["points_freed"].(int) > rows[j]["points_freed"].(int)
		}
		return rows[i]["loss_per_point"].(float64) < rows[j]["loss_per_point"].(float64)
	})
	return rows, considered, dropped, partial, nil
}

// freedPoints2 counts the nodes of before that left lacks: passive, ascendancy and weapon set points apart.
func freedPoints2(idx tree2IndexT, weaponSet map[int]int, before, left map[int]bool) (int, int, int) {
	freed, asc, sets := 0, 0, 0
	for cut := range before {
		switch {
		case left[cut]:
		case idx.byID[cut].Ascendancy != "":
			asc++
		case weaponSet[cut] > 0:
			sets++
		default:
			freed++
		}
	}
	return freed, asc, sets
}

// brokenRequirements2 names the attribute requirements after leaves unmet that base meets, as the sidebar warns of them.
func brokenRequirements2(base, after *poe2Calc) []string {
	var out []string
	for _, a := range []struct{ name, stat, req string }{{"Strength", "Str", "ReqStr"}, {"Dexterity", "Dex", "ReqDex"}, {"Intelligence", "Int", "ReqInt"}} {
		unmet := func(p *poe2Calc) bool { v, ok := p.out.Output[a.req]; return ok && v > p.out.Output[a.stat] }
		if unmet(after) && !unmet(base) {
			out = append(out, fmt.Sprintf("requirement: %s (%g needed, %g left)", requirementWarning(a.name, after.out.ReqItemNames[a.req+"Item"]),
				after.out.Output[a.req], after.out.Output[a.stat]))
		}
	}
	return out
}

// together removes the rows' nodes at once, as one edit_tree batch of deallocations does: the rows' losses are each
// removal alone, and removals that share a stat source cost more together than their sum.
func (r *rank2) together(rows []map[string]any) (map[string]any, bool, *ToolError) {
	if r.overBudget() {
		return nil, true, nil
	}
	ids := make([]int, len(rows))
	sum := 0.0
	for i, row := range rows {
		ids[i] = row["id"].(int)
		sum += row["loss"].(float64)
	}
	after, e := r.try2(func(ec *edit2Ctx) *ToolError {
		for _, id := range ids {
			if !ec.alloc()[id] {
				continue
			}
			if e := applyTreeOp2(ec, treeOp{Op: "deallocate", Node: json.RawMessage(strconv.Itoa(id))}); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil {
		return nil, false, e
	}
	st := r.base.treeState()
	weaponSet := map[int]int{}
	for i := 0; i+1 < len(st.AllocMode); i += 2 {
		weaponSet[st.AllocMode[i]] = st.AllocMode[i+1]
	}
	freed, asc, sets := freedPoints2(tree2Nodes(treeVersion2(r.base.c)), weaponSet, allocSet(r.base), allocSet(after))
	loss := r.val(r.base) - r.val(after)
	out := map[string]any{"ids": ids, "loss": round(loss), "sum_of_row_losses": round(sum), "points_freed": freed,
		"note": "one more calculation: every row above removed at once; each row's own loss is its removal alone"}
	if b := r.val(r.base); b != 0 {
		out["loss_pct"] = round(loss / math.Abs(b) * 100)
	}
	if asc > 0 {
		out["ascendancy_points_freed"] = asc
	}
	if sets > 0 {
		out["weapon_set_points_freed"] = sets
	}
	if broken := brokenRequirements2(r.base, after); len(broken) > 0 {
		out["flags"] = broken
	}
	out["after"] = statsOf2(after, r.watch)
	return out, false, nil
}

// supports ranks each support the PoE2 gem list offers that can support the group (the gem list's own sort cache,
// GemSelectControl) by adding it to the group as edit_skills op=add_gem does; the rows returned also try it in place
// of the support whose removal costs least.
func (r *rank2) supports(limit int) ([]map[string]any, int, bool, *ToolError) {
	group := r.in.Group
	if group == 0 {
		group = r.base.out.MainSocketGroup
	}
	groups, err := r.base.c.SkillGroups()
	if err != nil {
		return nil, 0, false, errf(CodeInternal, "skill groups: %v", err)
	}
	if group < 1 || group > len(groups) {
		e := errf(CodeInvalidValue, "There is no socket group %d.", group)
		e.Allowed = []any{fmt.Sprintf("1-%d", len(groups))}
		return nil, 0, false, e
	}
	g := groups[group-1]
	forced := forcedConditions2(r.base)
	weakest, weakestLoss := -1, math.Inf(1)
	for i, gem := range g.Gems {
		if !gem.Support || !gem.Enabled || gem.Generated {
			continue
		}
		after, e := r.try2(func(ec *edit2Ctx) *ToolError {
			return ec.do(func() error { return ec.c.RemoveGem(group, i+1) })
		})
		if e != nil {
			return nil, 0, false, e
		}
		if loss := r.val(r.base) - r.val(after); loss < weakestLoss {
			weakest, weakestLoss = i, loss
		}
	}
	var candidates []calculator2.GemListEntry
	var ids []string
	for _, ge := range gemList2() {
		if !ge.Support || ge.Legacy || slices.ContainsFunc(g.Gems, func(x exposition2.SkillGemView) bool { return x.ID == ge.ID || norm(x.Name) == norm(ge.Name) }) {
			continue
		}
		candidates = append(candidates, ge)
		ids = append(ids, ge.ID)
	}
	cache, err := r.base.c.GemSortCache(group, ids)
	if err != nil {
		return nil, 0, false, errf(CodeInternal, "gem sort cache: %v", err)
	}
	var rows []map[string]any
	entries := map[string]calculator2.GemListEntry{}
	considered := 0
	partial := false
	for i, ge := range candidates {
		if !cache.CanSupport[i] {
			continue
		}
		if r.overBudget() {
			partial = true
			break
		}
		considered++
		added, e := r.try2(func(ec *edit2Ctx) *ToolError { return ec.setGem2(group, len(g.Gems)+1, ge.ID, skillOp{}) })
		if e != nil {
			return nil, 0, false, e
		}
		row := map[string]any{"name": ge.Name}
		if r.in.WorstCase {
			row[apply2Key] = func(ec *edit2Ctx) *ToolError { return ec.setGem2(group, len(g.Gems)+1, ge.ID, skillOp{}) }
		}
		r.gainRow(row, "gain_added", r.val(added)-r.val(r.base))
		var flags []string
		if after, err := added.c.SkillGroups(); err == nil && group <= len(after) {
			if gems := after[group-1].Gems; len(gems) > len(g.Gems) && gems[len(gems)-1].Error != "" {
				flags = append(flags, plain(gems[len(gems)-1].Error))
			}
		}
		if d, ok := gemData2()[ge.ID]; ok && d.Tier > 0 {
			row["tier"] = d.Tier
		}
		if lvl := r.base.out.Level; ge.LevelRequirement > float64(lvl) {
			flags = append(flags, fmt.Sprintf("level: the gem needs character level %g; the build is %d", ge.LevelRequirement, lvl))
		}
		flags = append(flags, copyFlags2(ge.ID, group, groups)...)
		flags = append(flags, usageFlags2(ge.ID)...)
		flags = append(flags, ailmentFlags2(r.base, added, forced)...)
		if len(flags) > 0 {
			row["flags"] = flags
		}
		r.snap(row, added)
		rows = append(rows, row)
		entries[ge.Name] = ge
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i]["gain_added"].(float64) > rows[j]["gain_added"].(float64) })
	cut, e := r.configFlags(rows[:min(limit, len(rows))], forced, func(xml []byte, name string) (*poe2Calc, *ToolError) {
		return tryOn2(xml, func(ec *edit2Ctx) *ToolError { return ec.setGem2(group, len(g.Gems)+1, entries[name].ID, skillOp{}) })
	})
	if e != nil {
		return nil, 0, false, e
	}
	partial = partial || cut
	if weakest >= 0 {
		for _, row := range rows[:min(limit, len(rows))] {
			if r.overBudget() {
				partial = true
				break
			}
			ge := entries[row["name"].(string)]
			swapped, e := r.try2(func(ec *edit2Ctx) *ToolError { return ec.setGem2(group, weakest+1, ge.ID, skillOp{}) })
			if e != nil {
				return nil, 0, false, e
			}
			row["gain_swapped"] = round(r.val(swapped) - r.val(r.base))
			row["swaps_out"] = g.Gems[weakest].Name
		}
	}
	return rows, considered, partial, nil
}

// supportTierNote says what a support row's tier is: the gem data's own number, not a level requirement.
const supportTierNote = "tier is the gem's Tier in the game data (SkillGems), the number Path of Building's gem tooltip shows and price_build prices a support by, as the uncut support gem of that level; supports carry no character level requirement in the data, so tier does not gate a row by level."

var gemData2 = sync.OnceValue(func() map[string]poe2.Gem {
	out := make(map[string]poe2.Gem, len(poe2.Gems))
	for _, g := range poe2.Gems {
		out[g.ID] = g
	}
	return out
})

// copyFlags2 flags a support already in use: the same gem on another enabled group, which Path of Building counts in
// full (it limits only lineage supports, CalcPerform.lua:3786-3790), and a gem of the same gemFamily, which in the
// group itself is one support to the calculation (CalcSetup.lua:598-610, a family member supersedes the other).
func copyFlags2(id string, group int, groups []exposition2.SkillGroupView) []string {
	d, ok := gemData2()[id]
	if !ok {
		return nil
	}
	var out []string
	for i, og := range groups {
		if !og.Enabled {
			continue
		}
		for _, gem := range og.Gems {
			if !gem.Support || !gem.Enabled || gem.Generated {
				continue
			}
			od := gemData2()[gem.ID]
			family := d.GemFamily != "" && od.GemFamily == d.GemFamily && gem.ID != id
			switch {
			case i+1 == group && family:
				out = append(out, fmt.Sprintf("family: %s in this group is the same family (%s); the calculation applies only one of them", gem.Name, d.GemFamily))
			case i+1 != group && gem.ID == id:
				out = append(out, fmt.Sprintf("copy: already on group %d (%s); Path of Building counts every copy and limits only lineage supports", i+1, og.Label))
			case i+1 != group && family:
				out = append(out, fmt.Sprintf("family: %s on group %d (%s) is the same family (%s)", gem.Name, i+1, og.Label, d.GemFamily))
			}
		}
	}
	return out
}

var usageSentenceRe = regexp.MustCompile(`(?i)[^.]*\b(?:cannot be used|can only be used|require you to)\b[^.]*\.`)

// usageFlags2 flags a support that gives the skill a usage condition (its data adds SkillType.HasUsageCondition):
// no Path of Building module or class reads that type, so the calculation counts the skill as usable all the time.
func usageFlags2(id string) []string {
	d, ok := gemData2()[id]
	if !ok {
		return nil
	}
	ge, ok := calculator2.SkillEffect(d.GrantedEffectID)
	if !ok || !slices.Contains(ge.AddSkillTypes, "HasUsageCondition") {
		return nil
	}
	cond := "it adds a usage condition"
	if s := usageSentenceRe.FindString(ge.Description); s != "" {
		cond = strings.TrimSpace(s)
	}
	return []string{fmt.Sprintf("usage: %s Path of Building calculates the skill as usable all the time; the gain assumes the condition is always met", cond)}
}

// assumption2 is a PoE2 config option of an assumption section: its type, default and the enemy condition it sets.
type assumption2 struct {
	typ, enemyCond string
	def            any
}

var assumptions2 = sync.OnceValue(func() map[string]assumption2 {
	var all []struct {
		Var          string `json:"var"`
		Type         string `json:"type"`
		Section      string `json:"section"`
		IfEnemyCond  string `json:"ifEnemyCond"`
		DefaultState any    `json:"defaultState"`
	}
	_ = json.Unmarshal(configOptionsPoE2JSON, &all)
	out := map[string]assumption2{}
	section := ""
	for _, o := range all {
		if o.Var == "" {
			if o.Section != "" {
				section = o.Section
			}
			continue
		}
		if _, seen := out[o.Var]; !seen && slices.Contains(assumptionSections, section) {
			out[o.Var] = assumption2{typ: o.Type, enemyCond: o.IfEnemyCond, def: o.DefaultState}
		}
	}
	return out
})

// forcedConditions2 lists the build's config inputs of the assumption sections set away from their default, sorted.
func forcedConditions2(p *poe2Calc) []string {
	var out []string
	for name, v := range p.out.ConfigInputs {
		o, ok := assumptions2()[name]
		if !ok {
			continue
		}
		switch {
		case v.IsBoolean && v.Boolean && o.def != true:
		case v.IsNumber && v.Number != 0 && fmt.Sprint(o.def) != fmt.Sprint(v.Number):
		default:
			continue
		}
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// ailments2 pairs an ailment's chance output with the enemy condition a config option forces for it, by the option's
// ifEnemyCond or its var (conditionEnemyShocked has no ifEnemyCond).
var ailments2 = []struct{ chance, cond string }{
	{"ShockChance", "Shocked"}, {"IgniteChance", "Ignited"}, {"FreezeChance", "Frozen"},
	{"ChillChance", "Chilled"}, {"BleedChance", "Bleeding"}, {"PoisonChance", "Poisoned"},
}

// ailmentFlags2 flags a change that stops the skill inflicting an ailment while config forces the enemy to have it: the
// calculation keeps the forced condition's damage (Elemental Focus sets CannotShock, SkillStatMap.lua:1494-1497).
func ailmentFlags2(base, after *poe2Calc, forced []string) []string {
	var out []string
	for _, a := range ailments2 {
		b, ok := base.stat(a.chance)
		if !ok || b <= 0 || after.value(a.chance) > 0 {
			continue
		}
		for _, f := range forced {
			if f == "conditionEnemy"+a.cond || assumptions2()[f].enemyCond == a.cond {
				out = append(out, fmt.Sprintf("config: %s is forced on, but with this change the skill cannot inflict it (%s %g -> 0)", f, a.chance, round(b)))
			}
		}
	}
	return out
}

// configFlags flags rows whose gain's share of the ranked stat moves when forced conditions are off: the build with
// all of them off grades each row, and a row that moves is graded once more per condition to name the ones it needs.
// It reports whether it ran out of time.
func (r *rank2) configFlags(rows []map[string]any, forced []string, apply func(xml []byte, name string) (*poe2Calc, *ToolError)) (bool, *ToolError) {
	if len(forced) == 0 || len(rows) == 0 {
		return false, nil
	}
	type world struct {
		xml  []byte
		base *poe2Calc
	}
	worlds := map[string]*world{}
	worldOff := func(off []string) (*world, *ToolError) {
		k := strings.Join(off, ",")
		if w, ok := worlds[k]; ok {
			return w, nil
		}
		w, err := calc2(r.xml)
		if err != nil {
			return nil, errf(CodeInternal, "snapshot does not calculate: %v", err)
		}
		for _, f := range off {
			w.c.SetConfigInput(f, calculator2.ConfigValue{}, true)
		}
		text, err := w.c.Serialize()
		if err != nil {
			return nil, errf(CodeInternal, "the build does not serialize: %v", err)
		}
		p, err := calc2([]byte(text))
		if err != nil {
			return nil, errf(CodeInternal, "the build does not calculate: %v", err)
		}
		worlds[k] = &world{[]byte(text), p}
		return worlds[k], nil
	}
	share := func(gain float64, base *poe2Calc) float64 {
		if b := math.Abs(r.val(base)); b != 0 {
			return gain / b
		}
		return 0
	}
	gainIn := func(w *world, name string) (float64, *ToolError) {
		after, e := apply(w.xml, name)
		if e != nil {
			return 0, e
		}
		return r.val(after) - r.val(w.base), nil
	}
	all, e := worldOff(forced)
	if e != nil {
		return false, e
	}
	for _, row := range rows {
		if r.overBudget() {
			return true, nil
		}
		name := row["name"].(string)
		g := share(row["gain_added"].(float64), r.base)
		wg, e := gainIn(all, name)
		if e != nil {
			return false, e
		}
		if !differs(g, share(wg, all.base)) {
			continue
		}
		var needs []string
		for _, f := range forced {
			if len(forced) == 1 {
				needs = forced
				break
			}
			w, e := worldOff([]string{f})
			if e != nil {
				return false, e
			}
			one, e := gainIn(w, name)
			if e != nil {
				return false, e
			}
			if differs(g, share(one, w.base)) {
				needs = append(needs, f)
			}
		}
		if len(needs) == 0 {
			needs = []string{"only the forced conditions together"}
		}
		flags, _ := row["flags"].([]string)
		row["flags"] = append(flags, fmt.Sprintf("config: the gain needs %s forced on; with every forced condition off it is %g%% instead of %g%%",
			strings.Join(needs, ", "), round(100*share(wg, all.base)), round(100*g)))
	}
	return false, nil
}

var itemDBSlotNum = regexp.MustCompile(` \d$`)

// uniques ranks the uniques the item database lists for the slot (its Slot filter, obtainable ones) by equipping each
// there as edit_items op=equip_unique does; uniques already equipped by name are left out.
func (r *rank2) uniques() ([]map[string]any, int, bool, *ToolError) {
	page, err := r.base.c.ItemsPage()
	if err != nil {
		return nil, 0, false, errf(CodeInternal, "items page: %v", err)
	}
	if r.in.Slot == "" {
		e := invalidArg("kind=uniques needs slot.", nil)
		for _, sl := range page.Slots {
			if sl.NodeID == 0 && sl.Parent == "" {
				e.Valid = append(e.Valid, sl.Name)
			}
		}
		return nil, 0, false, e
	}
	sl, e := slot2(page, r.in.Slot)
	if e != nil {
		return nil, 0, false, e
	}
	filter := slices.Index(calculator2.ItemDBSlots, sl.Name)
	if filter < 0 {
		filter = slices.Index(calculator2.ItemDBSlots, itemDBSlotNum.ReplaceAllString(sl.Name, ""))
	}
	if filter < 1 {
		return nil, 0, false, poe2Unsupported("rank_candidates kind=uniques slot="+sl.Name, "The PoE2 item database filters uniques for "+strings.Join(calculator2.ItemDBSlots[1:], ", ")+".")
	}
	list, err := r.base.c.ItemDBRows(string(calculator2.ItemDBUnique), calculator2.ItemDBFilter{Slot: filter + 1})
	if err != nil {
		return nil, 0, false, errf(CodeInternal, "item database: %v", err)
	}
	equipped := map[string]bool{}
	if items, err := r.base.c.EquippedItems(); err == nil {
		for _, it := range items.Items {
			n, _ := itemNames(it)
			equipped[norm(n)] = true
		}
	}
	var rows []map[string]any
	considered := 0
	partial := false
	for _, it := range list {
		if equipped[uniqueTitle(it.Name)] || r.in.MaxLevelReq != nil && it.Level > float64(*r.in.MaxLevelReq) {
			continue
		}
		if r.overBudget() {
			partial = true
			break
		}
		after, e := r.try2(func(ec *edit2Ctx) *ToolError {
			return applyItemOp2(ec, itemOp{Op: "equip_unique", Name: it.Name, Slot: sl.Name})
		})
		if e != nil {
			if e.Code == CodeInvalidSlot {
				continue
			}
			if e.Code == CodeAmbiguous {
				r.skipped = append(r.skipped, fmt.Sprintf("%s in %s: %s", it.Name, sl.Name, e.Message))
				continue
			}
			return nil, 0, false, e
		}
		considered++
		row := map[string]any{"name": it.Name}
		if r.in.WorstCase {
			row[apply2Key] = func(ec *edit2Ctx) *ToolError {
				return applyItemOp2(ec, itemOp{Op: "equip_unique", Name: it.Name, Slot: sl.Name})
			}
		}
		r.gainRow(row, "gain", r.val(after)-r.val(r.base))
		r.snap(row, after)
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i]["gain"].(float64) > rows[j]["gain"].(float64) })
	return rows, considered, partial, nil
}
