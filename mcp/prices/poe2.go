package prices

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"
)

// Category2 is a poe.ninja Path of Exile 2 overview type: an exchange type is read from the Currency Exchange overview,
// a unique type from the item overview (poe.ninja estimates those from the trade site).
type Category2 string

const (
	Currency2          Category2 = "Currency"
	Runes              Category2 = "Runes"
	SoulCores          Category2 = "SoulCores"
	Idols              Category2 = "Idols"
	Abyss              Category2 = "Abyss"
	UncutGems          Category2 = "UncutGems"
	LineageSupportGems Category2 = "LineageSupportGems"
	UniqueWeapons      Category2 = "UniqueWeapons"
	UniqueArmours      Category2 = "UniqueArmours"
	UniqueAccessories  Category2 = "UniqueAccessories"
	UniqueFlasks       Category2 = "UniqueFlasks"
	UniqueJewels       Category2 = "UniqueJewels"
	UniqueCharms       Category2 = "UniqueCharms"
)

// Categories2 is every Path of Exile 2 overview a build's price can need.
var Categories2 = []Category2{Currency2, Runes, SoulCores, Idols, Abyss, UncutGems, LineageSupportGems,
	UniqueWeapons, UniqueArmours, UniqueAccessories, UniqueFlasks, UniqueJewels, UniqueCharms}

var (
	uniqueCategories2     = []Category2{UniqueWeapons, UniqueArmours, UniqueAccessories, UniqueFlasks, UniqueJewels, UniqueCharms}
	socketableCategories2 = []Category2{Runes, SoulCores, Idols, Abyss}
)

// Exchange is whether the type is read from the Currency Exchange overview.
func (c Category2) Exchange() bool {
	return !strings.HasPrefix(string(c), "Unique")
}

// Exalted is the unit every Path of Exile 2 price is answered in.
const Exalted = "exalted"

// core is a PoE2 overview's currency header: its values are in Primary, and Rates is each other currency per one
// Primary.
type core struct {
	Primary string             `json:"primary"`
	Rates   map[string]float64 `json:"rates"`
}

// exalted is one unit of the core's primary currency in exalted orbs.
func (c core) exalted() (float64, bool) {
	if c.Primary == "exalted" {
		return 1, true
	}
	r := c.Rates["exalted"]
	return r, r > 0
}

type exchangeLine2 struct {
	ID           string  `json:"id"`
	PrimaryValue float64 `json:"primaryValue"`
}

