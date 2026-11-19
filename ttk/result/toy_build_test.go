package result

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
)

const toyRawLimit = 48

func (s *toySpec) rate() float64 {
	return s.hit * s.scaleOr1() * (1 + s.poisonFraction) / s.action
}

func (s *toySpec) rng(seed uint32) *rand.Rand {
	return rand.New(rand.NewPCG(uint64(seed), 0x9e3779b97f4a7c15)) //nolint:gosec // reproducible from the seed by design
}

func (s *toySpec) runAveraged(reg *toyStates) *toyRun {
	r := newToyRun(s, nil, reg)
	r.run(true)

	return r
}

func newToyStates() *toyStates { return &toyStates{index: map[string]int{}} }

type toySlice struct {
	t0, t1 float64
	state  int
	d, e   float64
	last   bool
}

func (r *toyRun) deadSlices() []toySlice {
	var out []toySlice

	prev, di := 0.0, 0
	take := func(sl *toySlice, upTo float64) {
		for di < len(r.deliveries) && r.deliveries[di].t1 <= upTo+timeEps {
			if d := r.deliveries[di]; d.t1 > d.t0 {
				sl.d += d.damage
				sl.e += d.expDmg
			}

			di++
		}
	}

	for _, a := range r.actions {
		sl := toySlice{t0: prev, t1: a.t, state: a.state, d: a.dealt, e: a.expected}
		take(&sl, a.t)
		out = append(out, sl)
		prev = a.t
	}

	if r.end > prev+timeEps {
		sl := toySlice{t0: prev, t1: r.end, state: out[len(out)-1].state, last: true}
		take(&sl, r.end)
		out = append(out, sl)
	}

	if r.rng == nil {
		for i := range out {
			out[i].e = out[i].d
		}
	}

	return out
}

func (r *toyRun) lethalSlices() []toySlice {
	var out []toySlice

	prev := 0.0
	for _, a := range r.actions {
		if a.t > r.lethal+timeEps {
			break
		}

		sl := toySlice{t0: prev, t1: a.t, state: a.state, d: a.committed, e: a.expCommitted}
		if r.rng == nil {
			sl.e = sl.d
		}

		out = append(out, sl)
		prev = a.t
	}

	return out
}

type toyCause struct {
	id, label string
	group     CauseGroup
	reason    Reason
}

var (
	causeStart    = toyCause{"start", "Pool / sidebar DPS", GroupStart, ReasonNone}
	causeEnemy    = toyCause{"enemy", "This enemy, not Config's", GroupYours, ReasonNone}
	causeStacks   = toyCause{"stacks", "Stacks build up", GroupYours, ReasonNotBuilt}
	causeFlask    = toyCause{"flask", "Flask and buff downtime", GroupYours, ReasonExpired}
	causeBands    = toyCause{"life-bands", "Enemy life bands", GroupYours, ReasonNone}
	causeWhole    = toyCause{"whole-hits", "Whole hits", GroupYours, ReasonNone}
	causeImmune   = toyCause{"immune", "Immune and guarded windows", GroupEncounter, ReasonImmune}
	causeRecovery = toyCause{"recovery", "Enemy recovery and guard", GroupEncounter, ReasonNone}
	causeTargets  = toyCause{"targets", "Fewer enemies than targets per action", GroupEncounter, ReasonNone}
	causeDelays   = toyCause{"delays", "Delays you set", GroupSettings, ReasonActionDelay}
	causeUnsplit  = toyCause{"unsplit", "Several causes at once", GroupNotSplit, ReasonNone}
	causeLuck     = toyCause{"luck", "Luck in this fight", GroupLuck, ReasonNone}
)

func sigValue(st VisitedState, owned string) (float64, bool) {
	for _, v := range st.Signature {
		if v.Owned == owned {
			return v.Value, true
		}
	}

	return 0, false
}

