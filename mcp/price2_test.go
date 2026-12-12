package mcp

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/mcp/prices"
)

// poe2PriceBook reads prices/testdata/poe2_prices.json: poe.ninja's Path of Exile 2 responses, trimmed.
func poe2PriceBook(t *testing.T) *prices.Book {
	t.Helper()
	f, err := os.Open(filepath.Join("prices", "testdata", "poe2_prices.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, err := prices.FromSnapshot(f)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The fixture's exchange values are divines at 56.58 exalted each; its unique values are exalted.
const fixtureDivine2 = 56.58

func ex2(divines float64) float64 { return math.Round(divines*fixtureDivine2*100) / 100 }

var gemLevel2Re = regexp.MustCompile(` (\d+)/`)

func TestPriceBuildPoE2(t *testing.T) {
	offline(t)
	s := testServer2(t)
	s.opts.Prices = poe2PriceBook(t)
	h := importPoE2(t, s)
	body := "Rarity: RARE\nTest Shell\nFull Plate\nSockets: S S\nRune: Greater Iron Rune\nRune: Soul Core of Tacati\n+50 to maximum Life\n"
	call(t, s, "edit_items", map[string]any{"handle": h, "ops": []any{
		map[string]any{"op": "equip_unique", "name": "Birth of Fury", "slot": "Boots"},
		map[string]any{"op": "equip_text", "text": body, "slot": "Body Armour"},
	}})
	call(t, s, "edit_skills", map[string]any{"handle": h, "ops": []any{
		map[string]any{"op": "add_group", "gems": []string{"Archmage"}},
		map[string]any{"op": "add_gem", "group": 1, "gem": "Ahn's Citadel"},
	}})
	res := assertSize(t, s, "price_build", map[string]any{"handle": h}, 6000)
	cost := res["cost"].(map[string]any)
	if res["game"] != "poe2" || cost["unit"] != "exalted" || cost["league"] != "Conquerors of Wraeclast" || cost["divine_exalted"] != fixtureDivine2 {
		t.Fatalf("header = %v %v", res["game"], cost)
	}
	items, socketed, gems := cost["items"].([]any), cost["socketed"].([]any), cost["gems"].([]any)
	if p := priced(t, items, "Birth of Fury"); p["value"] != 13.37 || p["unit"] != "exalted" || p["listings"] != 54.0 || p["low_confidence"] != nil {
		t.Errorf("Birth of Fury = %v", p)
	}
	if p := priced(t, items, "Test Shell"); p["value"] != nil || p["price_source"] != "unknown" {
		t.Errorf("a rare must be unpriced, not free: %v", p)
	}
	if p := priced(t, socketed, "Greater Iron Rune"); p["value"] != ex2(0.0921) || p["slot"] != "Body Armour" || p["listings"] != nil {
		t.Errorf("rune = %v", p)
	}
	if p := priced(t, socketed, "Soul Core of Tacati"); p["value"] != ex2(0.03179) {
		t.Errorf("soul core = %v", p)
	}
	if p := priced(t, gems, "Ahn's Citadel"); p["value"] != ex2(2.59) {
		t.Errorf("lineage support = %v", p)
	}
	uncut := map[string]map[int]float64{"Skill": {10: 0.01351, 19: 0.09469, 20: 0.8063}, "Spirit": {10: 0.02481, 19: 0.03009, 20: 0.2876}}
	for name, kind := range map[string]string{"Spark": "Skill", "Archmage": "Spirit"} {
		p := priced(t, gems, name)
		m := gemLevel2Re.FindStringSubmatch(p["name"].(string))
		level, _ := strconv.Atoi(m[1])
		want, ok := uncut[kind][level]
		if !ok {
			t.Fatalf("%s: level %d is not in the fixture", name, level)
		}
		if p["value"] != ex2(want) || !strings.Contains(p["detail"].(string), "Uncut "+kind+" Gem (Level "+m[1]+")") {
			t.Errorf("%s = %v, want %v as Uncut %s Gem (Level %d)", name, p, ex2(want), kind, level)
		}
	}
	total, unknown := 0.0, 0
	for _, list := range [][]any{items, socketed, gems} {
		for _, p := range list {
			if v, ok := p.(map[string]any)["value"].(float64); ok {
				total += v
			} else {
				unknown++
			}
		}
	}
	got := cost["total_exalted"].(float64)
	if math.Abs(got-total) > 0.05 || cost["unknown"] != float64(unknown) || unknown == 0 {
		t.Errorf("total %v unknown %v, parts sum to %v with %d unknown", got, cost["unknown"], total, unknown)
	}
	if div := cost["total_divine"].(float64); math.Abs(div-total/fixtureDivine2) > 0.01 {
		t.Errorf("total_divine = %v, want %v", div, total/fixtureDivine2)
	}
}

// TestPriceBuildPoE2WithoutPoE2Prices: a price book with no PoE2 half answers PRICES_UNAVAILABLE on a PoE2 build,
// never PoE1 prices.
func TestPriceBuildPoE2WithoutPoE2Prices(t *testing.T) {
	offline(t)
	s := testServer2(t)
	s.opts.Prices = priceSnapshot(t, true)
	h := importPoE2(t, s)
	e := callErr(t, s, "price_build", map[string]any{"handle": h})
	if e.Code != CodePricesUnavailable || e.Game != "poe2" || !strings.Contains(e.Message, "no Path of Exile 2 prices") || e.Hint == "" {
		t.Fatalf("price_build = %s %q %q", e.Code, e.Message, e.Hint)
	}
}
