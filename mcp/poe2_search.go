package mcp

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Vilsol/go-pob/calculator2"
	"github.com/Vilsol/go-pob/data/tree2"
	exposition2 "github.com/Vilsol/go-pob/wasm2/exposition"
)

var searchKinds2 = []string{"gem", "support", "unique", "base", "node", "keystone", "affix", "config", "stat"}

func (s *Server) searchData2(args json.RawMessage) (any, *ToolError) {
	var in searchIn
	if e := decode(args, schemaSearchData, &in); e != nil {
		return nil, e
	}
	if in.Game != "" && gameOf(in.Game) == "" {
		return nil, invalidGame(in.Game)
	}
	limit, offset, e := searchPaging(in)
	if e != nil {
		return nil, e
	}
	var p *poe2Calc
	if in.Handle != "" {
		h, e := s.get(in.Handle)
		if e != nil {
			return nil, e
		}
		if !h.poe2 {
			return nil, invalidArg("handle is a Path of Exile 1 build; drop game or pass a PoE2 handle.", []string{"game", "handle"})
		}
		if p, e = h.calc2At(h.cur); e != nil {
			return nil, e
		}
	}
	var hits []hit
	switch in.Kind {
	case "gem", "support":
		hits = searchGems2(in)
	case "unique":
		hits = searchUniques2(in)
	case "base":
		hits = searchBases2(in)
	case "node", "keystone":
		hits = searchNodes2(in, p)
	case "config":
		hits = searchConfig2(in)
	case "stat":
		hits = searchStats2(in, p)
	case "mastery":
		return nil, poe2Unsupported("search_data kind=mastery", "The PoE2 tree has no masteries.")
	case "affix":
		if hits, e = searchAffixes2(in); e != nil {
			return nil, e
		}
	default:
		return nil, invalidArg(fmt.Sprintf("Unknown kind %q.", in.Kind), searchKinds2)
	}
	res := searchPage(in, hits, limit, offset)
	res["game"] = "poe2"
	if in.Kind == "affix" {
		res["affix_note"] = "One row per affix series the base rolls as a rare (spawn weight above 0), tiers listed best first: tier 1 is the highest level, as Path of Building's item editor numbers them; level is the item level the affix needs (ModItem.lua). Path of Building derives no character level requirement from affixes."
	}
	if in.Kind == "gem" || in.Kind == "support" {
		otherGemKind(res, in, len(hits), func(o searchIn) int { return len(searchGems2(o)) })
		gemLevelBasis(res, in)
	}
	return res, nil
}

// gemLevelBasis says which gem level the rows' gem_level and level_req are for.
func gemLevelBasis(res map[string]any, in searchIn) {
	if in.MaxLevelReq == nil {
		res["gem_level_basis"] = "gem_level is the gem's natural maximum, the level Path of Building adds a gem at by default; level_req is that level's requirement. Pass max_level_req for the level usable at a character level."
		return
	}
	res["gem_level_basis"] = fmt.Sprintf("gem_level is the highest level a level %d character meets the requirement of (Path of Building's match-character-level gem default); level_req is that level's requirement. max_level_req drops a gem only when its level 1 needs more, which no Path of Exile 2 gem does (level 1 needs level 0).", *in.MaxLevelReq)
}

// gemGemLevel is the level a search row shows: PoB's default gem level, or the character-level one at max_level_req.
func gemGemLevel(g calculator2.GemListEntry, in searchIn) (calculator2.GemLevelInfo, bool) {
	if in.MaxLevelReq == nil {
		return calculator2.GemLevelAt(g.ID, "normalMaximum", 0)
	}
	return calculator2.GemLevelAt(g.ID, "characterLevel", *in.MaxLevelReq)
}

