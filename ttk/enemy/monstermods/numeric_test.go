package monstermods

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/Vilsol/go-pob-data/poe"

	"github.com/Vilsol/go-pob/builds"
	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/storage"
	"github.com/Vilsol/go-pob/utils"
)

var initCalcData = sync.OnceValue(func() error {
	return poe.InitializeAll(raw.DataContext(context.Background()), raw.LatestVersion, assetcache.AssetLoaderWrapper{Storage: storage.Get()}, nil)
})

func calcFor(t *testing.T, fixture string) *calculator.MiscCalculator {
	t.Helper()
	if err := initCalcData(); err != nil {
		t.Fatalf("loading game data: %v", err)
	}
	xml, err := os.ReadFile(filepath.Join("testdata", fixture))
	if err != nil {
		t.Fatal(err)
	}
	build, err := builds.ParseBuild(xml)
	if err != nil {
		t.Fatal(err)
	}
	return calculator.GetMiscCalculator(build)
}

func number(name string, v float64) pob.Input { return pob.Input{Name: name, Number: utils.Ptr(v)} }

func enemyModsOf(t *testing.T, ids ...string) []mod.Mod {
	t.Helper()
	n, err := tables(t).Numeric(ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.EnemyMods) == 0 {
		t.Fatalf("%v: no enemy mods", ids)
	}
	return n.EnemyMods
}

func output(key string) func(*calculator.Environment) float64 {
	return func(env *calculator.Environment) float64 { return env.Player.Output[key] }
}

func mainHand(key string) func(*calculator.Environment) float64 {
	return func(env *calculator.Environment) float64 {
		return env.Player.OutputTable[calculator.OutTableMainHand][key]
	}
}

// TestDefensiveModsMoveTheHit applies each mod through CalcOverride.EnemyMods and checks the hit
// against PoB's formula for the property, with the config zeroing the enemy's own value so the
// expected ratio is the mod's alone: resist (CalcOffence.lua:503, 3623) scales by 1 - resist/100,
// physical reduction (:3565) by 1 - reduction/100 with no armour, damage taken (:3534-3535) by
// (1 + inc/100) * more, and ailment self effects (:5070, :5483) by 1 + inc/100.
func TestDefensiveModsMoveTheHit(t *testing.T) {
	cases := []struct {
		name    string
		fixture string
		mod     string
		config  []pob.Input
		read    func(*calculator.Environment) float64
		want    float64
	}{
		{"fire resist", "spell.xml", "MonsterModResistantToFire", []pob.Input{number("enemyFireResist", 0)}, output("FireHitAverage"), 0.25},
		{"self ignite duration", "spell.xml", "MonsterModResistantToFire", nil, output("IgniteDuration"), 0.2},
		{"cold resist", "cold-spell.xml", "MonsterModResistantToCold", []pob.Input{number("enemyColdResist", 0)}, output("ColdHitAverage"), 0.25},
		{"lightning resist", "lightning-spell.xml", "MonsterModResistantToLightning", []pob.Input{number("enemyLightningResist", 0)}, output("LightningHitAverage"), 0.25},
		{"self shock effect", "lightning-spell.xml", "MonsterModResistantToLightning", nil, output("ShockEffectMod"), 0.2},
		{"chaos resist", "chaos-spell.xml", "MonsterModResistantToChaos", []pob.Input{number("enemyChaosResist", 0)}, output("ChaosHitAverage"), 0.4},
		{"all elemental resist", "spell.xml", "MonsterModArakaaliTouched", []pob.Input{number("enemyFireResist", 0)}, output("FireHitAverage"), 0.7},
		{"physical damage reduction", "attack.xml", "MonsterModPhysicalDamageReduction", []pob.Input{number("enemyArmour", 0)}, mainHand("PhysicalHitAverage"), 0.5},
		{"damage taken", "spell.xml", "MonsterModBerserker", nil, output("FireHitAverage"), 0.7},
		{"spell damage taken", "spell.xml", "MonsterModSpellResistant", nil, output("FireHitAverage"), 0.5},
		{"spell damage taken, attack", "attack.xml", "MonsterModSpellResistant", nil, mainHand("PhysicalHitAverage"), 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := calcFor(t, c.fixture)
			base := c.read(m.Calc(&calculator.CalcOverride{ConfigInputs: c.config}))
			if base <= 0 {
				t.Fatalf("REFUSING: nothing to scale (%v)", base)
			}
			got := c.read(m.Calc(&calculator.CalcOverride{ConfigInputs: c.config, EnemyMods: enemyModsOf(t, c.mod)})) / base
			if math.Abs(got-c.want) > 1e-9 {
				t.Errorf("%s: ratio %v, want %v", c.mod, got, c.want)
			}
		})
	}
}

