package mcp

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Vilsol/go-pob/calculator2"
	"github.com/Vilsol/go-pob/data/poe2"
	"github.com/Vilsol/go-pob/data/tree2"
	exposition2 "github.com/Vilsol/go-pob/wasm2/exposition"
)

// optimize2 is optimize on a PoE2 build. Each state's edits are made on one working calculator that keeps the build's
// own calculation, as the app's edits read it; the build those edits make is saved and calculated afresh, as get_stats
// reads a revision, and the edits are undone.
func (s *Server) optimize2(args json.RawMessage) (any, *ToolError) {
	var in optimizeIn
	if e := decode(args, schemaOptimize, &in); e != nil {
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
	priced := in.Objective.Stat == buildCostKey || slices.ContainsFunc(in.Constraints, func(c constraintIn) bool { return c.Stat == buildCostKey }) ||
		(len(in.CostBudget) > 0 && string(in.CostBudget) != "null") || in.AllowUnknownPrice || in.RankBy != "" || in.FitBudget
	if priced {
		return nil, poe2Unsupported("optimize prices", "optimize does not price PoE2 candidates yet (price_build prices the build): drop BuildCost, cost_budget, allow_unknown_price, rank_by and fit_budget.")
	}
	return s.search(h, in, &opt2{s: s, base: base, xml: h.revs[h.cur].xml})
}

// opt2 is optimize over a PoE2 build.
type opt2 struct {
	s    *Server
	base *poe2Calc
	xml  []byte
	// w is the working calculator: the state's edits go on it and come off it again, and it is never calculated
	w    *poe2Calc
	acts []act2
	// order is the item acts in the items tab's slot order, which restores Weapon 1 before the Weapon 2 it decides
	order []int
	// trees marks a nodes slot, whose states are told apart by the tree they build; tree is the working
	// calculator's tree, which a state's tree edits are undone to
	trees bool
	tree  *tree2.UndoState
	// fail is the working calculator failing to restore, which every later calculation answers
	fail *ToolError
}

// act2 is how one slot's selection edits a PoE2 build.
type act2 struct {
	// skills marks an edit of the skills, made before the items' as edit_skills before edit_items, and undone by the
	// Skills tab's undo
	skills bool
	// stage makes the selection's skill edits without calculating and reports whether it edited anything
	stage func(c *exposition2.Calculator, sel []int) (bool, error)
	// an item slot: its name, its current item, the item each choice puts there on the working calculator, and what
	// adds a choice's item to another copy of the build
	slot   string
	baseID int
	ids    []int
	open   []func(c *exposition2.Calculator) error
	// tree is a nodes slot's, made after the items' as edit_tree after edit_items
	tree *nodes2
}

func (g *opt2) known(stat string) bool             { return g.base.known(stat) }
func (g *opt2) unknownStat(stat string) *ToolError { return unknownStat2(stat) }
func (g *opt2) value(stat string) float64          { return g.base.value(stat) }
func (g *opt2) summaryKeys() []string              { return summaryKeys2 }

func (g *opt2) costBudget(budgetIn, bool) (*costBudget, *ToolError) { return nil, nil }

func pointsInfo2(p *poe2Calc) pointsInfo {
	q := points2(p)
	return pointsInfo{Used: q.Used, Available: q.Max, AscUsed: q.AscUsed, LevelNeeded: q.LevelNeeded}
}

func (g *opt2) points() pointsInfo { return pointsInfo2(g.base) }

func (g *opt2) slots(in []optSlotIn) ([]optSlot, *ToolError) {
	xml := g.xml
	if slices.ContainsFunc(in, func(s optSlotIn) bool { return s.Kind == "supports" || s.Kind == "gem" }) {
		var e *ToolError
		if xml, e = skillsSave2(xml); e != nil {
			return nil, e
		}
	}
	w, err := calc2(xml)
	if err != nil {
		return nil, errf(CodeInternal, "snapshot does not calculate: %v", err)
	}
	g.w = w
	out, e := makeSlots(in, slotMakers{
		item:     g.itemSlot,
		supports: g.supportsSlot,
		gem:      g.gemSlot,
		nodes:    g.nodesSlot,
	})
	if e != nil {
		return nil, e
	}
	page, err := w.c.ItemsPage()
	if err != nil {
		return nil, errf(CodeInternal, "items page: %v", err)
	}
	for _, sl := range page.Slots {
		if i := slices.IndexFunc(g.acts, func(a act2) bool { return !a.skills && a.tree == nil && a.slot == sl.Name }); i >= 0 {
			g.order = append(g.order, i)
		}
	}
	return out, nil
}

// skillsSave2 is the build's save as an edit of its skills leaves it: the socket groups its calculation generated
// saved, as the Skills tab saves them once edited. Undo states start from it, so undoing a state's edits leaves the
// working calculator as the next state's edits find it.
func skillsSave2(xml []byte) ([]byte, *ToolError) {
	w, err := calc2(xml)
	if err != nil {
		return nil, errf(CodeInternal, "snapshot does not calculate: %v", err)
	}
	w.c.AddSkillsUndoState()
	if ok, err := w.c.SkillsUndo(false); err != nil || !ok {
		return nil, errf(CodeInternal, "the skills do not save: %v", err)
	}
	text, err := w.c.Serialize()
	if err != nil {
		return nil, errf(CodeInternal, "the build does not serialize: %v", err)
	}
	return []byte(text), nil
}

// built2 is the save a state's edits make, or why they cannot make it.
type built2 struct {
	text string
	bad  error
}

// build makes a state's edits on the working calculator, saves the build they make and undoes them. A state with a
// nodes slot is named by the other slots' picks and the tree it builds.
func (g *opt2) build(st state) (any, string) {
	c := g.w.c
	skills, placed, clicks, bad := g.stage(c, st, false)
	key := st.key()
	var text string
	if bad == nil {
		if g.trees {
			key = g.treeKey(c, st)
		}
		var err error
		if text, err = c.Serialize(); err != nil {
			bad = err
		}
	}
	if e := g.restore(c, skills, placed, clicks); e != nil && g.fail == nil {
		g.fail = e
	}
	return built2{text: text, bad: bad}, key
}

// treeKey is a state's other picks and the allocated nodes, their weapon sets and their attribute choices.
func (g *opt2) treeKey(c *exposition2.Calculator, st state) string {
	ts, err := c.TreeState()
	if err != nil {
		return st.key()
	}
	var b strings.Builder
	b.WriteString("tree ")
	for i, a := range g.acts {
		if a.tree == nil {
			fmt.Fprint(&b, st[i], "|")
		}
	}
	fmt.Fprint(&b, ts.Alloc, ts.AllocMode, "|")
	for _, t := range ts.Text {
		fmt.Fprint(&b, t.ID, ":", t.Name, ",")
	}
	return b.String()
}

// stage makes a state's edits on c: skills, then items in slot order, then the tree. It reports whether it edited the
// skills, the item acts it changed, how many tree edits changed the tree and why the edits cannot make the state.
func (g *opt2) stage(c *exposition2.Calculator, st state, add bool) (bool, []int, int, error) {
	skills := false
	for i, a := range g.acts {
		if !a.skills {
			continue
		}
		changed, err := a.stage(c, st[i])
		skills = skills || changed
		if err != nil {
			return skills, nil, 0, err
		}
	}
	var placed []int
	for i, a := range g.acts {
		if a.skills || a.tree != nil {
			continue
		}
		p := st[i][0]
		if a.ids[p] == a.baseID {
			continue
		}
		placed = append(placed, i)
		var err error
		if add {
			if err = a.open[p](c); err == nil {
				_, err = c.AddDisplayItem(a.slot)
			}
		} else {
			err = c.SetSlotItem(a.slot, a.ids[p])
		}
		if err != nil {
			return skills, placed, 0, err
		}
	}
	clicks := 0
	for i, a := range g.acts {
		if a.tree == nil {
			continue
		}
		n, err := a.tree.stage(c, st[i])
		clicks += n
		if err != nil {
			return skills, placed, clicks, err
		}
	}
	return skills, placed, clicks, nil
}

// restore undoes a state's edits: the tree's by restoring its undo state, the items' by equipping the slots' own items again in
// slot order, the skills' by the Skills tab's undo.
func (g *opt2) restore(c *exposition2.Calculator, skills bool, placed []int, clicks int) *ToolError {
	if clicks > 0 {
		if err := exposition2.RestoreTree(c, g.tree); err != nil {
			return errf(CodeInternal, "the working build does not restore: %v", err)
		}
	}
	for _, i := range placed {
		if err := c.SetSlotItem(g.acts[i].slot, 0); err != nil {
			return errf(CodeInternal, "the working build does not restore: %v", err)
		}
	}
	for _, i := range g.order {
		if slices.Contains(placed, i) {
			if err := c.SetSlotItem(g.acts[i].slot, g.acts[i].baseID); err != nil {
				return errf(CodeInternal, "the working build does not restore: %v", err)
			}
		}
	}
	if skills {
		c.AddSkillsUndoState()
		if ok, err := c.SkillsUndo(false); err != nil || !ok {
			return errf(CodeInternal, "the working build does not restore: %v", err)
		}
	}
	return nil
}

const (
	weaponSet1Key = "weapon_set_1_points"
	weaponSet2Key = "weapon_set_2_points"
)

func (g *opt2) measure(built any, ev *evaluation, watch []string) *ToolError {
	if g.fail != nil {
		return g.fail
	}
	b := built.(built2)
	if b.bad != nil {
		ev.unbuildable = b.bad.Error()
		return nil
	}
	p, err := calc2([]byte(b.text))
	if err != nil {
		return errf(CodeInternal, "the build does not calculate: %v", err)
	}
	for _, w := range watch {
		ev.vals[w] = p.value(w)
	}
	q := points2(p)
	ev.points = q.Used - g.points().Used
	ev.vals[levelKey] = float64(q.LevelNeeded)
	ev.vals[ascKey] = float64(q.AscUsed)
	ev.vals[weaponSet1Key] = float64(q.WeaponSetUsed[0])
	ev.vals[weaponSet2Key] = float64(q.WeaponSetUsed[1])
	return nil
}

// pools are PoB-PoE2's passive and weapon set points, each against its maximum (Build.lua:1025-1103).
func (g *opt2) pools() []pool {
	q := points2(g.base)
	return []pool{{pointsTotalKey, q.Max, q.Used}, {weaponSet1Key, q.WeaponSetMax, q.WeaponSetUsed[0]}, {weaponSet2Key, q.WeaponSetMax, q.WeaponSetUsed[1]}}
}

func (g *opt2) change(state) change                              { return nil }
func (g *opt2) annotate([]map[string]any, string)                {}
func (g *opt2) keepHint([]map[string]any, []constraintIn) string { return "" }

// commit makes the state's edits on a fresh copy of the revision, the items added as edit_items adds them.
func (g *opt2) commit(h *handle, st state) (int, any, *ToolError) {
	w, err := calc2(g.xml)
	if err != nil {
		return 0, nil, errf(CodeInternal, "snapshot does not calculate: %v", err)
	}
	if _, _, _, err := g.stage(w.c, st, true); err != nil {
		return 0, nil, errf(CodeInvalidValue, "%v", err)
	}
	xml, after, e := snapshot2(w.c)
	if e != nil {
		return 0, nil, e
	}
	rev := g.s.commit2(h, xml, after)
	d := deltaResult2(h, rev, g.base, after, false, []string{"applied the best feasible result"}, nil)
	return rev, d["delta"], nil
}

func (g *opt2) describe(res map[string]any) {
	res["game"] = "poe2"
	res["points"] = points2(g.base)
}

// itemSlot2 offers items for one slot: the current one, uniques by name and item texts, each of which must fit the
// slot as the items tab's editor says. Each is added to the working build once and equipped by choosing it.
func (g *opt2) itemSlot(in optSlotIn) (optSlot, *ToolError) {
	c := g.w.c
	page, err := c.ItemsPage()
	if err != nil {
		return optSlot{}, errf(CodeInternal, "items page: %v", err)
	}
	if in.Slot == "" {
		e := invalidArg("An item slot needs slot.", nil)
		for _, sl := range page.Slots {
			if sl.NodeID == 0 && sl.Parent == "" {
				e.Valid = append(e.Valid, sl.Name)
			}
		}
		return optSlot{}, e
	}
	sl, e := slot2(page, in.Slot)
	if e != nil {
		return optSlot{}, e
	}
	a := act2{slot: sl.Name, baseID: sl.ItemID}
	var labels []string
	if in.KeepCurrent == nil || *in.KeepCurrent {
		cur := "(empty)"
		for _, it := range page.Items {
			if it.ID == sl.ItemID && sl.ItemID != 0 {
				cur, _ = itemNames(it)
			}
		}
		labels = append(labels, "(current) "+cur)
		a.ids = append(a.ids, sl.ItemID)
		a.open = append(a.open, nil)
	}
	add := func(label func(name string) string, open func(c *exposition2.Calculator) error) *ToolError {
		if err := open(c); err != nil {
			return errf(CodeParseError, "The item text does not parse: %v", err)
		}
		page, err := c.ItemsPage()
		if err != nil {
			return errf(CodeInternal, "items page: %v", err)
		}
		if page.Display == nil {
			return errf(CodeParseError, "The item did not open in the editor.")
		}
		name, _ := itemNames(page.Display.Item)
		if !slices.Contains(page.Display.Fits, sl.Name) {
			e := errf(CodeInvalidSlot, "%s cannot go in %s.", name, sl.Name)
			e.ValidSlots = page.Display.Fits
			return e
		}
		id, err := c.AddDisplayItem(sl.Name)
		if err != nil {
			return errf(CodeInvalidSlot, "%s cannot go in %s: %v", name, sl.Name, err)
		}
		if err := c.SetSlotItem(sl.Name, sl.ItemID); err != nil {
			return errf(CodeInternal, "the working build does not restore: %v", err)
		}
		labels = append(labels, label(name))
		a.ids = append(a.ids, id)
		a.open = append(a.open, open)
		return nil
	}
	for _, u := range in.Uniques {
		name, e := resolveUnique2(u)
		if e != nil {
			return optSlot{}, e
		}
		if e := add(func(string) string { return name }, func(c *exposition2.Calculator) error {
			return c.OpenDBItem(string(calculator2.ItemDBUnique), name)
		}); e != nil {
			return optSlot{}, e
		}
	}
	for i, t := range in.Texts {
		text := strings.ReplaceAll(t, "\r\n", "\n")
		label := func(name string) string { return fmt.Sprintf("text %d: %s", i+1, name) }
		if e := add(label, func(c *exposition2.Calculator) error { return c.PasteItem(text) }); e != nil {
			return optSlot{}, e
		}
	}
	g.acts = append(g.acts, a)
	return optSlot{
		name: sl.Name, kind: slotOne, n: len(labels), start: []int{0},
		label:   func(sel []int) any { return labels[sel[0]] },
		sizeMsg: fmt.Sprintf("%d items", len(labels)),
		moveMsg: fmt.Sprintf("%d items", len(labels)),
	}, nil
}

// group2 is a socket group of the working build by index, the main group for 0.
func (g *opt2) group2(i int) (int, exposition2.SkillGroupView, *ToolError) {
	if i == 0 {
		i = g.w.out.MainSocketGroup
	}
	groups, err := g.w.c.SkillGroups()
	if err != nil {
		return 0, exposition2.SkillGroupView{}, errf(CodeInternal, "skill groups: %v", err)
	}
	if i < 1 || i > len(groups) {
		e := errf(CodeInvalidValue, "There is no socket group %d.", i)
		e.Allowed = []any{fmt.Sprintf("1-%d", len(groups))}
		return 0, exposition2.SkillGroupView{}, e
	}
	return i, groups[i-1], nil
}

// supportsSlot chooses k supports for a group from its replaceable supports and the candidates the gem list's
// compatibility check (GemSelectControl's sort cache) lets support it. A picked candidate takes the place of a
// replaced support that was not picked, as edit_skills set_gems puts a gem in a slot; a pick past them is added as
// add_gem adds it, and a replaced support left without a pick is removed as remove_gem removes it.
func (g *opt2) supportsSlot(in optSlotIn) (optSlot, *ToolError) {
	group, grp, e := g.group2(in.Group)
	if e != nil {
		return optSlot{}, e
	}
	var replace []int
	if len(in.Replace) == 0 {
		for i, gem := range grp.Gems {
			if gem.Support && !gem.Generated {
				replace = append(replace, i+1)
			}
		}
	} else {
		for _, r := range in.Replace {
			at, e := gemIndex(grp, group, r)
			if e != nil {
				return optSlot{}, e
			}
			if grp.Gems[at-1].Generated {
				return optSlot{}, errf(CodeInvalidValue, "%s is granted by %s and cannot be replaced.", grp.Gems[at-1].Name, grp.Source)
			}
			if !slices.Contains(replace, at) {
				replace = append(replace, at)
			}
		}
	}
	type pooled struct {
		name, id string
		// at is the 1-based gem slot of a replaceable support, 0 for a candidate
		at int
	}
	var pool []pooled
	if in.KeepCurrent == nil || *in.KeepCurrent {
		for _, at := range replace {
			pool = append(pool, pooled{grp.Gems[at-1].Name, grp.Gems[at-1].ID, at})
		}
	}
	var cands []calculator2.GemListEntry
	for _, c := range in.Candidates {
		ge, e := resolveGem2(c)
		if e != nil {
			return optSlot{}, e
		}
		if !ge.Support {
			return optSlot{}, errf(CodeInvalidValue, "%s is not a support gem.", ge.Name)
		}
		if !slices.ContainsFunc(pool, func(p pooled) bool { return p.name == ge.Name }) && !slices.ContainsFunc(cands, func(x calculator2.GemListEntry) bool { return x.ID == ge.ID }) {
			cands = append(cands, ge)
		}
	}
	var left []string
	if len(cands) > 0 {
		ids := make([]string, len(cands))
		for i, ge := range cands {
			ids[i] = ge.ID
		}
		cache, err := g.w.c.GemSortCache(group, ids)
		if err != nil {
			return optSlot{}, errf(CodeInternal, "gem sort cache: %v", err)
		}
		for i, ge := range cands {
			kept := slices.ContainsFunc(grp.Gems, func(x exposition2.SkillGemView) bool { return x.ID == ge.ID })
			if !cache.CanSupport[i] || kept {
				left = append(left, ge.Name)
				continue
			}
			pool = append(pool, pooled{ge.Name, ge.ID, 0})
		}
	}
	k := len(replace)
	if in.K != nil {
		k = *in.K
	}
	if k < 0 || k > len(pool) {
		return optSlot{}, invalidArg(fmt.Sprintf("k=%d but only %d supports are available to choose from.", k, len(pool)), nil)
	}
	n := len(pool)
	size := fmt.Sprintf("%d candidates choose %d = %.0f", n, k, binom(n, k))
	if len(left) > 0 {
		size += "; left out, already in the group or unable to support it: " + strings.Join(left[:min(len(left), 8)], ", ")
		if len(left) > 8 {
			size += fmt.Sprintf(" and %d more", len(left)-8)
		}
	}
	count := len(grp.Gems)
	g.acts = append(g.acts, act2{skills: true, stage: func(c *exposition2.Calculator, sel []int) (bool, error) {
		var freed []int
		for _, at := range replace {
			if !slices.ContainsFunc(sel, func(p int) bool { return pool[p].at == at }) {
				freed = append(freed, at)
			}
		}
		changed, end := false, count
		for _, p := range sel {
			if pool[p].at > 0 {
				continue
			}
			changed = true
			at := end + 1
			if len(freed) > 0 {
				at, freed = freed[0], freed[1:]
			} else {
				end++
			}
			if err := c.SetGem(group, at, pool[p].id); err != nil {
				return changed, err
			}
		}
		slices.Sort(freed)
		for _, at := range slices.Backward(freed) {
			changed = true
			if err := c.RemoveGem(group, at); err != nil {
				return changed, err
			}
		}
		return changed, nil
	}})
	return optSlot{
		name: fmt.Sprintf("supports g%d", group), kind: slotExact, n: n, k: k, start: seq(k),
		label: func(sel []int) any {
			names := make([]string, len(sel))
			for i, p := range sel {
				names[i] = pool[p].name
			}
			return names
		},
		sizeMsg: size,
		moveMsg: fmt.Sprintf("%d candidates choose %d needs %d swaps per sweep", n, k, k*(n-k)),
	}, nil
}

// gemQualityMax2 is the quality the PoE2 skills tab rates a gem at (SkillsTab.lua:965-966); PoE2 has no Awakened gems,
// and a corrupted gem's level is the Corrupt dropdown's, which gem slots do not vary.
const gemQualityMax2 = 20

var gemMaxLevels2 = sync.OnceValue(func() map[string]int {
	out := make(map[string]int, len(poe2.Gems))
	for _, g := range poe2.Gems {
		out[g.ID] = int(g.NaturalMaxLevel)
	}
	return out
})

// gemSlot varies one gem's level, up to its natural maximum, and its quality, up to 20, as edit_skills set_gem_level
// sets them; the current pair is always a choice.
func (g *opt2) gemSlot(in optSlotIn) (optSlot, *ToolError) {
	group, grp, e := g.group2(in.Group)
	if e != nil {
		return optSlot{}, e
	}
	if in.Gem == "" {
		return optSlot{}, invalidArg("A gem slot needs gem.", nil)
	}
	if in.Corrupted {
		return optSlot{}, poe2Unsupported("optimize gem corrupted", "A PoE2 gem slot varies level up to the gem's maximum and quality up to 20; drop corrupted.")
	}
	at, e := gemIndex(grp, group, in.Gem)
	if e != nil {
		return optSlot{}, e
	}
	gem := grp.Gems[at-1]
	if gem.Generated {
		return optSlot{}, errf(CodeInvalidValue, "%s is granted by %s; its level and quality are not editable.", gem.Name, grp.Source)
	}
	natural := gemMaxLevels2()[gem.ID]
	if natural < 1 {
		natural = 20
	}
	for _, l := range in.Levels {
		if l < 1 || l > natural {
			e := errf(CodeInvalidValue, "%s cannot be level %d.", gem.Name, l)
			e.Allowed = []any{fmt.Sprintf("1-%d", natural)}
			return optSlot{}, e
		}
	}
	for _, q := range in.Qualities {
		if q < 0 || q > gemQualityMax2 {
			e := errf(CodeInvalidValue, "%s cannot have %d%% quality.", gem.Name, q)
			e.Allowed = []any{fmt.Sprintf("0-%d", gemQualityMax2)}
			return optSlot{}, e
		}
	}
	cur := gemPair{gem.Level, int(gem.Quality)}
	levels, qualities := in.Levels, in.Qualities
	if len(levels) == 0 {
		levels = []int{cur.level, natural}
	}
	if len(qualities) == 0 {
		qualities = []int{cur.quality, gemQualityMax2}
	}
	pairs := []gemPair{cur}
	for _, l := range levels {
		for _, q := range qualities {
			if p := (gemPair{l, q}); !slices.Contains(pairs, p) {
				pairs = append(pairs, p)
			}
		}
	}
	g.acts = append(g.acts, act2{skills: true, stage: func(c *exposition2.Calculator, sel []int) (bool, error) {
		if sel[0] == 0 {
			return false, nil
		}
		p := pairs[sel[0]]
		if err := c.SetGemLevel(group, at, p.level); err != nil {
			return true, err
		}
		return true, c.SetGemQuality(group, at, p.quality)
	}})
	return optSlot{
		name: fmt.Sprintf("gem g%d %s", group, gem.Name), kind: slotOne, n: len(pairs), start: []int{0},
		label: func(sel []int) any {
			p := pairs[sel[0]]
			return fmt.Sprintf("%s level %d quality %d", gem.Name, p.level, p.quality)
		},
		sizeMsg: fmt.Sprintf("%d level and quality pairs", len(pairs)),
		moveMsg: fmt.Sprintf("%d level and quality pairs", len(pairs)),
	}, nil
}

// nodes2 is a nodes slot on a PoE2 build: passives to add, each with the path a click on it takes, and allocated
// passives to remove with the nodes that depend on them, as edit_tree allocates and deallocates them.
type nodes2 struct {
	idx     tree2IndexT
	adds    []tree2Node
	removes []tree2Node
	// branch marks a removal of the dead end that ends at the node, by its index in removes
	branch map[int]bool
}

// allocOf is the spec's allocated nodes as the last edit left them.
func allocOf(c *exposition2.Calculator) map[int]bool {
	out := map[int]bool{}
	if st, err := c.TreeState(); err == nil {
		for _, id := range st.Alloc {
			out[id] = true
		}
	}
	return out
}

// stage makes a selection's edits on c, removals first, and returns how many edits changed the tree. A removal clicks the
// allocated node (or the top of its dead end), which deallocates the nodes that depend on it; an add clicks the node,
// which allocates its path, or allocates an attribute node as the attribute popup does with the spec's attribute.
func (t *nodes2) stage(c *exposition2.Calculator, sel []int) (int, error) {
	clicks := 0
	click := func(id int) error {
		r, err := c.ClickNode(id, false, 0, false, 0, nil)
		if tree2.ClickResult(r) == tree2.ClickChanged {
			clicks++
		}
		return err
	}
	for _, p := range sel {
		if p < len(t.adds) {
			continue
		}
		r := p - len(t.adds)
		id := t.removes[r].ID
		alloc := allocOf(c)
		if !alloc[id] {
			continue
		}
		if t.branch[r] {
			if top := t.leafTop(c, alloc, id); top != 0 {
				id = top
			}
		}
		if err := click(id); err != nil {
			return clicks, err
		}
	}
	for _, p := range sel {
		if p >= len(t.adds) {
			continue
		}
		n := t.adds[p]
		if allocOf(c)[n.ID] {
			continue
		}
		if n.kind() == "attribute" {
			attr := 1
			if st, err := c.TreeState(); err == nil && st.AttributeIndex > 0 {
				attr = st.AttributeIndex
			}
			clicks++
			if err := c.AllocateAttributeNode(n.ID, attr, 0); err != nil {
				return clicks, err
			}
			continue
		}
		if err := click(n.ID); err != nil {
			return clicks, err
		}
	}
	return clicks, nil
}

// leafTop is the top of the allocated dead end that ends at id: the furthest node towards the class start whose
// removal takes away only id, its dependents and the path nodes that lead only to them, up to maxBranch points; 0
// when no path node leads only to id.
func (t *nodes2) leafTop(c *exposition2.Calculator, alloc map[int]bool, id int) int {
	top, cut := id, c.HoverNode(id, 0).Depends
	for {
		var out []int
		for _, o := range t.idx.byID[top].Linked {
			if alloc[o] && !slices.Contains(cut, o) {
				out = append(out, o)
			}
		}
		if len(out) != 1 {
			break
		}
		p := t.idx.byID[out[0]]
		next := c.HoverNode(out[0], 0).Depends
		if p.kind() == "start" || p.Ascendancy != "" || t.charged(next) > maxBranch {
			break
		}
		top, cut = out[0], next
	}
	if top == id {
		return 0
	}
	return top
}

// charged counts the passive points a node list costs: its nodes outside the ascendancies and the starts.
func (t *nodes2) charged(ids []int) int {
	n := 0
	for _, id := range ids {
		if m := t.idx.byID[id]; m.Ascendancy == "" && m.kind() != "start" {
			n++
		}
	}
	return n
}

func nodeLabel2(n tree2Node) string {
	return fmt.Sprintf("%s (%d)", n.Name, n.ID)
}

// nodesSlot offers passives to add and to remove on the build's own tree. The class and the ascendancy stay: a node of
// another ascendancy is refused rather than switching to it.
func (g *opt2) nodesSlot(in optSlotIn) (optSlot, *ToolError) {
	if in.Path != nil && !*in.Path {
		return optSlot{}, poe2Unsupported("optimize nodes path:false", "Drop path: a PoE2 allocation always takes the path, as a click on the tree does.")
	}
	c := g.w.c
	ts, err := c.TreeState()
	if err != nil {
		return optSlot{}, errf(CodeInternal, "tree state: %v", err)
	}
	if g.tree == nil {
		if g.tree, err = exposition2.TreeCheckpoint(c); err != nil {
			return optSlot{}, errf(CodeInternal, "tree state: %v", err)
		}
	}
	t := &nodes2{idx: tree2Nodes(treeVersion2(c)), branch: map[int]bool{}}
	alloc := allocOf(c)
	for _, cand := range in.Candidates {
		n, e := resolveNode2(c, json.RawMessage(strconv.Quote(cand)), false)
		if e != nil {
			return optSlot{}, e
		}
		switch {
		case n.kind() == "start":
			return optSlot{}, errf(CodeInvalidValue, "%s (id %d) is a start node.", n.Name, n.ID)
		case n.Ascendancy != "" && n.Ascendancy != ts.AscendClassBaseName:
			e := errf(CodeNotReachable, "%s (id %d) belongs to the %s ascendancy, not the build's.", n.Name, n.ID, n.Ascendancy)
			e.Reason = "another ascendancy"
			e.Hint = "optimize keeps the build's class and ascendancy; change them first with edit_tree."
			return optSlot{}, e
		case !alloc[n.ID] && len(c.HoverNode(n.ID, 0).Path) == 0:
			e := errf(CodeNotReachable, "%s (id %d) has no path from the allocated tree.", n.Name, n.ID)
			e.Reason = "no path"
			return optSlot{}, e
		}
		if !slices.ContainsFunc(t.adds, func(x tree2Node) bool { return x.ID == n.ID }) {
			t.adds = append(t.adds, n)
		}
	}
	for _, r := range in.Remove {
		n, e := resolveNode2(c, json.RawMessage(strconv.Quote(r)), true)
		if e != nil {
			return optSlot{}, e
		}
		if !alloc[n.ID] || n.kind() == "start" {
			return optSlot{}, errf(CodeInvalidValue, "%s (id %d) is not an allocated passive, so it cannot be removed.", n.Name, n.ID)
		}
		if !slices.ContainsFunc(t.removes, func(x tree2Node) bool { return x.ID == n.ID }) {
			t.removes = append(t.removes, n)
		}
	}
	k := len(t.adds)
	if in.K != nil {
		k = *in.K
	}
	if k < 0 || k > len(t.adds) {
		return optSlot{}, invalidArg(fmt.Sprintf("k=%d but only %d nodes are listed.", k, len(t.adds)), nil)
	}
	// a removal at the end of a dead end is offered with the path nodes that lead only to it too, which frees the
	// points a node further away needs
	points := map[int]int{}
	var seen [][]int
	for _, r := range slices.Clone(t.removes) {
		top := t.leafTop(c, alloc, r.ID)
		if top == 0 {
			continue
		}
		br := c.HoverNode(top, 0).Depends
		if slices.ContainsFunc(seen, func(x []int) bool {
			return len(x) == len(br) && !slices.ContainsFunc(x, func(id int) bool { return !slices.Contains(br, id) })
		}) {
			continue
		}
		seen = append(seen, br)
		t.branch[len(t.removes)] = true
		points[len(t.removes)] = t.charged(br)
		t.removes = append(t.removes, r)
	}
	nAdd := len(t.adds)
	sl := optSlot{name: "nodes", kind: slotUpTo, n: nAdd + len(t.removes), k: k, addN: nAdd, start: []int{}}
	removeIDs := make([]int, len(t.removes))
	for i, r := range t.removes {
		removeIDs[i] = r.ID
	}
	sl.fewest = fewestRemovals(nAdd, removeIDs, func(r int) bool { return t.branch[r] })
	sl.sizeMsg = fmt.Sprintf("subsets of up to %d of %d nodes to add, any of %d to remove (%d of them with the dead-end path that leads only to them) = %.0f; a new attribute node takes Strength, edit_tree's default, and is not searched over attributes; edit_tree op=set_attribute changes it", k, nAdd, len(t.removes), len(t.branch), math.Min(sl.count(), 1e18))
	sl.moveMsg = fmt.Sprintf("%d nodes to add and %d to remove need %d moves per sweep", nAdd, len(t.removes), sl.movesFor(sl.n))
	g.acts = append(g.acts, act2{tree: t})
	g.trees = true
	baseText := map[int]string{}
	for _, x := range ts.Text {
		baseText[x.ID] = x.Name
	}
	sl.label = func(sel []int) any {
		out := map[string]any{"add": []string{}}
		var add, rem []string
		for _, p := range sel {
			switch r := p - nAdd; {
			case p < nAdd:
				add = append(add, nodeLabel2(t.adds[p]))
			case t.branch[r]:
				rem = append(rem, fmt.Sprintf("%s with the path that leads only to it (%d points)", nodeLabel2(t.removes[r]), points[r]))
			default:
				rem = append(rem, nodeLabel2(t.removes[r]))
			}
		}
		out["add"] = nonNil(add)
		if len(t.removes) > 0 {
			out["remove"] = nonNil(rem)
		}
		removed, attrs := g.treeChange(t, alloc, baseText, sel)
		if len(rem) > 0 {
			out["removed_nodes"] = nonNil(removed)
		}
		if len(attrs) > 0 {
			out["attributes"] = attrs
		}
		return out
	}
	return sl, nil
}

// treeChange is what a selection does to the build's tree: the nodes it takes away, and the attribute each attribute
// node it allocates afresh takes.
func (g *opt2) treeChange(t *nodes2, before map[int]bool, baseText map[int]string, sel []int) ([]string, []string) {
	c := g.w.c
	clicks, err := t.stage(c, sel)
	var removed, attrs []string
	if ts, e := c.TreeState(); err == nil && e == nil {
		after := map[int]bool{}
		for _, id := range ts.Alloc {
			after[id] = true
		}
		for _, id := range slices.Sorted(maps.Keys(before)) {
			if !after[id] {
				removed = append(removed, nodeLabel2(t.idx.byID[id]))
			}
		}
		for _, x := range ts.Text {
			if n := t.idx.byID[x.ID]; n.IsAttribute && after[x.ID] && baseText[x.ID] != x.Name {
				attrs = append(attrs, fmt.Sprintf("%s: %s", nodeLabel2(n), x.Name))
			}
		}
	}
	if e := g.restore(c, false, nil, clicks); e != nil && g.fail == nil {
		g.fail = e
	}
	return removed, attrs
}
