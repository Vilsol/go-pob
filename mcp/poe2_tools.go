package mcp

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Vilsol/go-pob/data/tree2"
	exposition2 "github.com/Vilsol/go-pob/wasm2/exposition"
)

func classRows2(version string) []exposition2.TreeClassRow {
	rows, _ := exposition2.TreeClassList(version)
	return rows
}

func classNames2(version string) []string {
	rows := classRows2(version)
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Label)
	}
	return out
}

// resolveClass2 finds a class by its name or one of its ascendancies'; asc is that ascendancy's index, 0 for none.
func resolveClass2(version, name string) (exposition2.TreeClassRow, int, *ToolError) {
	rows := classRows2(version)
	if r, ok, _ := resolveName(name, rows, func(r exposition2.TreeClassRow) string { return r.Label }, nil); ok {
		return r, 0, nil
	}
	for _, r := range rows {
		for i, a := range r.Ascendancies {
			if i > 0 && norm(a) == norm(name) {
				return r, i, nil
			}
		}
	}
	e := errf(CodeInvalidValue, "No Path of Exile 2 class named %q.", name)
	e.Allowed = toAny(classNames2(version))
	return exposition2.TreeClassRow{}, 0, e
}

func resolveAscendancy2(row exposition2.TreeClassRow, name string) (int, *ToolError) {
	if name == "" || norm(name) == "none" {
		return 0, nil
	}
	if a, ok, _ := resolveName(name, row.Ascendancies[1:], func(s string) string { return s }, nil); ok {
		return slices.Index(row.Ascendancies, a), nil
	}
	e := errf(CodeInvalidValue, "%s has no ascendancy %q.", row.Label, name)
	e.Allowed = toAny(row.Ascendancies)
	return 0, e
}

func classRowByName(version, name string) (exposition2.TreeClassRow, bool) {
	for _, r := range classRows2(version) {
		if r.Label == name {
			return r, true
		}
	}
	return exposition2.TreeClassRow{}, false
}

func recalc(c *exposition2.Calculator) *ToolError {
	if _, err := c.Calculate(); err != nil {
		return errf(CodeInternal, "the build does not calculate: %v", err)
	}
	return nil
}

// setClass2 is the class and ascendancy dropdowns; a class change on a tree not connected to the new class's start
// takes the popup's Continue, which keeps PoB's behaviour of starting the tree over.
func setClass2(c *exposition2.Calculator, row exposition2.TreeClassRow, asc int, setAsc bool) *ToolError {
	if _, err := c.ChangeTreeClass(row.ClassID, exposition2.TreeClassContinue); err != nil {
		return errf(CodeInternal, "class change failed: %v", err)
	}
	if setAsc {
		if err := c.ChangeTreeAscendancy(asc); err != nil {
			return errf(CodeInternal, "ascendancy change failed: %v", err)
		}
	}
	return recalc(c)
}

