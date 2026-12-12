package mcp

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Vilsol/go-pob/data/poe2"
	"github.com/Vilsol/go-pob/mcp/prices"
	exposition2 "github.com/Vilsol/go-pob/wasm2/exposition"
)

const priceBuildDesc2 = "PoE2 builds: every price is in exalted (unit on each row; total_divine from the Currency Exchange's divine rate): equipped uniques by poe.ninja's estimate from trade listings for their name, base and corruption (listings and low_confidence as above), socketed runes, soul cores, idols and abyssal socketables and lineage supports at the Currency Exchange (no listings), any other gem as the uncut gem it is cut from (skill and spirit gems by level, supports by tier; detail names it); rare, magic and normal items are unknown."

// Price2 is what one Path of Exile 2 item, socketable or gem costs; Value is nil when it cannot be priced, which never
// counts as free.
type Price2 struct {
	Value  *float64 `json:"value"`
	Unit   string   `json:"unit,omitempty"`
	Source string   `json:"price_source"`
	Detail string   `json:"detail,omitempty"`
	// Listings is the trade listing count behind a unique's price; exchange prices carry none.
	Listings      *int `json:"listings,omitempty"`
	LowConfidence bool `json:"low_confidence,omitempty"`
}

func (p Price2) known() bool { return p.Value != nil }

func price2(q prices.Quote2, detail string) Price2 {
	v := math.Round(q.Exalted*100) / 100
	p := Price2{Value: &v, Unit: prices.Exalted, Source: priceNinja, Detail: detail, Listings: q.Listings}
	p.LowConfidence = q.Listings != nil && *q.Listings < prices.ThinMarket
	return p
}

func unknownPrice2(why string) Price2 { return Price2{Source: priceUnknown, Detail: why} }

// PricedPart2 is one slot's item, one socketed rune or soul core, or one gem in a PoE2 build's cost.
type PricedPart2 struct {
	Slot string `json:"slot,omitempty"`
	Name string `json:"name"`
	Price2
}

// BuildCost2 is a PoE2 build's price in exalted orbs: TotalExalted sums the known parts, Unknown counts the rest.
type BuildCost2 struct {
	Unit          string        `json:"unit"`
	TotalExalted  float64       `json:"total_exalted"`
	TotalDivine   *float64      `json:"total_divine"`
	DivineExalted *float64      `json:"divine_exalted"`
	DivineFrom    string        `json:"divine_source,omitempty"`
	Unknown       int           `json:"unknown"`
	LowConf       int           `json:"low_confidence"`
	League        string        `json:"league"`
	AgeMinutes    *int          `json:"snapshot_age_min"`
	Items         []PricedPart2 `json:"items"`
	Socketed      []PricedPart2 `json:"socketed"`
	Gems          []PricedPart2 `json:"gems"`
}

// item2Text is what pricing reads from a PoE2 item's text.
type item2Text struct {
	rarity, title, base string
	runes               []string
	corrupted           bool
}

var baseSuffix2Re = regexp.MustCompile(` \(.+\)$`)

func readItem2(text string) item2Text {
	lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	var out item2Text
	if len(lines) > 0 {
		out.rarity, _ = strings.CutPrefix(strings.TrimSpace(lines[0]), "Rarity: ")
	}
	if len(lines) > 2 {
		out.title, out.base = strings.TrimSpace(lines[1]), baseSuffix2Re.ReplaceAllString(strings.TrimSpace(lines[2]), "")
	}
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if r, ok := strings.CutPrefix(l, "Rune: "); ok && r != "None" && r != "" {
			out.runes = append(out.runes, r)
		}
		out.corrupted = out.corrupted || l == "Corrupted" || l == "Twice Corrupted"
	}
	return out
}

// PriceItem2 prices a PoE2 unique by poe.ninja's row for its name, base and corruption; other rarities are not priced.
func PriceItem2(book *prices.Book2, it item2Text) Price2 {
	if it.rarity != "UNIQUE" {
		return unknownPrice2("only uniques are priced on Path of Exile 2")
	}
	q, ok := book.Unique(it.title, it.base, it.corrupted)
	if !ok {
		return unknownPrice2("not listed on poe.ninja")
	}
	detail := ""
	if it.corrupted && !q.Corrupted {
		detail = "priced as the uncorrupted listing"
	}
	if !strings.EqualFold(q.BaseType, it.base) {
		detail = strings.TrimPrefix(detail+"; priced as the "+q.BaseType+" listing", "; ")
	}
	return price2(q, detail)
}

