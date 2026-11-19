package api

import (
	"errors"
	"fmt"
	"time"

	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/result"
)

// UnavailableReason is the failed row's reason while no engine is built in.
const UnavailableReason = "The time-to-kill engine is not in this version yet."

var errUnavailable = errors.New(UnavailableReason)

func unavailable() error { return fmt.Errorf("%w", errUnavailable) }

// Unavailable is the engine of a build without one: every run fails at once with UnavailableReason.
type Unavailable struct{}

type failedRun struct{ run string }

func (f failedRun) Step(time.Duration) bool { return true }

func (f failedRun) Progress() result.Progress {
	return result.Progress{Run: f.run, Phase: result.PhaseAveraged}
}

func (f failedRun) Result() *result.Result {
	return &result.Result{Status: result.Status{Outcome: result.OutcomeFailed, Reason: UnavailableReason}}
}

func (Unavailable) Version() string { return "none" }

func (Unavailable) Start(_ *pob.PathOfBuilding, _ enemy.Encounter, req result.RunRequest) (Run, error) {
	return failedRun{run: req.Run}, nil
}

func (Unavailable) Trace(result.TraceQuery) (*result.Window, error) { return nil, unavailable() }

func (Unavailable) TraceAgainst(result.TraceQuery, string) (*result.Window, error) {
	return nil, unavailable()
}

func (Unavailable) Seed(result.SeedRequest) (*result.Fight, error) { return nil, unavailable() }

func (Unavailable) Hold(result.HoldRequest) (*result.Hold, error) { return nil, unavailable() }

func (Unavailable) Rank(*pob.PathOfBuilding, result.RankRequest) (Ranking, error) {
	return nil, unavailable()
}

func (Unavailable) Preview(*pob.PathOfBuilding, []enemy.Encounter, result.PreviewRequest) (*result.BoardPreview, error) {
	return nil, unavailable()
}

func (Unavailable) Forget(string) {}

func (Unavailable) StockEnemies() StockCatalogue { return stockCatalogue() }

func (Unavailable) MonsterMods() ModCatalogue { return ModCatalogue{Waits: []string{WaitsMonsterMods}} }
