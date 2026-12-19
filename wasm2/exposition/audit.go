package exposition

import (
	"regexp"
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
	// PrefixLimit and SuffixLimit are Item.lua:1832-1846's limits for a magic item; 0 for other rarities.
	PrefixLimit, SuffixLimit int
	UnknownLines             []string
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
		if item.Rarity == "MAGIC" {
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
// line's {prefix}/{suffix} flag, else the affixes the base can roll whose wording matches the line, when they all have
// one type. Lines of one multi-line affix count once.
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
	var spawnable []*poe2.ItemMod
	affixes := item.Affixes()
	for n := range affixes {
		m := &affixes[n]
		if (m.Type == "Prefix" || m.Type == "Suffix") && item.GetModSpawnWeight(m, nil, nil) > 0 {
			spawnable = append(spawnable, m)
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
		for _, m := range spawnable {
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
