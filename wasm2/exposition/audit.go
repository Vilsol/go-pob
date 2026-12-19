package exposition

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/Vilsol/go-pob/calculator2"
	"github.com/Vilsol/go-pob/data/poe2"
)

// GemAssignmentWarnings is the sidebar's lineage support and gem group warnings. It is not exposed to JS.
func GemAssignmentWarnings(c *Calculator) []string {
	if c.env == nil {
		return nil
	}
	return calculator2.GemAssignmentWarnings(c.env)
}

// ItemAudit is what the realism audit reads of one equipped magic, rare or other item.
type ItemAudit struct {
	Slot   string
	Name   string
	Rarity string
	// LevelReq is item.requirements.level (Item.lua:1800-1819): the base's, a crafted affix's or a socketed rune's.
	LevelReq  int
	RuneLevel int
	// Prefixes and Suffixes are the explicit lines known to be each, Unknown the ones neither a flag nor the base's
	// affix table decides; a line that continues an affix already counted is in none of them.
	Prefixes, Suffixes, Unknown int
	// PrefixLimit and SuffixLimit are Item.lua:1832-1846's limits for a magic or rare item; 0 for other rarities.
	PrefixLimit, SuffixLimit int
	UnknownLines             []string
	// Crafted is a rare's {crafted} lines, which its counts leave out: ladder rares carry them beside six affixes.
	Crafted int
	// Jewel is an item of type Jewel, whose counts the audit does not judge.
	Jewel bool
}

var affixNumberRe = regexp.MustCompile(`\(-?[\d.]+-[\d.]+\)|-?[\d.]+`)

func affixShape(line string) string {
	return strings.ToLower(affixNumberRe.ReplaceAllString(line, "#"))
}

// ItemAudits lists the equipped items the items tab shows. It is not exposed to JS.
func ItemAudits(c *Calculator) ([]ItemAudit, error) {
	view, err := c.EquippedItems()
	if err != nil {
		return nil, err
	}
	out := make([]ItemAudit, 0, len(view.Items))
	for _, v := range view.Items {
		item := c.items.Items[v.ID]
		if item == nil {
			continue
		}
		a := ItemAudit{Slot: v.Slot, Name: item.Name, Rarity: item.Rarity, RuneLevel: int(item.Requirements.RuneLevel)}
		if item.Requirements.Level != nil {
			a.LevelReq = int(*item.Requirements.Level)
		}
		a.Jewel = item.Type == "Jewel"
		if item.Rarity == "MAGIC" || item.Rarity == "RARE" {
			a.PrefixLimit, a.SuffixLimit = affixLimits(item)
			countAffixes(item, &a)
		}
		out = append(out, a)
	}
	return out, nil
}

// affixLimits is the prefix and suffix limit Item.lua:1832-1846 gives a crafted item, for any magic or rare item.
//
//pob2:block:src/Classes/Item.lua:1832-1846
func affixLimits(item *calculator2.Item) (int, int) {
	clamp := func(limit *int, add, hi int) int {
		n := add
		if limit != nil {
			n += *limit
		}
		return max(min(n, hi), 0)
	}
	if item.Rarity == "MAGIC" {
		if item.PrefixLimit != nil || item.SuffixLimit != nil {
			return clamp(item.PrefixLimit, 1, 2), clamp(item.SuffixLimit, 1, 2)
		}
		return 1, 1
	}
	limit := 6
	if item.Type == "Jewel" && !(item.Base != nil && item.Base.SubType == "Abyss" && item.Corrupted) {
		limit = 4
	}
	if item.PrefixLimit != nil || item.SuffixLimit != nil {
		return clamp(item.PrefixLimit, limit/2, limit), clamp(item.SuffixLimit, limit/2, limit)
	}
	return limit / 2, limit / 2
}

// countAffixes sorts an item's explicit lines into prefixes and suffixes: a crafted item's affix lists, else each
// line's {prefix}/{suffix} flag, else the affixes of the base's table whose wording matches the line, when they all
// have one type. The table's spawn weights are not read: ladder items carry the type a weight of 0 leaves out. Lines
// of one multi-line affix count once.
func countAffixes(item *calculator2.Item, a *ItemAudit) {
	if item.Crafted {
		for _, affix := range item.Prefixes {
			if affix.ModID != "None" {
				a.Prefixes++
			}
		}
		for _, affix := range item.Suffixes {
			if affix.ModID != "None" {
				a.Suffixes++
			}
		}
		return
	}
	var table []*poe2.ItemMod
	affixes := item.Affixes()
	for n := range affixes {
		if m := &affixes[n]; m.Type == "Prefix" || m.Type == "Suffix" {
			table = append(table, m)
		}
	}
	mls := activeLines(item)
	lines := make([]string, len(mls))
	shapes := make([]string, len(mls))
	for i, ml := range mls {
		lines[i] = item.RangedLine(ml)
		shapes[i] = affixShape(lines[i])
	}
	continued := make([]bool, len(lines))
	for i, ml := range mls {
		if continued[i] {
			continue
		}
		if ml.Crafted && item.Rarity == "RARE" {
			a.Crafted++
			continue
		}
		switch {
		case ml.Prefix:
			a.Prefixes++
			continue
		case ml.Suffix:
			a.Suffixes++
			continue
		}
		var kinds []string
		var multi *poe2.ItemMod
		for _, m := range table {
			for _, l := range m.Lines {
				if affixShape(l) != shapes[i] {
					continue
				}
				if !containsString(kinds, m.Type) {
					kinds = append(kinds, m.Type)
				}
				if len(m.Lines) > 1 && multi == nil && otherLinesPresent(m, l, shapes, i) {
					multi = m
				}
				break
			}
		}
		if multi != nil {
			for _, l := range multi.Lines {
				for j := i + 1; j < len(shapes); j++ {
					if !continued[j] && shapes[j] == affixShape(l) && affixShape(l) != shapes[i] {
						continued[j] = true
						break
					}
				}
			}
		}
		switch {
		case len(kinds) == 1 && kinds[0] == "Prefix":
			a.Prefixes++
		case len(kinds) == 1 && kinds[0] == "Suffix":
			a.Suffixes++
		default:
			a.Unknown++
			a.UnknownLines = append(a.UnknownLines, lines[i])
		}
	}
}

