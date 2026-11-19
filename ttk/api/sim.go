package api

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/ttk/sim"
)

var errMapRank = errors.New("a map index has no fight of its own to rank: rank one of its lines")

// ErrNotYet is what the engine answers for a part of the page it does not compute yet.
var ErrNotYet = errors.New("not in this version of the engine yet")

// Sim is the time-to-kill engine of ttk/sim behind the page's boundary.
type Sim struct {
	tables Tables
	// cache keeps calc outputs across runs, keyed by build, enemy and state.
	cache *sim.Cache
	runs  map[string]*simRun
	// whatIfs lists a ranking's what-ifs; tests shorten it.
	whatIfs func(b *pob.PathOfBuilding, categories []string) []sim.WhatIf
}

func NewSim(t Tables) *Sim {
	return &Sim{tables: t, cache: sim.NewCache(), runs: map[string]*simRun{}, whatIfs: whatIfs}
}

// session is a finished run's traces: a single enemy's or a pack's.
type session interface {
	Window(q result.TraceQuery) (result.Window, error)
	Seed(seed uint32) (result.Fight, error)
}

// simRun runs in two steps: the averaged fight (phase 1), then the full run, so the board and the
// headline have their numbers before the sampled fights are done. Each step is one call into the
// engine; a cancel lands between the two. A map index is one step.
type simRun struct {
	id       string
	b        *pob.PathOfBuilding
	setup    sim.Setup
	req      *sim.Request
	pack     *sim.PackRequest
	session  session
	res      *result.Result
	progress result.Progress
	prepared bool
	done     bool
	tables   Tables
	saved    enemy.Encounter
	// notes are listed with the assumed states.
	notes []result.AssumedState
}

func (r *simRun) fail(err error) {
	r.res = &result.Result{Status: result.Status{Outcome: result.OutcomeFailed, Reason: err.Error()}}
	r.done = true
}

