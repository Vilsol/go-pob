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

// Tables are the game tables an encounter resolves against. All read the full download: the pruned one
// lacks columns they key on.
type Tables struct {
	Enemy func() (*enemy.Tables, error)
	Mods  func() (*monstermods.Tables, error)
	// Sources are the area, recipe, life-scaling and ailment tables; nil answers enemy.Sources{}.
	Sources func() (enemy.Sources, error)
}

// GameTables loads each table set once, on first use, for the game data version version() names then.
func GameTables(version func() string) Tables {
	cache := func() assetcache.AssetLoaderWrapper { return assetcache.AssetLoaderWrapper{Storage: storage.Get()} }
	enemyTables := sync.OnceValues(func() (*enemy.Tables, error) {
		return enemy.LoadTables(context.Background(), version(), cache()) //nolint:wrapcheck
	})
	return Tables{
		Enemy: enemyTables,
		Mods: sync.OnceValues(func() (*monstermods.Tables, error) {
			return monstermods.Load(context.Background(), version(), cache()) //nolint:wrapcheck
		}),
		Sources: sync.OnceValues(func() (enemy.Sources, error) {
			t, err := enemyTables()
			if err != nil {
				return enemy.Sources{}, err
			}
			return t.LoadSources(context.Background(), version(), cache()) //nolint:wrapcheck
		}),
	}
}

func (t Tables) sources() (enemy.Sources, error) {
	if t.Sources == nil {
		return enemy.Sources{}, nil
	}
	src, err := t.Sources()
	if err != nil {
		return enemy.Sources{}, fmt.Errorf("loading the area, recipe and life tables: %w", err)
	}
	return src, nil
}

// ErrWaits is a run refused because the enemy needs game tables the loaded game data version does not publish.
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

// Resolved is a saved encounter's enemy as the engine takes it: life and energy shield before the
// encounter's monster mods, which the engine applies itself.
type Resolved struct {
	Enemy        sim.Enemy
	Life         *sim.LifeRange
	EnergyShield *sim.LifeRange
	// Phases are the boss sheet's; none fights the boss as one pool.
	Phases []sim.Phase
	// Notes are what the page lists with the assumed states: why a boss is fought as one pool.
	Notes []result.AssumedState
}

// ResolveEnemy resolves a saved encounter's enemy through the enemy model, with the boss sheet's
// phases. The Config page's enemy keeps Config's defences.
func ResolveEnemy(b *pob.PathOfBuilding, saved enemy.Encounter, t Tables) (Resolved, error) {
	tables, err := t.Enemy()
	if err != nil {
		return Resolved{}, fmt.Errorf("loading the enemy tables: %w", err)
	}
	if saved.Enemy.Stock == result.EnemyFromConfig {
		return configEnemy(b, tables), nil
	}

	src, err := t.sources()
	if err != nil {
		return Resolved{}, err
	}
	r := tables.ResolveEncounter(saved, src)
	if w := waitsThatMatter(r.Waits); len(w) > 0 || len(r.Monsters) == 0 {
		if len(w) == 0 {
			w = r.Waits
		}
		return Resolved{}, fmt.Errorf("%w: %s", ErrWaits, strings.Join(w, "; "))
	}

	m := r.Monsters[0]
	out := Resolved{Enemy: sim.Enemy{
		Name: m.Name, Level: m.Level,
		FireResist: utils.Ptr(float64(m.Resistances.Fire)), ColdResist: utils.Ptr(float64(m.Resistances.Cold)),
		LightningResist: utils.Ptr(float64(m.Resistances.Lightning)), ChaosResist: utils.Ptr(float64(m.Resistances.Chaos)),
		Armour: utils.Ptr(m.Armour.Low), Evasion: utils.Ptr(m.Evasion.Low),
		DamageTakenMorePercent: r.DamageTakenMorePercent,
		LifeDamage:             m.Life.Low,
		EnergyShieldDamage:     m.EnergyShield,
	}, Phases: phasesOf(r)}
	if r.Custom {
		out.Enemy.Name = "custom " + out.Enemy.Name
	}
	if r.NoPhases != "" {
		out.Notes = append(out.Notes, result.AssumedState{Label: "Boss phases", Value: r.NoPhases})
	}
	if !m.Life.IsExact() {
		// the low reading is the nominal one: the life table ignored, as poedb publishes it
		out.Life = &sim.LifeRange{
			Low: m.Life.Low, Nominal: m.Life.Low, High: m.Life.High,
			Why:    "the life tables' readings disagree and none is checked in game",
			Settle: "the boss's life in game",
		}
	}
	return out, nil
}

// phasesOf are a resolved boss's phases from its sheet entry.
func phasesOf(r enemy.Resolved) []sim.Phase {
	if len(r.Sheet.Phases) == 0 {
		return nil
	}
	return sim.PhasesFromSheet(r.Sheet)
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
