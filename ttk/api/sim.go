package api

import (
	"errors"
	"fmt"
	"time"

	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/ttk/sim"
)

// ErrNotYet is what the engine answers for a part of the page it does not compute yet.
var ErrNotYet = errors.New("not in this version of the engine yet")

// Sim is the time-to-kill engine of ttk/sim behind the page's boundary.
type Sim struct {
	tables Tables
	// cache keeps calc outputs across runs, keyed by build, enemy and state.
	cache *sim.Cache
	runs  map[string]*simRun
}

func NewSim(t Tables) *Sim {
	return &Sim{tables: t, cache: sim.NewCache(), runs: map[string]*simRun{}}
}

// simRun runs in two steps: the averaged fight (phase 1), then the full run, so the board and the
// headline have their numbers before the sampled fights are done. Each step is one call into the
// engine; a cancel lands between the two.
type simRun struct {
	id       string
	b        *pob.PathOfBuilding
	setup    sim.Setup
	req      *sim.Request
	session  *sim.Session
	res      *result.Result
	progress result.Progress
	done     bool
	tables   Tables
	saved    enemy.Encounter
	// unapplied are monster-mod effects this engine version cannot take, listed with the assumed states.
	unapplied []string
}

func (r *simRun) fail(err error) {
	r.res = &result.Result{Status: result.Status{Outcome: result.OutcomeFailed, Reason: err.Error()}}
	r.done = true
}

func (r *simRun) simulate(mode result.RunMode) bool {
	r.req.Mode = mode
	s, err := sim.Simulate(r.req, sim.Options{Progress: func(p result.Progress) { r.progress = p }})
	if s != nil {
		r.session, r.res = s, s.Result()
		for _, u := range r.unapplied {
			r.res.Assumed = append(r.res.Assumed, result.AssumedState{Label: "Monster mod not simulated: " + u, Value: "ignored"})
		}
	}
	if err != nil {
		if s == nil {
			r.fail(err)
		}
		return true
	}
	return mode == result.ModeFull
}

func (r *simRun) Step(time.Duration) bool {
	if r.done {
		return true
	}
	if r.req == nil {
		req, err := r.prepare()
		if err != nil {
			r.fail(err)
			return true
		}
		r.req = req
		full := r.setup.Mode != result.ModeAveraged
		r.done = r.simulate(result.ModeAveraged) || !full
		return r.done
	}
	r.simulate(result.ModeFull)
	r.done = true
	return true
}

func (r *simRun) prepare() (*sim.Request, error) {
	switch kindOf(r.saved) {
	case result.KindPack:
		return nil, fmt.Errorf("packs are %w", ErrNotYet)
	case result.KindMap:
		return nil, fmt.Errorf("the map index is %w", ErrNotYet)
	}
	e, err := ResolveEnemy(r.b, r.saved, r.tables)
	if err != nil {
		return nil, err
	}
	r.setup.Enemy, r.setup.Life, r.setup.EnergyShield, r.unapplied = e.Enemy, e.Life, e.EnergyShield, e.Unapplied
	return sim.Prepare(r.b, r.setup) //nolint:wrapcheck
}

func (r *simRun) Progress() result.Progress {
	p := r.progress
	p.Run = r.id
	if p.Phase == "" {
		p.Phase = result.PhaseAveraged
	}
	return p
}

func (r *simRun) Result() *result.Result {
	if r.res == nil {
		return &result.Result{}
	}
	return r.res
}

func (s *Sim) Version() string { return "sim-" + sim.EngineVersion }

func (s *Sim) Start(b *pob.PathOfBuilding, saved enemy.Encounter, req result.RunRequest) (Run, error) {
	r := &simRun{
		id: req.Run, b: b, saved: saved, tables: s.tables,
		setup: sim.Setup{
			Encounter: req.Encounter, Cache: s.cache, Run: req.Run, Mode: req.Mode, Seed: req.Seed,
			Samples: req.Samples, Columns: req.Columns, CapSeconds: req.CapSeconds,
		},
	}
	s.runs[req.Run] = r
	return r, nil
}

func (s *Sim) session(run string) (*sim.Session, error) {
	r := s.runs[run]
	if r == nil || r.session == nil {
		return nil, fmt.Errorf("%w %q", errNoRun, run)
	}
	return r.session, nil
}

func (s *Sim) Trace(q result.TraceQuery) (*result.Window, error) {
	ses, err := s.session(q.Fight.Run)
	if err != nil {
		return nil, err
	}
	w, err := ses.Window(q)
	if err != nil {
		return nil, err //nolint:wrapcheck
	}
	return &w, nil
}

func (s *Sim) Seed(req result.SeedRequest) (*result.Fight, error) {
	ses, err := s.session(req.Run)
	if err != nil {
		return nil, err
	}
	f, err := ses.Seed(req.Seed)
	if err != nil {
		return nil, err //nolint:wrapcheck
	}
	return &f, nil
}

func (s *Sim) Hold(req result.HoldRequest) (*result.Hold, error) {
	ses, err := s.session(req.Run)
	if err != nil {
		return nil, err
	}
	h, err := ses.Hold(req.Cause)
	if err != nil {
		return nil, err //nolint:wrapcheck
	}
	return &h, nil
}

func (s *Sim) Rank(*pob.PathOfBuilding, result.RankRequest) (Ranking, error) {
	return nil, fmt.Errorf("ranking is %w", ErrNotYet)
}

func (s *Sim) Preview(*pob.PathOfBuilding, []enemy.Encounter, result.PreviewRequest) (*result.BoardPreview, error) {
	return nil, fmt.Errorf("a preview on the board is %w", ErrNotYet)
}

func (s *Sim) Forget(run string) { delete(s.runs, run) }

func (s *Sim) StockEnemies() StockCatalogue { return stockCatalogue() }

func (s *Sim) MonsterMods() ModCatalogue {
	t, err := s.tables.Mods()
	if err != nil {
		return ModCatalogue{Waits: []string{err.Error()}}
	}
	entries := t.Catalogue()
	out := ModCatalogue{Mods: make([]MonsterMod, len(entries))}
	for i, e := range entries {
		out.Mods[i] = MonsterMod{ID: e.ID, Label: e.Name, Timed: e.Timed, WikiValue: e.WikiOnly, Inert: !e.ChangesKillTime}
	}
	return out
}
