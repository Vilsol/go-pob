package sim

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/Vilsol/go-pob/ttk/result"
)

// EngineVersion keys results with the engine that produced them.
const EngineVersion = "3"

// Defaults for a request that leaves them unset.
const (
	DefaultSamples    = 200
	DefaultColumns    = 240
	DefaultCapSeconds = 600
	bandColumns       = 120
	histogramBins     = 20
	autoHolds         = 3
	// exactActions is the largest averaged kill, in actions, whose hits-to-kill table is computed exactly.
	exactActions = 10
	// exactCells is the grid the exact table convolves damage on.
	exactCells = 4096
)

// RangedInput is an input known only as a range; Apply returns the fight with the input at v.
type RangedInput struct {
	ID, Label, Unit, Why, Settle string
	// Cause is the account row the input feeds.
	Cause              string
	Low, Nominal, High float64
}

// Request is one encounter to run.
type Request struct {
	Run         string
	Fingerprint result.Fingerprint
	Encounter   result.EncounterSummary
	Scenario    Scenario
	Lookup      Lookup
	Reference   Reference
	Skill       string
	SkillGroup  int
	// Skills are the rotation's skills besides the main one, as the Config state reports them; Rotation the
	// result's entries, the main skill first. Without Full DPS both are empty and the main skill is the rotation.
	Skills   []SkillUse
	Rotation []result.RotationEntry
	Mode     result.RunMode
	Seed     uint32
	Samples  int
	Columns  int
	Ranged   []RangedInput
	// ApplyRanged builds the fight with ranged inputs at the given values; an input it is not given stays nominal.
	ApplyRanged func(values map[string]float64) (*Scenario, Lookup, error)
	Owned       []result.OwnedState
	Assumed     []result.AssumedState
	// Ailments is each damaging ailment's convergence check, deciding whether it runs as instances.
	Ailments []AilmentCheck
	// EnemyDiffs are the encounter's enemy values that differ from Config's.
	EnemyDiffs []result.EnemyDifference
}

// Options carries progress and cancel: closing Cancel stops the run at its next check.
type Options struct {
	Cancel   <-chan struct{}
	Progress func(result.Progress)
}

// Session holds one run's traces so the page can query windows, seeds and holds after the result.
type Session struct {
	req      *Request
	b        *builder
	averaged *Trace
	median   *Trace
	opt      Options
	// rangedRuns are the averaged fights at each ranged input's bounds, for trace queries.
	rangedRuns map[result.FightRef]*rangedRun
	// seeds of the sampled fights, re-run for a window's band.
	seeds []uint32
	res   *result.Result
}

var ErrCancelled = errors.New("cancelled")

func (s *Session) cancelled() bool {
	if s.opt.Cancel == nil {
		return false
	}

	select {
	case <-s.opt.Cancel:
		return true
	default:
		return false
	}
}

func (s *Session) progress(phase result.Phase, done, total int) {
	if s.opt.Progress != nil {
		s.opt.Progress(result.Progress{Run: s.req.Run, Phase: phase, StatesVisited: len(s.b.states), SamplesDone: done, SamplesTotal: total})
	}
}

