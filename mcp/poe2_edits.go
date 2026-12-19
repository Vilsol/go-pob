package mcp

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/Vilsol/go-pob/calculator2"
	"github.com/Vilsol/go-pob/pob"
	exposition2 "github.com/Vilsol/go-pob/wasm2/exposition"
)

// gemList2 is the PoE2 gem list the skills tab offers, legacy gems last so a name picks the current one.
var gemList2 = sync.OnceValue(func() []calculator2.GemListEntry {
	list, _ := exposition2.GemList()
	sort.SliceStable(list, func(i, j int) bool { return !list[i].Legacy && list[j].Legacy })
	return list
})

func resolveGem2(name string) (calculator2.GemListEntry, *ToolError) {
	list := gemList2()
	g, ok, hits := resolveName(name, list, func(g calculator2.GemListEntry) string { return g.Name }, nil)
	if ok {
		return g, nil
	}
	if len(hits) > 1 {
		e := errf(CodeAmbiguous, "%q matches several gems.", name)
		for _, h := range hits[:min(len(hits), 8)] {
			e.Candidates = append(e.Candidates, map[string]any{"name": h.Name, "id": h.ID})
		}
		return calculator2.GemListEntry{}, e
	}
	names := make([]string, 0, len(list))
	for _, g := range list {
		names = append(names, g.Name)
	}
	return calculator2.GemListEntry{}, notFound("gem", name, suggest(name, names, 5), "Find gems with search_data kind=gem game=poe2.")
}

func (ec *edit2Ctx) groups() []exposition2.SkillGroupView {
	g, _ := ec.c.SkillGroups()
	return g
}

func (ec *edit2Ctx) group(i int) (exposition2.SkillGroupView, *ToolError) {
	groups := ec.groups()
	if i < 1 || i > len(groups) {
		e := errf(CodeInvalidValue, "There is no socket group %d.", i)
		e.Allowed = []any{fmt.Sprintf("1-%d", len(groups))}
		if len(groups) == 0 {
			e.Allowed = nil
			e.Hint = "The build has no socket groups; add one with op=add_group."
		}
		return exposition2.SkillGroupView{}, e
	}
	return groups[i-1], nil
}

// gemIndex finds a gem of the group by name, 1-based.
func gemIndex(g exposition2.SkillGroupView, group int, name string) (int, *ToolError) {
	var names []string
	for i, gem := range g.Gems {
		if norm(gem.Name) == norm(name) {
			return i + 1, nil
		}
		names = append(names, gem.Name)
	}
	return 0, notFound(fmt.Sprintf("gem in group %d", group), name, suggest(name, names, 5), "get_build section=skills lists each group's gems.")
}

func gemLine(g exposition2.SkillGemView) string {
	line := fmt.Sprintf("%s %d/%g", g.Name, g.Level, g.Quality)
	if !g.Enabled {
		line += " (disabled)"
	}
	return line
}

// setGem2 puts a gem in a group's slot (the slot past the last adds one) with the op's level and quality.
func (ec *edit2Ctx) setGem2(group, slot int, id string, op skillOp) *ToolError {
	if e := ec.do(func() error { return ec.c.SetGem(group, slot, id) }); e != nil {
		return e
	}
	if op.Level != nil {
		if e := ec.do(func() error { return ec.c.SetGemLevel(group, slot, *op.Level) }); e != nil {
			return e
		}
	}
	if op.Quality != nil {
		if e := ec.do(func() error { return ec.c.SetGemQuality(group, slot, *op.Quality) }); e != nil {
			return e
		}
	}
	if op.Enabled != nil {
		if e := ec.do(func() error { return ec.c.SetGemEnabled(group, slot, *op.Enabled) }); e != nil {
			return e
		}
	}
	return nil
}

func (ec *edit2Ctx) placed(group int, from int) string {
	g, _ := ec.group(group)
	var parts []string
	for i := from; i < len(g.Gems); i++ {
		parts = append(parts, gemLine(g.Gems[i]))
	}
	return strings.Join(parts, ", ")
}