func (s *Server) newBuild2(args json.RawMessage) (any, *ToolError) {
	var in newBuildIn
	if e := decode(args, schemaNewBuild, &in); e != nil {
		return nil, e
	}
	if in.Game != "" && gameOf(in.Game) == "" {
		return nil, invalidGame(in.Game)
	}
	var c *exposition2.Calculator
	source := ""
	var from map[string]any
	if in.FromHandle != "" {
		h, e := s.get(in.FromHandle)
		if e != nil {
			return nil, e
		}
		from = copiedFrom(h)
		if !h.poe2 || gameOf(in.Game) == "poe1" {
			return nil, invalidArg("from_handle and game must name the same game.", []string{"game", "from_handle"})
		}
		p, e := h.working()
		if e != nil {
			return nil, e
		}
		c = p.c
		source = fmt.Sprintf("a copy of %s revision %d, which came from %s", h.id, h.cur, h.source)
	} else {
		if in.Class == "" {
			return nil, invalidArg("class is required.", classNames2(tree2.LatestTreeVersion))
		}
		var err error
		if c, err = exposition2.NewBuild(90, 0); err != nil {
			return nil, errf(CodeInternal, "new build failed: %v", err)
		}
		if e := recalc(c); e != nil {
			return nil, e
		}
	}
	if in.Class != "" || in.Ascendancy != "" {
		var row exposition2.TreeClassRow
		asc := 0
		if in.Class != "" {
			var e *ToolError
			if row, asc, e = resolveClass2(treeVersion2(c), in.Class); e != nil {
				return nil, e
			}
		} else if st, err := c.TreeState(); err == nil {
			var ok bool
			if row, ok = classRowByName(treeVersion2(c), st.ClassName); !ok {
				return nil, errf(CodeInternal, "the build's class %q is not on the tree", st.ClassName)
			}
		}
		if in.Ascendancy != "" {
			var e *ToolError
			if asc, e = resolveAscendancy2(row, in.Ascendancy); e != nil {
				return nil, e
			}
		}
		if e := setClass2(c, row, asc, asc != 0 || in.Ascendancy != "" || in.FromHandle == ""); e != nil {
			return nil, e
		}
	}
	if in.Level != nil {
		if *in.Level < 1 || *in.Level > 100 {
			e := errf(CodeInvalidValue, "level must be 1-100.")
			e.Allowed = []any{"1-100"}
			return nil, e
		}
		c.SetLevel(*in.Level)
		if e := recalc(c); e != nil {
			return nil, e
		}
	}
	again := ""
	if in.FromHandle == "" {
		st, _ := c.TreeState()
		again = "new_build game=poe2 class=" + st.ClassName
		source = again
	}
	h, e := s.addHandle2(c, in.Name, source, again, versions2(c, ""))
	if e != nil {
		return nil, e
	}
	sum, e := summary2(h, 0)
	if e != nil {
		return nil, e
	}
	if in.FromHandle == "" {
		h.again = fmt.Sprintf("%s level=%d", h.again, sum["level"])
		if a, _ := sum["ascendancy"].(string); a != "" {
			h.again += " ascendancy=" + a
		}
		h.source = h.again
	}
	res := map[string]any{
		"handle": h.id, "revision": 0, "versions": h.versions, "summary": sum,
		"next": "Add a skill with edit_skills op=add_group, allocate passives with edit_tree, gear with edit_items.",
	}
	if from != nil {
		res["copied_from"] = from
	}
	return res, nil
}

func (s *Server) importBuild2(in importIn, src, xml, kind string) (any, *ToolError) {
	if e := s.poe2Ready(); e != nil {
		return nil, e
	}
	c, err := exposition2.ParseBuild(xml)
	if err != nil {
		e := errf(CodeParseError, "The build does not parse: %v", err)
		e.Hint = "Pass the full PoB export code or XML."
		return nil, e
	}
	// a jewel can hold passives its tree does not connect, and the items load with the calculation
	if e := recalc(c); e != nil {
		return nil, e
	}
	droppedRows, droppedLines := droppedPassives2(c, xml)
	var conversion map[string]any
	// the build keeps its own tree, as the PoE2 app opens it; convert_tree:true is the tree page's Convert
	buildTree := ""
	if in.ConvertTree != nil && *in.ConvertTree {
		if v := treeVersion2(c); v != tree2.LatestTreeVersion {
			before := allocSet(&poe2Calc{c: c})
			if msg, err := c.ConvertTreeSpec(tree2.LatestTreeVersion, true); err != nil || msg != "" {
				return nil, errf(CodeInternal, "tree conversion failed: %v %s", err, msg)
			}
			buildTree = v
			if e := recalc(c); e != nil {
				return nil, e
			}
			after := allocSet(&poe2Calc{c: c})
			var lost []int
			for _, id := range slices.Sorted(maps.Keys(before)) {
				if !after[id] {
					lost = append(lost, id)
				}
			}
			if len(lost) > 0 {
				conversion = map[string]any{"from": v, "to": tree2.LatestTreeVersion, "allocated": len(before), "dropped": len(lost), "dropped_ids": lost[:min(len(lost), 10)],
					"note": fmt.Sprintf("Converting to %s kept %d of %d allocated nodes; the rest are not on %s or no longer connect to the class start.", tree2.LatestTreeVersion, len(before)-len(lost), len(before), tree2.LatestTreeVersion)}
			}
		}
	}
	source, again := "the "+map[string]string{"code": "PoB code", "xml": "build XML"}[kind]+" passed to import_build", ""
	if kind == "file" || kind == "url" {
		source = src
		again = "import_build source=" + src
	}
	h, e := s.addHandle2(c, in.Name, source, again, versions2(c, buildTree))
	if e != nil {
		return nil, e
	}
	sum, e := summary2(h, 0)
	if e != nil {
		return nil, e
	}
	if p, e := h.calc2At(0); e == nil {
		w, e := worstCase2(h.revs[0].xml, p)
		if e != nil {
			return nil, e
		}
		sum["worst_case"] = w
	}
	res := map[string]any{"handle": h.id, "revision": 0, "versions": h.versions, "summary": sum, "source_kind": kind}
	if conversion != nil {
		res["conversion"] = conversion
	}
	if len(droppedRows) > 0 {
		res["dropped_passives"] = droppedRows
		res["import_warnings"] = droppedLines
	}
	if p, e := h.calc2At(0); e == nil {
		if vars := unreadConfig2(p); len(vars) > 0 {
			res["unread_config"] = vars
			lines, _ := res["import_warnings"].([]string)
			res["import_warnings"] = append(lines, fmt.Sprintf("%d config variable(s) no Path of Building option reads are kept but change nothing: %s", len(vars), strings.Join(vars, ", ")))
		}
	}
	return res, nil
}

