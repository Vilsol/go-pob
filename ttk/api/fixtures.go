package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/result"
)

// FixtureStock as an encounter's stock id picks a fixture by name ("fixture:two-hit"); any other
// encounter gets the fixture of its kind.
const FixtureStock = "fixture:"

// RankingFixture is the fixture name holding a result.Ranking rather than a result.Result.
const RankingFixture = "ranking"

var (
	errNoFixture = errors.New("no fixture")
	errNoHold    = errors.New("no hold")
)

// Fixtures replays recorded results: a stand-in engine for the page while the real one is built.
// Its phases arrive one per step; traces return the recorded overview whatever the window.
type Fixtures struct {
	byName  map[string]*result.Result
	ranking *result.Ranking
	runs    map[string]*result.Result
}

// FixtureFile is one recorded fixture: its name (the file name without .json) and its JSON.
type FixtureFile struct {
	Name string
	JSON string
}

// NewFixtures decodes fixture files.
func NewFixtures(files []FixtureFile) (*Fixtures, error) {
	f := &Fixtures{byName: map[string]*result.Result{}, runs: map[string]*result.Result{}}
	for _, file := range files {
		name, text := file.Name, file.JSON
		if name == RankingFixture {
			f.ranking = &result.Ranking{}
			if err := json.Unmarshal([]byte(text), f.ranking); err != nil {
				return nil, fmt.Errorf("fixture %s: %w", name, err)
			}
			continue
		}
		r := &result.Result{}
		if err := json.Unmarshal([]byte(text), r); err != nil {
			return nil, fmt.Errorf("fixture %s: %w", name, err)
		}
		f.byName[name] = r
	}
	return f, nil
}

func (f *Fixtures) pick(e enemy.Encounter, kind result.EncounterKind) (*result.Result, error) {
	if name, ok := strings.CutPrefix(e.Enemy.Stock, FixtureStock); ok {
		if r := f.byName[name]; r != nil {
			return r, nil
		}
		return nil, fmt.Errorf("%w %q", errNoFixture, name)
	}
	if r := f.byName[string(kind)]; r != nil {
		return r, nil
	}
	return nil, fmt.Errorf("%w for a %s", errNoFixture, kind)
}

type fixtureRun struct {
	id     string
	full   *result.Result
	phases int
	filled int
}

// phase drops what the phases not yet filled would carry.
func phase(full *result.Result, filled int) *result.Result {
	out := *full
	phases := full.Status.Phases[:filled]
	out.Status.Phases = phases
	has := map[result.Phase]bool{}
	for _, p := range phases {
		has[p] = true
	}
	if !has[result.PhaseSampled] {
		out.Median, out.Sampled = nil, nil
	}
	if !has[result.PhaseRanged] {
		out.Ranged = nil
	}
	if !has[result.PhaseHolds] {
		out.Holds = nil
	}
	return &out
}

func (r *fixtureRun) Step(time.Duration) bool {
	if r.filled < r.phases {
		r.filled++
	}
	return r.filled == r.phases
}

func (r *fixtureRun) Progress() result.Progress {
	p := result.Progress{Run: r.id, Phase: result.PhaseAveraged}
	if r.filled > 0 {
		p.Phase = r.full.Status.Phases[r.filled-1]
	}
	if s := r.full.Sampled; s != nil && r.filled > 0 {
		p.SamplesTotal = s.Runs
		if p.Phase != result.PhaseAveraged {
			p.SamplesDone = s.Runs
		}
	}
	p.StatesVisited = len(r.full.States)
	return p
}

func (r *fixtureRun) Result() *result.Result {
	return phase(r.full, r.filled)
}

func (f *Fixtures) Version() string { return "fixtures" }