// groupKey2 is what a socket group keeps across an item or tree edit: its source, slot, own label and gems.
func groupKey2(g exposition2.SkillGroupView) string {
	parts := make([]string, 0, 3+len(g.Gems))
	parts = append(parts, g.Source, g.Slot, g.UserLabel)
	for _, gem := range g.Gems {
		parts = append(parts, gem.Name)
	}
	return strings.Join(parts, "\x00")
}

// groupMoves2 says which socket groups the batch renumbered, added or removed: Path of Building inserts and drops
// the groups items and passives grant and renumbers the rest, its main group following its group.
func groupMoves2(before, after []exposition2.SkillGroupView) map[string]any {
	left := map[string][]int{}
	for i, g := range before {
		left[groupKey2(g)] = append(left[groupKey2(g)], i)
	}
	seen := make([]bool, len(before))
	var moved, added, removed []map[string]any
	for i, g := range after {
		k := groupKey2(g)
		if q := left[k]; len(q) > 0 {
			left[k] = q[1:]
			seen[q[0]] = true
			if q[0] != i {
				moved = append(moved, map[string]any{"from": q[0] + 1, "to": i + 1, "label": plain(g.Label)})
			}
			continue
		}
		added = append(added, map[string]any{"group": i + 1, "label": plain(g.Label), "source": g.Source})
	}
	for i, g := range before {
		if !seen[i] {
			removed = append(removed, map[string]any{"group": i + 1, "label": plain(g.Label), "source": g.Source})
		}
	}
	if len(moved)+len(added)+len(removed) == 0 {
		return nil
	}
	out := map[string]any{}
	for k, v := range map[string][]map[string]any{"renumbered": moved, "added": added, "removed": removed} {
		if len(v) > 0 {
			out[k] = v
		}
	}
	return out
}

// trackGroups2 adds groupMoves2 of the whole batch to its result.
func trackGroups2(n int, apply func(ec *edit2Ctx, i int) *ToolError) func(ec *edit2Ctx, i int) *ToolError {
	var before []exposition2.SkillGroupView
	return func(ec *edit2Ctx, i int) *ToolError {
		if i == 0 {
			before = ec.groups()
		}
		if e := apply(ec, i); e != nil {
			return e
		}
		if i == n-1 {
			if moves := groupMoves2(before, ec.groups()); moves != nil {
				if ec.extra == nil {
					ec.extra = map[string]any{}
				}
				ec.extra["socket_groups"] = moves
				if moves["renumbered"] != nil || moves["removed"] != nil {
					ec.hints = append(ec.hints, "Socket group numbers changed; use the new ones in socket_groups for edit_skills.")
				}
			}
		}
		return nil
	}
}

var skillOps2 = []string{"add_group", "set_gems", "add_gem", "remove_gem", "set_main", "enable_group", "disable_group", "remove_group", "set_gem_level"}

func (s *Server) editSkills2(args json.RawMessage) (any, *ToolError) {
	var in editSkillsIn
	if e := decode(args, schemaEditSkills, &in); e != nil {
		return nil, e
	}
	if e := checkOps(len(in.Ops), 10); e != nil {
		return nil, e
	}
	return s.runEdit2(in.Handle, in.DryRun, in.Watch, len(in.Ops), func(ec *edit2Ctx, i int) *ToolError {
		return applySkillOp2(ec, in.Ops[i])
	})
}