// ratios lists each owned value that differs from Config, with damage(restored) / damage(actual).
func (s *toySpec) ratios(st VisitedState) []Share {
	var out []Share

	if v, ok := sigValue(st, "flask"); ok && v == 0 {
		out = append(out, Share{Cause: causeFlask.id, RestoredRatio: 1 / (1 - s.flaskLoss)})
	}

	if v, ok := sigValue(st, "poison"); ok && int(v) < s.steadyStacks() {
		out = append(out, Share{Cause: causeStacks.id, RestoredRatio: (1 + s.poisonFraction) / (1 + s.poisonFraction*v/float64(s.steadyStacks()))})
	}

	if v, ok := sigValue(st, "targets"); ok && int(v) < s.targets {
		out = append(out, Share{Cause: causeTargets.id, RestoredRatio: float64(s.targets) / math.Max(v, 0.5)})
	}

	return out
}

type causeAcc struct {
	seconds float64
	buckets []float64
	spans   []Span
}

func (a *causeAcc) add(sl toySlice, seconds float64, reason Reason, buckets []Bucket) {
	a.seconds += seconds

	if a.buckets == nil {
		a.buckets = make([]float64, len(buckets))
	}

	for i, b := range buckets {
		a.buckets[i] += seconds * overlap(sl.t0, sl.t1, b.StartSeconds, b.EndSeconds) / (sl.t1 - sl.t0)
	}

	if n := len(a.spans); n > 0 && near(a.spans[n-1].EndSeconds, sl.t0) && a.spans[n-1].Reason == reason {
		a.spans[n-1].EndSeconds = sl.t1
	} else {
		a.spans = append(a.spans, Span{StartSeconds: sl.t0, EndSeconds: sl.t1, Reason: reason})
	}
}

func overlap(a0, a1, b0, b1 float64) float64 {
	return math.Max(0, math.Min(a1, b1)-math.Max(a0, b0))
}

type toyAmounts struct{ start, end, added, culled, overkill float64 }

