package mcp

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Vilsol/go-pob/calculator2"
	"github.com/Vilsol/go-pob/data/tree2"
	"github.com/Vilsol/go-pob/pob2"
	exposition2 "github.com/Vilsol/go-pob/wasm2/exposition"
)

type tree2Node struct {
	ID          int
	Type        string
	Name        string
	Stats       []string
	Ascendancy  string
	IsAttribute bool
	AscStart    bool
	Linked      []int
}

// kind is the node's type in the PoE1 tools' words, plus "attribute" for PoE2's attribute nodes.
func (n tree2Node) kind() string {
	switch {
	case n.Type == "ClassStart" || n.Type == "AscendClassStart" || n.AscStart:
		return "start"
	case n.Type == "OnlyImage":
		return ""
	case n.Ascendancy != "":
		return "ascendancy"
	case n.Type == "Keystone":
		return "keystone"
	case n.Type == "Notable":
		return "notable"
	case n.Type == "Socket":
		return "jewel"
	case n.IsAttribute:
		return "attribute"
	}
	return "small"
}

type tree2IndexT struct {
	list []tree2Node
	byID map[int]tree2Node
}

var (
	tree2IndexMu sync.Mutex
	tree2Indexes = map[string]tree2IndexT{}
)

// tree2Nodes is the nodes of the tree version the PoE2 app draws, read once per version.
func tree2Nodes(version string) tree2IndexT {
	tree2IndexMu.Lock()
	defer tree2IndexMu.Unlock()
	if idx, ok := tree2Indexes[version]; ok {
		return idx
	}
	idx := tree2IndexT{byID: map[int]tree2Node{}}
	nodes, err := exposition2.TreeNodes(version)
	if err != nil {
		return idx
	}
	for _, t := range nodes {
		n := tree2Node{ID: t.ID, Type: t.Type, Name: t.Name, Stats: t.Stats, Ascendancy: t.Ascendancy, IsAttribute: t.IsAttribute, AscStart: t.IsAscendancyStart, Linked: t.Linked}
		if n.kind() == "" || n.Name == "" {
			continue
		}
		idx.list = append(idx.list, n)
		idx.byID[n.ID] = n
	}
	tree2Indexes[version] = idx
	return idx
}

// treeVersion2 is the tree the build's active spec calculates on.
func treeVersion2(c *exposition2.Calculator) string {
	return c.TreeSpecs().Version
}

func sidebarModSection(modNames []string) calculator2.ModSectionData {
	return calculator2.ModSectionData{ModName: modNames}
}

type edit2Ctx struct {
	s       *Server
	h       *handle
	c       *exposition2.Calculator
	out     *exposition2.Outputs
	applied []string
	extra   map[string]any
	hints   []string
}

func (ec *edit2Ctx) note(s string) {
	ec.applied = append(ec.applied, s)
}

// do runs one of the app's edits and calculates again, as the app does after each edit; the next edit reads the
// new calculation.
func (ec *edit2Ctx) do(edit func() error) *ToolError {
	if err := edit(); err != nil {
		e := errf(CodeInvalidValue, "%v", err)
		return e
	}
	out, err := ec.c.Calculate()
	if err != nil {
		return errf(CodeInternal, "the build does not calculate: %v", err)
	}
	ec.out = out
	return nil
}

func (ec *edit2Ctx) alloc() map[int]bool {
	out := map[int]bool{}
	if st, err := ec.c.TreeState(); err == nil {
		for _, id := range st.Alloc {
			out[id] = true
		}
	}
	return out
}