func applySkillOp2(ec *edit2Ctx, op skillOp) *ToolError {
	if op.Slot != "" && op.Op != "add_group" {
		return poe2Unsupported("edit_skills slot", "PoE2 gems are not socketed in items; drop slot.")
	}
	switch op.Op {
	case "add_group":
		if op.Slot != "" {
			return poe2Unsupported("edit_skills add_group slot", "PoE2 gems are not socketed in items; drop slot.")
		}
		var ids []string
		for _, name := range op.Gems {
			g, e := resolveGem2(name)
			if e != nil {
				return e
			}
			ids = append(ids, g.ID)
		}
		var group int
		if e := ec.do(func() error { var err error; group, err = ec.c.NewSocketGroup(); return err }); e != nil {
			return e
		}
		for i, id := range ids {
			if e := ec.setGem2(group, i+1, id, op); e != nil {
				return e
			}
		}
		if op.FullDPS != nil {
			if e := ec.do(func() error { return ec.c.SetSocketGroupIncludeInFullDPS(group, *op.FullDPS) }); e != nil {
				return e
			}
		}
		ec.note(fmt.Sprintf("add_group %d: %s", group, ec.placed(group, 0)))
	case "set_gems":
		g, e := ec.group(op.Group)
		if e != nil {
			return e
		}
		if len(op.Gems) == 0 {
			return invalidArg("set_gems needs gems.", nil)
		}
		first := 0
		if len(g.Gems) > 0 && g.Gems[0].Generated {
			first = 1
		}
		for i, name := range op.Gems {
			gem, e := resolveGem2(name)
			if e != nil {
				return e
			}
			slot := first + i + 1
			if slot <= len(g.Gems) && g.Gems[slot-1].ID == gem.ID {
				continue
			}
			if e := ec.setGem2(op.Group, slot, gem.ID, op); e != nil {
				return e
			}
		}
		for k := len(ec.groupsAt(op.Group).Gems); k > first+len(op.Gems); k-- {
			if e := ec.do(func() error { return ec.c.RemoveGem(op.Group, k) }); e != nil {
				return e
			}
		}
		if op.FullDPS != nil {
			if e := ec.do(func() error { return ec.c.SetSocketGroupIncludeInFullDPS(op.Group, *op.FullDPS) }); e != nil {
				return e
			}
		}
		ec.note(fmt.Sprintf("set_gems %d: %s", op.Group, ec.placed(op.Group, first)))
	case "add_gem":
		g, e := ec.group(op.Group)
		if e != nil {
			return e
		}
		gem, e := resolveGem2(op.Gem)
		if e != nil {
			return e
		}
		slot := len(g.Gems) + 1
		if e := ec.setGem2(op.Group, slot, gem.ID, op); e != nil {
			return e
		}
		ec.note(fmt.Sprintf("add_gem %d: %s", op.Group, ec.placed(op.Group, slot-1)))
	case "remove_gem":
		g, e := ec.group(op.Group)
		if e != nil {
			return e
		}
		k, e := gemIndex(g, op.Group, op.Gem)
		if e != nil {
			return e
		}
		if g.Gems[k-1].Generated {
			return errf(CodeInvalidValue, "%s is granted by %s and cannot be removed.", g.Gems[k-1].Name, g.Source)
		}
		if e := ec.do(func() error { return ec.c.RemoveGem(op.Group, k) }); e != nil {
			return e
		}
		ec.note(fmt.Sprintf("remove_gem %d: %s", op.Group, g.Gems[k-1].Name))
	case "set_main":
		if _, e := ec.group(op.Group); e != nil {
			return e
		}
		if e := ec.do(func() error { ec.c.SetMainSocketGroup(op.Group); return nil }); e != nil {
			return e
		}
		if op.Gem != "" {
			skills := ec.out.SocketGroups[op.Group-1].Skills
			k := slices.IndexFunc(skills, func(s string) bool { return norm(s) == norm(op.Gem) })
			if k < 0 {
				return notFound(fmt.Sprintf("active skill in group %d", op.Group), op.Gem, suggest(op.Gem, skills, 5), "")
			}
			if e := ec.do(func() error { ec.c.SetMainActiveSkill(k + 1); return nil }); e != nil {
				return e
			}
		}
		line := fmt.Sprintf("set_main %d", op.Group)
		if ms := mainSkill2(&poe2Calc{c: ec.c, out: ec.out}); ms != nil {
			line += ": " + ms.Name
		}
		ec.note(line)
	case "enable_group", "disable_group":
		if _, e := ec.group(op.Group); e != nil {
			return e
		}
		on := op.Op == "enable_group"
		if e := ec.do(func() error { return ec.c.SetSocketGroupEnabled(op.Group, on) }); e != nil {
			return e
		}
		ec.note(fmt.Sprintf("%s %d", op.Op, op.Group))
	case "remove_group":
		g, e := ec.group(op.Group)
		if e != nil {
			return e
		}
		if e := ec.do(func() error { return ec.c.DeleteSocketGroup(op.Group) }); e != nil {
			return e
		}
		ec.note(fmt.Sprintf("remove_group %d (%s)", op.Group, plain(g.Label)))
	case "set_gem_level":
		g, e := ec.group(op.Group)
		if e != nil {
			return e
		}
		k, e := gemIndex(g, op.Group, op.Gem)
		if e != nil {
			return e
		}
		if op.Level == nil && op.Quality == nil {
			return invalidArg("set_gem_level needs level and/or quality.", nil)
		}
		if op.Level != nil {
			if e := ec.do(func() error { return ec.c.SetGemLevel(op.Group, k, *op.Level) }); e != nil {
				return e
			}
		}
		if op.Quality != nil {
			if e := ec.do(func() error { return ec.c.SetGemQuality(op.Group, k, *op.Quality) }); e != nil {
				return e
			}
		}
		ec.note(fmt.Sprintf("set_gem_level %d: %s", op.Group, gemLine(ec.groupsAt(op.Group).Gems[k-1])))
	case "set_slot", "set_part":
		return poe2Unsupported("edit_skills "+op.Op, "")
	default:
		return invalidArg(fmt.Sprintf("Unknown op %q.", op.Op), skillOps2)
	}
	return nil
}

