package sim

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/result"
)

// WhatIf is one change a ranking runs: what it is, and the calc override that makes it.
type WhatIf struct {
	ID       string
	Label    string
	Category string
	Override calculator.CalcOverride
}

// TreeWhatIfs are the passive tree's what-ifs as the power report lists them: each node it reports alone, added
// when unallocated and removed when allocated, within maxDepth nodes of the tree (0 for every node).
// Masteries and cluster notables, which the report fills in only as it runs, are not listed.
func TreeWhatIfs(b *pob.PathOfBuilding, maxDepth int) []WhatIf {
	misc := calculator.GetMiscCalculator(b)
	report := misc.NewPowerBuilder(calculator.PowerStat{Stat: "FullDPS", Label: "Full DPS"}, maxDepth).Report()
	out := make([]WhatIf, 0, len(report))

	for _, e := range report {
		if e.Cluster || e.Effect != 0 || (maxDepth > 0 && !e.Allocated && e.PathDist > maxDepth) {
			continue
		}

		w := WhatIf{ID: "node:" + strconv.FormatInt(e.ID, 10), Label: e.Name, Category: "tree", Override: calculator.CalcOverride{AddNodes: []int64{e.ID}}}
		if e.Allocated {
			w.ID, w.Label = w.ID+":remove", "Remove "+e.Name
			w.Override = calculator.CalcOverride{RemoveNodes: []int64{e.ID}}
		}

		out = append(out, w)
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })

	return out
}

// With is the lookup with a what-if made in every state's calc. Its states are cached apart from the build's own
// and from other what-ifs', and shared with every run that makes the same what-if.
func (l *CalcLookup) With(w WhatIf) *CalcLookup {
	c := *l
	c.whatIf, c.whatIfKey = &w.Override, w.ID
	c.calcs = 0

	return &c
}

// DefaultRankTop is how many of the best estimated rows a ranking runs on the timeline when its options name none.
const DefaultRankTop = 20

// RankOptions are a ranking's progress, cancel and solver.
type RankOptions struct {
	Cancel   <-chan struct{}
	Progress func(done, total int)
	// ConstantRate ranks with the constant-rate solver instead of the timeline: the stated fallback when a full
	// ranking is too slow. Expected hits and breakpoints are then not filled.
	ConstantRate bool
	// Top is how many of the best estimated rows the timeline runs, 0 for DefaultRankTop; a row further down is run
	// too when its estimate is within the estimates' error of the last of them. Every other row keeps its estimate.
	Top int
	// Everything runs the timeline for every row.
	Everything bool
}

// encounterRun is one encounter's averaged fight under a what-if, single enemy or pack.
type encounterRun struct {
	name   string
	req    *Request
	pack   *PackRequest
	solver result.RankSolver
}

type ranked struct {
	dead, hits float64
	killed     bool
	tr         *Trace
	req        *Request
}

func whatIfLookup(l Lookup, w *WhatIf) (Lookup, error) {
	if w == nil {
		return l, nil
	}

	cl, ok := l.(*CalcLookup)
	if !ok {
		return nil, fmt.Errorf("a what-if needs the calc's lookup, not %T", l)
	}

	return cl.With(*w), nil
}

// run is the encounter's averaged fight with w made, nil for the build as it is.
func (r *encounterRun) run(w *WhatIf) (ranked, error) {
	if r.pack != nil {
		pk := *r.pack
		pk.Kinds = append([]PackKind(nil), r.pack.Kinds...)

		for i, k := range pk.Kinds {
			lk, err := whatIfLookup(k.Request.Lookup, w)
			if err != nil {
				return ranked{}, err
			}

			kr := *k.Request
			kr.Lookup = lk
			pk.Kinds[i].Request = &kr
		}

		pt, err := runPack(&pk, Expected, 0, true)
		if err != nil {
			return ranked{}, err
		}

		return ranked{dead: pt.Merged.EndSeconds, hits: float64(pt.Merged.Actions), killed: pt.Merged.Killed}, nil
	}

	lk, err := whatIfLookup(r.req.Lookup, w)
	if err != nil {
		return ranked{}, err
	}

	req := *r.req
	req.Lookup = lk

	if r.solver == result.SolverConstantRate {
		cr, err := ConstantRate(&req.Scenario, lk)
		if err != nil {
			return ranked{}, err
		}

		return ranked{dead: math.Min(cr, req.Scenario.CapSeconds), killed: cr <= req.Scenario.CapSeconds, req: &req}, nil
	}

	tr, err := Run(&req.Scenario, lk, Expected, 0)
	if err != nil {
		return ranked{}, err
	}

	h := (&Session{req: &req}).hitsAveraged(tr)

	return ranked{dead: tr.EndSeconds, hits: h.ExpectedHits, killed: tr.Killed, tr: tr, req: &req}, nil
}

