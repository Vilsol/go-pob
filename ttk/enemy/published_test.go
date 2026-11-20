package enemy

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/storage"
)

var testSources = sync.OnceValues(func() (Sources, error) {
	tb, err := testTables()
	if err != nil {
		return Sources{}, err
	}
	return tb.LoadSources(context.Background(), testVersion, assetcache.AssetLoaderWrapper{Storage: storage.Get()})
})

func sources(t *testing.T) Sources {
	t.Helper()
	src, err := testSources()
	if err != nil {
		t.Fatalf("loading %s sources: %v", testVersion, err)
	}
	if src.AilmentThresholds == nil || src.LifeScaling == nil || src.Areas == nil || src.Recipes == nil {
		t.Fatal(testVersion + " publishes every table, yet a source is missing")
	}
	return src
}

// One row of each table, as the 3.30 game data holds it.
func TestPublishedTablesAnswer(t *testing.T) {
	src := sources(t)

	var uberArenas []string
	for _, e := range pinnacleFights {
		if e.Uber {
			uberArenas = append(uberArenas, e.Arena)
		}
	}
	if len(uberArenas) != 10 {
		t.Fatalf("%d uber fights, want ten", len(uberArenas))
	}
	for _, arena := range uberArenas {
		r, ok := src.Recipes.Recipe(arena, true)
		if !ok || r.AreaLevel != 85 || !slices.Contains(r.ModIDs, modUberBossKey) {
			t.Errorf("%s: uber recipe %+v %v, want area level 85 with %s", arena, r, ok, modUberBossKey)
		}
	}
	if r, ok := src.Recipes.Recipe("MapWorldsPrimordialBoss3", false); ok {
		t.Errorf("the Exarch's quest and repeatable recipes are two rows, yet one answered: %+v", r)
	}

	index, ok := src.LifeScaling.Index("CleansingBoss")
	if !ok || index != 8 {
		t.Fatalf("the Exarch's life-scaling index %d %v, want 8", index, ok)
	}
	for level, want := range map[int]float64{79: 0, 83: 1550, 84: 4500, 85: 4500} {
		if got, ok := src.LifeScaling.Percent(index, level); !ok || got != Exact(want) {
			t.Errorf("Primordial table at %d: %v %v, want %v", level, got, ok, want)
		}
	}
	if _, ok := src.LifeScaling.Index("TheShaperBoss"); ok {
		t.Error("the Shaper carries a life table")
	}
	// BreachBossLifeScalingPerLevel names other columns, so go-pob-data does not publish it
	if i, ok := src.LifeScaling.Index("BreachBossChaosMap"); !ok || i != 4 {
		t.Errorf("a Breach boss's life-scaling index %d %v, want 4", i, ok)
	}
	breach := tables(t).Resolve(Spec{VarietyID: "BreachBossChaosMap", Level: 83, Rarity: Unique, InMap: true, MapBoss: true}, src)
	if !containsString(breach.Waits, WaitsLifeScaling) {
		t.Errorf("a Breach boss's unpublished life table: waits %v, want %q", breach.Waits, WaitsLifeScaling)
	}

	for tier, want := range map[int]int{1: 68, 16: 83, 17: 84} {
		if got, ok := src.Areas.MapTierLevel(tier); !ok || got != want {
			t.Errorf("tier %d: level %d %v, want %d", tier, got, ok, want)
		}
	}
	if got, ok := src.Areas.AreaLevel("MapWorldsElderArenaUber"); !ok || got != 84 {
		t.Errorf("Uber Elder's arena: level %d %v, want 84", got, ok)
	}
	i := slices.IndexFunc(src.Areas.Maps(), func(m MapArea) bool { return m.WorldAreaID == "MapWorldsStrand" })
	if i < 0 {
		t.Fatal("no Strand map")
	}
	if m := src.Areas.Maps()[i]; m.Tier != 4 || !slices.Equal(m.Bosses, []string{"MapBanditLeaderKraityn", "MapBanditBossHeavyStrike"}) {
		t.Errorf("Strand: %+v, want tier 4 with Kraityn and his lieutenant", m)
	}

	for id, want := range map[string]int{"TheShaperBoss": 504, "CleansingBoss": 301, "ConsumeBoss": 294} {
		if got, ok := src.AilmentThresholds.AilmentThreshold(id); !ok || got != want {
			t.Errorf("%s: ailment threshold %d%% %v, want %d%%", id, got, ok, want)
		}
	}
}