func (r *toyRun) account(basis Basis, slices []toySlice, am toyAmounts, states []VisitedState, buckets []Bucket) Account {
	s := r.s
	targets := float64(s.targets)
	rate := s.rate() * targets
	a := Account{
		Basis: basis, EndSeconds: slices[len(slices)-1].t1,
		StartPoolDamage: am.start, EndPoolDamage: am.end,
		AddedDamage: am.added, CulledDamage: am.culled, OverkillDamage: am.overkill,
		SidebarDPS: rate * s.sidebarRatio, ConfigDPS: rate, RotationDPS: rate,
	}

	acc := map[string]*causeAcc{}
	get := func(id string) *causeAcc {
		if acc[id] == nil {
			acc[id] = &causeAcc{}
		}

		return acc[id]
	}

	luck := 0.0
	splits := map[int]*Split{}
	uses := map[int]*StateUse{}
	var order []int

	for _, sl := range slices {
		if uses[sl.state] == nil {
			uses[sl.state] = &StateUse{State: sl.state}
			order = append(order, sl.state)
		}

		u := uses[sl.state]
		u.Seconds += sl.t1 - sl.t0
		u.Damage += sl.d
		u.ExpectedDamage += sl.e
		luck += (sl.e - sl.d) / rate

		deficit := (sl.t1 - sl.t0) - sl.e/rate
		st := states[sl.state]
		immune, _ := sigValue(st, "immune")
		reason := causeStacks.reason

		if r.phaseAt > 0 && sl.t0 >= r.phaseAt {
			reason = ReasonPhaseReset
		}

		switch shares := s.ratios(st); {
		case sl.last:
			get(causeWhole.id).add(sl, deficit, ReasonNone, buckets)
		case immune == 1:
			get(causeImmune.id).add(sl, deficit, ReasonImmune, buckets)
		case len(shares) == 0:
			get(causeWhole.id).add(sl, deficit, ReasonNone, buckets)
		case len(shares) == 1:
			get(shares[0].Cause).add(sl, deficit, reasonOf(shares[0].Cause, reason), buckets)
		default:
			sum := 0.0
			for _, sh := range shares {
				sum += math.Log(sh.RestoredRatio)
			}

			if splits[sl.state] == nil {
				sp := &Split{State: sl.state}
				for _, sh := range shares {
					sh.ShareFraction = math.Log(sh.RestoredRatio) / sum
					sp.Shares = append(sp.Shares, sh)
				}

				splits[sl.state] = sp
			}

			splits[sl.state].DeficitSeconds += deficit
			for _, sh := range splits[sl.state].Shares {
				get(sh.Cause).add(sl, deficit*sh.ShareFraction, reasonOf(sh.Cause, reason), buckets)
			}
		}
	}

	for _, i := range order {
		a.States = append(a.States, *uses[i])
	}

	splitIDs := make([]int, 0, len(splits))
	for i := range splits {
		splitIDs = append(splitIDs, i)
	}

	sort.Ints(splitIDs)

	for _, i := range splitIDs {
		a.Splits = append(a.Splits, *splits[i])
	}

	a.SplitCalcs = 2 * len(a.Splits)
	a.SplitCoveredFraction = 1

	removed := am.start - am.end
	row := func(c toyCause, parts ...Part) {
		cr := CauseRow{Cause: c.id, Group: c.group, Label: c.label, Parts: parts}

		if ac := acc[c.id]; ac != nil {
			cr.Parts = append(cr.Parts, Part{Label: "time lost", Term: TermDeficit, Seconds: ac.seconds})
			cr.Spans = ac.spans
			cr.Repeats = len(ac.spans)

			if len(parts) == 0 {
				cr.BucketSeconds = ac.buckets
			}
		}

		for _, p := range cr.Parts {
			cr.Seconds += p.Seconds
		}

		a.Rows = append(a.Rows, cr)
	}

	row(causeStart, Part{Label: "pool / sidebar DPS", Term: TermSidebar, Seconds: removed / a.SidebarDPS})
	row(causeEnemy, Part{Label: "against this enemy", Term: TermEnemy, Seconds: removed/a.ConfigDPS - removed/a.SidebarDPS})

	if s.poisonFraction > 0 {
		row(causeStacks)
	}

	if s.flaskDown > 0 {
		row(causeFlask)
	}

	if s.cullFraction > 0 {
		row(causeBands, Part{Label: "cull", Term: TermCulled, Seconds: -am.culled / rate})
	}

	row(causeWhole, Part{Label: "overkill and wind-up", Term: TermOverkill, Seconds: am.overkill / rate})

	if s.phaseFraction > 0 {
		row(causeImmune)
	}

	if s.regen > 0 || s.barrier > 0 {
		row(causeRecovery, Part{Label: "pool added", Term: TermAdded, Seconds: am.added / rate})
	}

	if len(s.kinds) > 1 || s.targets > 1 {
		row(causeTargets)
	}

	row(causeDelays)
	row(causeUnsplit)

	if r.rng != nil {
		row(causeLuck, Part{Label: "dice against expected damage", Term: TermLuck, Seconds: luck})
	}

	return a
}

func reasonOf(cause string, stacks Reason) Reason {
	switch cause {
	case causeStacks.id:
		return stacks
	case causeFlask.id:
		return ReasonExpired
	default:
		return ReasonNone
	}
}

func (r *toyRun) buckets() []Bucket {
	if r.phaseAt > 0 {
		return []Bucket{{0, r.phaseAt, "Phase 1"}, {r.phaseAt, r.end, "Phase 2"}}
	}

	out := make([]Bucket, 4)
	for i := range out {
		out[i] = Bucket{StartSeconds: r.end * float64(i) / 4, EndSeconds: r.end * float64(i+1) / 4, Label: fmt.Sprintf("Quarter %d", i+1)}
	}

	out[3].EndSeconds = r.end

	return out
}