func (r *encounterRun) capSeconds() float64 {
	if r.pack != nil {
		return r.pack.Kinds[0].Request.Scenario.CapSeconds
	}

	return r.req.Scenario.CapSeconds
}

// Rank runs every what-if against one encounter's averaged fight and ranks them by the time each saves, with the
// change in expected hits to kill, the next breakpoint and the account row each shrinks most. A cancelled ranking
// returns the rows done so far.
func Rank(req *Request, whatIfs []WhatIf, opt RankOptions) (*result.Ranking, error) {
	return rank(&encounterRun{name: req.Encounter.Name, req: req}, whatIfs, opt)
}

// RankPack ranks what-ifs on a pack: by the time to kill the pack, with actions for hits.
func RankPack(req *PackRequest, whatIfs []WhatIf, opt RankOptions) (*result.Ranking, error) {
	return rank(&encounterRun{name: req.Encounter.Name, pack: req}, whatIfs, opt)
}

func calcsOf(r *encounterRun) int {
	if r.pack != nil {
		n := 0
		for _, k := range r.pack.Kinds {
			n += cacheCalcs(k.Request.Lookup)
		}

		return n
	}

	return cacheCalcs(r.req.Lookup)
}

func cacheCalcs(l Lookup) int {
	if cl, ok := l.(*CalcLookup); ok {
		return cl.cache.Calcs()
	}

	return l.Calcs()
}

func rank(r *encounterRun, whatIfs []WhatIf, opt RankOptions) (*result.Ranking, error) {
	r.solver = result.SolverTimeline
	if opt.ConstantRate && r.pack == nil {
		r.solver = result.SolverConstantRate
	}

	calcs0 := calcsOf(r)

	base, err := r.run(nil)
	if err != nil {
		return nil, err
	}

	out := &result.Ranking{Encounter: r.name, BaseDeadSeconds: base.dead, BaseExpectedHits: base.hits, Total: len(whatIfs), Solver: r.solver}

	var baseRows map[string]float64
	if base.tr != nil {
		baseRows = accountRows(base)
	}

	cancelled := func() bool {
		if opt.Cancel == nil {
			return false
		}

		select {
		case <-opt.Cancel:
			return true
		default:
			return false
		}
	}

	stop := func(rows []result.RankRow) (*result.Ranking, error) {
		out.Rows = append([]result.RankRow(nil), rows...)
		out.Calcs = calcsOf(r) - calcs0
		sortRows(out.Rows)

		return out, fmt.Errorf("ranking: %w", ErrCancelled)
	}

	exact := func(w *WhatIf) (result.RankRow, error) {
		got, err := r.run(w)

		switch {
		case errors.Is(err, ErrNoDamage):
			// A what-if that leaves no damage never kills: it costs the whole cap.
			got = ranked{dead: r.capSeconds()}
		case err != nil:
			return result.RankRow{}, fmt.Errorf("%s: %w", w.Label, err)
		}

		row := result.RankRow{
			ID: w.ID, WhatIf: w.Label, Category: w.Category, DeadSeconds: got.dead, SavedSeconds: base.dead - got.dead,
			ExpectedHits: got.hits, DeltaExpectedHits: got.hits - base.hits,
		}

		if got.tr != nil {
			s := &Session{req: got.req}
			if bps := s.breakpoints(got.tr); len(bps) > 0 {
				row.Breakpoint = bps[0]
			}

			row.Shrinks = shrinks(baseRows, accountRows(got))
		}

		return row, nil
	}

	if opt.Everything || r.solver == result.SolverConstantRate || base.tr == nil {
		rows := make([]result.RankRow, 0, len(whatIfs))

		for i := range whatIfs {
			if cancelled() {
				return stop(rows)
			}

			row, err := exact(&whatIfs[i])
			if err != nil {
				return nil, err
			}

			rows = append(rows, row)
			out.Done = i + 1

			if opt.Progress != nil {
				opt.Progress(out.Done, out.Total)
			}
		}

		out.Rows = rows
		sortRows(out.Rows)
		out.Calcs = calcsOf(r) - calcs0

		return out, nil
	}

	return r.estimated(out, base, whatIfs, opt, exact, cancelled, stop, calcs0)
}

