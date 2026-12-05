package sim

import (
	"fmt"
	"math"
	"sort"

	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/result"
)

// PackMember is one kind of enemy in a pack and how many of it.
type PackMember struct {
	Label string
	Enemy Enemy
	Count int
}

// PreparePack builds a pack from a build: each kind's fight is prepared as the fight against one of it, and every
// kind shares the player. A pack starts warm unless the encounter says otherwise.
func PreparePack(b *pob.PathOfBuilding, st Setup, members []PackMember, targets int) (*PackRequest, error) {
	if len(members) == 0 || len(members) > MaxPackKinds || targets < 1 {
		return nil, fmt.Errorf("%w: %d kinds (1 to %d), %d targets per action", ErrPackSetup, len(members), MaxPackKinds, targets)
	}

	if st.Encounter.Start == "" {
		st.Encounter.Start = result.StartWarm
	}

	if st.Cache == nil {
		st.Cache = NewCache()
	}

	st.Encounter.Kind = result.KindPack
	st.Life, st.EnergyShield, st.Phases = nil, nil, nil
	req := &PackRequest{Run: st.Run, TargetsPerAction: targets, Mode: st.Mode, Seed: st.Seed, Samples: st.Samples, Columns: st.Columns, CapSeconds: st.CapSeconds}
	keys := make([]string, 0, len(members))

	for _, m := range members {
		if m.Count < 1 {
			return nil, fmt.Errorf("%w: %q has no enemies", ErrPackSetup, m.Label)
		}

		s := st
		s.Enemy = m.Enemy

		kr, err := Prepare(b, s)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.Label, err)
		}

		holdRuled(kr)

		if len(kr.Scenario.Timed) > 0 || len(kr.Ranged) > 0 {
			return nil, fmt.Errorf("%w: %q has timed or ranged monster mods, which a pack does not run", ErrPackSetup, m.Label)
		}

		if len(kr.Scenario.Toggles) > packKindShift {
			return nil, fmt.Errorf("%w: %d toggles", ErrPackSetup, len(kr.Scenario.Toggles))
		}

		req.Kinds = append(req.Kinds, PackKind{Label: m.Label, Count: m.Count, Request: kr})
		keys = append(keys, fmt.Sprintf("%d×%s", m.Count, m.Enemy.Key()))
	}

	first := req.Kinds[0].Request
	req.Reference = packReference(req.Kinds)
	req.Encounter = first.Encounter
	req.Fingerprint = first.Fingerprint
	req.Fingerprint.Encounter = hash(struct {
		E result.Encounter
		K []string
		T int
	}{st.Encounter, keys, targets})
	req.Fingerprint.Enemy = hash(keys)
	req.Assumed = first.Assumed
	req.Owned = append(append([]result.OwnedState(nil), first.Owned...), result.OwnedState{
		ID: "pack:targets", Simulated: true, ConfigValue: "one enemy",
		Label: fmt.Sprintf("Packs: each action hits up to %d living enemies, the first in the pack's order, until each dies", targets),
	}, result.OwnedState{
		ID: "pack:explosions", ConfigValue: "not in the fight",
		Label: "Enemy explosions on kill",
		Why:   "Path of Building computes an explosion's damage on its own skill, the build's on-kill explosion group, as its average damage times its explode chance against the killed enemy's life; the fight does not yet commit it to the enemies left",
	})

	return req, nil
}

// packReference is the rates that remove the whole pack, at one target, in the time each kind's own rates take
// for its share: the pool-weighted harmonic mean of the kinds' rates.
func packReference(kinds []PackKind) Reference {
	var pool, sidebar, config, rotation, culled float64

	for _, k := range kinds {
		p := float64(k.Count) * k.Request.Scenario.PoolDamage
		r := k.Request.Reference
		pool += p
		sidebar += p / r.SidebarDPS
		config += p / r.ConfigDPS
		rotation += p / r.RotationDPS
		culled += p / r.CulledRotationDPS
	}

	r := kinds[0].Request.Reference
	r.SidebarDPS, r.ConfigDPS, r.RotationDPS, r.CulledRotationDPS = pool/sidebar, pool/config, pool/rotation, pool/culled

	return r
}