func (r *toyRun) ledgers(buckets []Bucket) []Ledger {
	out := make([]Ledger, 0, len(r.enemies))

	for i, e := range r.enemies {
		l := Ledger{
			Enemy: i, PoolDamage: r.s.kinds[e.kind].pool, EndPoolDamage: e.pool,
			AddedDamage: e.added, CulledDamage: e.culled, OverkillDamage: e.overkill, CommittedNeverDealtDamage: e.neverDealt,
		}
		if e.dead {
			l.EndPoolDamage = 0
		}

		for _, src := range []string{r.s.skill + " hit", "Poison"} {
			if src == "Poison" && r.s.poisonFraction == 0 {
				continue
			}

			ls := LedgerSource{Source: src, BucketDamage: make([]float64, len(buckets))}

			for _, d := range r.deliveries {
				if d.enemy != i || d.source != src {
					continue
				}

				ls.Damage += d.damage

				for bi, b := range buckets {
					switch {
					case d.t1 > d.t0:
						ls.BucketDamage[bi] += d.damage * overlap(d.t0, d.t1, b.StartSeconds, b.EndSeconds) / (d.t1 - d.t0)
					case d.t0 > b.StartSeconds && d.t0 <= b.EndSeconds || d.t0 == 0 && bi == 0:
						ls.BucketDamage[bi] += d.damage
					}
				}
			}

			l.Sources = append(l.Sources, ls)
		}

		out = append(out, l)
	}

	return out
}

func (r *toyRun) flaskIntervals() []Interval {
	s := r.s
	if s.flaskDown == 0 {
		return nil
	}

	var out []Interval
	for t := 0.0; t < r.end; t += s.flaskUp + s.flaskDown {
		out = append(out, Interval{StartSeconds: t, EndSeconds: math.Min(t+s.flaskUp, r.end), ProbabilityFraction: 1, Label: "up"})
	}

	return out
}

func (r *toyRun) phaseIntervals() []Interval {
	if r.phaseAt == 0 {
		return nil
	}

	immuneEnd := math.Min(r.immuneEnd, r.end)

	return []Interval{
		{StartSeconds: 0, EndSeconds: r.phaseAt, ProbabilityFraction: 1, Label: "Phase 1"},
		{StartSeconds: r.phaseAt, EndSeconds: immuneEnd, ProbabilityFraction: 1, Label: "Immune", Reason: ReasonImmune},
		{StartSeconds: immuneEnd, EndSeconds: r.end, ProbabilityFraction: 1, Label: "Phase 2"},
	}
}

func (r *toyRun) tracks() []Track {
	s := r.s
	out := []Track{{
		ID: "skill:0", Group: TrackActions, Kind: TrackMarks, Label: s.skill,
		RatePerSecond: float64(len(r.actions)) / r.end,
	}}

	if s.flaskDown > 0 {
		up := 0.0
		for _, iv := range r.flaskIntervals() {
			up += iv.EndSeconds - iv.StartSeconds
		}

		out = append(out, Track{ID: "flask", Group: TrackBuffs, Kind: TrackIntervals, Label: "Bottled Faith", Owned: "flask", UptimeFraction: up / r.end})
	}

	if s.poisonFraction > 0 {
		top := 0.0
		for _, st := range r.stackSteps {
			top = math.Max(top, st.Value)
		}

		out = append(out, Track{ID: "poison", Group: TrackStacks, Kind: TrackSteps, Label: "Poison", Owned: "poison", MaxValue: top})
	}

	if r.phaseAt > 0 {
		out = append(out, Track{ID: "phase", Group: TrackEnemy, Kind: TrackIntervals, Label: "Phase"})
	}

	if len(r.enemies) > 1 {
		out = append(out, Track{ID: "alive", Group: TrackEnemy, Kind: TrackSteps, Label: "Alive", MaxValue: float64(len(r.enemies))})
	}

	out = append(out, Track{ID: "onslaught", Group: TrackConstant, Kind: TrackIntervals, Label: "Onslaught", Constant: true, UptimeFraction: 1})

	return out
}

func (r *toyRun) interp(x float64, committed bool) float64 {
	p := r.points
	i := sort.Search(len(p), func(i int) bool { return p[i].t > x }) - 1

	i = max(i, 0)
	after := func(k int) float64 {
		if committed {
			return p[k].comA
		}

		return p[k].poolA
	}

	if i == len(p)-1 || p[i+1].t <= p[i].t {
		return after(i)
	}

	next := p[i+1].poolB
	if committed {
		next = p[i+1].comB
	}

	return after(i) + (next-after(i))*(x-p[i].t)/(p[i+1].t-p[i].t)
}