// probe is a state an estimate calculates, standing for the fight's time in its life band.
type probe struct {
	state   State
	seconds float64
	rate    float64
}

// probes are the states an estimate reads: for each life band the fight visited, the state it spent the most time in
// there, standing for all of that band's time; the band it spent the most time in first.
func probes(tr *Trace, lookup Lookup) ([]probe, error) {
	tau := make([]float64, len(tr.States))

	for _, sg := range tr.segments {
		for _, m := range sg.mix {
			tau[m.state] += (sg.t1 - sg.t0) * m.w
		}
	}

	var (
		heaviest [3]int
		seconds  [3]float64
	)

	for b := range heaviest {
		heaviest[b] = -1
	}

	for i, s := range tr.States {
		b := s.Band()
		seconds[b] += tau[i]

		if tau[i] > 0 && (heaviest[b] < 0 || tau[i] > tau[heaviest[b]]) {
			heaviest[b] = i
		}
	}

	var out []probe

	for b, i := range heaviest {
		if i < 0 {
			continue
		}

		o, err := lookup.Outputs(tr.States[i])
		if err != nil {
			return nil, err
		}

		out = append(out, probe{state: tr.States[i], seconds: seconds[b], rate: rankRate(o)})
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].seconds > out[j].seconds })

	return out, nil
}

// rankRate is a state's rate for an estimate: the main skill's and every Full DPS skill's the rotation uses.
func rankRate(o *Outputs) float64 {
	v := o.DPS()
	for _, s := range o.Skills {
		if s.Role != RoleSpam {
			v += s.DPS
		}
	}

	return v
}