// runEdit2 applies n ops in order to a fresh copy of the handle's current revision; any failing op aborts the batch.
func (s *Server) runEdit2(handleID string, dryRun bool, watch []string, n int, apply func(ec *edit2Ctx, i int) *ToolError) (any, *ToolError) {
	h, e := s.get(handleID)
	if e != nil {
		return nil, e
	}
	before, e := h.calc2At(h.cur)
	if e != nil {
		return nil, e
	}
	w, e := h.working()
	if e != nil {
		return nil, e
	}
	ec := &edit2Ctx{s: s, h: h, c: w.c, out: w.out}
	for i := range n {
		if e := apply(ec, i); e != nil {
			e.atOp(i)
			if e.Hint == "" {
				e.Hint = "Nothing was applied; fix this op and resend the batch."
			}
			return nil, e
		}
	}
	xml, after, e := snapshot2(ec.c)
	if e != nil {
		return nil, e
	}
	rev := h.cur
	if !dryRun {
		rev = s.commit2(h, xml, after)
	}
	res := deltaResult2(h, rev, before, after, dryRun, ec.applied, watch)
	for k, v := range ec.extra {
		res[k] = v
	}
	if u := unknownWatch2(before, watch); len(u) > 0 {
		res["unknown_watch"] = u
	}
	if len(ec.hints) > 0 {
		res["hint"] = ec.hints[0]
	}
	capWriteResult(res)
	return res, nil
}

// resolveNode2 finds a node by id or name; among same-named nodes an unallocated one with the shortest path wins,
// or an allocated one when allocated is set.
func resolveNode2(c *exposition2.Calculator, raw json.RawMessage, allocated bool) (tree2Node, *ToolError) {
	idx := tree2Nodes(treeVersion2(c))
	var id int
	var name string
	if err := json.Unmarshal(raw, &id); err != nil {
		if err := json.Unmarshal(raw, &name); err != nil || strings.TrimSpace(name) == "" {
			return tree2Node{}, invalidArg("node must be a node id or name.", nil)
		}
		if n, err := strconv.Atoi(strings.TrimSpace(name)); err == nil {
			id = n
		}
	}
	if id != 0 {
		n, ok := idx.byID[id]
		if !ok {
			return tree2Node{}, notFound("node with id", strconv.Itoa(id), nil, "Find nodes with search_data kind=node.")
		}
		return n, nil
	}
	var same []tree2Node
	for _, n := range idx.list {
		if norm(n.Name) == norm(name) && n.kind() != "start" {
			same = append(same, n)
		}
	}
	if len(same) == 0 {
		picked, ok, hits := resolveName(name, idx.list, func(n tree2Node) string { return n.Name }, nil)
		if !ok {
			var names []string
			for _, h := range hits {
				names = append(names, h.Name)
			}
			if len(names) == 0 {
				for _, n := range idx.list {
					names = append(names, n.Name)
				}
			}
			return tree2Node{}, notFound("node", name, suggest(name, dedupe(names), 5), "Find nodes with search_data kind=node.")
		}
		for _, n := range idx.list {
			if norm(n.Name) == norm(picked.Name) && n.kind() != "start" {
				same = append(same, n)
			}
		}
	}
	if len(same) == 1 {
		return same[0], nil
	}
	alloc := map[int]bool{}
	if st, err := c.TreeState(); err == nil {
		for _, id := range st.Alloc {
			alloc[id] = true
		}
	}
	best, bestCost := same[0], -1
	for _, n := range same {
		if alloc[n.ID] != allocated {
			continue
		}
		cost := len(c.HoverNode(n.ID, 0).Path)
		if allocated {
			cost = 0
		} else if cost == 0 {
			continue
		}
		if bestCost < 0 || cost < bestCost {
			best, bestCost = n, cost
		}
	}
	return best, nil
}