func (r *toyRun) minMax(c0, c1 float64, committed bool) (float64, float64) {
	lo, hi := r.interp(c0, committed), r.interp(c0, committed)
	consider := func(v float64) { lo, hi = math.Min(lo, v), math.Max(hi, v) }
	consider(r.interp(c1, committed))

	for _, p := range r.points {
		if p.t >= c0 && p.t <= c1 {
			if committed {
				consider(p.comB)
				consider(p.comA)
			} else {
				consider(p.poolB)
				consider(p.poolA)
			}
		}
	}

	return lo, hi
}

func column(t, t0, width float64, n int) int {
	return min(max(int((t-t0)/width), 0), n-1)
}

func (r *toyRun) window(t0, t1 float64, n int, slices []toySlice) Window {
	width := (t1 - t0) / float64(n)
	rate := r.s.rate() * float64(r.s.targets)
	w := Window{
		StartSeconds: t0, EndSeconds: t1, Columns: n, ColumnSeconds: width, RawLimit: toyRawLimit,
		PoolMinDamage: make([]float64, n), PoolMaxDamage: make([]float64, n),
		CommittedMinDamage: make([]float64, n), CommittedMaxDamage: make([]float64, n),
		PaceFraction: make([]float64, n), DominantState: make([]int, n),
	}

	best := make([]float64, n)

	for c := range n {
		c0, c1 := t0+width*float64(c), t0+width*float64(c+1)
		w.PoolMinDamage[c], w.PoolMaxDamage[c] = r.minMax(c0, c1, false)
		w.CommittedMinDamage[c], w.CommittedMaxDamage[c] = r.minMax(c0, c1, true)

		dealt := 0.0
		for _, d := range r.deliveries {
			if d.t1 > d.t0 {
				dealt += d.damage * overlap(d.t0, d.t1, c0, c1) / (d.t1 - d.t0)
			} else if d.t0 > c0 && d.t0 <= c1 {
				dealt += d.damage
			}
		}

		w.PaceFraction[c] = dealt / (rate * width)

		for _, sl := range slices {
			if ov := overlap(sl.t0, sl.t1, c0, c1); ov > best[c] {
				best[c], w.DominantState[c] = ov, sl.state
			}
		}
	}

	sk := SkillColumns{Skill: 0, Hits: make([]int, n), Crits: make([]int, n), Misses: make([]int, n)}
	var marks []HitMark

	for _, m := range r.marks {
		if m.TimeSeconds < t0 || m.TimeSeconds > t1 {
			continue
		}

		marks = append(marks, m)
		c := column(m.TimeSeconds, t0, width, n)

		switch m.Kind {
		case HitCrit:
			sk.Crits[c]++
		case HitMiss:
			sk.Misses[c]++
		default:
			sk.Hits[c]++
		}
	}

	w.Skills = []SkillColumns{sk}
	w.HitCount = len(marks)

	if len(marks) <= toyRawLimit {
		w.HitMarks = marks
	}

	var points []PoolPoint
	for _, p := range r.points {
		if p.t >= t0 && p.t <= t1 {
			points = append(points,
				PoolPoint{TimeSeconds: p.t, PoolDamage: p.poolB, PendingDamage: p.poolB - p.comB},
				PoolPoint{TimeSeconds: p.t, PoolDamage: p.poolA, PendingDamage: p.poolA - p.comA})
		}
	}

	w.PointCount = len(points)
	if len(points) <= toyRawLimit {
		w.Points = points
	}

	var spans []StateSpan
	for _, sl := range slices {
		a, b := math.Max(sl.t0, t0), math.Min(sl.t1, t1)
		if b <= a {
			continue
		}

		if k := len(spans); k > 0 && spans[k-1].State == sl.state && near(spans[k-1].EndSeconds, a) {
			spans[k-1].EndSeconds = b
		} else {
			spans = append(spans, StateSpan{StartSeconds: a, EndSeconds: b, State: sl.state})
		}
	}

	w.SpanCount = len(spans)
	if len(spans) <= toyRawLimit {
		w.StateSpans = spans
	}

	if r.s.flaskDown > 0 {
		w.Tracks = append(w.Tracks, intervalTrack("flask", r.flaskIntervals(), t0, t1, n, true))
	}

	if r.phaseAt > 0 {
		w.Tracks = append(w.Tracks, intervalTrack("phase", r.phaseIntervals(), t0, t1, n, false))
	}

	if r.s.poisonFraction > 0 {
		w.Tracks = append(w.Tracks, stepTrack("poison", r.stackSteps, t0, t1, n))
	}

	if len(r.enemies) > 1 {
		w.Tracks = append(w.Tracks, stepTrack("alive", r.alive, t0, t1, n))
	}

	return w
}

