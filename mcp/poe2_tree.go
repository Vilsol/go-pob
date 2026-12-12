package mcp

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Vilsol/go-pob/calculator2"
	"github.com/Vilsol/go-pob/data/tree2"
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

var treeOps2 = []string{"allocate", "deallocate", "set_class", "set_ascendancy", "reset"}

func (s *Server) editTree2(args json.RawMessage) (any, *ToolError) {
	var in editTreeIn
	if e := decode(args, schemaEditTree, &in); e != nil {
		return nil, e
	}
	if e := checkOps(len(in.Ops), 20); e != nil {
		return nil, e
	}
	return s.runEdit2(in.Handle, in.DryRun, in.Watch, len(in.Ops), trackGroups2(len(in.Ops), func(ec *edit2Ctx, i int) *ToolError {
		return applyTreeOp2(ec, in.Ops[i])
	}))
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
		before := ec.alloc()
		if before[n.ID] {
			ec.note(fmt.Sprintf("%s (id %d) is already allocated", n.Name, n.ID))
			return nil
		}
		var result int
		e = ec.do(func() error {
			var err error
			if n.kind() == "attribute" {
				attr := 1
				if st, err := ec.c.TreeState(); err == nil && st.AttributeIndex > 0 {
					attr = st.AttributeIndex
				}
				result = int(tree2.ClickChanged)
				return ec.c.AllocateAttributeNode(n.ID, attr, 0)
			}
			result, err = ec.c.ClickNode(n.ID, false, 0, false, 0, nil)
			return err
		})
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
		ec.note(fmt.Sprintf("allocate %s (id %d) via %d path nodes", n.Name, n.ID, added))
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