// Simulate runs every phase the request's mode asks for and fills the result.
func Simulate(req *Request, opt Options) (*Session, error) {
	if req.Samples <= 0 {
		req.Samples = DefaultSamples
	}

	if req.Columns <= 0 {
		req.Columns = DefaultColumns
	}

	if req.Scenario.CapSeconds <= 0 {
		req.Scenario.CapSeconds = DefaultCapSeconds
	}

	s := &Session{req: req, opt: opt, b: newBuilder(&req.Scenario, req.Lookup, req.Reference, req.Columns, req.Skill, req.Skills)}
	res := &result.Result{
		Schema:      result.Schema,
		Fingerprint: req.Fingerprint,
		Encounter:   req.Encounter,
		Status:      result.Status{CapSeconds: req.Scenario.CapSeconds},
		Reference:   req.Reference.result(),
		Rotation:    req.rotation(),
		Owned:       append([]result.OwnedState(nil), req.Owned...),
		Assumed:     req.Assumed,
	}
	s.res = res

	fail := func(err error) (*Session, error) {
		res.Status.Outcome = result.OutcomeFailed
		if errors.Is(err, ErrCancelled) {
			res.Status.Outcome = result.OutcomeCancelled
		}

		res.Status.Reason = err.Error()

		return s, err
	}

	tr, err := Run(&req.Scenario, req.Lookup, Expected, 0)
	if err != nil {
		return fail(err)
	}

	s.averaged = tr

	if err := s.measureReaction(tr); err != nil {
		return fail(err)
	}

	ruledMeans(&req.Scenario, tr, res.Owned)

	avg := s.b.fight(tr, result.FightAveraged)
	res.Averaged = &avg
	res.Status.Outcome = result.OutcomeNotKilled

	if tr.Killed {
		res.Status.Outcome = result.OutcomeKilled
	}

	res.Hits = s.hitsAveraged(tr)
	res.Levers = s.levers(tr)
	res.Status.Phases = append(res.Status.Phases, result.PhaseAveraged)
	s.progress(result.PhaseAveraged, 0, 0)

	if req.Mode == result.ModeAveraged {
		s.finish()

		return s, nil
	}

	if s.cancelled() {
		return fail(fmt.Errorf("run %s: %w", req.Run, ErrCancelled))
	}

	if err := s.sampled(); err != nil {
		return fail(err)
	}

	res.Status.Phases = append(res.Status.Phases, result.PhaseSampled, result.PhaseSplit)

	if len(req.Ranged) > 0 {
		if err := s.ranged(); err != nil {
			return fail(err)
		}

		res.Status.Phases = append(res.Status.Phases, result.PhaseRanged)
	}

	if s.cancelled() {
		return fail(fmt.Errorf("run %s: %w", req.Run, ErrCancelled))
	}

	if err := s.autoHolds(); err != nil {
		return fail(err)
	}

	res.Status.Phases = append(res.Status.Phases, result.PhaseHolds)
	s.finish()

	return s, nil
}

// measureReaction re-runs the averaged fight with cooldown skills pressed the moment a use is back: the difference
// is what the reaction time before them costs.
func (s *Session) measureReaction(tr *Trace) error {
	if len(tr.waits) == 0 {
		return nil
	}

	sc := s.req.Scenario
	sc.noCooldownReaction = true

	quick, err := Run(&sc, s.req.Lookup, Expected, 0)
	if err != nil {
		return err
	}

	if tr.Killed && quick.Killed {
		s.b.reactionDead = tr.EndSeconds - quick.EndSeconds
		s.b.reactionLethal = tr.LethalSeconds - quick.LethalSeconds
	}

	return nil
}

func (req *Request) rotation() []result.RotationEntry {
	if len(req.Rotation) > 0 {
		return req.Rotation
	}

	return []result.RotationEntry{{Skill: req.Skill, SkillGroup: req.SkillGroup}}
}

// Result is the filled result.
func (s *Session) Result() *result.Result { return s.res }

// Averaged is the averaged fight's trace.
func (s *Session) Averaged() *Trace { return s.averaged }

func (s *Session) finish() {
	s.res.States = s.b.visited()
	s.res.Spread = result.SpreadHistogram

	switch {
	case s.res.Hits.Exact:
		s.res.Spread = result.SpreadHits
	case s.res.Averaged.EndSeconds > 60:
		s.res.Spread = result.SpreadFigure
	}
}

func seedOf(base uint32, i int) uint32 {
	z := uint64(base)<<32 | uint64(i) //nolint:gosec // i is a run index, never negative
	z += 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z ^= z >> 31

	return uint32(z) ^ uint32(z>>32) //nolint:gosec // folding 64 bits into a 32-bit seed is the point
}

type sampleRun struct {
	seed   uint32
	killed bool
	end    float64
}