// PackSession holds one pack run's traces for windows and seeds after the result.
type PackSession struct {
	req      *PackRequest
	b        *builder
	averaged *PackTrace
	median   *PackTrace
	opt      Options
	res      *result.Result
}

func (s *PackSession) Result() *result.Result { return s.res }

// Averaged is the averaged pack fight's traces.
func (s *PackSession) Averaged() *PackTrace { return s.averaged }

func (s *PackSession) cancelled() bool {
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

func newPackBuilder(req *PackRequest) *builder {
	first := req.Kinds[0].Request
	lookups := make([]Lookup, len(req.Kinds))

	for i, k := range req.Kinds {
		lookups[i] = k.Request.Lookup
	}

	k := float64(req.TargetsPerAction)
	ref := req.Reference
	ref.SidebarDPS *= k
	ref.ConfigDPS *= k
	ref.RotationDPS *= k
	ref.CulledRotationDPS *= k
	ref.MainHitDPS *= k
	ref.FullPreCullDPS *= k
	ref.Gaps = append([]rateGap(nil), ref.Gaps...)

	for i := range ref.Gaps {
		ref.Gaps[i].dps *= k
	}

	b := newBuilder(&first.Scenario, &packLookup{kinds: lookups, empty: &Outputs{Skill: first.Skill, CullMultiplier: 1}}, ref, req.Columns, first.Skill, first.Skills)
	b.dims = append(b.dims, dim{
		cause: CauseTargets, group: result.GroupEncounter, label: "Target slots left empty", config: 0, slots: true,
		get:  func(s State) int { return boolInt(s&emptySlotBit != 0) },
		set:  func(s State, v int) State { return s&^emptySlotBit | State(v)*emptySlotBit }, //nolint:gosec // 0 or 1
		held: func(State) bool { return false }, stack: -1, timed: -1, recent: -1, folded: -1,
	})

	return b
}

// SimulatePack runs a pack: the averaged fight, then the sampled ones the mode asks for.
func SimulatePack(req *PackRequest, opt Options) (*PackSession, error) {
	if req.Samples <= 0 {
		req.Samples = DefaultSamples
	}

	if req.Columns <= 0 {
		req.Columns = DefaultColumns
	}

	for i := range req.Kinds {
		sc := &req.Kinds[i].Request.Scenario
		if req.CapSeconds > 0 {
			sc.CapSeconds = req.CapSeconds
		}

		if sc.CapSeconds <= 0 {
			sc.CapSeconds = DefaultCapSeconds
		}
	}

	first := req.Kinds[0].Request
	s := &PackSession{req: req, opt: opt, b: newPackBuilder(req)}
	res := &result.Result{
		Schema: result.Schema, Fingerprint: req.Fingerprint, Encounter: req.Encounter,
		Status:    result.Status{CapSeconds: first.Scenario.CapSeconds},
		Reference: req.Reference.result(), Rotation: first.rotation(), Owned: req.Owned, Assumed: req.Assumed,
	}
	s.res = res

	fail := func(err error) (*PackSession, error) {
		res.Status.Outcome = result.OutcomeFailed
		res.Status.Reason = err.Error()

		return s, err
	}

	pt, err := runPack(req, Expected, 0, false)
	if err != nil {
		return fail(err)
	}

	s.averaged = pt
	avg := s.fight(pt, result.FightAveraged)
	res.Averaged = &avg
	res.Status.Outcome = result.OutcomeNotKilled

	if pt.Merged.Killed {
		res.Status.Outcome = result.OutcomeKilled
	}

	res.Hits = result.HitsToKill{ExpectedHits: float64(pt.Merged.Actions)}
	res.Pack = s.pack(pt)
	res.Status.Phases = append(res.Status.Phases, result.PhaseAveraged)

	if opt.Progress != nil {
		opt.Progress(result.Progress{Run: req.Run, Phase: result.PhaseAveraged, StatesVisited: len(s.b.states)})
	}

	if req.Mode != result.ModeAveraged {
		if err := s.sampled(); err != nil {
			return fail(err)
		}

		res.Status.Phases = append(res.Status.Phases, result.PhaseSampled, result.PhaseSplit)
	}

	res.States = s.b.visited()
	res.Spread = result.SpreadHistogram

	if res.Averaged.EndSeconds > 60 {
		res.Spread = result.SpreadFigure
	}

	return s, nil
}

// fight is one pack trace as the page reads it: the merged account and plot, one ledger per enemy, and the
// alive and not-yet-lethal counts as tracks.
func (s *PackSession) fight(pt *PackTrace, kind result.FightKind) result.Fight {
	s.b.emptySpans = pt.Empty
	f := s.b.fight(pt.Merged, kind)
	edges, _ := fightBuckets(pt.Merged)

	f.Ledgers = f.Ledgers[:0]
	for j, tr := range pt.Foes {
		l := s.b.ledger(tr, edges)
		l.Enemy = j
		l.CommittedNeverDealtDamage = tr.CommittedNeverDealt
		f.Ledgers = append(f.Ledgers, l)
	}

	f.Annotations = nil
	f.Tracks = packTracks(f.Tracks, pt)
	f.Overview.Tracks = s.packWindowTracks(f.Overview.Tracks, pt, &f.Overview)

	return f
}

// packTracks drops the single enemy's life-band tracks, which a pack has one of per enemy, and adds its counts.
func packTracks(in []result.Track, pt *PackTrace) []result.Track {
	out := in[:0:0]

	for _, t := range in {
		if t.ID != TrackFullLife && t.ID != TrackLowLife {
			out = append(out, t)
		}
	}

	n := float64(len(pt.Foes))

	return append(out,
		result.Track{ID: TrackAlive, Group: result.TrackEnemy, Kind: result.TrackSteps, Label: "Enemies alive", MaxValue: n},
		result.Track{ID: TrackDoomed, Group: result.TrackEnemy, Kind: result.TrackSteps, Label: "Enemies not yet lethal", MaxValue: n})
}

func (s *PackSession) packWindowTracks(in []result.TrackWindow, pt *PackTrace, w *result.Window) []result.TrackWindow {
	out := in[:0:0]

	for _, t := range in {
		if t.Track != TrackFullLife && t.Track != TrackLowLife {
			out = append(out, t)
		}
	}

	return append(out,
		stepWindow(TrackAlive, pt.Alive, w.StartSeconds, w.EndSeconds, w.Columns, w.ColumnSeconds, w.RawLimit),
		stepWindow(TrackDoomed, pt.Doomed, w.StartSeconds, w.EndSeconds, w.Columns, w.ColumnSeconds, w.RawLimit))
}

// pack is the result's pack form: kills per second, each kind's exact table, each enemy's lethal and death.
func (s *PackSession) pack(pt *PackTrace) *result.Pack {
	req := s.req
	out := &result.Pack{Count: len(pt.Foes), TargetsPerAction: req.TargetsPerAction, Alive: pt.Alive}

	if pt.Merged.Killed && pt.Merged.LethalSeconds > 0 {
		out.KillsPerSecond = float64(out.Count) / pt.Merged.LethalSeconds
	}

	for _, k := range req.Kinds {
		pk := result.PackKind{Label: k.Label, Count: k.Count, PoolDamage: k.Request.Scenario.PoolDamage}

		if tr, err := Run(&k.Request.Scenario, k.Request.Lookup, Expected, 0); err == nil {
			pk.Hits = (&Session{req: k.Request}).hitsAveraged(tr)
		}

		out.Kinds = append(out.Kinds, pk)
	}

	for j, tr := range pt.Foes {
		e := result.PackEnemy{Kind: pt.Kinds[j]}
		if tr.Killed {
			e.DeadSeconds, e.LethalSeconds = tr.EndSeconds, tr.LethalSeconds
		}

		out.Enemies = append(out.Enemies, e)
	}

	return out
}

type packSample struct {
	seed   uint32
	killed bool
	end    float64
	points []result.PoolPoint
}

// sampled runs the sampled pack fights: their kill times, the pool band across them, and the median fight.
func (s *PackSession) sampled() error {
	req := s.req
	n := req.Samples
	runs := make([]packSample, n)

	for i := range n {
		if i%16 == 0 && s.cancelled() {
			return fmt.Errorf("sampled packs: %w", ErrCancelled)
		}

		seed := seedOf(req.Seed, i)

		pt, err := runPack(req, Sampled, seed, false)
		if err != nil {
			return err
		}

		runs[i] = packSample{seed: seed, killed: pt.Merged.Killed, end: pt.Merged.EndSeconds, points: pt.Merged.Points()}

		if s.opt.Progress != nil {
			s.opt.Progress(result.Progress{Run: req.Run, Phase: result.PhaseSampled, StatesVisited: len(s.b.states), SamplesDone: i + 1, SamplesTotal: n})
		}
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

	bandEnd := 0.0
	flat := make([]sampleRun, n)

	for i, r := range runs {
		bandEnd = math.Max(bandEnd, r.end)
		flat[i] = sampleRun{seed: r.seed, killed: r.killed, end: r.end}
	}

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
		st.MeanSeconds, st.StdDevSeconds, st.SamplingErrorSeconds = mean, sd, sd/math.Sqrt(float64(len(killed)))
		st.Percentiles = result.Percentiles{
			P5Seconds: quantile(killed, 0.05), P25Seconds: quantile(killed, 0.25), P50Seconds: quantile(killed, 0.5),
			P75Seconds: quantile(killed, 0.75), P95Seconds: quantile(killed, 0.95),
		}
		st.Bins = bins(killed, flat, order)
	}

	st.Band = packBand(runs, bandEnd, bandColumns)
	s.res.Sampled = st

	pt, err := runPack(req, Sampled, st.MedianSeed, false)
	if err != nil {
		return err
	}

	s.median = pt
	med := s.fight(pt, result.FightSampled)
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

// packBand is the sampled packs' pool at each column's end, as quantiles across the fights.
func packBand(runs []packSample, end float64, columns int) result.Band {
	b := result.Band{EndSeconds: end, Columns: columns, ColumnSeconds: end / float64(columns)}
	cols := make([][]float64, 5)

	for q := range cols {
		cols[q] = make([]float64, columns)
	}

	vals := make([]float64, len(runs))

	for k := range columns {
		t := end * float64(k+1) / float64(columns)
		for i, r := range runs {
			vals[i] = poolAt(r.points, t)
		}

		sort.Float64s(vals)

		for q, at := range []float64{0.05, 0.25, 0.5, 0.75, 0.95} {
			cols[q][k] = quantile(vals, at)
		}
	}

	b.P5Damage, b.P25Damage, b.P50Damage, b.P75Damage, b.P95Damage = cols[0], cols[1], cols[2], cols[3], cols[4]

	return b
}

// Window answers a trace query on the averaged or median pack fight, or a sampled one re-run from its seed.
func (s *PackSession) Window(q result.TraceQuery) (result.Window, error) {
	pt := s.averaged

	switch {
	case q.Fight.Kind == result.FightSampled && s.median != nil && q.Fight.Seed == s.median.Merged.Seed:
		pt = s.median
	case q.Fight.Kind == result.FightSampled:
		var err error

		if pt, err = runPack(s.req, Sampled, q.Fight.Seed, false); err != nil {
			return result.Window{}, err
		}
	}

	a, c := math.Max(0, q.StartSeconds), math.Min(pt.Merged.EndSeconds, q.EndSeconds)
	if c <= a {
		return result.Window{}, fmt.Errorf("empty window [%v, %v]", q.StartSeconds, q.EndSeconds)
	}

	s.b.emptySpans = pt.Empty
	w := s.b.window(pt.Merged, s.b.global(pt.Merged), a, c, q.Columns, true)
	w.Tracks = s.packWindowTracks(w.Tracks, pt, &w)

	return w, nil
}

// Seed re-runs one sampled pack fight from its seed.
func (s *PackSession) Seed(seed uint32) (result.Fight, error) {
	pt, err := runPack(s.req, Sampled, seed, false)
	if err != nil {
		return result.Fight{}, err
	}

	f := s.fight(pt, result.FightSampled)
	s.res.States = s.b.visited()

	return f, nil
}