func intervalTrack(id string, all []Interval, t0, t1 float64, n int, coverage bool) TrackWindow {
	width := (t1 - t0) / float64(n)
	lw := TrackWindow{Track: id}

	if coverage {
		lw.CoverageFraction = make([]float64, n)
	}

	var in []Interval
	for _, iv := range all {
		a, b := math.Max(iv.StartSeconds, t0), math.Min(iv.EndSeconds, t1)
		if b < a {
			continue
		}

		iv.StartSeconds, iv.EndSeconds = a, b
		in = append(in, iv)

		for c := 0; coverage && c < n; c++ {
			lw.CoverageFraction[c] += iv.ProbabilityFraction * overlap(a, b, t0+width*float64(c), t0+width*float64(c+1)) / width
		}
	}

	lw.ElementCount = len(in)
	if len(in) <= toyRawLimit {
		lw.Intervals = in
	}

	return lw
}

func stepTrack(id string, steps []Step, t0, t1 float64, n int) TrackWindow {
	width := (t1 - t0) / float64(n)
	lw := TrackWindow{Track: id, MinValue: make([]float64, n), MaxValue: make([]float64, n)}

	valueAt := func(x float64) float64 {
		v := 0.0
		for _, s := range steps {
			if s.TimeSeconds > x {
				break
			}

			v = s.Value
		}

		return v
	}

	var in []Step
	for c := range n {
		c0, c1 := t0+width*float64(c), t0+width*float64(c+1)
		lw.MinValue[c], lw.MaxValue[c] = valueAt(c0), valueAt(c0)

		for _, s := range steps {
			if s.TimeSeconds > c0 && s.TimeSeconds <= c1 {
				lw.MinValue[c] = math.Min(lw.MinValue[c], s.Value)
				lw.MaxValue[c] = math.Max(lw.MaxValue[c], s.Value)
			}
		}
	}

	for _, s := range steps {
		if s.TimeSeconds >= t0 && s.TimeSeconds <= t1 {
			in = append(in, s)
		}
	}

	lw.ElementCount = len(in)
	if len(in) <= toyRawLimit {
		lw.Steps = in
	}

	return lw
}

