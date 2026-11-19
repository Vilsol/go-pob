package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/storage"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/enemy/monstermods"
	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/ttk/sim"
	"github.com/Vilsol/go-pob/utils"
)

// Tables are the game tables an encounter resolves against. Both read the full download: the pruned one
// lacks columns they key on.
type Tables struct {
	Enemy func() (*enemy.Tables, error)
	Mods  func() (*monstermods.Tables, error)
}

// GameTables loads each table set once, on first use, for the game data version version() names then.
func GameTables(version func() string) Tables {
	cache := func() assetcache.AssetLoaderWrapper { return assetcache.AssetLoaderWrapper{Storage: storage.Get()} }
	return Tables{
		Enemy: sync.OnceValues(func() (*enemy.Tables, error) {
			return enemy.LoadTables(context.Background(), version(), cache()) //nolint:wrapcheck
		}),
		Mods: sync.OnceValues(func() (*monstermods.Tables, error) {
			return monstermods.Load(context.Background(), version(), cache()) //nolint:wrapcheck
		}),
	}
}

// ErrWaits is a run refused because the enemy needs game tables go-pob-data does not publish yet.
var ErrWaits = errors.New("the enemy waits for game data")

// waitsThatMatter are the waits that change the pool or the damage the engine reads; the ailment threshold
// is not read by this engine version.
func waitsThatMatter(waits []string) []string {
	var out []string
	for _, w := range waits {
		if w != enemy.WaitsAilmentThreshold {
			out = append(out, w)
		}
	}
	return out
}

// Resolved is a saved encounter's enemy as the engine takes it.
type Resolved struct {
	Enemy        sim.Enemy
	Life         *sim.LifeRange
	EnergyShield *sim.LifeRange
	// Unapplied are what the encounter's monster mods do that this engine version cannot take yet.
	Unapplied []string
}

// ResolveEnemy resolves a saved encounter's enemy through the enemy model, and its monster mods'
// pool changes through the monster-mod tables. The Config page's enemy keeps Config's defences.
func ResolveEnemy(b *pob.PathOfBuilding, saved enemy.Encounter, t Tables) (Resolved, error) {
	tables, err := t.Enemy()
	if err != nil {
		return Resolved{}, fmt.Errorf("loading the enemy tables: %w", err)
	}
	if saved.Enemy.Stock == result.EnemyFromConfig {
		return configEnemy(b, tables), nil
	}

	r := tables.ResolveEncounter(saved, enemy.Sources{})
	if w := waitsThatMatter(r.Waits); len(w) > 0 || len(r.Monsters) == 0 {
		if len(w) == 0 {
			w = r.Waits
		}
		return Resolved{}, fmt.Errorf("%w: %s", ErrWaits, strings.Join(w, "; "))
	}

	m := r.Monsters[0]
	life, lifeRange := m.Life.Low, (*sim.LifeRange)(nil)
	es := m.EnergyShield
	out := Resolved{Enemy: sim.Enemy{
		Name: m.Name, Level: m.Level,
		FireResist: utils.Ptr(float64(m.Resistances.Fire)), ColdResist: utils.Ptr(float64(m.Resistances.Cold)),
		LightningResist: utils.Ptr(float64(m.Resistances.Lightning)), ChaosResist: utils.Ptr(float64(m.Resistances.Chaos)),
		Armour: utils.Ptr(m.Armour.Low), Evasion: utils.Ptr(m.Evasion.Low),
		DamageTakenMorePercent: r.DamageTakenMorePercent,
	}}
	if r.Custom {
		out.Enemy.Name = "custom " + out.Enemy.Name
	}

	scale := 1.0
	if len(saved.Mods) > 0 {
		mods, err := t.Mods()
		if err != nil {
			return Resolved{}, fmt.Errorf("loading the monster mods: %w", err)
		}
		n, err := mods.Numeric(saved.Mods)
		if err != nil {
			return Resolved{}, err //nolint:wrapcheck
		}
		scale += n.Pool.LifeIncreasePercent / 100
		if p := n.Pool.LifeAsEnergyShieldPercent; p != 0 {
			es += life * scale * p / 100
		}
		if len(n.EnemyMods) > 0 {
			out.Unapplied = append(out.Unapplied, fmt.Sprintf("%d monster-mod stats on the enemy's defences", len(n.EnemyMods)))
		}
		if n.Pool.LifeRegenPercentPerSecond != 0 {
			out.Unapplied = append(out.Unapplied, "monster-mod life regeneration")
		}
		for _, u := range n.Unread {
			out.Unapplied = append(out.Unapplied, u.Mod+": "+u.Stat)
		}
	}
	out.Enemy.LifeDamage = life * scale
	out.Enemy.EnergyShieldDamage = es
	if !m.Life.IsExact() {
		// the low reading is the nominal one: the life table ignored, as poedb publishes it
		lifeRange = &sim.LifeRange{
			Low: m.Life.Low * scale, Nominal: m.Life.Low * scale, High: m.Life.High * scale,
			Why:    "the life tables' readings disagree and none is checked in game",
			Settle: "the boss's life in game",
		}
	}
	out.Life = lifeRange
	return out, nil
}

// configEnemy is the Config page's enemy: its level and boss setting through the enemy model's pool, with
// Config's own defences.
func configEnemy(b *pob.PathOfBuilding, t *enemy.Tables) Resolved {
	// one calc of the build, for the level Config resolves
	level := calculator.GetMiscCalculator(b).Base().EnemyLevel
	rarity, mapBoss := enemy.Unique, true
	if b.GetStringOption("enemyIsBoss") == "None" {
		rarity, mapBoss = enemy.Rare, false
	}
	_, inMap := t.Map[level]
	s := t.Resolve(enemy.Spec{Level: level, Rarity: rarity, InMap: inMap, MapBoss: mapBoss}, enemy.Sources{})
	return Resolved{Enemy: sim.Enemy{Name: "Config's enemy", Level: level, LifeDamage: s.Life.Low, EnergyShieldDamage: s.EnergyShield}}
}
