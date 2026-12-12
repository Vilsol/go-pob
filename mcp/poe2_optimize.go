package mcp

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/Vilsol/go-pob/calculator2"
	"github.com/Vilsol/go-pob/data/poe2"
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
		return nil, poe2Unsupported("optimize prices", "Path of Exile 2 builds have no prices: drop BuildCost, cost_budget, allow_unknown_price, rank_by and fit_budget.")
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
		nodes: func(optSlotIn) (optSlot, *ToolError) {
			return optSlot{}, poe2Unsupported("optimize kind=nodes", "On a PoE2 build optimize item, supports and gem slots; rank passives with rank_candidates kind=nodes.")
		},
	})
	if e != nil {
		return nil, e
	}
	page, err := w.c.ItemsPage()
	if err != nil {
		return nil, errf(CodeInternal, "items page: %v", err)
	}
	for _, sl := range page.Slots {
		if i := slices.IndexFunc(g.acts, func(a act2) bool { return !a.skills && a.slot == sl.Name }); i >= 0 {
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

func (g *opt2) build(st state) (any, string) { return st, st.key() }

// stage makes a state's edits on c: skills, then items in slot order. It reports whether it edited the skills, the
// item acts it changed, and why the edits cannot make the state.
func (g *opt2) stage(c *exposition2.Calculator, st state, add bool) (bool, []int, error) {
	skills := false
	for i, a := range g.acts {
		if !a.skills {
			continue
		}
		changed, err := a.stage(c, st[i])
		skills = skills || changed
		if err != nil {
			return skills, nil, err
		}
	}
	var placed []int
	for i, a := range g.acts {
		if a.skills {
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
			return skills, placed, err
		}
	}
	return skills, placed, nil
}

func (g *opt2) measure(built any, ev *evaluation, watch []string) *ToolError {
	st := built.(state)
	c := g.w.c
	skills, placed, bad := g.stage(c, st, false)
	var text string
	if bad == nil {
		var err error
		if text, err = c.Serialize(); err != nil {
			bad = err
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
	if bad != nil {
		ev.unbuildable = bad.Error()
		return nil
	}
	p, err := calc2([]byte(text))
	if err != nil {
		return errf(CodeInternal, "the build does not calculate: %v", err)
	}
	for _, w := range watch {
		ev.vals[w] = p.value(w)
	}
	pts := pointsInfo2(p)
	ev.points = pts.Used - g.points().Used
	ev.vals[levelKey] = float64(pts.LevelNeeded)
	ev.vals[ascKey] = float64(pts.AscUsed)
	return nil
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
	if _, _, err := g.stage(w.c, st, true); err != nil {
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