// exportGate2 refuses to export while the audit finds errors, unless accept names a reason; the reason and the
// errors it accepts are appended to the exported build's notes.
func exportGate2(h *handle, accept string) ([]byte, []string, *ToolError) {
	p, e := h.calc2At(h.cur)
	if e != nil {
		return nil, nil, e
	}
	errs := auditErrors(audit2(p))
	if len(errs) == 0 {
		xml, e := exportXML2(h, "")
		return xml, nil, e
	}
	lines := make([]string, len(errs))
	for i, f := range errs {
		lines[i] = f.Message
	}
	if strings.TrimSpace(accept) == "" {
		e := errf(CodeAuditErrors, "The build has %d audit error(s): the game does not allow it as it stands.", len(errs))
		for _, f := range errs {
			e.Candidates = append(e.Candidates, map[string]any{"kind": f.Kind, "message": f.Message})
		}
		e.Hint = "Fix them (each edit's warnings_added and get_build's audit list them), or export with accept_warnings=\"<reason>\"; the reason goes into the build's notes."
		return nil, nil, e
	}
	notes := "Exported with audit errors accepted: " + strings.TrimSpace(accept) + "\n- " + strings.Join(lines, "\n- ")
	xml, e := exportXML2(h, notes)
	return xml, lines, e
}

// exportXML2 is the current revision as PoB-PoE2 saves it, with its PlayerStat rows from the sidebar's stat list
// and addNotes, if any, appended to its notes.
func exportXML2(h *handle, addNotes string) ([]byte, *ToolError) {
	p, e := h.calc2At(h.cur)
	if e != nil {
		return nil, e
	}
	if addNotes != "" {
		old := p.c.Notes()
		p.c.SetNotes(strings.TrimSpace(old + "\n\n" + addNotes))
		defer p.c.SetNotes(old)
	}
	var player []exposition2.SavedStat
	seen := map[string]bool{}
	var list []displayStat
	_ = json.Unmarshal(displayStatsPoE2JSON, &list)
	for _, d := range list {
		if seen[d.Stat] || d.Stat == "" {
			continue
		}
		seen[d.Stat] = true
		if v, ok := p.out.Output[d.Stat]; ok {
			player = append(player, exposition2.SavedStat{Stat: d.Stat, Value: v})
		}
	}
	text, err := p.c.SerializeWithStats(player, nil, nil)
	if err != nil {
		return nil, errf(CodeInternal, "the build does not serialize: %v", err)
	}
	return []byte(text), nil
}