func dedupe(list []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range list {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

var treeOps2 = []string{"allocate", "deallocate", "set_attribute", "set_class", "set_ascendancy", "reset"}

// defaultAttribute is what an attribute node takes when no attribute is given: the option AllocNode gives a path
// while spec.attributeIndex is unset.
const defaultAttribute = "Strength"

var attributeNames = []string{"Strength", "Dexterity", "Intelligence"}

func parseAttribute(s string) (string, *ToolError) {
	switch norm(s) {
	case "strength", "str":
		return "Strength", nil
	case "dexterity", "dex":
		return "Dexterity", nil
	case "intelligence", "int":
		return "Intelligence", nil
	}
	return "", invalidArg(fmt.Sprintf("No attribute %q.", s), attributeNames)
}

// attributeChoice is node n's option for attribute, refused when the node does not offer it.
func attributeChoice(c *exposition2.Calculator, n tree2Node, attribute string) (exposition2.AttributeChoice, *ToolError) {
	choices, err := exposition2.AttributeChoices(c, n.ID)
	if err != nil {
		return exposition2.AttributeChoice{}, errf(CodeInternal, "the build is not calculated: %v", err)
	}
	var offered []string
	for _, ch := range choices {
		if ch.Name == attribute {
			return ch, nil
		}
		offered = append(offered, ch.Name)
	}
	if len(offered) == 0 {
		return exposition2.AttributeChoice{}, invalidArg(fmt.Sprintf("%s (id %d) is not an attribute node.", n.Name, n.ID), nil)
	}
	return exposition2.AttributeChoice{}, invalidArg(fmt.Sprintf("%s (id %d) does not offer %s; it offers %s.", n.Name, n.ID, attribute, strings.Join(offered, ", ")), offered)
}

// allocatedAttributes is the attribute each allocated attribute node holds, its tree name ("Attribute") when none.
func allocatedAttributes(c *exposition2.Calculator) map[int]string {
	st, err := c.TreeState()
	if err != nil {
		return nil
	}
	idx := tree2Nodes(treeVersion2(c))
	text := map[int]string{}
	for _, t := range st.Text {
		text[t.ID] = t.Name
	}
	out := map[int]string{}
	for _, id := range st.Alloc {
		if n, ok := idx.byID[id]; ok && n.IsAttribute {
			out[id] = n.Name
			if t, ok := text[id]; ok {
				out[id] = t
			}
		}
	}
	return out
}

// byAttribute groups the attribute node ids keep accepts by the attribute they hold.
func byAttribute(attrs map[int]string, keep func(id int) bool) map[string][]int {
	out := map[string][]int{}
	for _, id := range slices.Sorted(maps.Keys(attrs)) {
		if keep == nil || keep(id) {
			out[attrs[id]] = append(out[attrs[id]], id)
		}
	}
	return out
}

func (s *Server) editTree2(args json.RawMessage) (any, *ToolError) {
	var in editTreeIn
	if e := decode(args, schemaEditTree, &in); e != nil {
		return nil, e
	}
	if e := checkOps(len(in.Ops), 20); e != nil {
		return nil, e
	}
	var before map[int]string
	return s.runEdit2(in.Handle, in.DryRun, in.Watch, len(in.Ops), trackGroups2(len(in.Ops), func(ec *edit2Ctx, i int) *ToolError {
		if i == 0 {
			before = allocatedAttributes(ec.c)
		}
		if e := applyTreeOp2(ec, in.Ops[i]); e != nil {
			return e
		}
		if i == len(in.Ops)-1 {
			after := allocatedAttributes(ec.c)
			if took := byAttribute(after, func(id int) bool { return before[id] != after[id] }); len(took) > 0 {
				if ec.extra == nil {
					ec.extra = map[string]any{}
				}
				ec.extra["attribute_nodes"] = took
			}
		}
		return nil
	}))
}

// attributeHotkey is the hotkey that gives the attribute nodes on n's path attribute: its index at the first
// attribute node of the path, 0 when the path holds none.
func attributeHotkey(ec *edit2Ctx, n tree2Node, attribute string) (int, *ToolError) {
	idx := tree2Nodes(treeVersion2(ec.c))
	for _, id := range ec.c.HoverNode(n.ID, 0).Path {
		if p, ok := idx.byID[id]; ok && p.IsAttribute && id != n.ID {
			ch, e := attributeChoice(ec.c, p, attribute)
			if e != nil {
				return 0, e
			}
			return ch.Index, nil
		}
	}
	return 0, nil
}

// setAttribute2 switches allocated attribute nodes to attribute, as a click with that attribute's hotkey held does.
func setAttribute2(ec *edit2Ctx, op treeOp) *ToolError {
	if op.Attribute == "" {
		return invalidArg("set_attribute needs attribute.", attributeNames)
	}
	attribute, e := parseAttribute(op.Attribute)
	if e != nil {
		return e
	}
	raws := []json.RawMessage{op.Node}
	if err := json.Unmarshal(op.Node, &raws); err != nil {
		raws = []json.RawMessage{op.Node}
	}
	alloc := ec.alloc()
	var changed, kept []string
	for _, raw := range raws {
		n, e := resolveNode2(ec.c, raw, true)
		if e != nil {
			return e
		}
		if !n.IsAttribute {
			return invalidArg(fmt.Sprintf("%s (id %d) is not an attribute node.", n.Name, n.ID), nil)
		}
		if !alloc[n.ID] {
			e := invalidArg(fmt.Sprintf("%s (id %d) is not allocated.", n.Name, n.ID), nil)
			e.Hint = "Allocate it with edit_tree op=allocate node=<id> attribute=<attribute>."
			return e
		}
		ch, e := attributeChoice(ec.c, n, attribute)
		if e != nil {
			return e
		}
		if allocatedAttributes(ec.c)[n.ID] == attribute {
			kept = append(kept, strconv.Itoa(n.ID))
			continue
		}
		if e := ec.do(func() error { _, err := ec.c.ClickNode(n.ID, false, ch.Index, false, 0, nil); return err }); e != nil {
			return e
		}
		if got := allocatedAttributes(ec.c)[n.ID]; got != attribute {
			return errf(CodeInternal, "%s (id %d) holds %s after switching to %s", n.Name, n.ID, got, attribute)
		}
		changed = append(changed, strconv.Itoa(n.ID))
	}
	line := "set_attribute " + attribute
	if len(changed) > 0 {
		line += " on " + strings.Join(changed, ", ")
	}
	if len(kept) > 0 {
		line += "; already " + attribute + ": " + strings.Join(kept, ", ")
	}
	ec.note(line)
	return nil
}

func applyTreeOp2(ec *edit2Ctx, op treeOp) *ToolError {
	switch op.Op {
	case "allocate":
		if op.Path != nil && !*op.Path {
			return poe2Unsupported("edit_tree allocate path:false", "Drop path: a PoE2 allocation always takes the path, as a click on the tree does.")
		}
		n, e := resolveNode2(ec.c, op.Node, false)
		if e != nil {
			return e
		}
		attribute := defaultAttribute
		if op.Attribute != "" {
			if attribute, e = parseAttribute(op.Attribute); e != nil {
				return e
			}
		}
		before := ec.alloc()
		if before[n.ID] {
			line := fmt.Sprintf("%s (id %d) is already allocated", n.Name, n.ID)
			if op.Attribute != "" && n.IsAttribute {
				line += "; set_attribute changes its attribute"
			}
			ec.note(line)
			return nil
		}
		var result int
		if n.IsAttribute {
			choices, err := exposition2.AttributeChoices(ec.c, n.ID)
			if err != nil {
				return errf(CodeInternal, "the build is not calculated: %v", err)
			}
			if _, e := attributeChoice(ec.c, n, attribute); e != nil {
				return e
			}
			pick := slices.IndexFunc(choices, func(ch exposition2.AttributeChoice) bool { return ch.Name == attribute }) + 1
			e = ec.do(func() error {
				result = int(tree2.ClickChanged)
				return ec.c.AllocateAttributeNode(n.ID, pick, 0)
			})
		} else {
			var hotkey int
			if hotkey, e = attributeHotkey(ec, n, attribute); e != nil {
				return e
			}
			e = ec.do(func() error {
				var err error
				result, err = ec.c.ClickNode(n.ID, false, hotkey, false, 0, nil)
				return err
			})
		}
		if e != nil {
			return e
		}
		switch tree2.ClickResult(result) {
		case tree2.ClickChanged:
		case tree2.ClickConfirmClassChange:
			e := errf(CodeNotReachable, "%s (id %d) belongs to another class's ascendancy.", n.Name, n.ID)
			e.Reason = "another class"
			e.Hint = "Change class first with edit_tree op=set_class."
			return e
		default:
			e := errf(CodeNotReachable, "%s (id %d) has no path from the allocated tree.", n.Name, n.ID)
			e.Reason = "no path"
			return e
		}
		added := 0
		for id := range ec.alloc() {
			if !before[id] && id != n.ID {
				added++
			}
		}
		line := fmt.Sprintf("allocate %s (id %d) via %d path nodes", n.Name, n.ID, added)
		took := byAttribute(allocatedAttributes(ec.c), func(id int) bool { return !before[id] })
		for _, a := range slices.Sorted(maps.Keys(took)) {
			line += fmt.Sprintf("; %d attribute nodes took %s", len(took[a]), a)
		}
		ec.note(line)
	case "deallocate":
		if op.WithDependents != nil && !*op.WithDependents {
			return poe2Unsupported("edit_tree deallocate with_dependents:false", "Drop with_dependents: PoB-PoE2 always removes the nodes that depend on the one removed.")
		}
		n, e := resolveNode2(ec.c, op.Node, true)
		if e != nil {
			return e
		}
		before := ec.alloc()
		if !before[n.ID] {
			ec.note(fmt.Sprintf("%s (id %d) is not allocated; nothing to remove", n.Name, n.ID))
			return nil
		}
		if e := ec.do(func() error { _, err := ec.c.ClickNode(n.ID, false, 0, false, 0, nil); return err }); e != nil {
			return e
		}
		removed := 0
		after := ec.alloc()
		for id := range before {
			if !after[id] && id != n.ID {
				removed++
			}
		}
		ec.note(fmt.Sprintf("deallocate %s (id %d) and %d dependent nodes", n.Name, n.ID, removed))
	case "set_attribute":
		return setAttribute2(ec, op)
	case "set_class":
		if op.Class == "" {
			return invalidArg("set_class needs class.", classNames2(treeVersion2(ec.c)))
		}
		row, asc, e := resolveClass2(treeVersion2(ec.c), op.Class)
		if e != nil {
			return e
		}
		if op.Ascendancy != "" {
			if asc, e = resolveAscendancy2(row, op.Ascendancy); e != nil {
				return e
			}
		}
		used := len(ec.alloc())
		if e := setClass2(ec.c, row, asc, true); e != nil {
			return e
		}
		ec.out, _ = ec.c.Calculate()
		line := "set_class " + row.Label
		if asc > 0 {
			line += " (" + row.Ascendancies[asc] + ")"
		}
		if left := len(ec.alloc()); left < used {
			line += fmt.Sprintf("; the tree kept %d of %d nodes", left, used)
		}
		ec.note(line)
	case "set_ascendancy":
		row, ok := classRowByName(treeVersion2(ec.c), ec.out.ClassName)
		if !ok {
			return errf(CodeInternal, "the build's class %q is not on the tree", ec.out.ClassName)
		}
		asc, e := resolveAscendancy2(row, op.Ascendancy)
		if e != nil {
			return e
		}
		if e := ec.do(func() error { return ec.c.ChangeTreeAscendancy(asc) }); e != nil {
			return e
		}
		ec.note("set_ascendancy " + row.Ascendancies[asc])
	case "reset":
		if e := ec.do(ec.c.ResetTree); e != nil {
			return e
		}
		ec.note("reset the tree")
	case "set_mastery":
		return poe2Unsupported("edit_tree set_mastery", "The PoE2 tree has no masteries.")
	default:
		return invalidArg(fmt.Sprintf("Unknown op %q.", op.Op), slices.Concat(treeOps2, []string{"set_mastery (PoE1 only)"}))
	}
	return nil
}

// droppedPassives2 is, for each tree spec of a PoE2 build, the allocated nodes Path of Building does not keep when it
// loads the spec: ids its tree does not have, and nodes the tree no longer connects to the class start, which Load
// prunes without a word. A spec labelled with the wrong tree version imports with fewer passives that way.
func droppedPassives2(c *exposition2.Calculator, xml string) ([]map[string]any, []string) {
	b, err := pob2.ParseBuild([]byte(xml))
	if err != nil {
		return nil, nil
	}
	loaded, err := exposition2.SpecAllocations(c, "")
	if err != nil || len(loaded) != len(b.Tree.Specs) {
		return nil, nil
	}
	var rows []map[string]any
	var lines []string
	for i := range b.Tree.Specs {
		spec := &b.Tree.Specs[i]
		declared := tree2.DefaultTreeVersion
		if spec.TreeVersion != nil {
			declared = *spec.TreeVersion
		}
		loads := tree2.HostedTreeVersion(declared)
		have := treeNodeIDs2(loads)
		listed := specNodeIDs2(spec)
		kept := map[int]bool{}
		for _, id := range loaded[i] {
			kept[id] = true
		}
		var notOnTree, unconnected []int
		for _, id := range listed {
			switch {
			case kept[id]:
			case !have[id]:
				notOnTree = append(notOnTree, id)
			default:
				unconnected = append(unconnected, id)
			}
		}
		dropped := len(notOnTree) + len(unconnected)
		if dropped == 0 {
			continue
		}
		title := "Default"
		if spec.Title != nil {
			title = *spec.Title
		}
		row := map[string]any{"spec": i + 1, "title": title, "tree_version": declared, "loads_on": loads,
			"allocated": len(listed), "dropped": dropped, "not_on_tree": len(notOnTree), "unconnected": len(unconnected),
			"dropped_ids": slices.Concat(notOnTree, unconnected)[:min(dropped, 10)]}
		line := fmt.Sprintf("Tree spec %d (%q) allocates %d nodes; on the %s tree Path of Building keeps %d: %d are not on that tree and %d no longer connect to the class start, and Load drops both.",
			i+1, title, len(listed), loads, len(listed)-dropped, len(notOnTree), len(unconnected))
		if declared != loads {
			line += fmt.Sprintf(" Its tree version %s is not one go-pob loads, so it opened on %s.", declared, loads)
		}
		for _, v := range tree2.TreeVersionList {
			if v == loads {
				continue
			}
			other, err := exposition2.SpecAllocations(c, v)
			if err != nil {
				continue
			}
			on := map[int]bool{}
			for _, id := range other[i] {
				on[id] = true
			}
			if !slices.ContainsFunc(listed, func(id int) bool { return !on[id] }) {
				row["fits_tree"] = v
				line += fmt.Sprintf(" On the %s tree it keeps every one: it was likely made on %s and labelled %s. Set its treeVersion back to %s and import again to keep them; convert_tree:true then moves it onto %s as the tree page's Convert does and lists what that drops.", v, v, declared, v, tree2.LatestTreeVersion)
				break
			}
		}
		rows = append(rows, row)
		lines = append(lines, line)
	}
	return rows, lines
}

// specNodeIDs2 is the spec's allocated node ids: its nodes and its weapon sets' nodes.
func specNodeIDs2(spec *pob2.Spec) []int {
	var lists []string
	if spec.Nodes != nil {
		lists = append(lists, *spec.Nodes)
	}
	for _, w := range []*pob2.WeaponSet{spec.WeaponSet1, spec.WeaponSet2, spec.WeaponSet3} {
		if w != nil {
			lists = append(lists, w.Nodes)
		}
	}
	seen := map[int]bool{}
	var out []int
	for _, l := range lists {
		for _, id := range pob2.NodeIDs(l) {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	slices.Sort(out)
	return out
}

var (
	treeIDs2Mu sync.Mutex
	treeIDs2   = map[string]map[int]bool{}
)

// treeNodeIDs2 is every node id of a tree version, nil when the version does not load.
func treeNodeIDs2(version string) map[int]bool {
	treeIDs2Mu.Lock()
	defer treeIDs2Mu.Unlock()
	if ids, ok := treeIDs2[version]; ok {
		return ids
	}
	nodes, err := exposition2.TreeNodes(version)
	if err != nil {
		return nil
	}
	ids := make(map[int]bool, len(nodes))
	for _, n := range nodes {
		ids[n.ID] = true
	}
	treeIDs2[version] = ids
	return ids
}
