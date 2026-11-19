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
}

// StockCatalogue is the enemy picker's list; Waits names the tables whose absence hides a group.
type StockCatalogue struct {
	Enemies []enemy.StockEntry
	Waits   []string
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

func stockCatalogue() StockCatalogue {
	list, waits := enemy.StockList(enemy.Sources{})
	return StockCatalogue{Enemies: list, Waits: waits}
}