func searchGems2(in searchIn) []hit {
	var out []hit
	for _, g := range gemList2() {
		if (in.Kind == "support") != g.Support {
			continue
		}
		if !hasAllTags(g.Tags, in.Tags) {
			continue
		}
		if in.MaxLevelReq != nil && int(g.LevelRequirement) > *in.MaxLevelReq {
			continue
		}
		r, ok := matchQuery(in.Query, g.Name, strings.Join(g.Tags, " "))
		if !ok {
			continue
		}
		out = append(out, hit{r, g.Name, func() map[string]any {
			row := map[string]any{"name": g.Name, "id": g.ID, "tags": g.Tags, "support": g.Support}
			if info, ok := gemGemLevel(g, in); ok {
				row["gem_level"], row["level_req"], row["max_level"] = info.Level, int(info.LevelRequirement), info.NaturalMaxLevel
				if info.Tier > 0 {
					row["tier"] = info.Tier
				}
			}
			if g.Legacy {
				row["legacy"] = true
			}
			return row
		}})
	}
	return out
}

// slotFits2 is a slot filter on an item's primary slot, "Ring 1" matching rings.
func slotFits2(slot, primary string) bool {
	if slot == "" {
		return true
	}
	want := strings.TrimRight(norm(slot), " 0123456789")
	return want == strings.TrimRight(norm(primary), " 0123456789")
}

func searchUniques2(in searchIn) []hit {
	db := calculator2.ItemDB(calculator2.ItemDBUnique)
	var out []hit
	for _, name := range uniqueNames2() {
		item := db[name]
		if item == nil || !slotFits2(in.Slot, item.GetPrimarySlot()) {
			continue
		}
		level := 0
		if item.Requirements.Level != nil {
			level = int(*item.Requirements.Level)
		}
		if in.MaxLevelReq != nil && level > *in.MaxLevelReq {
			continue
		}
		r, ok := matchQuery(in.Query, item.Title, item.BaseName)
		if !ok {
			continue
		}
		out = append(out, hit{r, name, func() map[string]any {
			row := map[string]any{"name": item.Title, "base": item.BaseName, "slot": item.GetPrimarySlot(), "level_req": level}
			if v, err := exposition2.ItemDBTooltip(string(calculator2.ItemDBUnique), name); err == nil {
				row["key_mods"] = rankKeyLines(itemLines(v), 4)
			}
			return row
		}})
	}
	return out
}

func searchBases2(in searchIn) []hit {
	var out []hit
	for _, g := range exposition2.CraftBases() {
		kind, _, _ := strings.Cut(g.Type, ":")
		if in.Slot != "" && !slotFits2(in.Slot, kind) && !(strings.HasPrefix(norm(in.Slot), "weapon") && weaponType2(kind)) {
			continue
		}
		for _, b := range g.Bases {
			r, ok := matchQuery(in.Query, b, g.Type)
			if !ok {
				continue
			}
			out = append(out, hit{r, b, func() map[string]any { return map[string]any{"name": b, "type": g.Type} }})
		}
	}
	return out
}

func weaponType2(t string) bool {
	switch t {
	case "Amulet", "Belt", "Body Armour", "Boots", "Gloves", "Helmet", "Ring", "Jewel", "Flask", "Charm", "Life Flask", "Mana Flask":
		return false
	}
	return !strings.Contains(t, "Flask") && !strings.Contains(t, "Jewel")
}

func searchNodes2(in searchIn, p *poe2Calc) []hit {
	alloc := map[int]bool{}
	asc := ""
	if p != nil {
		if st := p.treeState(); st != nil {
			for _, id := range st.Alloc {
				alloc[id] = true
			}
			asc = st.AscendClassBaseName
		}
	}
	var out []hit
	version := tree2.LatestTreeVersion
	if p != nil {
		version = treeVersion2(p.c)
	}
	for _, n := range tree2Nodes(version).list {
		k := n.kind()
		if k == "start" || in.Kind == "keystone" && k != "keystone" {
			continue
		}
		if p != nil && n.Ascendancy != "" && n.Ascendancy != asc {
			continue
		}
		r, ok := matchQuery(in.Query, n.Name, strings.Join(n.Stats, " "))
		if !ok {
			continue
		}
		out = append(out, hit{r, n.Name, func() map[string]any {
			row := map[string]any{"id": n.ID, "name": n.Name, "type": k}
			if len(n.Stats) > 0 {
				row["stats"] = n.Stats
			}
			if p != nil {
				row["allocated"] = alloc[n.ID]
				if !alloc[n.ID] {
					if path := p.c.HoverNode(n.ID, 0).Path; len(path) > 0 {
						row["path_cost"] = len(path)
					}
				}
			}
			return row
		}})
	}
	return out
}