func (s *Server) revertBuild2(args json.RawMessage) (any, *ToolError) {
	var in revertIn
	if e := decode(args, schemaRevertBuild, &in); e != nil {
		return nil, e
	}
	h, e := s.get(in.Handle)
	if e != nil {
		return nil, e
	}
	to := h.cur - 1
	if in.ToRevision != nil {
		to = *in.ToRevision
	}
	if to < 0 {
		e := errf(CodeInvalidValue, "Handle %s is at revision 0; there is nothing before it.", h.id)
		e.Allowed = []any{fmt.Sprintf("0-%d", h.latest())}
		return nil, e
	}
	before, e := h.calc2At(h.cur)
	if e != nil {
		return nil, e
	}
	after, e := h.calc2At(to)
	if e != nil {
		return nil, e
	}
	from := h.cur
	h.cur = to
	res := deltaResult2(h, from, before, after, false, []string{fmt.Sprintf("revert to revision %d", to)}, nil)
	res["revision"] = to
	res["latest_revision"] = h.latest()
	capWriteResult(res)
	return res, nil
}

var sections2 = []string{"summary", "tree", "items", "skills", "config", "notes", "warnings"}

func (s *Server) getBuild2(args json.RawMessage) (any, *ToolError) {
	var in getBuildIn
	if e := decode(args, schemaGetBuild, &in); e != nil {
		return nil, e
	}
	h, e := s.get(in.Handle)
	if e != nil {
		return nil, e
	}
	p, e := h.calc2At(h.cur)
	if e != nil {
		return nil, e
	}
	limit := capSection
	if in.Detail {
		limit = capSectionDetail
	}
	section := in.Section
	if section == "" {
		section = "summary"
	}
	res := map[string]any{"handle": h.id, "revision": h.cur, "section": section, "game": "poe2"}
	switch section {
	case "summary":
		sum, e := summary2(h, h.cur)
		if e != nil {
			return nil, e
		}
		for k, v := range sum {
			res[k] = v
		}
		if items, err := p.c.EquippedItems(); err == nil {
			res["item_count"] = len(items.Items)
		}
		if groups, err := p.c.SkillGroups(); err == nil {
			res["group_count"] = len(groups)
		}
		res["versions"] = h.versions
		fitBudget(res, "warnings", limit, "get_build section=warnings")
	case "tree":
		treeSection2(res, p, in.Detail)
		fitBudget(res, "notables", limit, "get_build section=tree detail=true")
	case "items":
		rows := itemsSection2(p, in.Detail)
		offset, e := pageCursor(in.Cursor, "i", len(rows))
		if e != nil {
			return nil, e
		}
		res["item_count"] = len(rows)
		res["items"] = rows[offset:]
		if omitted := fitBudget(res, "items", limit, ""); omitted > 0 {
			next := "i" + strconv.Itoa(len(rows)-omitted)
			res["next_cursor"] = next
			res["how_to_get_more"] = fmt.Sprintf("get_build section=items detail=%v cursor=%s (items %d-%d omitted)", in.Detail, next, len(rows)-omitted+1, len(rows))
		}
	case "skills":
		groups := skillsSection2(p)
		offset, e := pageCursor(in.Cursor, "g", len(groups))
		if e != nil {
			return nil, e
		}
		res["group_count"] = len(groups)
		res["groups"] = groups[offset:]
		if omitted := fitBudget(res, "groups", limit, ""); omitted > 0 {
			next := "g" + strconv.Itoa(len(groups)-omitted)
			res["next_cursor"] = next
			res["how_to_get_more"] = fmt.Sprintf("get_build section=skills detail=true cursor=%s (groups %d-%d omitted)", next, len(groups)-omitted+1, len(groups))
		}
	case "config":
		res["config"] = configSection2(p)
		fitBudget(res, "config", limit, "get_build section=config detail=true")
	case "notes":
		notes := p.c.Notes()
		if len(notes) > limit-200 {
			notes = notes[:limit-200]
			res["truncated"] = true
			if !in.Detail {
				res["how_to_get_more"] = "get_build section=notes detail=true"
			}
		}
		res["notes"] = notes
	case "warnings":
		res["warnings"] = toAny(nonNil(warnings2(p)))
		res["audit"] = nonNil(audit2(p))
		if m := manaUse2(p); m != nil {
			res["mana_use"] = m
		}
		fitBudget(res, "warnings", limit, "get_build section=warnings detail=true")
	case "sockets":
		return nil, poe2Unsupported("get_build section=sockets", "PoE2 items hold runes, not linked gem sockets; section=items lists each item's mods.")
	default:
		return nil, invalidArg(fmt.Sprintf("Unknown section %q.", section), sections2)
	}
	return res, nil
}