// PriceGem2 prices a PoE2 gem as what it is cut from: a lineage support by its own exchange price, any other support
// as the uncut support gem of its tier, a persistent buff as the uncut spirit gem of its level, any other skill as the
// uncut skill gem of its level.
func PriceGem2(book *prices.Book2, g exposition2.SkillGemView) Price2 {
	row, ok := poe2.GemByID(g.ID)
	if !ok {
		return unknownPrice2("gem not in the game data")
	}
	if row.Support && slices.Contains(row.Tags, "lineage") {
		if q, ok := book.LineageGem(row.Name); ok {
			return price2(q, "lineage support, currency exchange")
		}
		return unknownPrice2("not listed on poe.ninja")
	}
	kind, level, of := "Skill", g.Level, "level"
	switch {
	case row.Support:
		kind, level, of = "Support", max(int(row.Tier), 1), "tier"
	case row.GemType == "Buff" && slices.Contains(row.Tags, "persistent"):
		kind = "Spirit"
	}
	q, priced, ok := book.UncutGem(kind, level)
	if !ok {
		return unknownPrice2(fmt.Sprintf("Uncut %s Gem (Level %d) not listed on poe.ninja", kind, level))
	}
	detail := fmt.Sprintf("priced as Uncut %s Gem (Level %d), the uncut gem of its %s", kind, priced, of)
	if priced != level {
		detail += fmt.Sprintf(" (%d, above the highest listed)", level)
	}
	return price2(q, detail)
}

// PriceBuild2 prices every item a PoE2 build wears, every rune, soul core and other socketable in them, and every
// enabled gem of the enabled groups no item grants.
func PriceBuild2(book *prices.Book2, p *poe2Calc) BuildCost2 {
	cost := BuildCost2{Unit: prices.Exalted, Items: []PricedPart2{}, Socketed: []PricedPart2{}, Gems: []PricedPart2{}}
	add := func(into *[]PricedPart2, part PricedPart2) {
		*into = append(*into, part)
		if part.known() {
			cost.TotalExalted += *part.Value
		} else {
			cost.Unknown++
		}
		if part.LowConfidence {
			cost.LowConf++
		}
	}
	if items, err := p.c.EquippedItems(); err == nil {
		for _, view := range items.Items {
			text, err := p.c.ItemText(view.ID)
			if err != nil {
				continue
			}
			it := readItem2(text)
			name, _ := itemNames(view)
			add(&cost.Items, PricedPart2{Slot: view.Slot, Name: name, Price2: PriceItem2(book, it)})
			for _, r := range it.runes {
				pr := unknownPrice2("not listed on poe.ninja")
				if q, ok := book.Socketable(r); ok {
					pr = price2(q, "currency exchange")
				}
				add(&cost.Socketed, PricedPart2{Slot: view.Slot, Name: r, Price2: pr})
			}
		}
	}
	if groups, err := p.c.SkillGroups(); err == nil {
		for _, g := range groups {
			if !g.Enabled || g.Source != "" {
				continue
			}
			for _, gem := range g.Gems {
				if !gem.Enabled || gem.Generated {
					continue
				}
				add(&cost.Gems, PricedPart2{Slot: g.Slot, Name: fmt.Sprintf("%s %d/%g", gem.Name, gem.Level, gem.Quality), Price2: PriceGem2(book, gem)})
			}
		}
	}
	cost.TotalExalted = math.Round(cost.TotalExalted*100) / 100
	league, at := book.Info()
	cost.League = league
	if !at.IsZero() {
		age := int(time.Since(at).Minutes())
		cost.AgeMinutes = &age
	}
	if div, ok := book.Divine(); ok && div > 0 {
		d, t := math.Round(div*100)/100, math.Round(cost.TotalExalted/div*100)/100
		cost.DivineExalted, cost.TotalDivine, cost.DivineFrom = &d, &t, prices.DivineFromExchange2
	}
	return cost
}

// prices2 is the PoE2 book, or the error a pricing call answers when there is none or it has no data.
func (s *Server) prices2(what string) (*prices.Book2, *ToolError) {
	if s.opts.Prices == nil {
		e := errf(CodePricesUnavailable, "%s needs prices; this server was started with --no-prices.", what)
		e.Hint = "Restart go-pob mcp without --no-prices, or with --prices <snapshot file>."
		return nil, e
	}
	book := s.opts.Prices.PoE2()
	if err := book.Ready(); err != nil {
		e := errf(CodePricesUnavailable, "No Path of Exile 2 prices: %v.", err)
		e.Game = "poe2"
		e.Hint = "The price service may not serve Path of Exile 2 prices yet; start go-pob mcp with --prices <snapshot file> holding a poe2 half, or try again later."
		return nil, e
	}
	return book, nil
}

func (s *Server) priceBuild2(args json.RawMessage) (any, *ToolError) {
	var in priceBuildIn
	if e := decode(args, schemaPriceBuild, &in); e != nil {
		return nil, e
	}
	book, e := s.prices2("price_build")
	if e != nil {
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
	cost := PriceBuild2(book, p)
	if w := book.Warning(); w != "" {
		s.pendingWarnings = append(s.pendingWarnings, w)
	}
	return map[string]any{"handle": h.id, "revision": rev, "game": "poe2", "cost": cost, "source": "poe.ninja"}, nil
}