func searchConfig2(in searchIn) []hit {
	var out []hit
	for _, o := range configOptionsPoE2() {
		r := min(rankMatch(in.Query, o.cleanLabel(), o.Section), rankMatch(in.Query, o.Var, ""))
		if r == rankNone {
			continue
		}
		out = append(out, hit{r, o.cleanLabel(), func() map[string]any {
			row := map[string]any{"var": o.Var, "label": o.cleanLabel(), "type": o.Type}
			if len(o.List) > 0 {
				var vals []any
				for _, l := range o.List {
					vals = append(vals, l.Val)
				}
				row["values"] = vals
			}
			if d := o.defaultValue(); d != nil {
				row["default"] = d
			}
			return row
		}})
	}
	return out
}

func searchStats2(in searchIn, p *poe2Calc) []hit {
	var out []hit
	for _, k := range statKeys2() {
		info := statTable2()[k]
		r := min(rankMatch(in.Query, k, ""), rankMatch(in.Query, info.Label, ""))
		if r == rankNone {
			continue
		}
		out = append(out, hit{r, k, func() map[string]any {
			row := map[string]any{"key": info.Key, "label": info.Label}
			if info.Group != "" {
				row["group"] = info.Group
			}
			return row
		}})
	}
	if p == nil {
		return out
	}
	extra := map[string]float64{}
	for k, v := range p.out.Output {
		extra[k] = v
	}
	for k, v := range p.out.Minion {
		extra["Minion"+k] = v
	}
	for k, v := range extra {
		if _, ok := statTable2()[k]; ok {
			continue
		}
		if r := rankMatch(in.Query, k, ""); r != rankNone {
			out = append(out, hit{r, k, func() map[string]any {
				return map[string]any{"key": k, "value": round(v), "group": "output"}
			}})
		}
	}
	return out
}

// searchAffixes2 lists the affix series a base rolls, each with its tiers.
func searchAffixes2(in searchIn) ([]hit, *ToolError) {
	if in.Base == "" {
		return nil, invalidArg("kind=affix needs base (an item base, e.g. Gold Ring).", nil)
	}
	var names []string
	base := ""
	for _, g := range exposition2.CraftBases() {
		for _, b := range g.Bases {
			names = append(names, b)
			if norm(b) == norm(in.Base) {
				base = b
			}
		}
	}
	if base == "" {
		e := errf(CodeInvalidValue, "No PoE2 base %q.", in.Base)
		e.DidYouMean = suggest(in.Base, names, 5)
		e.Hint = "search_data kind=base game=poe2 lists the bases."
		return nil, e
	}
	affixes, ok := exposition2.BaseAffixes(base)
	if !ok {
		return nil, errf(CodeInvalidValue, "%s cannot be crafted.", base)
	}
	type series struct {
		label, typ string
		tiers      []map[string]any
	}
	var order []*series
	byKey := map[string]*series{}
	for _, a := range affixes {
		label := affixNumberRe.ReplaceAllString(affixRangeRe.ReplaceAllString(strings.Join(a.Lines, " / "), "#"), "#")
		k := a.Type + label
		sr, ok := byKey[k]
		if !ok {
			sr = &series{label: label, typ: a.Type}
			byKey[k] = sr
			order = append(order, sr)
		}
		sr.tiers = append(sr.tiers, map[string]any{"tier": a.Tier, "level": a.Level, "affix": a.Affix, "text": strings.Join(a.Lines, " / "), "id": a.ID})
	}
	var out []hit
	for _, sr := range order {
		r, ok := matchQuery(in.Query, sr.label, sr.typ)
		if !ok {
			continue
		}
		out = append(out, hit{r, sr.label, func() map[string]any {
			return map[string]any{"label": sr.label, "type": sr.typ, "tiers": sr.tiers}
		}})
	}
	return out, nil
}