func treeSection2(res map[string]any, p *poe2Calc, detail bool) {
	st := p.treeState()
	version := treeVersion2(p.c)
	index := tree2Nodes(version)
	var keystones, notables, asc, jewels, all []any
	small, attributes := 0, 0
	jewelAt := map[int]string{}
	texts := map[int]exposition2.TreeNodeText{}
	if st != nil {
		for _, j := range st.Jewels {
			jewelAt[j.Socket] = j.Title
		}
		for _, t := range st.Text {
			texts[t.ID] = t
		}
	}
	if st != nil {
		for _, id := range st.Alloc {
			n, ok := index.byID[id]
			if !ok {
				continue
			}
			all = append(all, id)
			row := map[string]any{"id": id, "name": n.Name}
			switch n.kind() {
			case "keystone":
				keystones = append(keystones, row)
			case "notable":
				if detail {
					row["stats"] = n.Stats
				}
				notables = append(notables, row)
			case "ascendancy":
				asc = append(asc, row)
			case "jewel":
				delete(row, "name")
				if t := jewelAt[id]; t != "" {
					row["item"] = t
				}
				jewels = append(jewels, row)
			case "attribute":
				attributes++
				if detail {
					if t, ok := texts[id]; ok {
						row["name"] = t.Name
					}
				}
			case "small":
				small++
			}
		}
	}
	res["class"] = p.out.ClassName
	res["ascendancy"] = ascendancy2(p.out)
	res["points"] = points2Summary(p)
	res["keystones"] = nonNil(keystones)
	res["notables"] = nonNil(notables)
	res["ascendancy_nodes"] = nonNil(asc)
	res["jewel_sockets"] = nonNil(jewels)
	res["small_node_count"] = small
	res["attribute_node_count"] = attributes
	if attributes > 0 {
		res["attribute_nodes"] = byAttribute(allocatedAttributes(p.c), nil)
	}
	res["tree_version"] = version
	if detail {
		res["node_ids"] = all
	}
}

// itemLines is an app tooltip's mod lines without colour codes, in tooltip order.
func itemLines(v exposition2.ItemView) []string {
	var out []string
	for _, group := range v.Lines {
		for _, l := range group {
			out = append(out, plain(l))
		}
	}
	return out
}

// rankKeyLines puts life, resistance, attribute and damage lines first, as keyMods does for PoE1 items.
func rankKeyLines(lines []string, n int) []string {
	type ranked struct {
		line string
		rank int
	}
	list := make([]ranked, 0, len(lines))
	for _, l := range lines {
		r := len(keyModWords)
		lower := strings.ToLower(l)
		for i, w := range keyModWords {
			if strings.Contains(lower, w) {
				r = i
				break
			}
		}
		list = append(list, ranked{l, r})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].rank < list[j].rank })
	out := []string{}
	for _, l := range list {
		if len(out) == n {
			break
		}
		out = append(out, l.line)
	}
	return out
}

func itemNames(v exposition2.ItemView) (string, string) {
	switch len(v.Name) {
	case 0:
		return "", ""
	case 1:
		return plain(v.Name[0]), ""
	}
	return plain(v.Name[0]), plain(v.Name[1])
}

func itemsSection2(p *poe2Calc, detail bool) []any {
	items, err := p.c.EquippedItems()
	if err != nil {
		return []any{}
	}
	rows := []any{}
	for _, it := range items.Items {
		name, base := itemNames(it)
		row := map[string]any{"slot": it.Slot, "item_id": it.ID, "name": name, "rarity": it.Rarity}
		if base != "" {
			row["base"] = base
		}
		if detail {
			row["mods"] = nonNil(itemLines(it))
		} else {
			row["key_mods"] = rankKeyLines(itemLines(it), 4)
		}
		rows = append(rows, row)
	}
	return rows
}