func (s *Session) sampled() error {
	req := s.req
	n := req.Samples
	runs := make([]sampleRun, n)

	for i := range n {
		if i%16 == 0 && s.cancelled() {
			return fmt.Errorf("sampled fights: %w", ErrCancelled)
		}

		seed := seedOf(req.Seed, i)

		tr, err := run(&req.Scenario, req.Lookup, Sampled, seed, true)
		if err != nil {
			return err
		}

		runs[i] = sampleRun{seed: seed, killed: tr.Killed, end: tr.EndSeconds}
		s.progress(result.PhaseSampled, i+1, n)
	}

	bandEnd := 0.0
	for _, r := range runs {
		bandEnd = math.Max(bandEnd, r.end)
		s.seeds = append(s.seeds, r.seed)
	}

	b, err := s.band(0, bandEnd, bandColumns)
	if err != nil {
		return err
	}

	order := make([]int, n)
	for i := range order {
		order[i] = i
	}

	sort.SliceStable(order, func(a, b int) bool {
		ra, rb := runs[order[a]], runs[order[b]]
		if ra.killed != rb.killed {
			return ra.killed
		}

		return ra.end < rb.end
	})

	var killed []float64

	for _, i := range order {
		if runs[i].killed {
			killed = append(killed, runs[i].end)
		}
	}

	st := &result.Sampled{Runs: n, KilledRuns: len(killed)}
	pick := func(q float64) uint32 { return runs[order[min(n-1, int(q*float64(n-1)+0.5))]].seed }
	st.MedianSeed, st.FastSeed, st.SlowSeed = pick(0.5), pick(0.05), pick(0.95)

	if len(killed) > 0 {
		mean, sd := meanSD(killed)
		st.MeanSeconds = mean
		st.StdDevSeconds = sd
		st.SamplingErrorSeconds = sd / math.Sqrt(float64(len(killed)))
		st.Percentiles = result.Percentiles{
			P5Seconds: quantile(killed, 0.05), P25Seconds: quantile(killed, 0.25), P50Seconds: quantile(killed, 0.5),
			P75Seconds: quantile(killed, 0.75), P95Seconds: quantile(killed, 0.95),
		}
		st.Bins = bins(killed, runs, order)
	}

	st.Band = *b
	s.res.Sampled = st

	tr, err := Run(&req.Scenario, req.Lookup, Sampled, st.MedianSeed)
	if err != nil {
		return err
	}

	s.median = tr
	med := s.b.fight(tr, result.FightSampled)
	med.Pick = result.PickMedian

	for rank, i := range order {
		if runs[i].seed == st.MedianSeed {
			med.PercentileFraction = float64(rank) / float64(max(n-1, 1))

			break
		}
	}

	s.res.Median = &med

	return nil
}

func sampleBand(sc *Scenario, lookup Lookup, seed uint32, times, out []float64) error {
	tr, err := runPool(sc, lookup, Sampled, seed)
	if err != nil {
		return err
	}

	points := tr.Points()
	for k := range times {
		out[k] = poolAt(points, times[k])
	}

	return nil
}

func meanSD(xs []float64) (float64, float64) {
	mean := 0.0
	for _, x := range xs {
		mean += x
	}

	mean /= float64(len(xs))

	v := 0.0
	for _, x := range xs {
		v += (x - mean) * (x - mean)
	}

	if len(xs) > 1 {
		v /= float64(len(xs) - 1)
	}

	return mean, math.Sqrt(v)
}

// quantile of sorted xs, linear between ranks.
func quantile(xs []float64, q float64) float64 {
	if len(xs) == 1 {
		return xs[0]
	}

	pos := q * float64(len(xs)-1)
	i := int(math.Floor(pos))

	if i+1 >= len(xs) {
		return xs[len(xs)-1]
	}

	return xs[i] + (xs[i+1]-xs[i])*(pos-float64(i))
}

