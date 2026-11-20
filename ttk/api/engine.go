// Package api is what the time-to-kill page calls: the Engine a run goes through, the run registry
// the worker steps, the board's fingerprints and the operations on a config set's saved encounters.
package api

import (
	"time"

	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/result"
)

// Engine computes time-to-kill results. Every call is synchronous: a run and a ranking advance in
// steps, so the worker can take a cancel between two of them.
type Engine interface {
	// Version is part of every fingerprint; a change that can move a result changes it.
	Version() string
	// Start begins a run of saved against b. req.Encounter is saved as a request; the engine
	// resolves the enemy from saved, which carries what an EnemyRef cannot (variety, rarity).
	Start(b *pob.PathOfBuilding, saved enemy.Encounter, req result.RunRequest) (Run, error)
	// Trace, Seed and Hold read a run that Start began and Forget has not dropped.
	Trace(q result.TraceQuery) (*result.Window, error)
	// TraceAgainst is Trace with the ghost lines of run baseline's averaged fight over the same columns: a zoomed or
	// brushed window's "previous run". A baseline that cannot ghost this run (gone, or another kind of fight) gives
	// the window without ghosts.
	TraceAgainst(q result.TraceQuery, baseline string) (*result.Window, error)
	Seed(req result.SeedRequest) (*result.Fight, error)
	Hold(req result.HoldRequest) (*result.Hold, error)
	Rank(b *pob.PathOfBuilding, req result.RankRequest) (Ranking, error)
	// Preview runs one what-if against the named encounters of saved, the active config set's list.
	Preview(b *pob.PathOfBuilding, saved []enemy.Encounter, req result.PreviewRequest) (*result.BoardPreview, error)
	Forget(run string)

	StockEnemies() StockCatalogue
	MonsterMods() ModCatalogue
}

// Run is one run in progress.
type Run interface {
	// Step works for about budget and reports whether the run is finished.
	Step(budget time.Duration) bool
	Progress() result.Progress
	// Result is what the run has so far; Status.Phases lists the phases filled.
	Result() *result.Result
}

// Ranking is one ranking in progress.
type Ranking interface {
	Step(budget time.Duration) bool
	Ranking() *result.Ranking
	// Err is why a finished ranking stopped early.
	Err() error
	// Simulate runs estimated rows on the timeline: those named by ID, first, and with everything every other one.
	// The ranking's Step runs them.
	Simulate(ids []string, everything bool) error
	// Queued is how many rows wait for a timeline run, Simulated how many estimates a run has replaced.
	Queued() int
	Simulated() int
}

// StockCatalogue is the enemy picker's list; Waits names the tables whose absence hides a group.
type StockCatalogue struct {
	Enemies []enemy.StockEntry
	Waits   []string
	// EnemyWaits are the listed enemies a run refuses until go-pob-data publishes the tables named.
	EnemyWaits []StockWaits
}

type StockWaits struct {
	ID    string
	Waits []string
}

// MonsterMod is one row of the monster-mod picker.
type MonsterMod struct {
	ID    string
	Label string
	// Timed mods carry the clock mark.
	Timed bool
	// WikiValue says the sheet's value comes from the wiki, not the game files.
	WikiValue bool
	// Inert mods cannot change a kill time; the picker greys them.
	Inert bool
}

type ModCatalogue struct {
	Mods  []MonsterMod
	Waits []string
}

// WaitsMonsterMods is what the mod picker waits for until the monster-mod sheet exists.
const WaitsMonsterMods = "the monster-mod sheet and Mods.{Id,Domain,Stats}"

// a stock fight that waits for the area or recipe tables does so before any monster table is read
func stockCatalogue() StockCatalogue { return stockCatalogueFrom(&enemy.Tables{}, enemy.Sources{}) }

func stockCatalogueFrom(tables *enemy.Tables, src enemy.Sources) StockCatalogue {
	list, waits := enemy.StockList(src)
	out := StockCatalogue{Enemies: list, Waits: waits}
	for _, e := range list {
		if e.Kind == enemy.KindMonster {
			continue
		}
		r := tables.ResolveEncounter(enemy.Encounter{Enemy: enemy.Enemy{Stock: e.ID}}, src)
		if w := waitsThatMatter(r.Waits); len(w) > 0 {
			out.EnemyWaits = append(out.EnemyWaits, StockWaits{ID: e.ID, Waits: w})
		}
	}
	return out
}
