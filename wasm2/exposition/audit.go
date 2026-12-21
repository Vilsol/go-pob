package exposition

import (
	"fmt"
	"math/bits"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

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
	LevelReq int
	// BaseLevel is the base's own requirement, the lowest of the bases sharing its name, and RuneLevel a socketed
	// rune's; LevelReq above both is what the item's text says or an affix's.
	BaseLevel, RuneLevel int
	// Prefixes and Suffixes are the affixes its explicit lines are at the least; Unknown the lines no affix of its
	// tables has.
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

var tableShapes sync.Map

// tableShape is affixShape of an affix table's line, kept: an item's lines compare against every line of its table.
func tableShape(line string) string {
	if v, ok := tableShapes.Load(line); ok {
		return v.(string)
	}
	v := affixShape(line)
	tableShapes.Store(line, v)
	return v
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
		if item.Base != nil {
			a.BaseLevel = int(item.Base.Req.Level)
			for _, b := range item.BaseCandidates {
				a.BaseLevel = min(a.BaseLevel, int(b.Req.Level))
			}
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

// countAffixes counts an item's prefixes and suffixes: a crafted item's affix lists, else the fewest affixes above the
// item's limits that its explicit lines can be. A line's {prefix}/{suffix} flag decides its type; otherwise it is any
// affix of the base's table, or a {desecrated} line's of the desecrated table, with its wording, alone or with the
// affix's other lines. The tables' spawn weights are not read: ladder items carry the type a weight of 0 leaves out.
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
	var lines []affixLine
	for _, ml := range item.ExplicitModLines {
		switch {
		case ml.Disabled:
		case ml.Crafted && item.Rarity == "RARE":
			a.Crafted++
		default:
			text := item.RangedLine(ml)
			lines = append(lines, affixLine{text: text, shape: affixShape(text), ml: ml})
		}
	}
	s := affixSearch{limits: [2]int{a.PrefixLimit, a.SuffixLimit}, groups: make([][]affixGroup, len(lines))}
	table := affixPool(item, item.Affixes())
	desecrated := affixPool(item, poe2.ItemModsOf("Desecrated"))
	var unknown uint64
	for i, l := range lines {
		switch {
		case l.ml.Prefix:
			s.groups[i] = []affixGroup{{lines: 1 << i}}
		case l.ml.Suffix:
			s.groups[i] = []affixGroup{{kind: 1, lines: 1 << i}}
		default:
			groups := affixGroups(table, lines, i)
			if l.ml.Desecrated || len(groups) == 0 {
				groups = append(groups, affixGroups(desecrated, lines, i)...)
			}
			s.groups[i] = groups
		}
		if len(s.groups[i]) == 0 {
			unknown |= 1 << i
			a.Unknown++
			a.UnknownLines = append(a.UnknownLines, l.text)
		}
	}
	s.search(unknown, [2]int{})
	a.Prefixes, a.Suffixes = s.best[0], s.best[1]
}

type affixLine struct {
	text, shape string
	ml          *calculator2.ModLine
}

// affixGroup is the lines, as a bit set, one affix can account for; kind is 0 for a prefix and 1 for a suffix.
type affixGroup struct {
	kind  int
	lines uint64
}

// affixSearch finds the affixes that account for every line and exceed the limits least, then the fewest of them.
type affixSearch struct {
	limits [2]int
	groups [][]affixGroup
	best   [2]int
	found  bool
}

func (s *affixSearch) cost(n [2]int) (int, int) {
	return max(n[0]-s.limits[0], 0) + max(n[1]-s.limits[1], 0), n[0] + n[1]
}

func (s *affixSearch) search(covered uint64, n [2]int) {
	over, total := s.cost(n)
	if s.found {
		if bestOver, bestTotal := s.cost(s.best); over > bestOver || over == bestOver && total >= bestTotal {
			return
		}
	}
	line := bits.TrailingZeros64(^covered)
	if line >= len(s.groups) {
		s.best, s.found = n, true
		return
	}
	for _, g := range s.groups[line] {
		if g.lines&covered == 0 {
			next := n
			next[g.kind]++
			s.search(covered|g.lines, next)
		}
	}
}

// affixPool is the prefixes and suffixes of mods an item can carry: the HandWraps mods share wordings with other bases'
// affixes and exist only on the monk glove base.
//
//pob2:block:src/Classes/Item.lua:768-771
func affixPool(item *calculator2.Item, mods []poe2.ItemMod) []*poe2.ItemMod {
	var out []*poe2.ItemMod
	for n := range mods {
		m := &mods[n]
		if m.Type != "Prefix" && m.Type != "Suffix" || strings.HasPrefix(m.ID, "HandWraps") && !strings.Contains(item.Name, "Fists of Stone") {
			continue
		}
		out = append(out, m)
	}
	return out
}

// affixGroups is what the pool's affixes with line i's wording can account for: line i with the lines that carry the
// affix's other wordings and the same fractured and desecrated flags, or line i alone.
func affixGroups(pool []*poe2.ItemMod, lines []affixLine, i int) []affixGroup {
	var out []affixGroup
	add := func(g affixGroup) {
		if !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	for _, m := range pool {
		at := slices.IndexFunc(m.Lines, func(l string) bool { return tableShape(l) == lines[i].shape })
		if at < 0 {
			continue
		}
		kind := 0
		if m.Type == "Suffix" {
			kind = 1
		}
		sets := []uint64{1 << i}
		for n, l := range m.Lines {
			if n == at {
				continue
			}
			var next []uint64
			for _, set := range sets {
				for j, o := range lines {
					if set&(1<<j) == 0 && o.shape == tableShape(l) && o.ml.Fractured == lines[i].ml.Fractured && o.ml.Desecrated == lines[i].ml.Desecrated {
						next = append(next, set|1<<j)
					}
				}
			}
			sets = next
		}
		for _, set := range sets {
			add(affixGroup{kind: kind, lines: set})
		}
		// alone when each other wording is on the item, perhaps merged into another affix's line
		if !slices.ContainsFunc(m.Lines, func(l string) bool {
			return !slices.ContainsFunc(lines, func(o affixLine) bool { return o.shape == tableShape(l) })
		}) {
			add(affixGroup{kind: kind, lines: 1 << i})
		}
	}
	return out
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
