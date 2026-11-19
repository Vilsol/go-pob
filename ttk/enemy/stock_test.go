package enemy

import (
	"reflect"
	"testing"

	"github.com/Vilsol/go-pob/ttk/enemy/bosssheet"
)

// fakeAreas and fakeRecipes stand in for WorldAreas, MapTiers, Maps and MapDeviceRecipes with the
// 3.30 rows the data trace read: the pinnacle arenas at 84, every uber recipe at 85 with
// UberBossKeyImplicit, and tier 16 at 83.
type fakeAreas struct{}

func (fakeAreas) AreaLevel(id string) (int, bool) {
	levels := map[string]int{"MapWorldsShapersRealm": 84, "MapWorldsElderArenaUber": 84, "MapWorldsPrimordialBoss3": 84}
	l, ok := levels[id]
	return l, ok
}

func (fakeAreas) MapTierLevel(tier int) (int, bool) { return 67 + tier, tier >= 1 && tier <= 16 }

func (fakeAreas) Maps() []MapArea {
	return []MapArea{{WorldAreaID: "MapWorldsStrand", Name: "Strand Map", Tier: 16, Bosses: []string{"MapBanditLeaderKraityn"}}}
}

type fakeRecipes struct{}

func (fakeRecipes) Recipe(_ string, uber bool) (Recipe, bool) {
	if !uber {
		return Recipe{}, false
	}
	return Recipe{AreaLevel: 85, ModIDs: []string{"UberBossKeyImplicit"}}, true
}

var wired = Sources{Areas: fakeAreas{}, Recipes: fakeRecipes{}, LifeScaling: primordialTable{}}

func TestStockVarietiesExist(t *testing.T) {
	tb := tables(t)
	list, _ := StockList(Sources{})
	for _, e := range list {
		for _, id := range e.Varieties {
			if _, ok := tb.Varieties[id]; !ok {
				t.Errorf("%s: no variety %s in %s", e.ID, id, testVersion)
			}
		}
	}
	if len(list) != 1+20 {
		t.Errorf("%d stock entries, want the monster and twenty pinnacle and uber fights", len(list))
	}
}

func TestUnwiredStockWaits(t *testing.T) {
	tb := tables(t)
	for id, want := range map[string]string{"shaper": WaitsAreas, "shaper-uber": WaitsRecipes, "fear": WaitsAreas} {
		got := tb.ResolveEncounter(Encounter{Enemy: Enemy{Stock: id}}, Sources{})
		if len(got.Monsters) != 0 || !containsString(got.Waits, want) {
			t.Errorf("%s: %d monsters, waits %v; want none and %q", id, len(got.Monsters), got.Waits, want)
		}
	}
	if _, waits := StockList(Sources{}); !reflect.DeepEqual(waits, []string{WaitsMaps}) {
		t.Errorf("stock list waits %v, want the map boss tables", waits)
	}
}

func TestStockFights(t *testing.T) {
	tb := tables(t)
	for _, c := range []struct {
		id         string
		level      int
		life       []Range
		damageMore float64
	}{
		{"shaper", 84, []Range{Exact(75_193_704)}, 0},
		// Uber fights: the data trace's predictions at level 85, never published.
		{"shaper-uber", 85, []Range{Exact(80_112_822)}, -70},
		{"uber-elder", 84, []Range{Exact(48_405_947), Exact(48_405_947)}, 0},
		{"exarch", 84, []Range{{42_002_733, 125_525_623}}, 0},
		{"exarch-uber", 85, []Range{{44_750_522, 133_423_947}}, -70},
		{"fear-uber", 85, []Range{{45_063_462, 134_356_981}}, -70},
	} {
		got := tb.ResolveEncounter(Encounter{Enemy: Enemy{Stock: c.id}}, wired)
		var lives []Range
		for _, m := range got.Monsters {
			lives = append(lives, m.Life)
			if m.Level != c.level || m.Rarity != Unique {
				t.Errorf("%s: level %d rarity %s, want %d unique", c.id, m.Level, m.Rarity, c.level)
			}
		}
		if !reflect.DeepEqual(lives, c.life) || got.DamageTakenMorePercent != c.damageMore {
			t.Errorf("%s: lives %v damage taken %v%%, want %v and %v%%", c.id, lives, got.DamageTakenMorePercent, c.life, c.damageMore)
		}
	}
}

func TestOrdinaryMonster(t *testing.T) {
	tb := tables(t)
	// The data trace's predictions for a tier 16 Noble Dead, before rare affixes and map mods.
	for rarity, want := range map[Rarity]float64{Normal: 41_622, Magic: 103_222, Rare: 203_946} {
		got := tb.ResolveEncounter(Encounter{Enemy: Enemy{Stock: "monster", Variety: "OriathanCitizenZombieFemale1", Level: 83, Rarity: rarity.String()}}, Sources{})
		if len(got.Monsters) != 1 || got.Monsters[0].Life != Exact(want) {
			t.Errorf("%s Noble Dead: %+v, want life %.0f", rarity, got.Monsters, want)
		}
	}
	generic := tb.ResolveEncounter(Encounter{Enemy: Enemy{Stock: "monster", Level: 60}}, Sources{})
	if m := generic.Monsters[0]; m.Life != Exact(float64(tb.Level(60).Life)) || m.EnergyShield != 0 || len(generic.Waits) != 0 {
		t.Errorf("generic level 60 monster: %+v waits %v", m, generic.Waits)
	}
}

func TestMapBossesComeFromTheAreaTables(t *testing.T) {
	tb := tables(t)
	list, waits := StockList(wired)
	if waits != nil {
		t.Fatalf("waits %v with every source wired", waits)
	}
	e := list[len(list)-1]
	if e.Kind != KindMapBoss || e.Level != 83 {
		t.Fatalf("last entry %+v, want the tier 16 map boss", e)
	}
	// The data trace's prediction for the T16 Strand boss.
	got := tb.ResolveEncounter(Encounter{Enemy: Enemy{Stock: e.ID}}, wired)
	if len(got.Monsters) != 1 || got.Monsters[0].Life != Exact(7_095_625) {
		t.Errorf("Strand boss: %+v, want life 7095625", got.Monsters)
	}
}

func TestCustomValuesForkTheStockEnemy(t *testing.T) {
	tb := tables(t)
	enc := Encounter{Enemy: Enemy{Stock: "shaper", Custom: &Custom{Name: "Tired Shaper", Life: ptr(1e6), Resistances: &Resistances{Fire: 0}}}}
	got := tb.ResolveEncounter(enc, wired)
	m := got.Monsters[0]
	if !got.Custom || m.Name != "Tired Shaper" || m.Life != Exact(1e6) || m.Resistances != (Resistances{}) || m.Armour.High != 99_834 {
		t.Errorf("custom shaper: %+v", m)
	}
}

func TestBossesWithoutPhasesSayWhy(t *testing.T) {
	tb := tables(t)
	for id, want := range map[string]string{
		"shaper":     "no boss sheet entry: fought as one pool",
		"uber-elder": "the boss sheet has no phases: phase life thresholds and immune durations: no source read",
		"monster":    "",
	} {
		got := tb.ResolveEncounter(Encounter{Enemy: Enemy{Stock: id, Level: 70}}, wired)
		if got.NoPhases != want {
			t.Errorf("%s: %q, want %q", id, got.NoPhases, want)
		}
	}
}

func TestBossSheetNamesStockEntries(t *testing.T) {
	for _, b := range bosssheet.Bosses {
		if _, ok := FindStock(b.Stock, Sources{}); !ok {
			t.Errorf("boss sheet entry %q names no stock enemy", b.Stock)
		}
	}
}