func (r *simRun) simulate(mode result.RunMode) bool {
	opt := sim.Options{Progress: func(p result.Progress) { r.progress = p }}
	var err error
	if r.pack != nil {
		r.pack.Mode = mode
		var s *sim.PackSession
		if s, err = sim.SimulatePack(r.pack, opt); s != nil {
			r.session, r.res = s, s.Result()
		}
	} else {
		r.req.Mode = mode
		var s *sim.Session
		if s, err = sim.Simulate(r.req, opt); s != nil {
			r.session, r.res = s, s.Result()
		}
	}
	if r.res != nil && len(r.notes) > 0 {
		r.res.Assumed = append(slices.Clone(r.res.Assumed), r.notes...)
	}
	if err != nil {
		if r.res == nil {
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
	if !r.prepared {
		r.prepared = true
		if err := r.prepare(); err != nil {
			r.fail(err)
			return true
		}
		if r.res != nil {
			r.done = true
			return true
		}
		full := r.setup.Mode != result.ModeAveraged
		r.done = r.simulate(result.ModeAveraged) || !full
		return r.done
	}
	r.simulate(result.ModeFull)
	r.done = true
	return true
}

func (r *simRun) prepare() error {
	if kindOf(r.saved) == result.KindMap {
		res, err := r.mapIndex()
		r.res = res
		return err
	}
	e, notes, err := prepareEncounter(r.b, r.setup, r.saved, r.tables)
	r.req, r.pack, r.notes = e.Request, e.Pack, notes
	return err
}

// mapIndex runs each encounter a map line names, averaged, from the active config set's list.
func (r *simRun) mapIndex() (*result.Result, error) {
	list, err := enemy.LoadEncounters(r.b, activeConfigSetID(r.b))
	if err != nil {
		return nil, err //nolint:wrapcheck
	}
	lines := Request(r.saved).Map.Lines
	encounters := map[string]sim.Encounter{}
	for _, l := range lines {
		if l.Kind == result.MapTravel {
			continue
		}
		if _, ok := encounters[l.Encounter]; ok {
			continue
		}
		i := slices.IndexFunc(list, func(e enemy.Encounter) bool { return e.Name == l.Encounter })
		if i < 0 {
			return nil, fmt.Errorf("the map line %q names no saved encounter", l.Encounter)
		}
		if kindOf(list[i]) == result.KindMap {
			return nil, fmt.Errorf("the map line %q names another map", l.Encounter)
		}
		st := r.setup
		st.Mode = result.ModeAveraged
		e, _, err := prepareEncounter(r.b, st, list[i], r.tables)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", l.Encounter, err)
		}
		encounters[l.Encounter] = e
	}
	return sim.MapIndex(r.saved.Name, lines, encounters, sim.MovementSpeed(r.b)) //nolint:wrapcheck
}

// prepareEncounter prepares a saved single enemy or pack for the engine, with its monster mods and the
// boss sheet's phases.
func prepareEncounter(b *pob.PathOfBuilding, st sim.Setup, saved enemy.Encounter, t Tables) (sim.Encounter, []result.AssumedState, error) {
	out := sim.Encounter{Name: saved.Name}
	e, err := ResolveEnemy(b, saved, t)
	if err != nil {
		return out, nil, err
	}
	st.Encounter = Request(saved)
	st.Enemy, st.Life, st.EnergyShield, st.Phases = e.Enemy, e.Life, e.EnergyShield, e.Phases
	if len(saved.Mods) > 0 {
		if st.MonsterMods, err = t.Mods(); err != nil {
			return out, nil, fmt.Errorf("loading the monster mods: %w", err)
		}
	}
	if kindOf(saved) == result.KindPack {
		members := []sim.PackMember{{Label: saved.Name, Enemy: e.Enemy, Count: saved.Settings.Count}}
		out.Pack, err = sim.PreparePack(b, st, members, targetsOf(saved))
		return out, e.Notes, err //nolint:wrapcheck
	}
	out.Request, err = sim.Prepare(b, st)
	return out, e.Notes, err //nolint:wrapcheck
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

func (s *Sim) session(run string) (session, error) {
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
	one, ok := ses.(*sim.Session)
	if !ok {
		return nil, fmt.Errorf("\"if this were gone\" on a pack is %w", ErrNotYet)
	}
	h, err := one.Hold(req.Cause)
	if err != nil {
		return nil, err //nolint:wrapcheck
	}
	return &h, nil
}

// whatIfs are the ranking's what-ifs in the categories named, all when none is.
func whatIfs(b *pob.PathOfBuilding, categories []string) []sim.WhatIf {
	all := sim.TreeWhatIfs(b, 0)
	if len(categories) == 0 {
		return all
	}
	return slices.DeleteFunc(all, func(w sim.WhatIf) bool { return !slices.Contains(categories, w.Category) })
}

// simRanking ranks what-ifs on a finished run's averaged fight. Its first step lists the what-ifs;
// each later step ranks as many as fit its budget.
type simRanking struct {
	list    func(b *pob.PathOfBuilding, categories []string) []sim.WhatIf
	b       *pob.PathOfBuilding
	run     *simRun
	cats    []string
	whatIfs []sim.WhatIf
	listed  bool
	out     *result.Ranking
	err     error
}

func (k *simRanking) rank(ws []sim.WhatIf, opt sim.RankOptions) (*result.Ranking, error) {
	if k.run.pack != nil {
		return sim.RankPack(k.run.pack, ws, opt) //nolint:wrapcheck
	}
	return sim.Rank(k.run.req, ws, opt) //nolint:wrapcheck
}

func (k *simRanking) Step(budget time.Duration) bool {
	if k.err != nil {
		return true
	}
	if !k.listed {
		k.listed = true
		k.whatIfs = k.list(k.b, k.cats)
		k.out = &result.Ranking{Encounter: k.run.saved.Name, Total: len(k.whatIfs), Solver: result.SolverTimeline}
		if len(k.whatIfs) > 0 {
			return false
		}
	}
	stop := make(chan struct{})
	deadline := time.Now().Add(budget)
	opt := sim.RankOptions{Cancel: stop, Progress: func(int, int) {
		if stop != nil && time.Now().After(deadline) {
			close(stop)
			stop = nil
		}
	}}
	got, err := k.rank(k.whatIfs[k.out.Done:], opt)
	if err != nil && !errors.Is(err, sim.ErrCancelled) {
		k.err = err
		return true
	}
	if k.out.Done == 0 {
		k.out.BaseDeadSeconds, k.out.BaseExpectedHits, k.out.Solver = got.BaseDeadSeconds, got.BaseExpectedHits, got.Solver
	}
	k.out.Rows = append(k.out.Rows, got.Rows...)
	sort.SliceStable(k.out.Rows, func(i, j int) bool { return k.out.Rows[i].SavedSeconds > k.out.Rows[j].SavedSeconds })
	k.out.Done += got.Done
	k.out.Calcs += got.Calcs
	return k.out.Done >= k.out.Total
}

func (k *simRanking) Ranking() *result.Ranking {
	if k.out == nil {
		return &result.Ranking{Encounter: k.run.saved.Name}
	}
	return k.out
}

func (k *simRanking) Err() error { return k.err }

// Rank ranks the tree's what-ifs on run req.Run's averaged fight, single enemy or pack.
func (s *Sim) Rank(b *pob.PathOfBuilding, req result.RankRequest) (Ranking, error) {
	r := s.runs[req.Run]
	if r != nil && kindOf(r.saved) == result.KindMap {
		return nil, fmt.Errorf("%w", errMapRank)
	}
	if r == nil || (r.req == nil && r.pack == nil) {
		return nil, fmt.Errorf("%w %q that a ranking can start from", errNoRun, req.Run)
	}
	return &simRanking{list: s.whatIfs, b: b, run: r, cats: req.Categories}, nil
}

// Preview runs the what-if req names, by its label, against each named encounter of saved. Map indexes and
// encounters that cannot run are left out of the preview.
func (s *Sim) Preview(b *pob.PathOfBuilding, saved []enemy.Encounter, req result.PreviewRequest) (*result.BoardPreview, error) {
	all := s.whatIfs(b, nil)
	i := slices.IndexFunc(all, func(w sim.WhatIf) bool { return w.Label == req.WhatIf })
	if i < 0 {
		return nil, fmt.Errorf("no what-if %q", req.WhatIf)
	}
	var encounters []sim.Encounter
	for _, e := range saved {
		if !slices.Contains(req.Encounters, e.Name) || kindOf(e) == result.KindMap {
			continue
		}
		st := sim.Setup{Cache: s.cache, Mode: result.ModeAveraged}
		if p, _, err := prepareEncounter(b, st, e, s.tables); err == nil {
			encounters = append(encounters, p)
		}
	}
	p, err := sim.Preview(all[i], encounters)
	if err != nil {
		return nil, err //nolint:wrapcheck
	}
	return &p, nil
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
