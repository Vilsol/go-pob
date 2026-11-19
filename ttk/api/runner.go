package api

import (
	"errors"
	"fmt"
	"time"

	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/result"
)

// Runner keeps the runs and rankings in progress, by id, for a worker that steps them.
type Runner struct {
	Engine Engine
	// Data is the game data version every fingerprint carries.
	Data string

	runs     map[string]*running
	rankings map[string]Ranking
}

type running struct {
	run         Run
	fingerprint result.Fingerprint
	summary     result.EncounterSummary
	done        bool
}

// Step is one step's report: the progress, how many phases are filled and whether the run is finished.
type Step struct {
	Progress result.Progress
	Phases   int
	Done     bool
}

type RankStep struct {
	Ranking *result.Ranking
	Done    bool
	// Queued rows wait for a timeline run; Simulated estimates a run has replaced.
	Queued    int
	Simulated int
}

// RankSimulate asks the ranking of base run Run to run estimated rows on the timeline: those named by their ID, and
// with Everything every one.
type RankSimulate struct {
	Run        string
	IDs        []string
	Everything bool
}

var errNoRun = errors.New("no such run")

func NewRunner(e Engine, data string) *Runner {
	return &Runner{Engine: e, Data: data, runs: map[string]*running{}, rankings: map[string]Ranking{}}
}

// Start begins req.Run, replacing a run of the same id. req.Encounter is derived from saved, whatever the
// page sent.
func (r *Runner) Start(b *pob.PathOfBuilding, saved enemy.Encounter, req result.RunRequest) error {
	build, err := BuildFingerprint(b)
	if err != nil {
		return err
	}
	r.Cancel(result.CancelRequest{Run: req.Run})
	var list []enemy.Encounter
	if len(saved.Map) > 0 {
		list, _ = enemy.LoadEncounters(b, activeConfigSetID(b))
	}
	req.Encounter = Request(saved)
	run, err := r.Engine.Start(b, saved, req)
	if err != nil {
		return fmt.Errorf("starting %s: %w", saved.Name, err)
	}
	r.runs[req.Run] = &running{
		run:         run,
		fingerprint: fingerprintIn(build, saved, list, r.Data, r.Engine.Version()),
		summary:     Summarize(saved),
	}
	return nil
}

// Step advances a run by about budgetMs milliseconds.
func (r *Runner) Step(run string, budgetMs int) (Step, error) {
	x, ok := r.runs[run]
	if !ok {
		return Step{}, fmt.Errorf("%w %q", errNoRun, run)
	}
	if !x.done {
		x.done = x.run.Step(time.Duration(budgetMs) * time.Millisecond)
	}
	p := x.run.Progress()
	p.Run = run
	return Step{Progress: p, Phases: len(x.run.Result().Status.Phases), Done: x.done}, nil
}

// Result is what a run has so far, keyed by the fingerprint of the build and encounter it started from.
func (r *Runner) Result(run string) (*result.Result, error) {
	x, ok := r.runs[run]
	if !ok {
		return nil, fmt.Errorf("%w %q", errNoRun, run)
	}
	out := *x.run.Result()
	out.Schema = result.Schema
	out.Fingerprint = x.fingerprint
	out.Encounter = x.summary
	return &out, nil
}

// Cancel drops a run; a finished run's traces go with it.
func (r *Runner) Cancel(req result.CancelRequest) {
	if _, ok := r.runs[req.Run]; ok {
		delete(r.runs, req.Run)
		r.Engine.Forget(req.Run)
	}
}

// CancelRank stops the ranking of base run req.Run and keeps the run.
func (r *Runner) CancelRank(req result.CancelRequest) {
	delete(r.rankings, req.Run)
}

func (r *Runner) Trace(q result.TraceQuery) (*result.Window, error) {
	return r.Engine.Trace(q) //nolint:wrapcheck
}

// TraceAgainst is Trace with the ghosts of run baseline's averaged fight.
func (r *Runner) TraceAgainst(q result.TraceQuery, baseline string) (*result.Window, error) {
	return r.Engine.TraceAgainst(q, baseline) //nolint:wrapcheck
}

func (r *Runner) Seed(req result.SeedRequest) (*result.Fight, error) {
	return r.Engine.Seed(req) //nolint:wrapcheck
}

func (r *Runner) Hold(req result.HoldRequest) (*result.Hold, error) {
	return r.Engine.Hold(req) //nolint:wrapcheck
}

// Rank begins a ranking under req.Run, the base run's id; CancelRank with that id stops it.
func (r *Runner) Rank(b *pob.PathOfBuilding, req result.RankRequest) error {
	k, err := r.Engine.Rank(b, req)
	if err != nil {
		return err //nolint:wrapcheck
	}
	r.rankings[req.Run] = k
	return nil
}

// RankStep advances a ranking. A finished ranking is kept, so RankSimulate can ask it for more timeline runs.
func (r *Runner) RankStep(run string, budgetMs int) (RankStep, error) {
	k, ok := r.rankings[run]
	if !ok {
		return RankStep{}, fmt.Errorf("%w %q", errNoRun, run)
	}
	done := k.Step(time.Duration(budgetMs) * time.Millisecond)
	out := RankStep{Ranking: k.Ranking(), Done: done, Queued: k.Queued(), Simulated: k.Simulated()}
	if err := k.Err(); done && err != nil {
		delete(r.rankings, run)
		return out, fmt.Errorf("ranking: %w", err)
	}
	return out, nil
}

// RankSimulate queues estimated rows of a ranking for timeline runs; RankStep runs them.
func (r *Runner) RankSimulate(req RankSimulate) error {
	k, ok := r.rankings[req.Run]
	if !ok {
		return fmt.Errorf("%w %q", errNoRun, req.Run)
	}
	return k.Simulate(req.IDs, req.Everything) //nolint:wrapcheck
}

// Preview runs a what-if against the active config set's encounters named in req.
func (r *Runner) Preview(b *pob.PathOfBuilding, req result.PreviewRequest) (*result.BoardPreview, error) {
	saved, err := enemy.LoadEncounters(b, activeConfigSetID(b))
	if err != nil {
		return nil, err //nolint:wrapcheck
	}
	return r.Engine.Preview(b, saved, req) //nolint:wrapcheck
}

func (r *Runner) Board(b *pob.PathOfBuilding) (Board, error) {
	return ReadBoard(b, r.Data, r.Engine.Version())
}

func activeConfigSetID(b *pob.PathOfBuilding) int {
	if sets := b.Config.ConfigSets; len(sets) > 0 {
		return sets[b.ActiveConfigSetIndex()].ID
	}
	return 1
}