func (f *Fixtures) Start(_ *pob.PathOfBuilding, saved enemy.Encounter, req result.RunRequest) (Run, error) {
	full, err := f.pick(saved, req.Encounter.Kind)
	if err != nil {
		return nil, err
	}
	phases := len(full.Status.Phases)
	if req.Mode == result.ModeAveraged {
		phases = min(phases, 1)
	}
	f.runs[req.Run] = full
	return &fixtureRun{id: req.Run, full: full, phases: phases}, nil
}

func (f *Fixtures) run(id string) (*result.Result, error) {
	r := f.runs[id]
	if r == nil {
		return nil, fmt.Errorf("%w %q", errNoRun, id)
	}
	return r, nil
}

func (f *Fixtures) Trace(q result.TraceQuery) (*result.Window, error) {
	r, err := f.run(q.Fight.Run)
	if err != nil {
		return nil, err
	}
	fight := r.Averaged
	if q.Fight.Kind == result.FightSampled && r.Median != nil {
		fight = r.Median
	}
	if fight == nil {
		return nil, fmt.Errorf("%w: run %q has no %s fight", errNoFixture, q.Fight.Run, q.Fight.Kind)
	}
	w := fight.Overview
	return &w, nil
}

// TraceAgainst gives a recorded window without ghosts: a recorded result keeps no baseline run.
func (f *Fixtures) TraceAgainst(q result.TraceQuery, _ string) (*result.Window, error) {
	return f.Trace(q)
}

func (f *Fixtures) Seed(req result.SeedRequest) (*result.Fight, error) {
	r, err := f.run(req.Run)
	if err != nil {
		return nil, err
	}
	if r.Median == nil {
		return nil, fmt.Errorf("%w: run %q has no sampled fight", errNoFixture, req.Run)
	}
	fight := *r.Median
	fight.Seed, fight.Pick = req.Seed, result.PickBin
	return &fight, nil
}

func (f *Fixtures) Hold(req result.HoldRequest) (*result.Hold, error) {
	r, err := f.run(req.Run)
	if err != nil {
		return nil, err
	}
	for _, h := range r.Holds {
		if h.Cause == req.Cause {
			return &h, nil
		}
	}
	return nil, fmt.Errorf("%w for %q", errNoHold, req.Cause)
}

type fixtureRanking struct{ r *result.Ranking }

func (k fixtureRanking) Step(time.Duration) bool  { return true }
func (k fixtureRanking) Ranking() *result.Ranking { return k.r }
func (k fixtureRanking) Err() error               { return nil }
func (k fixtureRanking) Queued() int              { return 0 }
func (k fixtureRanking) Simulated() int           { return 0 }

func (k fixtureRanking) Simulate([]string, bool) error {
	return fmt.Errorf("running a recorded ranking's rows is %w", ErrNotYet)
}

func (f *Fixtures) Rank(*pob.PathOfBuilding, result.RankRequest) (Ranking, error) {
	if f.ranking == nil {
		return nil, fmt.Errorf("%w %q", errNoFixture, RankingFixture)
	}
	return fixtureRanking{f.ranking}, nil
}

func (f *Fixtures) Preview(_ *pob.PathOfBuilding, _ []enemy.Encounter, req result.PreviewRequest) (*result.BoardPreview, error) {
	if f.ranking != nil {
		// a preview names its what-if by label, the request by the row's id
		label := req.WhatIf
		for _, row := range f.ranking.Rows {
			if row.ID != "" && row.ID == req.WhatIf {
				label = row.WhatIf
			}
		}
		for _, p := range f.ranking.Previews {
			if p.WhatIf == label {
				return &p, nil
			}
		}
	}
	return nil, fmt.Errorf("%w: no preview of %q", errNoFixture, req.WhatIf)
}

func (f *Fixtures) Forget(run string) { delete(f.runs, run) }

func (f *Fixtures) StockEnemies() StockCatalogue { return stockCatalogue() }

func (f *Fixtures) MonsterMods() ModCatalogue {
	return ModCatalogue{Waits: []string{WaitsMonsterMods}}
}