// estimated ranks every what-if by an estimate: the base fight's time in each life band scaled by the rate of the
// state it spent the most time in there, before over after the what-if. The band the fight spent the most time in
// is one calc; a what-if that leaves its rate as it was has the others calculated too, and one that leaves every
// one as it was is not run. Then the timeline runs the best Top, and every row whose estimated saving, raised by the
// most a run saved beyond its estimate, passes the last of them (or saves anything, when fewer save), until none does.
func (r *encounterRun) estimated(out *result.Ranking, base ranked, whatIfs []WhatIf, opt RankOptions,
	exact func(w *WhatIf) (result.RankRow, error), cancelled func() bool, stop func([]result.RankRow) (*result.Ranking, error), calcs0 int,
) (*result.Ranking, error) {
	ps, err := probes(base.tr, r.req.Lookup)
	if err != nil {
		return nil, err
	}

	top := opt.Top
	if top <= 0 {
		top = DefaultRankTop
	}

	total := len(whatIfs) + min(top, len(whatIfs))
	rows := make([]result.RankRow, 0, len(whatIfs))
	unchanged := make([]bool, len(whatIfs))

	for i := range whatIfs {
		if cancelled() {
			return stop(rows)
		}

		w := &whatIfs[i]

		lk, err := whatIfLookup(r.req.Lookup, w)
		if err != nil {
			return nil, err
		}

		// k is the base fight's time over the what-if's, by band; it stays 1 while the probes see no change.
		k := 1.0
		dead, hits := r.capSeconds(), 0.0
		same := true

		for j, p := range ps {
			o, err := lk.Outputs(p.state)

			switch {
			case errors.Is(err, ErrNoDamage):
				k = math.Inf(1)
			case err != nil:
				return nil, fmt.Errorf("%s: %w", w.Label, err)
			case rankRate(o) == p.rate:
				continue
			case j == 0:
				k = p.rate / rankRate(o)
			default:
				k = 1 + p.seconds/base.dead*(p.rate/rankRate(o)-1)
			}

			same = false

			break
		}

		if !math.IsInf(k, 1) {
			dead, hits = math.Min(base.dead*k, dead), base.hits*k
		}

		unchanged[i] = same
		rows = append(rows, result.RankRow{
			ID: w.ID, WhatIf: w.Label, Category: w.Category, DeadSeconds: dead, SavedSeconds: base.dead - dead,
			ExpectedHits: hits, DeltaExpectedHits: hits - base.hits, Estimate: true,
		})
		out.Done = i + 1

		if opt.Progress != nil {
			opt.Progress(out.Done, total)
		}
	}

	order := make([]int, len(rows))
	for i := range order {
		order[i] = i
	}

	sort.SliceStable(order, func(a, b int) bool { return rows[order[a]].SavedSeconds > rows[order[b]].SavedSeconds })

	gap, beat, ran := 0.0, 0.0, 0
	runRow := func(i int) error {
		est := rows[i]

		row, err := exact(&whatIfs[i])
		if err != nil {
			return err
		}

		gap = math.Max(gap, math.Abs(row.DeadSeconds-est.DeadSeconds))
		beat = math.Max(beat, row.SavedSeconds-est.SavedSeconds)

		rows[i] = row
		ran++

		if opt.Progress != nil {
			opt.Progress(len(whatIfs)+ran, max(total, len(whatIfs)+ran))
		}

		return nil
	}

	for _, i := range order[:min(top, len(order))] {
		if cancelled() {
			return stop(rows)
		}

		if err := runRow(i); err != nil {
			return nil, err
		}
	}

	for len(order) > top {
		sort.SliceStable(order, func(a, b int) bool { return rows[order[a]].SavedSeconds > rows[order[b]].SavedSeconds })

		boundary := math.Max(rows[order[top-1]].SavedSeconds, 0)
		more := false

		for _, i := range order[top:] {
			if !rows[i].Estimate || unchanged[i] || rows[i].SavedSeconds+beat <= boundary {
				continue
			}

			if cancelled() {
				return stop(rows)
			}

			if err := runRow(i); err != nil {
				return nil, err
			}

			more = true
		}

		if !more {
			break
		}
	}

	out.Rows = rows
	sortRows(out.Rows)
	out.Calcs = calcsOf(r) - calcs0

	if slices.ContainsFunc(rows, func(row result.RankRow) bool { return row.Estimate }) {
		out.EstimateErrorSeconds = gap
	}

	return out, nil
}

func sortRows(rows []result.RankRow) {
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].SavedSeconds > rows[j].SavedSeconds })
}

// accountRows are an averaged fight's account rows by cause, without the cause split's calcs.
func accountRows(r ranked) map[string]float64 {
	b := newBuilder(&r.req.Scenario, r.req.Lookup, r.req.Reference, 1, r.req.Skill, r.req.Skills)
	b.noSplit = true
	edges := []float64{0, r.tr.EndSeconds}
	acc := b.account(r.tr, b.global(r.tr), 0, r.tr.EndSeconds, result.BasisDead, edges)
	out := map[string]float64{}

	for _, row := range acc.Rows {
		out[row.Cause] = row.Seconds
	}

	return out
}

// shrinks is the row a what-if shrinks most; empty when none shrinks.
func shrinks(base, got map[string]float64) string {
	best, cause := 0.0, ""

	for c, v := range base {
		if d := v - got[c]; d > best {
			best, cause = d, c
		}
	}

	return cause
}

// Encounter is one saved encounter for a board preview: a single enemy or a pack.
type Encounter struct {
	Name    string
	Request *Request
	Pack    *PackRequest
}

// Preview runs one what-if against every encounter: the board's second change column.
func Preview(w WhatIf, encounters []Encounter) (result.BoardPreview, error) {
	out := result.BoardPreview{WhatIf: w.Label}

	for _, e := range encounters {
		r := &encounterRun{name: e.Name, req: e.Request, pack: e.Pack}

		base, err := r.run(nil)
		if err != nil {
			return out, fmt.Errorf("%s: %w", e.Name, err)
		}

		got, err := r.run(&w)
		if err != nil {
			return out, fmt.Errorf("%s: %w", e.Name, err)
		}

		out.Rows = append(out.Rows, result.PreviewRow{Encounter: e.Name, BaseDeadSeconds: base.dead, DeadSeconds: got.dead, ChangeSeconds: got.dead - base.dead})
	}

	return out, nil
}