func (r *toyRun) fight(kind FightKind, seed uint32, pick Pick, pct float64) *Fight {
	s := r.s
	buckets := r.buckets()
	f := &Fight{
		Kind: kind, Seed: seed, Pick: pick, PercentileFraction: pct,
		Killed: r.killed, EndSeconds: r.end, Actions: len(r.actions), Buckets: buckets,
	}

	var am toyAmounts
	for _, e := range r.enemies {
		f.PoolDamage += s.kinds[e.kind].pool
		am.added += e.added
		am.culled += e.culled
		am.overkill += e.overkill

		if !e.dead {
			f.EndPoolDamage += e.pool
		}
	}

	for _, m := range r.marks {
		if m.Kind != HitMiss {
			f.Hits++
		}
	}

	am.start, am.end = f.PoolDamage, f.EndPoolDamage

	if r.killed {
		f.DeadSeconds = r.end
	}

	f.LethalSeconds = r.lethal
	dead := r.deadSlices()
	f.Dead = r.account(BasisDead, dead, am, r.reg.list, buckets)

	if r.lethal > 0 {
		lethal := r.lethalSlices()
		la := toyAmounts{start: am.start, added: am.added, culled: am.culled}

		for _, sl := range lethal {
			la.overkill += sl.d
		}

		la.overkill -= am.start + am.added - am.culled
		if la.overkill < -timeEps*am.start {
			panic(fmt.Sprintf("%s: committed damage short of the pool at lethal: %v", s.name, la.overkill))
		}

		acc := r.account(BasisLethal, lethal, la, r.reg.list, buckets)
		f.Lethal = &acc
	}

	f.Ledgers = r.ledgers(buckets)

	for _, e := range r.enemies {
		if e.added > 0 {
			src := "Regeneration"
			if s.barrier > 0 {
				src = "Magma Barrier"
			}

			f.Enemy.Added = append(f.Enemy.Added, PoolFlow{Source: src, Damage: e.added})
		}

		f.Enemy.CulledDamage += e.culled
	}

	if r.phaseAt > 0 {
		f.Annotations = append(f.Annotations,
			Annotation{Kind: AnnotationPhase, Label: "Phase 1", StartSeconds: 0, EndSeconds: r.phaseAt, Source: "boss sheet: phase 2 at 50% life"},
			Annotation{Kind: AnnotationImmune, Label: "Immune", StartSeconds: r.phaseAt, EndSeconds: math.Min(r.immuneEnd, r.end), Source: "boss sheet: immune during the phase change"},
			Annotation{Kind: AnnotationPhase, Label: "Phase 2", StartSeconds: r.phaseAt, EndSeconds: r.end, Source: "boss sheet"})
	}

	if s.cullFraction > 0 {
		f.Annotations = append(f.Annotations, Annotation{Kind: AnnotationCull, Label: "Cull", StartSeconds: 0, EndSeconds: r.end, LevelFraction: s.cullFraction, Source: "culling strike"})
	}

	f.Tracks = r.tracks()
	f.Overview = r.window(0, r.end, s.columns, dead)

	return f
}

type toySample struct {
	seed    uint32
	killed  bool
	end     float64
	endPool float64
	run     *toyRun
}

func (s *toySpec) samplesRun() []toySample {
	out := make([]toySample, s.samples)

	for i := range out {
		seed := s.seed + uint32(i)*2654435761
		r := newToyRun(s, s.rng(seed), newToyStates())
		r.run(true)

		pool := 0.0
		for _, e := range r.enemies {
			pool += e.pool
		}

		out[i] = toySample{seed: seed, killed: r.killed, end: r.end, endPool: pool, run: r}
	}

	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.killed != b.killed {
			return a.killed
		}

		if a.end != b.end {
			return a.end < b.end
		}

		if a.endPool != b.endPool {
			return a.endPool < b.endPool
		}

		return a.seed < b.seed
	})

	return out
}

func rank(n int, q float64) int { return int(math.Round(q * float64(n-1))) }

func (s *toySpec) sampled(runs []toySample) *Sampled {
	n := len(runs)
	out := &Sampled{
		Runs:       n,
		MedianSeed: runs[rank(n, 0.5)].seed,
		FastSeed:   runs[rank(n, 0.05)].seed,
		SlowSeed:   runs[rank(n, 0.95)].seed,
	}

	var killed []toySample
	for _, r := range runs {
		if r.killed {
			killed = append(killed, r)
		}
	}

	out.KilledRuns = len(killed)

	if k := len(killed); k > 0 {
		at := func(q float64) float64 { return killed[rank(k, q)].end }
		out.Percentiles = Percentiles{at(0.05), at(0.25), at(0.5), at(0.75), at(0.95)}

		for _, r := range killed {
			out.MeanSeconds += r.end
		}

		out.MeanSeconds /= float64(k)

		for _, r := range killed {
			out.StdDevSeconds += (r.end - out.MeanSeconds) * (r.end - out.MeanSeconds)
		}

		out.StdDevSeconds = math.Sqrt(out.StdDevSeconds / float64(k))
		out.SamplingErrorSeconds = out.StdDevSeconds / math.Sqrt(float64(k))

		lo, hi := killed[0].end, killed[k-1].end
		bins := 12
		width := (hi - lo) / float64(bins)

		if width == 0 {
			bins, width = 1, s.action
		}

		for b := range bins {
			out.Bins = append(out.Bins, Bin{StartSeconds: lo + width*float64(b), EndSeconds: lo + width*float64(b+1)})
		}

		for _, r := range killed {
			b := column(r.end, lo, width, bins)
			if out.Bins[b].Runs == 0 {
				out.Bins[b].Seed = r.seed
			}

			out.Bins[b].Runs++
		}
	}

	end := 0.0
	for _, r := range runs {
		end = math.Max(end, r.end)
	}

	band := Band{EndSeconds: end, Columns: s.columns, ColumnSeconds: end / float64(s.columns)}
	cols := make([][]float64, 5)

	for c := range s.columns {
		x := band.ColumnSeconds * (float64(c) + 0.5)
		vals := make([]float64, n)

		for i, r := range runs {
			if x <= r.end {
				vals[i] = r.run.interp(x, false)
			}
		}

		sort.Float64s(vals)

		for q, p := range []float64{0.05, 0.25, 0.5, 0.75, 0.95} {
			cols[q] = append(cols[q], vals[rank(n, p)])
		}
	}

	band.P5Damage, band.P25Damage, band.P50Damage, band.P75Damage, band.P95Damage = cols[0], cols[1], cols[2], cols[3], cols[4]
	out.Band = band

	return out
}