func activeLines(item *calculator2.Item) []*calculator2.ModLine {
	var out []*calculator2.ModLine
	for _, ml := range item.ExplicitModLines {
		if !ml.Disabled {
			out = append(out, ml)
		}
	}
	return out
}

// otherLinesPresent is whether every other line of a multi-line affix is on the item after line i.
func otherLinesPresent(m *poe2.ItemMod, matched string, shapes []string, i int) bool {
	for _, l := range m.Lines {
		if l == matched {
			continue
		}
		found := false
		for j := i + 1; j < len(shapes); j++ {
			if shapes[j] == affixShape(l) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// BaseAffix is one prefix or suffix a crafted rare of a base can roll. Tier numbers it among the base's affixes of its
// type and stat order as the item editor's slider does, 1 the highest level (ItemsTab.lua:2410-2423, 2470, 1096); Tiers
// is that series' size. Level is ModItem.lua's level, the item level the affix needs.
type BaseAffix struct {
	ID    string
	Type  string
	Affix string
	Lines []string
	Level int
	Tier  int
	Tiers int
}

// BaseAffixes lists the prefixes and suffixes a rare of base can roll (Item:GetModSpawnWeight above 0, as the editor's
// affix lists filter them), by series then tier. It is not exposed to JS.
func BaseAffixes(base string) ([]BaseAffix, bool) {
	item, ok := calculator2.CraftItem(3, "", base, nil)
	if !ok {
		return nil, false
	}
	var mods []*poe2.ItemMod
	affixes := item.Affixes()
	for n := range affixes {
		if m := &affixes[n]; (m.Type == "Prefix" || m.Type == "Suffix") && item.GetModSpawnWeight(m, nil, nil) > 0 {
			mods = append(mods, m)
		}
	}
	series := func(m *poe2.ItemMod) string { return fmt.Sprint(m.Type, m.StatOrder) }
	out := make([]BaseAffix, 0, len(mods))
	for _, m := range mods {
		a := BaseAffix{ID: m.ID, Type: m.Type, Affix: m.Affix, Lines: m.Lines, Level: int(m.Level), Tier: 1}
		for _, o := range mods {
			if series(o) == series(m) {
				a.Tiers++
				if o.Level > m.Level {
					a.Tier++
				}
			}
		}
		out = append(out, a)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type == "Prefix"
		}
		if li, lj := strings.Join(out[i].Lines, "/"), strings.Join(out[j].Lines, "/"); affixShape(li) != affixShape(lj) {
			return affixShape(li) < affixShape(lj)
		}
		return out[i].Tier < out[j].Tier
	})
	return out, true
}

// SupersededSupport is an enabled support in a group whose effect the calculation drops for another support of its gem
// family, or another copy of itself, in the group (CalcSetup.lua:583-625 marks it superseded); By is the one that
// counts.
type SupersededSupport struct {
	Group int
	Label string
	Gem   string
	By    string
}

// SupersededSupports lists the superseded supports of the last calculation's enabled groups. It is not exposed to JS.
func SupersededSupports(c *Calculator) []SupersededSupport {
	if c.env == nil {
		return nil
	}
	labels := calculator2.SocketGroupViews(c.env)
	sameFamily := func(a, b *calculator2.GemEffect) bool {
		if a.GrantedEffect == b.GrantedEffect {
			return true
		}
		for _, f := range a.GrantedEffect.GemFamily {
			if containsString(b.GrantedEffect.GemFamily, f) {
				return true
			}
		}
		return false
	}
	var out []SupersededSupport
	for i, group := range c.env.SocketGroupList {
		if !group.Enabled {
			continue
		}
		for _, g := range group.GemList {
			if !g.Enabled || g.SupportEffect == nil || !g.SupportEffect.Superseded || g.SupportEffect.GrantedEffect == nil {
				continue
			}
			s := SupersededSupport{Group: i + 1, Gem: g.SupportEffect.GrantedEffect.Name}
			if i < len(labels) {
				s.Label = labels[i].Label
			}
			for _, o := range group.GemList {
				if o != g && o.Enabled && o.SupportEffect != nil && !o.SupportEffect.Superseded && o.SupportEffect.GrantedEffect != nil && sameFamily(g.SupportEffect, o.SupportEffect) {
					s.By = o.SupportEffect.GrantedEffect.Name
					break
				}
			}
			out = append(out, s)
		}
	}
	return out
}
