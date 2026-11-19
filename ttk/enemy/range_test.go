package enemy

import "testing"

// primordialTable stands in for AdditionalLifeScaling IntId 8, PrimordialBossLifeScalingPerLevel
// (MoreLife: level 79 0, 83 1550, 84 4500, 85 4500), and the varieties whose template scripts set
// that index, as read from the 3.30 client.
type primordialTable struct{}

var primordialVarieties = map[string]bool{
	"CleansingBoss": true, "ConsumeBoss": true,
	"AngerBoss": true, "BenevolenceBoss": true, "IgnoranceBoss": true,
	"AngerBossUBER": true, "BenevolenceBossUBER": true, "IgnoranceBossUBER": true,
}

func (primordialTable) Index(id string) (int, bool) {
	if primordialVarieties[id] {
		return 8, true
	}
	return 0, false
}

func (primordialTable) Percent(index, level int) (int, bool) {
	rows := map[int]int{79: 0, 83: 1550, 84: 4500, 85: 4500}
	v, ok := rows[level]
	return v, ok && index == 8
}

// The three candidate lives of each fight on the Primordial table, as the data trace computed
// them: the table ignored (poedb), added to the map and map boss rows, added in place of the map
// boss row. None is checked in game.
var primordialLives = []struct {
	variety        string
	level          int
	ignored, added float64
	addedNoMapBoss float64
}{
	{"CleansingBoss", 84, 42_002_733, 125_525_623, 87_550_549},
	{"CleansingBoss", 85, 44_750_522, 133_423_947, 93_107_096},
	{"ConsumeBoss", 84, 41_121_557, 122_892_218, 85_713_824},
	{"ConsumeBoss", 85, 43_811_700, 130_624_843, 91_153_800},
	{"AngerBoss", 84, 58_745_081, 175_560_311, 122_448_320},
	{"AngerBossUBER", 85, 45_063_462, 134_356_981, 93_758_195},
	{"BenevolenceBossUBER", 85, 45_063_462, 134_356_981, 93_758_195},
	{"IgnoranceBossUBER", 85, 45_063_462, 134_356_981, 93_758_195},
}

func TestPrimordialBossesReturnARange(t *testing.T) {
	tb := tables(t)
	src := Sources{LifeScaling: primordialTable{}}
	for _, c := range primordialLives {
		spec := Spec{VarietyID: c.variety, Level: c.level, Rarity: Unique, InMap: true, MapBoss: true}
		got := tb.Resolve(spec, src).Life
		if want := (Range{Low: c.ignored, High: c.added}); got != want {
			t.Errorf("%s L%d: life %v, want %v", c.variety, c.level, got, want)
		}
		v := tb.Varieties[c.variety]
		scaling := LifeScalingPercents{Map: tb.Map[c.level].LifePercent, MapBoss: tb.MapBoss[c.level].LifePercent}
		readings := lifeTableReadings(scaling, 4500)
		if got := Life(BaseLife(tb.Level(c.level).Life, v.LifeMultiplier), tb.RarityLifePercent[Unique], readings[2]); got != c.addedNoMapBoss {
			t.Errorf("%s L%d: life without the map boss row %.0f, want %.0f", c.variety, c.level, got, c.addedNoMapBoss)
		}
	}
}

func TestNoLifeTableIsExact(t *testing.T) {
	got := tables(t).Resolve(Spec{VarietyID: "TheShaperBoss", Level: 84, Rarity: Unique, InMap: true, MapBoss: true}, Sources{LifeScaling: primordialTable{}})
	if !got.Life.IsExact() || got.Life.Low != 75_193_704 {
		t.Errorf("Shaper life %v, want exactly 75193704", got.Life)
	}
}

func TestUnwiredLifeTableWaits(t *testing.T) {
	got := tables(t).Resolve(Spec{VarietyID: "CleansingBoss", Level: 84, Rarity: Unique, InMap: true, MapBoss: true, LifeTable: true}, Sources{})
	if got.Life != Exact(42_002_733) || len(got.Waits) == 0 || got.Waits[0] != WaitsLifeScaling {
		t.Errorf("life %v waits %v, want poedb's figure and a wait on %q", got.Life, got.Waits, WaitsLifeScaling)
	}
}

// The Magma Barrier's quick_guard_damage_absorb_limit rows as the 3.30 skill table holds them.
var magmaBarrier = []LevelValue{{1, 90}, {45, 7_500}, {46, 7_800}, {67, 30_000}, {68, 50_000}, {84, 850_000}}

func TestPerLevelStepToLinear(t *testing.T) {
	for _, c := range []struct {
		level int
		want  Range
	}{
		{83, Range{50_000, 800_000}},
		{84, Exact(850_000)},
		{68, Exact(50_000)},
		{90, Exact(850_000)},
	} {
		if got := PerLevel(magmaBarrier, c.level); got != c.want {
			t.Errorf("level %d: %v, want %v", c.level, got, c.want)
		}
	}
}