func (ec *edit2Ctx) groupsAt(i int) exposition2.SkillGroupView {
	g, _ := ec.group(i)
	return g
}

var itemOps2 = []string{"equip_unique", "craft", "equip_text", "unequip", "set_flask_active"}

func (s *Server) editItems2(args json.RawMessage) (any, *ToolError) {
	var in editItemsIn
	if e := decode(args, schemaEditItems, &in); e != nil {
		return nil, e
	}
	if e := checkOps(len(in.Ops), 10); e != nil {
		return nil, e
	}
	return s.runEdit2(in.Handle, in.DryRun, in.Watch, len(in.Ops), trackGroups2(len(in.Ops), func(ec *edit2Ctx, i int) *ToolError {
		return applyItemOp2(ec, in.Ops[i])
	}))
}

func (ec *edit2Ctx) page() (*exposition2.ItemsPageView, *ToolError) {
	p, err := ec.c.ItemsPage()
	if err != nil {
		return nil, errf(CodeInternal, "items page: %v", err)
	}
	return p, nil
}

// itemSlot2 is a slot the item ops take and list: every slot the items tab shows, the tree's jewel sockets included.
func itemSlot2(sl exposition2.ItemSlotView) bool { return sl.Parent == "" }

// slot2 resolves a slot name against the items tab's shown slots.
func slot2(page *exposition2.ItemsPageView, name string) (exposition2.ItemSlotView, *ToolError) {
	var names []string
	for _, sl := range page.Slots {
		if !itemSlot2(sl) {
			continue
		}
		if norm(sl.Name) == norm(name) || norm(sl.Label) == norm(name) {
			return sl, nil
		}
		names = append(names, sl.Name)
	}
	e := errf(CodeInvalidSlot, "No item slot %q.", name)
	e.ValidSlots = names
	return exposition2.ItemSlotView{}, e
}

func fitsFor(page *exposition2.ItemsPageView, id int) []string {
	var out []string
	for _, sl := range page.Slots {
		if slices.Contains(sl.Choices, id) && itemSlot2(sl) {
			out = append(out, sl.Name)
		}
	}
	return out
}