func skillsSection2(p *poe2Calc) []any {
	groups, err := p.c.SkillGroups()
	if err != nil {
		return []any{}
	}
	out := []any{}
	for i, g := range groups {
		gems := []any{}
		for j, gem := range g.Gems {
			row := map[string]any{"index": j + 1, "name": gem.Name, "level": gem.Level, "quality": gem.Quality, "support": gem.Support, "enabled": gem.Enabled}
			if gem.Generated {
				row["granted"] = true
			}
			if gem.Error != "" {
				row["error"] = plain(gem.Error)
			}
			gems = append(gems, row)
		}
		row := map[string]any{"group": i + 1, "label": plain(g.Label), "enabled": g.Enabled, "main": i+1 == p.out.MainSocketGroup, "gems": gems, "in_full_dps": g.IncludeInFullDPS}
		if g.Slot != "" {
			row["slot"] = g.Slot
		}
		if g.Source != "" {
			row["source"] = g.Source
		}
		out = append(out, row)
	}
	return out
}

func configSection2(p *poe2Calc) []any {
	labels := map[string]string{}
	for _, o := range configOptionsPoE2() {
		labels[o.Var] = o.cleanLabel()
	}
	vars := make([]string, 0, len(p.out.ConfigInputs))
	for k := range p.out.ConfigInputs {
		vars = append(vars, k)
	}
	sort.Strings(vars)
	out := make([]any, 0, len(vars))
	for _, k := range vars {
		v := p.out.ConfigInputs[k]
		var val any
		switch {
		case v.IsNumber:
			val = v.Number
		case v.IsBoolean:
			val = v.Boolean
		default:
			val = v.String
		}
		row := map[string]any{"var": k, "value": val}
		if l := labels[k]; l != "" {
			row["label"] = l
		}
		out = append(out, row)
	}
	return out
}

func (s *Server) getStats2(args json.RawMessage) (any, *ToolError) {
	var in getStatsIn
	if e := decode(args, schemaGetStats, &in); e != nil {
		return nil, e
	}
	h, e := s.get(in.Handle)
	if e != nil {
		return nil, e
	}
	rev := h.cur
	if in.Revision != nil {
		rev = *in.Revision
	}
	p, e := h.calc2At(rev)
	if e != nil {
		return nil, e
	}
	keys := slices.Clone(in.Stats)
	for _, g := range in.Groups {
		list, ok := statGroups2[g]
		if !ok {
			return nil, invalidArg(fmt.Sprintf("Unknown group %q.", g), groupNames)
		}
		keys = append(keys, list...)
	}
	if len(keys) == 0 && in.Explain == "" {
		keys = summaryKeys2
	}
	stats := map[string]float64{}
	var unknown []map[string]any
	var absent []string
	for _, k := range keys {
		if v, ok := p.stat(k); ok {
			stats[k] = round(v)
		} else if _, known := statTable2()[k]; known {
			stats[k] = 0
			if slices.Contains(in.Stats, k) {
				absent = append(absent, k)
			}
		} else if slices.Contains(in.Stats, k) {
			unknown = append(unknown, map[string]any{"key": k, "did_you_mean": suggest(k, statKeys2(), 3)})
		}
	}
	res := map[string]any{"handle": h.id, "revision": rev, "game": "poe2", "stats": stats}
	if ms := mainSkill2(p); ms != nil {
		res["main_skill"] = ms.Name
	}
	if len(unknown) > 0 {
		res["unknown"] = unknown
	}
	if len(absent) > 0 {
		res["not_computed"] = absent
		res["not_computed_note"] = "PoB-PoE2 did not calculate these for this build (shown as 0); some exist only under a condition."
	}
	if len(in.Stats) == 0 && len(in.Groups) == 0 && in.Explain == "" {
		w, e := worstCase2(h.revs[rev].xml, p)
		if e != nil {
			return nil, e
		}
		res["worst_case"] = w
	}
	if in.Explain != "" {
		ex, e := explain2(p, in.Explain)
		if e != nil {
			return nil, e
		}
		res["explain"] = ex
	}
	limit := capStats
	if len(in.Stats) > 0 || len(in.Groups) > 1 {
		limit = capStatsDetail
	}
	if b, _ := json.Marshal(res); len(b) > limit {
		trimStats(res, limit)
	}
	return res, nil
}