// TestBlockLowersHitChance: CalcOffence.lua:2267-2272 multiplies the hit chance by 1 - block/100.
func TestBlockLowersHitChance(t *testing.T) {
	m := calcFor(t, "attack.xml")
	if b := mainHand("enemyBlockChance")(m.Base()); b != 0 {
		t.Fatalf("REFUSING: the enemy already blocks %v%%", b)
	}
	env := m.Calc(&calculator.CalcOverride{EnemyMods: enemyModsOf(t, "MonsterModAttackBlock")})
	out := env.Player.Output
	block := mainHand("enemyBlockChance")(env)
	if got, want := out["HitChance"], out["AccuracyHitChance"]*0.5; got != want || block != 50 {
		t.Errorf("hit chance %v with block %v, want %v", got, block, want)
	}
}

// TestEvasionIncreaseIsDoubledEvasion: CalcOffence.lua:2256 reads the enemy's evasion as
// BASE * (1 + INC/100), so 100% increased evasion hits like twice the base evasion.
func TestEvasionIncreaseIsDoubledEvasion(t *testing.T) {
	m := calcFor(t, "attack.xml")
	db := m.Base().Enemy.ModDB
	if inc := db.Sum(mod.TypeIncrease, nil, "Evasion"); inc != 0 {
		t.Fatalf("REFUSING: the enemy already has %v%% increased evasion", inc)
	}
	baseEvasion := db.Sum(mod.TypeBase, nil, "Evasion")
	withMod := m.Calc(&calculator.CalcOverride{EnemyMods: enemyModsOf(t, "MonsterModIncreasedEvasionRating")}).Player.Output["AccuracyHitChance"]
	doubled := m.Calc(&calculator.CalcOverride{ConfigInputs: []pob.Input{number("enemyEvasion", 2*baseEvasion)}}).Player.Output["AccuracyHitChance"]
	if withMod != doubled || withMod >= m.Base().Player.Output["AccuracyHitChance"] {
		t.Errorf("hit chance %v with the mod, %v at doubled evasion, %v base", withMod, doubled, m.Base().Player.Output["AccuracyHitChance"])
	}
}

// TestHexproofDropsCurses: CalcPerform.lua:2696 applies no curse to a Hexproof enemy, so the cursed
// build hits like the uncursed one.
func TestHexproofDropsCurses(t *testing.T) {
	plain := calcFor(t, "spell.xml").Base().Player.Output["FireHitAverage"]
	cursed := calcFor(t, "spell-cursed.xml")
	if cursed.Base().Player.Output["FireHitAverage"] <= plain {
		t.Fatal("REFUSING: the curse does not raise the hit")
	}
	if got := cursed.Calc(&calculator.CalcOverride{EnemyMods: enemyModsOf(t, "MonsterModHexproof")}).Player.Output["FireHitAverage"]; got != plain {
		t.Errorf("hexproof hit %v, want the uncursed %v", got, plain)
	}
}

func TestPoolAndUnread(t *testing.T) {
	n, err := tables(t).Numeric([]string{"MonsterModIncreasedLife", "MonsterModLifeRegeneration", "MonsterModEnergyShieldAura", "MonsterDoryanisSafeguards"})
	if err != nil {
		t.Fatal(err)
	}
	if want := (Pool{LifeIncreasePercent: 40, LifeAsEnergyShieldPercent: 40, LifeRegenPercentPerSecond: 3}); n.Pool != want {
		t.Errorf("pool %+v, want %+v", n.Pool, want)
	}
	if len(n.EnemyMods) != 0 {
		t.Errorf("%d enemy mods, want none", len(n.EnemyMods))
	}
	want := []StatValue{{"MonsterDoryanisSafeguards", "avoid_damage_%", 50}, {"MonsterDoryanisSafeguards", "global_defences_+%", 100}}
	if !slices.Equal(n.Unread, want) {
		t.Errorf("unread %v, want %v", n.Unread, want)
	}
	if _, err := tables(t).Numeric([]string{"NoSuchMod"}); err == nil {
		t.Error("an unknown mod is accepted")
	}
}

// TestDefensiveStatsExist: every listed stat is carried by a prefix or suffix at the tested version.
func TestDefensiveStatsExist(t *testing.T) {
	carried := map[string]bool{}
	for _, m := range tables(t).Mods {
		if g := GroupOf(m); g == GroupPrefix || g == GroupSuffix {
			for _, s := range m.Stats {
				carried[s.ID] = true
			}
		}
	}
	for _, d := range Defensive {
		if !carried[d.Stat] {
			t.Errorf("%s: no prefix or suffix carries it", d.Stat)
		}
	}
}