var uniqueNames2 = sync.OnceValue(func() []string {
	db := calculator2.ItemDB(calculator2.ItemDBUnique)
	out := make([]string, 0, len(db))
	for name := range db {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
})

func resolveUnique2(name string) (string, *ToolError) {
	list := uniqueNames2()
	title := func(n string) string { t, _, _ := strings.Cut(n, ","); return t }
	if u, ok, hits := resolveName(name, list, title, func(n string) string { return n }); ok {
		return u, nil
	} else if len(hits) > 1 {
		e := errf(CodeAmbiguous, "%q matches several uniques.", name)
		for _, h := range hits[:min(len(hits), 8)] {
			e.Candidates = append(e.Candidates, map[string]any{"name": h})
		}
		return "", e
	}
	return "", notFound("unique", name, suggest(name, list, 5), "Find uniques with search_data kind=unique game=poe2.")
}

// equipDisplay adds the editor's item to the build in slot, the first slot it fits when slot is "".
func (ec *edit2Ctx) equipDisplay(slot, what string) *ToolError {
	page, e := ec.page()
	if e != nil {
		return e
	}
	if page.Display == nil {
		return errf(CodeParseError, "The item did not open in the editor.")
	}
	var fits []string
	for _, sl := range page.Slots {
		if itemSlot2(sl) && slices.Contains(page.Display.Fits, sl.Name) {
			fits = append(fits, sl.Name)
		}
	}
	if slot == "" {
		if len(fits) == 0 {
			e := errf(CodeInvalidSlot, "%s fits no item slot.", what)
			return e
		}
		slot = fits[0]
	} else {
		sl, e := slot2(page, slot)
		if e != nil {
			e.ValidSlots = fits
			return e
		}
		if !slices.Contains(fits, sl.Name) {
			e := errf(CodeInvalidSlot, "%s cannot go in %s.", what, sl.Name)
			e.ValidSlots = fits
			return e
		}
		slot = sl.Name
	}
	if e := ec.do(func() error { _, err := ec.c.AddDisplayItem(slot); return err }); e != nil {
		return e
	}
	ec.note(fmt.Sprintf("%s in %s", what, slot))
	return nil
}

// weaponSetOf2 is the weapon set a weapon slot name belongs to, 0 for any other slot: "Weapon 1" is set 1,
// "Weapon 1 Swap" set 2 and "Weapon 1 Set 3" set 3, as PoB-PoE2 names them.
func weaponSetOf2(slot string) int {
	n := norm(slot)
	switch {
	case !strings.HasPrefix(n, "weapon"):
		return 0
	case strings.Contains(n, "set 3"):
		return 3
	case strings.Contains(n, "swap"):
		return 2
	}
	return 1
}

// applyItemOp2 runs an op on a weapon slot of another weapon set with that set active, as the items tab only shows
// the active set's weapon slots, then makes the build's own set active again.
func applyItemOp2(ec *edit2Ctx, op itemOp) *ToolError {
	e := applyItemOp2InSet(ec, op)
	if e == nil || e.Code != CodeInvalidSlot || len(e.ValidSlots) == 0 {
		return e
	}
	page, pe := ec.page()
	if pe != nil {
		return pe
	}
	set := weaponSetOf2(op.Slot)
	if set == 0 || set == page.WeaponSet {
		sets := [][]string{1: {"Weapon 1", "Weapon 2"}, 2: {"Weapon 1 Swap", "Weapon 2 Swap"}, 3: {"Weapon 1 Set 3", "Weapon 2 Set 3"}}
		var other []string
		for _, fit := range e.ValidSlots {
			for k, active := range sets[min(max(page.WeaponSet, 1), 3)] {
				if fit != active {
					continue
				}
				for set := 1; set <= min(page.WeaponSetCount, 3); set++ {
					if set != page.WeaponSet {
						other = append(other, sets[set][k])
					}
				}
			}
		}
		e.ValidSlots = append(e.ValidSlots, other...)
		return e
	}
	if set > page.WeaponSetCount {
		return errf(CodeInvalidSlot, "%q is weapon set %d; this build has %d weapon sets.", op.Slot, set, page.WeaponSetCount)
	}
	own := page.WeaponSet
	if e := ec.do(func() error { return ec.c.SetWeaponSet(set) }); e != nil {
		return e
	}
	e = applyItemOp2InSet(ec, op)
	if back := ec.do(func() error { return ec.c.SetWeaponSet(own) }); back != nil && e == nil {
		return back
	}
	return e
}

func applyItemOp2InSet(ec *edit2Ctx, op itemOp) *ToolError {
	switch op.Op {
	case "equip_unique":
		name, e := resolveUnique2(op.Name)
		if e != nil {
			return e
		}
		raw, err := exposition2.ItemDBRaw(string(calculator2.ItemDBUnique), name)
		if err != nil {
			return errf(CodeInternal, "unique %s: %v", name, err)
		}
		if e := ec.do(func() error { return ec.c.OpenItemText(raw, true) }); e != nil {
			return e
		}
		return ec.equipDisplay(op.Slot, "equip_unique "+name)
	case "equip_text":
		if strings.TrimSpace(op.Text) == "" {
			return invalidArg("equip_text needs text.", nil)
		}
		if err := ec.c.OpenItemText(op.Text, false); err != nil {
			e := errf(CodeParseError, "The item text does not parse: %v", err)
			return e
		}
		page, e := ec.page()
		if e != nil {
			return e
		}
		what := "equip_text"
		if page.Display != nil {
			n, _ := itemNames(page.Display.Item)
			what += " " + n
		}
		return ec.equipDisplay(op.Slot, what)
	case "craft":
		if len(op.Affixes) > 0 || op.Sockets != "" {
			return poe2Unsupported("edit_items craft affixes", "On PoE2 craft takes a base only; equip_text the whole item text to give it mods.")
		}
		if op.Base == "" {
			return invalidArg("craft needs base.", nil)
		}
		var bases []string
		names := map[string]bool{}
		for _, g := range exposition2.CraftBases() {
			bases = append(bases, g.Bases...)
		}
		for _, b := range bases {
			names[b] = true
		}
		// a plain name crafts the name's default base, as an item text naming it does
		for _, typ := range calculator2.ItemBaseTypeList() {
			for _, e := range calculator2.ItemBaseLists()[typ] {
				if !names[e.Name] {
					names[e.Name] = true
					bases = append(bases, e.Name)
				}
			}
		}
		base, ok, _ := resolveName(op.Base, bases, func(s string) string { return s }, nil)
		if !ok {
			return notFound("base", op.Base, suggest(op.Base, bases, 5), "Find bases with search_data kind=base game=poe2.")
		}
		if e := ec.do(func() error { return ec.c.CraftDisplayItem(3, "New Item", base) }); e != nil {
			return e
		}
		return ec.equipDisplay(op.Slot, "craft Rare "+base)
	case "unequip":
		page, e := ec.page()
		if e != nil {
			return e
		}
		sl, e := slot2(page, op.Slot)
		if e != nil {
			return e
		}
		if sl.ItemID == 0 {
			ec.note(sl.Name + " is already empty")
			return nil
		}
		if e := ec.do(func() error { return ec.c.SetSlotItem(sl.Name, 0) }); e != nil {
			return e
		}
		ec.note("unequip " + sl.Name)
	case "set_flask_active":
		page, e := ec.page()
		if e != nil {
			return e
		}
		sl, e := slot2(page, op.Slot)
		if e != nil {
			return e
		}
		if !sl.Activatable {
			e := errf(CodeInvalidSlot, "%s is not a flask or charm slot.", sl.Name)
			for _, x := range page.Slots {
				if x.Activatable {
					e.ValidSlots = append(e.ValidSlots, x.Name)
				}
			}
			return e
		}
		on := op.Active == nil || *op.Active
		if e := ec.do(func() error { return ec.c.SetSlotActive(sl.Name, on) }); e != nil {
			return e
		}
		ec.note(fmt.Sprintf("set_flask_active %s %v", sl.Name, on))
	case "socket_jewel":
		return poe2Unsupported("edit_items socket_jewel", "")
	default:
		return invalidArg(fmt.Sprintf("Unknown op %q.", op.Op), itemOps2)
	}
	return nil
}

var buildOps2 = []string{"set_level", "set_config", "unset_config", "set_notes", "append_notes"}

func (s *Server) editBuild2(args json.RawMessage) (any, *ToolError) {
	var in editBuildIn
	if e := decode(args, schemaEditBuild, &in); e != nil {
		return nil, e
	}
	if e := checkOps(len(in.Ops), 20); e != nil {
		return nil, e
	}
	return s.runEdit2(in.Handle, in.DryRun, in.Watch, len(in.Ops), func(ec *edit2Ctx, i int) *ToolError {
		return applyBuildOp2(ec, in.Ops[i])
	})
}

func configValueOf(in pob.Input) calculator2.ConfigValue {
	switch {
	case in.Number != nil:
		return calculator2.ConfigValue{Number: *in.Number, IsNumber: true}
	case in.Boolean != nil:
		return calculator2.ConfigValue{Boolean: *in.Boolean, IsBoolean: true}
	case in.String != nil:
		return calculator2.ConfigValue{String: *in.String, IsString: true}
	}
	return calculator2.ConfigValue{}
}

func applyBuildOp2(ec *edit2Ctx, op buildOp) *ToolError {
	switch op.Op {
	case "set_level":
		if op.Level == nil || *op.Level < 1 || *op.Level > 100 {
			e := errf(CodeInvalidValue, "level must be 1-100.")
			e.Allowed = []any{"1-100"}
			return e
		}
		if e := ec.do(func() error { ec.c.SetLevel(*op.Level); return nil }); e != nil {
			return e
		}
		ec.note(fmt.Sprintf("set_level %d", *op.Level))
	case "set_bandit", "set_pantheon":
		return poe2Unsupported("edit_build "+op.Op, "Path of Exile 2 has no bandits or pantheon.")
	case "set_config", "unset_config":
		if op.Var == "" {
			return invalidArg(op.Op+" needs var.", nil)
		}
		if op.Var == "customMods" {
			return setCustomMods2(ec, op)
		}
		if _, kept := ec.out.ConfigInputs[op.Var]; kept && op.Op == "unset_config" && !configVars2()[op.Var] {
			if e := ec.do(func() error { ec.c.SetConfigInput(op.Var, calculator2.ConfigValue{}, true); return nil }); e != nil {
				return e
			}
			ec.note("unset_config " + op.Var + " (no option reads it)")
			return nil
		}
		o, e := resolveConfigIn(configOptionsPoE2(), op.Var)
		if e != nil {
			if e.Hint != "" {
				e.Hint = "Retry with a var from search_data kind=config game=poe2."
			}
			return e
		}
		if op.Op == "unset_config" {
			if e := ec.do(func() error { ec.c.SetConfigInput(o.Var, calculator2.ConfigValue{}, true); return nil }); e != nil {
				return e
			}
			ec.note("unset_config " + o.Var)
			return nil
		}
		if op.Value == nil {
			return invalidArg("set_config needs value.", nil)
		}
		in, isDefault, e := configInput(o, op.Value)
		if e != nil {
			return e
		}
		v := configValueOf(in)
		if e := ec.do(func() error { ec.c.SetConfigInput(o.Var, v, isDefault); return nil }); e != nil {
			return e
		}
		ec.note(fmt.Sprintf("set_config %s (%s) = %v", o.Var, o.cleanLabel(), op.Value))
	case "set_notes", "append_notes":
		text := op.Text
		if op.Op == "append_notes" {
			if notes := ec.c.Notes(); notes != "" {
				text = notes + "\n" + text
			}
		}
		if e := ec.do(func() error { ec.c.SetNotes(text); return nil }); e != nil {
			return e
		}
		ec.note(op.Op)
	default:
		return invalidArg(fmt.Sprintf("Unknown op %q.", op.Op), buildOps2)
	}
	return nil
}

// setCustomMods2 sets the active config set's first custom modifier block, which the calculation parses as PoB-PoE2's
// ConfigTab does (calc_setup's custom modifier lines); unset_config clears every block.
func setCustomMods2(ec *edit2Ctx, op buildOp) *ToolError {
	if op.Op == "unset_config" {
		if e := ec.do(func() error { ec.c.SetCustomModifierBlocks(nil); return nil }); e != nil {
			return e
		}
		ec.note("unset_config customMods")
		return nil
	}
	text, ok := op.Value.(string)
	if !ok {
		return invalidArg("customMods takes a string: one modifier per line.", nil)
	}
	blocks := ec.c.CustomModifierBlocks()
	if len(blocks) == 0 {
		blocks = []exposition2.CustomBlock{{Title: "Default", Enabled: true}}
	}
	blocks[0].Text = text
	if e := ec.do(func() error { ec.c.SetCustomModifierBlocks(blocks); return nil }); e != nil {
		return e
	}
	ec.note("set_config customMods")
	return nil
}