// explain2 lists the mod sources of a sidebar stat, as its breakdown's mod table shows them.
func explain2(p *poe2Calc, key string) (map[string]any, *ToolError) {
	info, ok := statTable2()[key]
	if !ok || len(info.ModNames) == 0 || info.ModNames[0] == "" {
		return nil, poe2Unsupported("get_stats explain="+key, "On a PoE2 build explain covers sidebar stats that list their mods (Life, Mana, Spirit, Armour, Evasion, EnergyShield, ...).")
	}
	rows, err := p.c.SidebarModSection(sidebarModSection(info.ModNames))
	if err != nil {
		return nil, errf(CodeInternal, "breakdown failed: %v", err)
	}
	v, _ := p.stat(key)
	out := map[string]any{"stat": key, "value": round(v)}
	var sources []map[string]any
	for _, r := range rows {
		src := plain(r.SourceName)
		if src == "" {
			src = plain(r.Source)
		}
		sources = append(sources, map[string]any{"source": src, "value": plain(r.Value), "type": r.Name})
	}
	if len(sources) > 8 {
		out["more_sources"] = len(sources) - 8
		sources = sources[:8]
	}
	out["sources"] = nonNil(sources)
	return out, nil
}

type ref2 struct {
	h   *handle
	rev int
	p   *poe2Calc
}

func (s *Server) parseRef2(r string) (ref2, *ToolError) {
	id, revText, hasRev := strings.Cut(strings.TrimSpace(r), "@")
	h, e := s.get(id)
	if e != nil {
		return ref2{}, e
	}
	rev := h.cur
	if hasRev {
		n, err := strconv.Atoi(revText)
		if err != nil {
			return ref2{}, invalidArg(fmt.Sprintf("%q is not handle@revision.", r), nil)
		}
		rev = n
	}
	p, e := h.calc2At(rev)
	if e != nil {
		return ref2{}, e
	}
	return ref2{h, rev, p}, nil
}

func (s *Server) compareBuilds2(args json.RawMessage) (any, *ToolError) {
	var in compareIn
	if e := decode(args, schemaCompareBuilds, &in); e != nil {
		return nil, e
	}
	if in.Steps {
		return nil, poe2Unsupported("compare_builds steps", "Compare two revisions without steps.")
	}
	a, e := s.parseRef2(in.A)
	if e != nil {
		return nil, e
	}
	b, e := s.parseRef2(in.B)
	if e != nil {
		return nil, e
	}
	keys := in.Stats
	if len(keys) == 0 {
		keys = summaryKeys2
	}
	var rows []map[string]any
	for _, k := range keys {
		va, vb := a.p.value(k), b.p.value(k)
		if round(va) == round(vb) && len(in.Stats) == 0 {
			continue
		}
		rows = append(rows, map[string]any{"stat": k, "a": round(va), "b": round(vb), "pct": pct(va, vb)})
	}
	res := map[string]any{"a": fmt.Sprintf("%s@%d", a.h.id, a.rev), "b": fmt.Sprintf("%s@%d", b.h.id, b.rev), "game": "poe2", "stats": nonNil(rows)}
	if in.Structure == nil || *in.Structure {
		res["structure"] = structureDiff2(a.p, b.p)
	}
	if out, _ := json.Marshal(res); len(out) > capCompare {
		st, _ := res["structure"].(map[string]any)
		for _, k := range []string{"config_changed", "gems_changed", "items_changed", "nodes_removed", "nodes_added"} {
			if out, _ := json.Marshal(res); len(out) <= capCompare || st == nil {
				break
			}
			if list, ok := st[k].([]string); ok && len(list) > 10 {
				st[k] = append(list[:10], fmt.Sprintf("... %d more", len(list)-10))
			}
		}
		res["truncated"] = true
	}
	return res, nil
}