type exchangeOverview2 struct {
	Core  core            `json:"core"`
	Lines []exchangeLine2 `json:"lines"`
	Items []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"items"`
}

// Line2 is one PoE2 unique row.
type Line2 struct {
	Name         string  `json:"name"`
	BaseType     string  `json:"baseType"`
	Corrupted    bool    `json:"corrupted"`
	PrimaryValue float64 `json:"primaryValue"`
	ListingCount int     `json:"listingCount"`
}

type itemOverview2 struct {
	Core  core    `json:"core"`
	Lines []Line2 `json:"lines"`
}

// Quote2 is one PoE2 price in exalted orbs. Listings is the trade listing count behind a unique's price; an exchange
// price has none (nil).
type Quote2 struct {
	Exalted   float64
	Listings  *int
	BaseType  string
	Corrupted bool
}

type source2 interface {
	league() (string, error)
	overview2(league string, c Category2) ([]byte, time.Time, error)
}

type loaded2 struct {
	exchange map[string]float64
	lines    []Line2
}

// Book2 answers Path of Exile 2 price lookups in exalted orbs, loading each overview on first need, as Book does.
type Book2 struct {
	mu        sync.Mutex
	src       source2
	leagueID  string
	leagueErr error
	data      map[Category2]loaded2
	fetched   map[Category2]time.Time
	failed    map[Category2]time.Time
	divine    float64
	divineOK  bool
	errs      []string
	warned    bool
	now       func() time.Time
}

func newBook2(src source2) *Book2 {
	return &Book2{src: src, data: map[Category2]loaded2{}, fetched: map[Category2]time.Time{}, failed: map[Category2]time.Time{}, now: time.Now}
}

func (b *Book2) league() (string, error) {
	if b.leagueID == "" && b.leagueErr == nil {
		b.leagueID, b.leagueErr = b.src.league()
		if b.leagueErr != nil {
			b.errs = append(b.errs, b.leagueErr.Error())
		}
	}
	return b.leagueID, b.leagueErr
}

func (b *Book2) load(c Category2) loaded2 {
	if d, ok := b.data[c]; ok {
		return d
	}
	if t, ok := b.failed[c]; ok && b.now().Sub(t) < retryFailed {
		return loaded2{}
	}
	league, err := b.league()
	if err != nil {
		return loaded2{}
	}
	raw, at, err := b.src.overview2(league, c)
	var d loaded2
	if err == nil {
		d, err = b.parse(c, raw)
	}
	if err != nil {
		b.failed[c] = b.now()
		b.errs = append(b.errs, fmt.Sprintf("%s: %v", c, err))
		return loaded2{}
	}
	b.data[c], b.fetched[c] = d, at
	return d
}

func (b *Book2) parse(c Category2, raw []byte) (loaded2, error) {
	if !c.Exchange() {
		var ov itemOverview2
		if err := json.Unmarshal(raw, &ov); err != nil {
			return loaded2{}, fmt.Errorf("overview: %w", err)
		}
		perEx, ok := ov.Core.exalted()
		if !ok {
			return loaded2{}, fmt.Errorf("no exalted rate for primary %q", ov.Core.Primary)
		}
		for i := range ov.Lines {
			ov.Lines[i].PrimaryValue *= perEx
		}
		return loaded2{lines: ov.Lines}, nil
	}
	var ov exchangeOverview2
	if err := json.Unmarshal(raw, &ov); err != nil {
		return loaded2{}, fmt.Errorf("overview: %w", err)
	}
	perEx, ok := ov.Core.exalted()
	if !ok {
		return loaded2{}, fmt.Errorf("no exalted rate for primary %q", ov.Core.Primary)
	}
	byID := map[string]float64{}
	for _, l := range ov.Lines {
		byID[l.ID] = l.PrimaryValue
	}
	out := map[string]float64{}
	for _, it := range ov.Items {
		if v := byID[it.ID]; v > 0 {
			out[strings.ToLower(it.Name)] = v * perEx
		}
	}
	if c == Currency2 && !b.divineOK {
		if v, ok := out["divine orb"]; ok {
			b.divine, b.divineOK = v, true
		}
	}
	return loaded2{exchange: out}, nil
}

// Ready is nil when the league loads: the price service has Path of Exile 2 prices.
func (b *Book2) Ready() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, err := b.league()
	return err
}

// Info is the league priced and the time its oldest loaded overview was fetched (zero before any loaded).
func (b *Book2) Info() (string, time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	league, _ := b.league()
	var oldest time.Time
	for _, t := range b.fetched {
		if oldest.IsZero() || t.Before(oldest) {
			oldest = t
		}
	}
	return league, oldest
}

// Warning returns the load failures not yet reported, once; empty when there are none.
func (b *Book2) Warning() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.warned || len(b.errs) == 0 {
		return ""
	}
	b.warned = true
	return "poe.ninja Path of Exile 2 prices unavailable, affected prices are unknown: " + strings.Join(b.errs, "; ")
}

// DivineFromExchange2 is where the PoE2 divine rate comes from: the Currency Exchange overview's Divine Orb line.
const DivineFromExchange2 = "poe.ninja currency exchange"

// Divine is one Divine Orb in exalted orbs, from the Currency Exchange.
func (b *Book2) Divine() (float64, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.load(Currency2)
	return b.divine, b.divineOK
}

func (b *Book2) exchange(name string, cats []Category2) (Quote2, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, c := range cats {
		if v, ok := b.load(c).exchange[strings.ToLower(name)]; ok {
			return Quote2{Exalted: v}, true
		}
	}
	return Quote2{}, false
}

// Socketable prices a rune, soul core, idol or abyssal socketable by name at the Currency Exchange.
func (b *Book2) Socketable(name string) (Quote2, bool) {
	return b.exchange(name, socketableCategories2)
}

// Currency prices a currency item by name at the Currency Exchange.
func (b *Book2) Currency(name string) (Quote2, bool) {
	return b.exchange(name, []Category2{Currency2})
}

// LineageGem prices a lineage support gem by name at the Currency Exchange.
func (b *Book2) LineageGem(name string) (Quote2, bool) {
	return b.exchange(name, []Category2{LineageSupportGems})
}

// UncutGem prices "Uncut <kind> Gem (Level <level>)" (kind Skill, Spirit or Support) at the Currency Exchange; a level
// above the highest the exchange lists takes that highest one. It returns the level priced.
func (b *Book2) UncutGem(kind string, level int) (Quote2, int, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	ex := b.load(UncutGems).exchange
	prefix := strings.ToLower("Uncut " + kind + " Gem (Level ")
	top := 0
	for name := range ex {
		if n, ok := strings.CutPrefix(name, prefix); ok {
			var l int
			if _, err := fmt.Sscanf(n, "%d)", &l); err == nil && l > top {
				top = l
			}
		}
	}
	if top > 0 && level > top {
		level = top
	}
	v, ok := ex[fmt.Sprintf("%s%d)", prefix, level)]
	return Quote2{Exalted: v}, level, ok
}

// Unique prices a unique by name. Of its rows it takes those on the item's base type when any is (poe.ninja lists a
// unique once per base it drops on), then those of the item's corruption; a corrupted item with no corrupted row
// takes the uncorrupted one, an uncorrupted item never a corrupted one. The most listed row wins.
func (b *Book2) Unique(name, baseType string, corrupted bool) (Quote2, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var rows []Line2
	for _, c := range uniqueCategories2 {
		for _, l := range b.load(c).lines {
			if strings.EqualFold(l.Name, name) {
				rows = append(rows, l)
			}
		}
	}
	if onBase := filter2(rows, func(l Line2) bool { return strings.EqualFold(l.BaseType, baseType) }); len(onBase) > 0 {
		rows = onBase
	}
	same := filter2(rows, func(l Line2) bool { return l.Corrupted == corrupted })
	if len(same) == 0 && corrupted {
		same = filter2(rows, func(l Line2) bool { return !l.Corrupted })
	}
	if len(same) == 0 {
		return Quote2{}, false
	}
	sort.SliceStable(same, func(i, j int) bool {
		if same[i].ListingCount != same[j].ListingCount {
			return same[i].ListingCount > same[j].ListingCount
		}
		return same[i].PrimaryValue < same[j].PrimaryValue
	})
	l := same[0]
	n := l.ListingCount
	return Quote2{Exalted: l.PrimaryValue, Listings: &n, BaseType: l.BaseType, Corrupted: l.Corrupted}, true
}

func filter2(rows []Line2, keep func(Line2) bool) []Line2 {
	var out []Line2
	for _, l := range rows {
		if keep(l) {
			out = append(out, l)
		}
	}
	return out
}

// Snapshot2 is the Path of Exile 2 half of a snapshot.
type Snapshot2 struct {
	League        string                        `json:"league"`
	FetchedAt     time.Time                     `json:"fetched_at"`
	DivineExalted float64                       `json:"divine_exalted"`
	Responses     map[Category2]json.RawMessage `json:"responses"`
}

type snapshotSource2 struct{ snap Snapshot2 }

func (s snapshotSource2) league() (string, error) {
	if s.snap.League == "" {
		return "", fmt.Errorf("snapshot names no league")
	}
	return s.snap.League, nil
}

func (s snapshotSource2) overview2(_ string, c Category2) ([]byte, time.Time, error) {
	r, ok := s.snap.Responses[c]
	if !ok {
		return nil, time.Time{}, fmt.Errorf("not in the snapshot")
	}
	return r, s.snap.FetchedAt, nil
}

// noPoE2 is the source of a snapshot without a Path of Exile 2 half.
type noPoE2 struct{}

func (noPoE2) league() (string, error) {
	return "", fmt.Errorf("the price snapshot holds no Path of Exile 2 prices")
}

func (noPoE2) overview2(string, Category2) ([]byte, time.Time, error) {
	return nil, time.Time{}, fmt.Errorf("the price snapshot holds no Path of Exile 2 prices")
}

func (b *Book2) snapshot() (*Snapshot2, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	league, err := b.league()
	if err != nil {
		return nil, fmt.Errorf("poe2: %w", err)
	}
	snap := &Snapshot2{League: league, Responses: map[Category2]json.RawMessage{}}
	for _, c := range Categories2 {
		raw, at, err := b.src.overview2(league, c)
		if err != nil {
			return nil, fmt.Errorf("poe2 %s: %w", c, err)
		}
		snap.Responses[c] = raw
		if snap.FetchedAt.IsZero() || at.Before(snap.FetchedAt) {
			snap.FetchedAt = at
		}
	}
	if v, ok := newBook2(snapshotSource2{*snap}).Divine(); ok {
		snap.DivineExalted = v
	}
	return snap, nil
}

// WriteSnapshot writes a snapshot holding only Path of Exile 2 prices.
func (b *Book2) WriteSnapshot(w io.Writer) error {
	snap, err := b.snapshot()
	if err != nil {
		return err
	}
	if err := json.NewEncoder(w).Encode(Snapshot{PoE2: snap}); err != nil {
		return fmt.Errorf("price snapshot: %w", err)
	}
	return nil
}
