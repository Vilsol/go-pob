package enemy

import (
	"context"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/Vilsol/go-pob-data/fields"
	"github.com/Vilsol/go-pob-data/loader"

	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/storage"
)

// testVersion is the game data every expected value below was published for.
const testVersion = "3.30"

var testTables = sync.OnceValues(func() (*Tables, error) {
	return LoadTables(context.Background(), testVersion, assetcache.AssetLoaderWrapper{Storage: storage.Get()})
})

func tables(t *testing.T) *Tables {
	t.Helper()
	tb, err := testTables()
	if err != nil {
		t.Fatalf("loading %s tables: %v", testVersion, err)
	}
	return tb
}

// poedbLife is poedb.tw's computed life of a unique monster at a level, from its monster pages for
// 3.30. poedb computes from the same tables, so a match shows we share its model, not that the
// game uses it.
var poedbLife = []struct {
	name    string
	variety string
	level   int
	want    float64
	source  string
}{
	{"The Shaper", "TheShaperBoss", 84, 75_193_704, "https://poedb.tw/us/The_Shaper"},
	{"The Shaper, standalone", "TheShaperBossStandalone", 68, 3_567_267, "https://poedb.tw/us/The_Shaper"},
	{"Master of the Blade, map boss", "MapBanditLeaderKraityn", 73, 1_106_109, "https://poedb.tw/us/Master_of_the_Blade"},
	{"Master of the Blade, standalone", "MapBanditLeaderKraitynStandalone", 68, 390_170, "https://poedb.tw/us/Master_of_the_Blade"},
	{"Master of the Blade, pantheon", "MapBanditLeaderKraitynPantheon", 68, 836_078, "https://poedb.tw/us/Master_of_the_Blade"},
	{"The Searing Exarch", "CleansingBoss", 84, 42_002_733, "https://poedb.tw/us/The_Searing_Exarch"},
	{"The Searing Exarch, gauntlet", "CleansingBossGauntlet", 68, 1_992_653, "https://poedb.tw/us/The_Searing_Exarch"},
	{"The Elder", "TheElder", 83, 47_135_222, "https://poedb.tw/us/The_Elder"},
	{"The Elder, standalone", "TheElderStandalone_", 68, 2_591_842, "https://poedb.tw/us/The_Elder"},
	{"Uber Elder: The Elder", "TheElderUber", 84, 48_405_947, "https://poedb.tw/us/Uber_Elder"},
	{"Uber Elder: The Shaper", "TheShaperBossUberElder", 84, 48_405_947, "https://poedb.tw/us/Uber_Elder"},
}

func TestLifeReproducesPublishedValues(t *testing.T) {
	tb := tables(t)
	for _, c := range poedbLife {
		t.Run(c.name, func(t *testing.T) {
			v, ok := tb.Varieties[c.variety]
			if !ok {
				t.Fatalf("no variety %s", c.variety)
			}
			scaling := LifeScalingPercents{Map: tb.Map[c.level].LifePercent, MapBoss: tb.MapBoss[c.level].LifePercent}
			got := Life(BaseLife(tb.Level(c.level).Life, v.LifeMultiplier), tb.RarityLifePercent[Unique], scaling)
			if got != c.want {
				t.Errorf("%s L%d: life %.0f, %s publishes %.0f (ratio %.6f)", c.variety, c.level, got, c.source, c.want, got/c.want)
			}
		})
	}
}

func TestRarityLifePercentsFromMods(t *testing.T) {
	tb := tables(t)
	want := map[Rarity]int{Normal: 0, Magic: 148, Rare: 390, Unique: 698}
	for r, w := range want {
		if got := tb.RarityLifePercent[r]; got != w {
			t.Errorf("%s: %d, want %d", r, got, w)
		}
	}
}

// The pruned download either refuses or, once its field list carries the columns, agrees with the full one.
func TestPrunedDownloadRefusesOrAgrees(t *testing.T) {
	ctx := loader.WithVariants(context.Background(), fields.MinVariant)
	pruned, err := LoadTables(ctx, testVersion, assetcache.AssetLoaderWrapper{Storage: storage.Get()})
	if err != nil {
		if !strings.Contains(err.Error(), "MonsterVarieties.MonsterTypesKey") {
			t.Errorf("refusal does not name the missing columns: %v", err)
		}
		return
	}
	if !reflect.DeepEqual(pruned, tables(t)) {
		t.Error("the pruned tables load but differ from the full ones")
	}
}