func structureDiff2(a, b *poe2Calc) map[string]any {
	treeA, treeB := tree2Nodes(treeVersion2(a.c)), tree2Nodes(treeVersion2(b.c))
	alloc := func(p *poe2Calc) map[int]bool {
		out := map[int]bool{}
		if st := p.treeState(); st != nil {
			for _, id := range st.Alloc {
				out[id] = true
			}
		}
		return out
	}
	inA, inB := alloc(a), alloc(b)
	name := func(id int) string {
		if n, ok := treeB.byID[id]; ok {
			return n.Name
		}
		if n, ok := treeA.byID[id]; ok {
			return n.Name
		}
		return strconv.Itoa(id)
	}
	added, removed := []string{}, []string{}
	for id := range inB {
		if !inA[id] {
			added = append(added, name(id))
		}
	}
	for id := range inA {
		if !inB[id] {
			removed = append(removed, name(id))
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	itemsOf := func(p *poe2Calc) map[string]string {
		out := map[string]string{}
		if items, err := p.c.EquippedItems(); err == nil {
			for _, it := range items.Items {
				n, _ := itemNames(it)
				out[it.Slot] = n + "\x00" + strings.Join(itemLines(it), "\n")
			}
		}
		return out
	}
	ia, ib := itemsOf(a), itemsOf(b)
	slots := map[string]bool{}
	for k := range ia {
		slots[k] = true
	}
	for k := range ib {
		slots[k] = true
	}
	slotList := make([]string, 0, len(slots))
	for k := range slots {
		slotList = append(slotList, k)
	}
	sort.Strings(slotList)
	items := []map[string]any{}
	for _, slot := range slotList {
		if ia[slot] == ib[slot] {
			continue
		}
		na, ta, _ := strings.Cut(ia[slot], "\x00")
		nb, tb, _ := strings.Cut(ib[slot], "\x00")
		row := map[string]any{"slot": slot, "a": na, "b": nb}
		if na == nb {
			la, lb := strings.Split(ta, "\n"), strings.Split(tb, "\n")
			row["lines_added"], row["lines_removed"] = setDiff(lb, la), setDiff(la, lb)
		}
		items = append(items, row)
	}
	groupsOf := func(p *poe2Calc) []exposition2.SkillGroupView {
		g, _ := p.c.SkillGroups()
		return g
	}
	ga, gb := groupsOf(a), groupsOf(b)
	gems := []map[string]any{}
	names := func(g exposition2.SkillGroupView) []string {
		out := make([]string, 0, len(g.Gems))
		for _, x := range g.Gems {
			out = append(out, x.Name)
		}
		return out
	}
	for i := 0; i < max(len(ga), len(gb)); i++ {
		var na, nb []string
		if i < len(ga) {
			na = names(ga[i])
		}
		if i < len(gb) {
			nb = names(gb[i])
		}
		if slices.Equal(na, nb) {
			continue
		}
		gems = append(gems, map[string]any{"group": i + 1, "removed": gemNameDiff(na, nb), "added": gemNameDiff(nb, na)})
	}
	config := []string{}
	ca, cb := configSection2(a), configSection2(b)
	toMap := func(list []any) map[string]string {
		out := map[string]string{}
		for _, r := range list {
			m := r.(map[string]any)
			out[m["var"].(string)] = fmt.Sprint(m["value"])
		}
		return out
	}
	ma, mb := toMap(ca), toMap(cb)
	vars := map[string]bool{}
	for k := range ma {
		vars[k] = true
	}
	for k := range mb {
		vars[k] = true
	}
	for k := range vars {
		if ma[k] != mb[k] {
			config = append(config, fmt.Sprintf("%s: %s -> %s", k, orDefault(ma[k]), orDefault(mb[k])))
		}
	}
	sort.Strings(config)
	out := map[string]any{"nodes_added": added, "nodes_removed": removed, "items_changed": items, "gems_changed": gems,
		"config_changed": config, "level": []int{a.out.Level, b.out.Level}}
	if a.out.ClassName != b.out.ClassName || a.out.AscendClassName != b.out.AscendClassName {
		out["class"] = []string{a.out.ClassName + "/" + a.out.AscendClassName, b.out.ClassName + "/" + b.out.AscendClassName}
	}
	return out
}
