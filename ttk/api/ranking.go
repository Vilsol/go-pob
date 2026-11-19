package api

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"time"

	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/ttk/sim"
)

// simRanking ranks what-ifs on a finished run's averaged fight, a slice per step. A single enemy is ranked as the
// engine's Rank ranks it in one call: every what-if estimated first, then the best on the timeline, then any row whose
// estimate, raised by the most a run beat its estimate, can pass the last of them. Each what-if's estimate and run
// depend on nothing but the run and the what-if, so slicing them across steps gives the rows one call gives. A pack is
// run on the timeline row by row.
type simRanking struct {
	list    func(b *pob.PathOfBuilding, categories []string) []sim.WhatIf
	b       *pob.PathOfBuilding
	run     *simRun
	cats    []string
	whatIfs []sim.WhatIf
	listed  bool
	out     *result.Ranking
	err     error

	// top is how many of the best estimates the timeline runs first.
	top int
	// estimated is set once every what-if has its estimate; queue holds the rows the timeline runs next.
	estimated bool
	queue     []queued
	byID      map[string]sim.WhatIf
	// gap is the largest gap between a run and its estimate, beat the most a run saved beyond it.
	gap, beat float64
	simulated int
	// boundary is the current pass's last top row's saving; ran says whether the pass ran a row.
	boundary float64
	ran      bool
}

// queued is a row waiting for a timeline run; a pass row runs only if, when its turn comes, it can still pass the
// boundary its pass started with, as the engine checks it.
type queued struct {
	id   string
	pass bool
}

func (k *simRanking) rank(ws []sim.WhatIf, opt sim.RankOptions) (*result.Ranking, error) {
	if k.run.pack != nil {
		return sim.RankPack(k.run.pack, ws, opt) //nolint:wrapcheck
	}
	return sim.Rank(k.run.req, ws, opt) //nolint:wrapcheck
}

// within ranks ws with a cancel that lands once the budget is spent, or once done reports reach stopAt.
func (k *simRanking) within(ws []sim.WhatIf, deadline time.Time, stopAt int, everything bool) (*result.Ranking, error) {
	stop := make(chan struct{})
	opt := sim.RankOptions{Cancel: stop, Everything: everything, Progress: func(done, _ int) {
		if stop != nil && (done >= stopAt || time.Now().After(deadline)) {
			close(stop)
			stop = nil
		}
	}}
	got, err := k.rank(ws, opt)
	if err != nil && !errors.Is(err, sim.ErrCancelled) {
		return nil, err
	}
	return got, nil
}

func (k *simRanking) Step(budget time.Duration) bool {
	if k.err != nil {
		return true
	}
	if !k.listed {
		k.listed = true
		k.whatIfs = k.list(k.b, k.cats)
		k.out = &result.Ranking{Encounter: k.run.saved.Name, Total: len(k.whatIfs), Solver: result.SolverTimeline}
		k.byID = make(map[string]sim.WhatIf, len(k.whatIfs))
		for _, w := range k.whatIfs {
			k.byID[w.ID] = w
		}
		if k.top <= 0 {
			k.top = sim.DefaultRankTop
		}
		k.boundary = -1
		return len(k.whatIfs) == 0
	}
	deadline := time.Now().Add(budget)
	if !k.estimated {
		rest := k.whatIfs[k.out.Done:]
		// The engine estimates every what-if it is given before it runs any: the cancel lands at the end of the
		// estimates, and the timeline runs are this ranking's own, below.
		got, err := k.within(rest, deadline, len(rest), false)
		if err != nil {
			k.err = err
			return true
		}
		if k.out.Done == 0 {
			k.out.BaseDeadSeconds, k.out.BaseExpectedHits, k.out.Solver = got.BaseDeadSeconds, got.BaseExpectedHits, got.Solver
		}
		k.add(got)
		k.out.Done += got.Done
		if k.out.Done < k.out.Total {
			return false
		}
		k.estimated = true
		for _, id := range k.best() {
			k.queue = append(k.queue, queued{id: id})
		}
		return k.next()
	}
	for len(k.queue) > 0 && k.queue[0].pass && !k.passes(k.queue[0].id) {
		k.queue = k.queue[1:]
	}
	if len(k.queue) == 0 {
		return k.next()
	}
	// A pass row runs alone, since the row after it is checked against the error its run may raise; rows asked for
	// outright run together, as many as the budget allows.
	n := 1
	if !k.queue[0].pass {
		n = slices.IndexFunc(k.queue, func(q queued) bool { return q.pass })
		if n < 0 {
			n = len(k.queue)
		}
	}
	ws := make([]sim.WhatIf, n)
	for i, q := range k.queue[:n] {
		ws[i] = k.byID[q.id]
	}
	got, err := k.within(ws, deadline, n, true)
	if err != nil {
		k.err = err
		return true
	}
	k.ran = k.ran || k.queue[0].pass
	k.queue = k.queue[got.Done:]
	k.add(got)
	return k.next()
}