// Every pinnacle and uber fight resolves on the published tables: its arena's or recipe's level, a life for
// each variety, and no wait but the ailment threshold.
func TestEveryPinnacleFightResolves(t *testing.T) {
	tb, src := tables(t), sources(t)
	if len(pinnacleFights) != 20 {
		t.Fatalf("%d pinnacle and uber fights, want twenty", len(pinnacleFights))
	}
	for _, e := range pinnacleFights {
		got := tb.ResolveEncounter(Encounter{Enemy: Enemy{Stock: e.ID}}, src)
		for _, w := range got.Waits {
			if w != WaitsAilmentThreshold {
				t.Errorf("%s: waits %q", e.Name, w)
			}
		}
		if len(got.Monsters) != len(e.Varieties) {
			t.Errorf("%s: %d monsters, want %d", e.Name, len(got.Monsters), len(e.Varieties))
		}
		for _, m := range got.Monsters {
			if m.Level < 79 || m.Level > 85 || m.Life.Low <= 0 {
				t.Errorf("%s: %s at level %d with life %v", e.Name, m.Name, m.Level, m.Life)
			}
		}
	}
}

// A version before the tables answers every lookup by waiting, never with a zero.
func TestOlderVersionsWait(t *testing.T) {
	cache := assetcache.AssetLoaderWrapper{Storage: storage.Get()}
	for _, c := range []struct {
		version string
		ailment bool
	}{{"3.27", false}, {"3.28", true}, {"3.29", true}} {
		t.Run(c.version, func(t *testing.T) {
			tb, err := LoadTables(context.Background(), c.version, cache)
			if err != nil {
				t.Fatal(err)
			}
			src, err := tb.LoadSources(context.Background(), c.version, cache)
			if err != nil {
				t.Fatal(err)
			}
			if src.LifeScaling != nil || src.Areas != nil || src.Recipes != nil || (src.AilmentThresholds != nil) != c.ailment {
				t.Fatalf("sources: life %v areas %v recipes %v ailment %v; want only the ailment threshold column (%v)",
					src.LifeScaling != nil, src.Areas != nil, src.Recipes != nil, src.AilmentThresholds != nil, c.ailment)
			}
			got := tb.Resolve(Spec{VarietyID: "CleansingBoss", Level: 84, Rarity: Unique, InMap: true, MapBoss: true, LifeTable: true}, src)
			if !containsString(got.Waits, WaitsLifeScaling) || got.Life.Low == 0 {
				t.Errorf("Exarch: life %v waits %v, want a life and a wait on %q", got.Life, got.Waits, WaitsLifeScaling)
			}
			if c.ailment == (got.AilmentThreshold == Range{}) || c.ailment == containsString(got.Waits, WaitsAilmentThreshold) {
				t.Errorf("Exarch: ailment threshold %v waits %v", got.AilmentThreshold, got.Waits)
			}
			uber := tb.ResolveEncounter(Encounter{Enemy: Enemy{Stock: "exarch-uber"}}, src)
			if len(uber.Monsters) != 0 || !containsString(uber.Waits, WaitsRecipes) {
				t.Errorf("Uber Exarch: %d monsters, waits %v; want none and %q", len(uber.Monsters), uber.Waits, WaitsRecipes)
			}
		})
	}
}

func TestLifeTablePercentBetweenRows(t *testing.T) {
	primordial := []LevelValue{{79, 0}, {83, 1550}, {84, 4500}, {85, 4500}}
	for _, c := range []struct {
		level int
		want  Range
	}{
		{83, Exact(1550)},
		{85, Exact(4500)},
		{78, Exact(0)},
		{80, Range{0, 387.5}},
		{86, Range{0, 4500}},
	} {
		if got := LifeTablePercent(primordial, c.level); got != c.want {
			t.Errorf("level %d: %v, want %v", c.level, got, c.want)
		}
	}
}