// exactHits enumerates miss / hit / crit sequences against one pool.
func (s *toySpec) exactHits(pool, hitChance, scale float64) HitsToKill {
	e := s.hit * s.scaleOr1() * scale
	n := e * s.normalHit()

	type node struct {
		normal, crit int
		p, best      float64
		path         string
	}

	frontier := []node{{p: 1, best: 1}}
	out := HitsToKill{Exact: true}

	for k := 1; len(frontier) > 0; k++ {
		next := map[[2]int]*node{}
		kill := HitOutcome{Hits: k, Seconds: float64(k) * s.action}
		bestKill := 0.0
		left := 0.0

		step := func(from node, normal, crit int, p float64, label string) {
			path := label
			if from.path != "" {
				path = from.path + ", " + label
			}

			nd := node{normal: from.normal + normal, crit: from.crit + crit, p: from.p * p, best: from.best * p, path: path}
			if float64(nd.normal)*n+float64(nd.crit)*n*s.critMult >= pool {
				kill.ProbabilityFraction += nd.p
				if nd.best > bestKill {
					bestKill, kill.Condition = nd.best, "most likely: "+path
				}

				return
			}

			key := [2]int{nd.normal, nd.crit}
			if old := next[key]; old != nil {
				old.p += nd.p
				if nd.best > old.best {
					old.best, old.path = nd.best, nd.path
				}

				return
			}

			next[key] = &nd
		}

		for _, from := range frontier {
			step(from, 0, 0, 1-hitChance, "miss")
			step(from, 1, 0, hitChance*(1-s.critChance), "hit")
			step(from, 0, 1, hitChance*s.critChance, "crit")
		}

		frontier = frontier[:0]
		keys := make([][2]int, 0, len(next))

		for key := range next {
			keys = append(keys, key)
		}

		sort.Slice(keys, func(i, j int) bool {
			return keys[i][0] < keys[j][0] || keys[i][0] == keys[j][0] && keys[i][1] < keys[j][1]
		})

		for _, key := range keys {
			frontier = append(frontier, *next[key])
			left += next[key].p
		}

		if kill.ProbabilityFraction > 0 {
			out.Outcomes = append(out.Outcomes, kill)
		}

		if left < 1e-12 {
			last := &out.Outcomes[len(out.Outcomes)-1]
			last.ProbabilityFraction += left
			if left > 0 {
				last.Condition += ", or more misses"
			}

			break
		}
	}

	for _, o := range out.Outcomes {
		out.ExpectedHits += float64(o.Hits) * o.ProbabilityFraction
		if o.Hits == 1 {
			out.OneShotFraction = o.ProbabilityFraction
		}
	}

	return out
}

// fractionalHits is the averaged fight's hits with the last one counted by the part it needed.
func (r *toyRun) fractionalHits() float64 {
	n := float64(len(r.actions))
	if n == 0 || !r.killed {
		return n
	}

	last := r.actions[len(r.actions)-1]
	over := 0.0

	for _, e := range r.enemies {
		over += e.overkill
	}

	if last.dealt == 0 {
		return n
	}

	return n - math.Min(over, last.dealt)/last.dealt
}