func bins(killed []float64, runs []sampleRun, order []int) []result.Bin {
	lo, hi := killed[0], killed[len(killed)-1]
	nb := histogramBins

	if hi-lo < 1e-9 {
		nb = 1
		hi = lo + 1e-9
	}

	w := (hi - lo) / float64(nb)
	out := make([]result.Bin, nb)

	for i := range out {
		out[i] = result.Bin{StartSeconds: lo + float64(i)*w, EndSeconds: lo + float64(i+1)*w}
	}

	out[nb-1].EndSeconds = hi

	for _, i := range order {
		r := runs[i]
		if !r.killed {
			continue
		}

		k := min(int((r.end-lo)/w), nb-1)
		if out[k].Runs == 0 {
			out[k].Seed = r.seed
		}

		out[k].Runs++
	}

	return out
}

// band is the sampled fights' pool over [a, c] at its columns' ends, as quantiles across the fights.
func (s *Session) band(a, c float64, columns int) (*result.Band, error) {
	b := &result.Band{StartSeconds: a, EndSeconds: c, Columns: columns, ColumnSeconds: (c - a) / float64(columns)}
	times := make([]float64, columns)

	for k := range times {
		times[k] = a + (c-a)*float64(k+1)/float64(columns)
	}

	pools := make([][]float64, len(s.seeds))

	for i, seed := range s.seeds {
		if i%16 == 0 && s.cancelled() {
			return nil, fmt.Errorf("sampled band: %w", ErrCancelled)
		}

		pools[i] = make([]float64, columns)
		if err := sampleBand(&s.req.Scenario, s.req.Lookup, seed, times, pools[i]); err != nil {
			return nil, err
		}
	}

	qs := []float64{0.05, 0.25, 0.5, 0.75, 0.95}
	cols := make([][]float64, len(qs))

	for i := range cols {
		cols[i] = make([]float64, columns)
	}

	vals := make([]float64, len(pools))

	for k := range columns {
		for i := range pools {
			vals[i] = pools[i][k]
		}

		sort.Float64s(vals)

		for q := range qs {
			cols[q][k] = quantile(vals, qs[q])
		}
	}

	b.P5Damage, b.P25Damage, b.P50Damage, b.P75Damage, b.P95Damage = cols[0], cols[1], cols[2], cols[3], cols[4]

	return b, nil
}

// Window answers a trace query on the averaged or median fight, or a sampled fight re-run from its seed.
func (s *Session) Window(q result.TraceQuery) (result.Window, error) {
	var tr *Trace

	b := s.b

	switch {
	case q.Fight.Ranged != "":
		ref := q.Fight
		ref.Run, ref.Kind, ref.Seed = s.req.Run, result.FightAveraged, 0

		rr, ok := s.rangedRuns[ref]
		if !ok {
			return result.Window{}, fmt.Errorf("no ranged fight %+v", q.Fight)
		}

		tr, b = rr.tr, rr.b
	case q.Fight.Kind == result.FightSampled && s.median != nil && q.Fight.Seed == s.median.Seed:
		tr = s.median
	case q.Fight.Kind == result.FightSampled:
		var err error

		tr, err = Run(&s.req.Scenario, s.req.Lookup, Sampled, q.Fight.Seed)
		if err != nil {
			return result.Window{}, err
		}
	default:
		tr = s.averaged
	}

	a := math.Max(0, q.StartSeconds)
	c := math.Min(tr.EndSeconds, q.EndSeconds)

	if c <= a {
		return result.Window{}, fmt.Errorf("empty window [%v, %v]", q.StartSeconds, q.EndSeconds)
	}

	w := b.window(tr, b.global(tr), a, c, q.Columns, true)

	if len(s.seeds) > 0 && q.Fight.Ranged == "" {
		band, err := s.band(a, c, w.Columns)
		if err != nil {
			return result.Window{}, err
		}

		w.Band = band
	}

	return w, nil
}

// Seed re-runs one sampled fight from its seed: trace, tracks and account with its luck row.
func (s *Session) Seed(seed uint32) (result.Fight, error) {
	tr, err := Run(&s.req.Scenario, s.req.Lookup, Sampled, seed)
	if err != nil {
		return result.Fight{}, err
	}

	f := s.b.fight(tr, result.FightSampled)
	s.res.States = s.b.visited()

	return f, nil
}