// passes is whether a pass row can still pass its pass's boundary.
func (k *simRanking) passes(id string) bool {
	i := slices.IndexFunc(k.out.Rows, func(r result.RankRow) bool { return r.ID == id })
	row := k.out.Rows[i]
	return row.Estimate && !k.unchanged(row) && row.SavedSeconds+k.beat > k.boundary
}

// add merges a slice's rows: a row run on the timeline replaces its estimate and measures the estimate's error.
func (k *simRanking) add(got *result.Ranking) {
	k.out.Calcs += got.Calcs
	for _, row := range got.Rows {
		i := slices.IndexFunc(k.out.Rows, func(r result.RankRow) bool { return r.ID == row.ID })
		if i < 0 {
			k.out.Rows = append(k.out.Rows, row)
			continue
		}
		if est := k.out.Rows[i]; est.Estimate && !row.Estimate {
			k.gap = math.Max(k.gap, math.Abs(row.DeadSeconds-est.DeadSeconds))
			k.beat = math.Max(k.beat, row.SavedSeconds-est.SavedSeconds)
			k.simulated++
		}
		k.out.Rows[i] = row
	}
	sort.SliceStable(k.out.Rows, func(i, j int) bool { return k.out.Rows[i].SavedSeconds > k.out.Rows[j].SavedSeconds })
	k.out.EstimateErrorSeconds = 0
	if slices.ContainsFunc(k.out.Rows, func(r result.RankRow) bool { return r.Estimate }) {
		k.out.EstimateErrorSeconds = k.gap
	}
}

// best are the ids of the top estimated rows.
func (k *simRanking) best() []string {
	var out []string
	for _, row := range k.out.Rows[:min(k.top, len(k.out.Rows))] {
		if row.Estimate {
			out = append(out, row.ID)
		}
	}
	return out
}

// next starts a pass over the rows below the top once the queue is empty, as long as the last pass ran a row, and
// reports whether the ranking is finished.
func (k *simRanking) next() bool {
	if len(k.queue) > 0 {
		return false
	}
	rows := k.out.Rows
	if len(rows) <= k.top || (k.boundary >= 0 && !k.ran) {
		return true
	}
	k.boundary, k.ran = math.Max(rows[k.top-1].SavedSeconds, 0), false
	for _, row := range rows[k.top:] {
		k.queue = append(k.queue, queued{id: row.ID, pass: true})
	}
	return false
}

// unchanged is an estimate the engine saw change nothing: the base fight's own time and hits, which it never runs.
func (k *simRanking) unchanged(row result.RankRow) bool {
	return row.DeadSeconds == k.out.BaseDeadSeconds && row.ExpectedHits == k.out.BaseExpectedHits
}

// Simulate queues rows still estimated to run on the timeline: the ones named first, then, with everything, every
// other one, best first.
func (k *simRanking) Simulate(ids []string, everything bool) error {
	if !k.estimated {
		return fmt.Errorf("%w", errNotRanked)
	}
	var front []queued
	for _, id := range ids {
		if _, ok := k.byID[id]; !ok {
			return fmt.Errorf("%w %q in this ranking", errNoWhatIf, id)
		}
		if k.isEstimate(id) && !slices.ContainsFunc(front, func(q queued) bool { return q.id == id }) {
			front = append(front, queued{id: id})
		}
	}
	if everything {
		for _, row := range k.out.Rows {
			if row.Estimate && !slices.ContainsFunc(front, func(q queued) bool { return q.id == row.ID }) {
				front = append(front, queued{id: row.ID})
			}
		}
	}
	k.queue = append(front, k.queue...)
	return nil
}

func (k *simRanking) isEstimate(id string) bool {
	i := slices.IndexFunc(k.out.Rows, func(r result.RankRow) bool { return r.ID == id })
	return i >= 0 && k.out.Rows[i].Estimate
}

var (
	errNotRanked = errors.New("the ranking has not estimated every what-if yet")
	errNoWhatIf  = errors.New("no what-if")
)

func (k *simRanking) Ranking() *result.Ranking {
	if k.out == nil {
		return &result.Ranking{Encounter: k.run.saved.Name}
	}
	return k.out
}

func (k *simRanking) Err() error { return k.err }

// Queued is how many rows wait for a timeline run, Simulated how many estimates a run has replaced.
func (k *simRanking) Queued() int    { return len(k.queue) }
func (k *simRanking) Simulated() int { return k.simulated }
