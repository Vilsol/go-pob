// Package simref is a small, slow reference for the time-to-kill timeline: it steps a fixed clock instead
// of jumping between events, and shares no code with the engine it checks.
package simref

import (
	"math"
	"math/rand/v2"
	"sort"
)

// Roll is one damage type of a hit: its non-crit range and the calc's two averages.
type Roll struct {
	Min, Max, HitAverage, CritAverage float64
}

// Hand is one way the skill lands its hits.
type Hand struct {
	Action        float64
	HitsPerAction float64
	HitChance     float64
	CritChance    float64
	AverageHit    float64
	NonCrit, Crit float64
	Rolls         []Roll
	// CritMin and CritMax are a crit's range over all types; 0 when unknown.
	CritMin, CritMax float64
	Ailments         []Ailment
}

// Ailment is a damaging ailment a landed hit applies: so many per non-crit and per crit, each dealing
// between its low and high figure per second as the hit rolled low or high.
type Ailment struct {
	Kind                             int
	Duration                         float64
	PerHit, PerCrit                  float64
	HitMin, HitMax, CritMin, CritMax float64
	// Strongest is how many of the strongest deal damage at once; 0 is every one.
	Strongest int
}

type live struct {
	kind, strongest int
	ends, count     float64
	lo, hi          float64
}

// State is what the skill does while the flasks are as given.
type State struct {
	Hands []Hand
	// Simultaneous hands all swing each action, which takes SimultaneousAction seconds.
	Simultaneous       bool
	SimultaneousAction float64
	Dot                float64
	// Cull kills a hit target at this fraction of its maximum life. A sampled hit has RegularCull, and a sampled
	// crit CriticalCull too, when either is set.
	Cull                      float64
	RegularCull, CriticalCull float64
	// ChargeOnCrit is the chance a crit gives every flask a charge.
	ChargeOnCrit float64
	// OtherDamage is one use of each of the fight's other skills.
	OtherDamage []float64
}

// Other is a skill besides the main one: on its own clock every Every seconds from Start, or, with Every 0, used
// in place of the main skill whenever one of its Uses is back, taking Action seconds; a use comes back Cooldown
// seconds after the use that spent it started, one at a time.
//
// A Brand is Copies brands, each put on the enemy by its own Action-long cast in place of the main skill. One stays
// on for Attached seconds after its cast lands (0: for good) and goes off every Every seconds while on, counted from
// when it went on; a cast that lands while it is still on extends it and keeps that count. A copy is cast when it is
// off, or when it would come off before a cast begun after the main skill's next action could land.
type Other struct {
	Every, Start           float64
	Action, Cooldown, Uses float64
	Brand                  bool
	Copies                 int
	Attached               float64
}

// Flask is an owned on-or-off state with charges.
type Flask struct {
	Duration, Used, Max, Gain, GainMod, NotConsume float64
	AlwaysOn                                       bool
}

// Life bands as Now carries them.
const (
	Normal = iota
	FullLife
	LowLife
)

// Now is what the skill's state depends on at one moment.
type Now struct {
	Up   []bool
	Band int
	// Stacks are the counts on the enemy; the expected run's may be fractional.
	Stacks []float64
	// Timed says which timed enemy states are on; Recent which recently conditions.
	Timed  []bool
	Recent []bool
	// Folded says which folded effects empower the action under way.
	Folded []bool
	// Counts are the ruled counts; the expected run's may be fractional.
	Counts []float64
}

// Folded is an effect the calc averages over its uptime: from time 0, a use every Cycle seconds empowers the main
// skill's next Count actions, replacing what the last use left.
type Folded struct {
	Count, Cycle float64
}

// Recently is a condition on for four seconds after a landed hit, after a crit, or after a kill; a warm start has
// it on.
type Recently struct {
	OnCrit, OnKill, Warm bool
}

// Timed is an enemy state on a cycle (on from every multiple of Period for Active seconds), or a guard of
// Guard pool that returns Return seconds after it breaks. Regen is pool recovered per second while on.
type Timed struct {
	Period, Active float64
	Guard, Return  float64
	Regen          float64
}

// Ramp is a count on the enemy each landed hit adds to, up to Cap; a warm start begins at Warm.
type Ramp struct {
	Cap, Warm, PerLanded float64
}

// Count is a count with a rule, kept apart from Ramps: each landed hit, crit, non-crit and use of the main skill adds its
// Per figure with its Chance, at most once every LandedCooldown seconds for landed hits, and PerSecond adds
// steadily; it never passes Cap nor falls below Floor. With Duration > 0 it expires: each gain separately when
// Each, else all at once Duration after the last gain. With DecayRate > 0 it falls at that rate once DecayDelay
// passes without a gain. The averaged run adds expected gains, and counts a gain as made, for expiry and decay,
// once the chances since the last one sum to one.
type Count struct {
	Cap, Floor, Warm                    float64
	PerLanded, PerCrit, PerUse          float64
	LandedChance, CritChance, UseChance float64
	PerNonCrit, NonCritChance           float64
	LandedCooldown                      float64
	PerSecond                           float64
	Duration                            float64
	Each                                bool
	DecayDelay, DecayRate               float64
}

// Fight is one encounter. State maps the moment to what the skill does.
type Fight struct {
	Pool, Life, Cap, Delay, Reaction float64
	Warm                             bool
	Flasks                           []Flask
	// Bands: the enemy is on full life until its life is first hit and on low life at LowLife of it.
	Bands   bool
	LowLife float64
	Ramps   []Ramp
	// Phases split the pool by Share; after each but the last the enemy is immune for Immune seconds.
	Phases []Phase
	// Regen is pool the enemy recovers per second, never past Pool.
	Regen float64
	Timed []Timed
	// Others are the rotation's skills besides the main one.
	Others []Other
	Recent []Recently
	Folded []Folded
	Counts []Count
	State  func(now Now) State
}

// Phase is one stretch of a boss fight.
type Phase struct {
	Share, Immune float64
}

// Outcome is when the fight ended.
type Outcome struct {
	Killed  bool
	Seconds float64
	Actions int
}

type flask struct {
	Flask
	up      bool
	ends    float64
	charges float64
	pressAt float64
	waiting bool
}

type sim struct {
	f       *Fight
	step    float64
	rng     *rand.Rand
	flasks  []flask
	pool    float64
	dotOn   bool
	turn    int
	actions int
	band    int
	live    []live
	stacks  []float64
	clock   float64
	// landedLast is the hits the last action landed.
	landedLast float64
	phase      int
	immuneTill float64
	on         []bool
	guardLeft  []float64
	backAt     []float64
	clockNow   float64
	// The ailments' rate changes only when an instance starts or ends.
	dot     float64
	dirty   bool
	nextEnd float64
	// Each other skill's next use on its own clock, stored uses, next use back and when it may be pressed.
	nextUse, uses, useBack, pressAt []float64
	// Each brand's copies: on until offAt, next going off at goesOff; placing the copy the cast under way puts on.
	offAt, goesOff [][]float64
	placing        []int
	// lastOn is when each recently condition was last turned on; critLast whether the last action crit.
	lastOn           []float64
	landed, critLast bool
	// foldNext is each folded effect's next use, foldLeft the actions it still empowers, foldOn whether it
	// empowers the action under way.
	foldNext, foldLeft []float64
	foldOn             []bool
	counts             []countRun
	critsLast          float64
}

type countRun struct {
	v, acc           float64
	gains            []gained
	gainedAt, chance float64
	landedBack       float64
}

type gained struct{ at, n float64 }

// choose is the skill an action starting at at uses: the first other skill with a use back or brand to cast,
// else -1. next is when the main skill's action, if it took this one, would let the following one start.
func (s *sim) choose(at, next float64) int {
	for k, o := range s.f.Others {
		if o.Every > 0 || o.Brand {
			continue
		}

		for s.useBack[k] <= at+1e-12 {
			if s.uses[k] < 1 {
				s.pressAt[k] = s.useBack[k] + s.f.Reaction
			}

			s.uses[k]++
			back := s.useBack[k]
			s.useBack[k] = math.Inf(1)

			if s.uses[k] < o.Uses-1e-9 {
				s.useBack[k] = back + o.Cooldown
			}
		}
	}

	for k, o := range s.f.Others {
		if !o.Brand && o.Every == 0 && s.uses[k] >= 1-1e-9 && at >= s.pressAt[k]-1e-12 {
			if s.uses[k] >= o.Uses-1e-9 {
				s.useBack[k] = at + o.Cooldown
			}

			s.uses[k]--

			return k
		}

		if !o.Brand {
			continue
		}

		pick := -1

		for j, off := range s.offAt[k] {
			if off < next+o.Action-1e-12 && (pick < 0 || off < s.offAt[k][pick]) {
				pick = j
			}
		}

		if pick >= 0 {
			s.placing[k] = pick

			return k
		}
	}

	return -1
}

// place puts brand k's copy on at at, when its cast lands.
func (s *sim) place(k int, at float64) {
	o := s.f.Others[k]
	j := s.placing[k]

	if s.offAt[k][j] < at-1e-12 {
		s.goesOff[k][j] = at + o.Every
	}

	s.offAt[k][j] = math.Inf(1)
	if o.Attached > 0 {
		s.offAt[k][j] = at + o.Attached
	}
}

// strike lands an other skill's use at at; it reports a death.
func (s *sim) strike(st *State, k int, at float64) bool {
	if at < s.immuneTill || k >= len(st.OtherDamage) {
		return false
	}

	s.pool -= st.OtherDamage[k]
	s.guard(st.OtherDamage[k], at)

	if c := s.cullOf(st, true, false); s.pool <= 0 || (s.floor() == 0 && c > 0 && s.pool <= c*s.f.Life) {
		return true
	}

	s.phaseOver(at)
	s.lifeBand()

	return false
}

// Expected steps the fight with every hit at its expected damage and every press spending its expected charges.
func Expected(f *Fight, step float64) Outcome {
	return (&sim{f: f, step: step}).run()
}

// Sampled steps the fight with rolled hits, misses and crits from seed.
func Sampled(f *Fight, step float64, seed uint64) Outcome {
	return (&sim{f: f, step: step, rng: rand.New(rand.NewPCG(seed, ^seed))}).run() //nolint:gosec // a seeded simulation must replay
}

func (s *sim) roll() float64 { return s.rng.Float64() }

func (s *sim) use(fl *flask, now float64) {
	spent := fl.Used
	if s.rng == nil {
		spent *= 1 - fl.NotConsume
	} else if s.roll() < fl.NotConsume {
		spent = 0
	}

	fl.charges = math.Max(0, fl.charges-spent)
	fl.up = true
	fl.ends = now + fl.Duration
	fl.waiting = false
}

func (s *sim) now() Now {
	out := make([]bool, len(s.flasks))
	for i := range s.flasks {
		out[i] = s.flasks[i].up
	}

	recent := make([]bool, len(s.lastOn))
	for k, t := range s.lastOn {
		recent[k] = s.clockNow < t+4-1e-9
	}

	var counts []float64
	for k := range s.counts {
		if counts == nil {
			counts = make([]float64, len(s.counts))
		}

		counts[k] = s.counts[k].v
	}

	return Now{Up: out, Band: s.band, Stacks: append([]float64(nil), s.stacks...), Timed: append([]bool(nil), s.on...), Recent: recent, Folded: append([]bool(nil), s.foldOn...), Counts: counts}
}

// tickTimed switches cycles at now and brings broken guards back.
func (s *sim) tickTimed(now float64) {
	for i, tm := range s.f.Timed {
		switch {
		case tm.Guard > 0:
			if !s.on[i] && now >= s.backAt[i] {
				s.on[i], s.guardLeft[i] = true, tm.Guard
				s.pool += tm.Guard
			}
		case tm.Period > 0:
			s.on[i] = math.Mod(now+1e-9, tm.Period) < tm.Active
		}
	}
}

// guard takes damage the enemy took from its guards.
func (s *sim) guard(d, now float64) {
	for i, tm := range s.f.Timed {
		if tm.Guard > 0 && s.on[i] {
			s.guardLeft[i] -= d
			if s.guardLeft[i] <= 0 {
				s.on[i], s.backAt[i] = false, now+tm.Return
			}
		}
	}
}

func (s *sim) regen() float64 {
	r := s.f.Regen
	for i, tm := range s.f.Timed {
		if s.on[i] {
			r += tm.Regen
		}
	}

	return r
}

// floor is the pool the current phase stops at.
func (s *sim) floor() float64 {
	if s.phase >= len(s.f.Phases)-1 {
		return 0
	}

	share := 0.0
	for i := 0; i <= s.phase; i++ {
		share += s.f.Phases[i].Share
	}

	return s.f.Pool * (1 - share)
}

// phaseOver checks whether the pool reached the phase's end at now: the boss turns immune and its ailments end.
func (s *sim) phaseOver(now float64) {
	if fl := s.floor(); fl > 0 && s.pool <= fl {
		s.pool = fl
		s.immuneTill = now + s.f.Phases[s.phase].Immune
		s.phase++
		s.live = nil
		s.dirty = true
	}
}

// build adds landed hits to every ramp.
func (s *sim) build(landed float64) {
	for i, r := range s.f.Ramps {
		s.stacks[i] = math.Min(r.Cap, s.stacks[i]+landed*r.PerLanded)
	}
}

// lifeBand follows life down and back up: full while it is full, low at or below the threshold.
func (s *sim) lifeBand() {
	if !s.f.Bands {
		return
	}

	life := s.pool
	for i := range s.on {
		if s.on[i] && s.f.Timed[i].Guard > 0 {
			life -= math.Max(0, s.guardLeft[i])
		}
	}

	switch {
	case life <= s.f.LowLife*s.f.Life:
		s.band = LowLife
	case life < s.f.Life:
		s.band = Normal
	default:
		s.band = FullLife
	}
}

func (s *sim) flaskTick(now float64) {
	for i := range s.flasks {
		fl := &s.flasks[i]
		if fl.AlwaysOn {
			continue
		}

		if fl.up && now >= fl.ends {
			fl.up = false
		}

		if !fl.up && !fl.waiting && fl.charges >= fl.Used-1e-9 {
			fl.waiting = true
			fl.pressAt = now + s.f.Reaction
		}

		if !fl.up && fl.waiting && now >= fl.pressAt {
			s.use(fl, fl.pressAt)
		}
	}
}

func (s *sim) critCharges(n float64) {
	for i := range s.flasks {
		fl := &s.flasks[i]
		fl.charges = math.Min(fl.Max, fl.charges+n*fl.GainMod)
	}
}

func (s *sim) hitDamage(h *Hand, crit bool) (float64, float64) {
	scale := 1.0
	if blend := h.CritChance*h.Crit + (1-h.CritChance)*h.NonCrit; blend > 0 {
		scale = h.AverageHit / blend
	}

	if len(h.Rolls) == 0 {
		if crit && h.Crit > 0 {
			return h.Crit * scale, 0.5
		}

		if !crit && h.NonCrit > 0 {
			return h.NonCrit * scale, 0.5
		}

		return h.AverageHit, 0.5
	}

	var sumMin, sumMax float64

	for _, r := range h.Rolls {
		sumMin += r.Min
		sumMax += r.Max
	}

	total, plain, width := 0.0, 0.0, 0.0

	for _, r := range h.Rolls {
		lo, hi, avg := r.Min, r.Max, r.HitAverage

		if crit {
			avg = r.CritAverage

			switch {
			case h.CritMax > 0 && sumMin > 0 && sumMax > 0:
				lo, hi = r.Min/sumMin*h.CritMin, r.Max/sumMax*h.CritMax
			case r.HitAverage > 0:
				lo, hi = r.Min*r.CritAverage/r.HitAverage, r.Max*r.CritAverage/r.HitAverage
			default:
				lo, hi = avg, avg
			}
		}

		d, first, w := s.luckyDraw(lo, hi, avg)
		total += d
		plain += first * w
		width += w
	}

	// An ailment takes the plain draws, which luck does not bend.
	at := 0.5
	if width > 0 {
		at = plain / width
	}

	return total * scale, at
}

// luckyDraw rolls between lo and hi with the luck that gives the average: a share of best-of-two (or of
// best-of-two and best-of-three) rolls above the middle, worst-of below it; past that, a plain roll scaled.
func (s *sim) luckyDraw(lo, hi, avg float64) (float64, float64, float64) {
	span := hi - lo
	if span <= 0 {
		return avg, 0.5, 0
	}

	off := avg - (lo+hi)/2
	sign := 1.0

	if off < 0 {
		sign, off = -1, -off
	}

	draws := 1

	switch {
	case off < 1e-12*hi:
	case off <= span/6:
		if s.roll() < off/(span/6) {
			draws = 2
		}
	case off <= span/4:
		draws = 2
		if s.roll() < (off-span/6)*12/span {
			draws = 3
		}
	default:
		k := avg / ((lo + hi) / 2)
		u := s.roll()

		return (lo + u*span) * k, u, span * k
	}

	u := s.roll()
	first := u

	for range draws - 1 {
		v := s.roll()
		if (sign > 0 && v > u) || (sign < 0 && v < u) {
			u = v
		}
	}

	return lo + u*span, first, span
}

// inflict adds what one landed hit's ailments apply now; weight scales the expected run's counts.
func (s *sim) inflict(h *Hand, now float64, crit bool, at, weight float64) {
	s.dirty = s.dirty || len(h.Ailments) > 0

	for _, a := range h.Ailments {
		if s.rng == nil {
			c := h.CritChance
			s.live = append(s.live,
				live{kind: a.Kind, strongest: a.Strongest, ends: now + a.Duration, count: weight * (1 - c) * a.PerHit, lo: a.HitMin, hi: a.HitMax},
				live{kind: a.Kind, strongest: a.Strongest, ends: now + a.Duration, count: weight * c * a.PerCrit, lo: a.CritMin, hi: a.CritMax})

			continue
		}

		per, lo, hi := a.PerHit, a.HitMin, a.HitMax
		if crit {
			per, lo, hi = a.PerCrit, a.CritMin, a.CritMax
		}

		n := math.Floor(per)
		if s.roll() < per-n {
			n++
		}

		v := lo + (hi-lo)*at
		s.live = append(s.live, live{kind: a.Kind, strongest: a.Strongest, ends: now + a.Duration, count: n, lo: v, hi: v})
	}
}

// ailmentDot is the ailments' damage per second now: every instance, or the strongest. The expected run
// takes the strongest one's expectation over a fine grid; it does not handle more than one strongest.
func (s *sim) ailmentDot(now float64) float64 {
	if !s.dirty && now < s.nextEnd {
		return s.dot
	}

	s.dirty = false
	s.nextEnd = math.Inf(1)

	for _, l := range s.live {
		if l.ends > now {
			s.nextEnd = math.Min(s.nextEnd, l.ends)
		}
	}

	s.dot = s.ailmentRate(now)

	return s.dot
}

func (s *sim) ailmentRate(now float64) float64 {
	kept := s.live[:0]
	for _, l := range s.live {
		if l.ends > now {
			kept = append(kept, l)
		}
	}

	s.live = kept
	total := 0.0
	kinds := map[int][]live{}

	for _, l := range s.live {
		if l.strongest == 0 {
			total += l.count * (l.lo + l.hi) / 2

			continue
		}

		kinds[l.kind] = append(kinds[l.kind], l)
	}

	for _, ls := range kinds {
		n := ls[0].strongest
		if s.rng != nil {
			var vals []float64

			for _, l := range ls {
				for range int(l.count) {
					vals = append(vals, l.lo)
				}
			}

			sort.Sort(sort.Reverse(sort.Float64Slice(vals)))

			for i := 0; i < n && i < len(vals); i++ {
				total += vals[i]
			}

			continue
		}

		top := 0.0
		for _, l := range ls {
			top = math.Max(top, l.hi)
		}

		const grid = 500

		for g := range grid {
			x := (float64(g) + 0.5) * top / grid
			none := 1.0

			for _, l := range ls {
				above := 0.0

				switch {
				case x < l.lo:
					above = 1
				case x < l.hi:
					above = (l.hi - x) / (l.hi - l.lo)
				}

				// A count above one is that many independent chances.
				pieces := math.Max(1, math.Ceil(l.count-1e-12))
				none *= math.Pow(1-l.count/pieces*above, pieces)
			}

			total += (1 - none) * top / grid
		}
	}

	return total
}

// swing returns one action's damage, rolled hit by hit, landing on the pool in order, and each hit's cull.
func (s *sim) swing(st *State) ([]float64, []float64) {
	var hands []*Hand

	if st.Simultaneous {
		for i := range st.Hands {
			hands = append(hands, &st.Hands[i])
		}
	} else {
		hands = []*Hand{&st.Hands[s.turn%len(st.Hands)]}
	}

	s.turn++
	s.landed, s.critLast = false, false
	s.critsLast = 0

	if s.rng == nil {
		sum := 0.0
		s.landedLast = 0

		for _, h := range hands {
			s.landedLast += h.HitsPerAction * h.HitChance
			s.landed = s.landed || h.HitChance >= 1
			s.critLast = s.critLast || h.HitChance*h.CritChance >= 1

			sum += h.AverageHit * h.HitChance * h.HitsPerAction
			s.critsLast += h.HitsPerAction * h.HitChance * h.CritChance
			s.critCharges(h.HitsPerAction * h.HitChance * h.CritChance * st.ChargeOnCrit)
			s.inflict(h, s.clock, false, 0.5, h.HitsPerAction*h.HitChance)
		}

		return []float64{sum}, []float64{st.Cull}
	}

	var out, culls []float64

	s.landedLast = 0

	for _, h := range hands {
		n := int(math.Floor(h.HitsPerAction))
		if s.roll() < h.HitsPerAction-float64(n) {
			n++
		}

		for range n {
			if s.roll() >= h.HitChance {
				out = append(out, 0)
				culls = append(culls, s.cullOf(st, false, false))

				continue
			}

			s.landedLast++
			s.landed = true
			crit := s.roll() < h.CritChance
			s.critLast = s.critLast || crit

			if crit {
				s.critsLast++
			}
			d, at := s.hitDamage(h, crit)
			out = append(out, d)
			culls = append(culls, s.cullOf(st, true, crit))
			s.inflict(h, s.clock, crit, at, 1)

			if crit && s.roll() < st.ChargeOnCrit {
				s.critCharges(1)
			}
		}
	}

	return out, culls
}

func (s *sim) cullOf(st *State, landed, crit bool) float64 {
	switch {
	case st.RegularCull == 0 && st.CriticalCull == 0:
		return st.Cull
	case !landed:
		return 0
	case crit:
		return math.Max(st.RegularCull, st.CriticalCull)
	default:
		return st.RegularCull
	}
}

func (s *sim) actionTime(st *State) float64 {
	if st.Simultaneous {
		return st.SimultaneousAction
	}

	return st.Hands[s.turn%len(st.Hands)].Action
}

func (s *sim) run() Outcome {
	f := s.f
	s.pool = f.Pool
	s.flasks = make([]flask, len(f.Flasks))

	for i, fl := range f.Flasks {
		s.flasks[i] = flask{Flask: fl, charges: fl.Used}
		if f.Warm {
			s.flasks[i].charges = fl.Max
		}

		if fl.AlwaysOn {
			s.flasks[i].up = true

			continue
		}

		s.use(&s.flasks[i], 0)
	}

	s.on = make([]bool, len(f.Timed))
	s.guardLeft = make([]float64, len(f.Timed))
	s.backAt = make([]float64, len(f.Timed))

	for i, tm := range f.Timed {
		s.on[i] = true
		if tm.Guard > 0 {
			s.guardLeft[i] = tm.Guard
			s.pool += tm.Guard
		}
	}

	s.lastOn = make([]float64, len(f.Recent))
	for k, r := range f.Recent {
		s.lastOn[k] = math.Inf(-1)
		if f.Warm && r.Warm {
			s.lastOn[k] = 0
		}
	}

	s.counts = make([]countRun, len(f.Counts))
	for k, c := range f.Counts {
		s.counts[k].v = c.Floor
		if f.Warm {
			s.counts[k].v = c.Warm
			if c.Each && c.Warm > c.Floor {
				s.counts[k].gains = []gained{{0, c.Warm - c.Floor}}
			}
		}
	}

	s.stacks = make([]float64, len(f.Ramps))
	for i, r := range f.Ramps {
		if f.Warm {
			s.stacks[i] = r.Warm
		}
	}

	s.lifeBand()
	st := f.State(s.now())
	hasHands := len(st.Hands) > 0
	s.dotOn = !hasHands
	hitAt := math.Inf(1)
	startAt := math.Inf(1)
	acting := -1

	n := len(f.Others)
	s.nextUse, s.uses, s.useBack, s.pressAt = make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)

	s.offAt, s.goesOff, s.placing = make([][]float64, n), make([][]float64, n), make([]int, n)

	for k, o := range f.Others {
		s.nextUse[k], s.useBack[k] = math.Inf(1), math.Inf(1)

		switch {
		case o.Brand:
			s.offAt[k], s.goesOff[k] = make([]float64, o.Copies), make([]float64, o.Copies)

			for j := range o.Copies {
				s.offAt[k][j], s.goesOff[k][j] = math.Inf(-1), math.Inf(1)
				if f.Warm {
					s.offAt[k][j], s.goesOff[k][j] = math.Inf(1), o.Every
					if o.Attached > 0 {
						s.offAt[k][j] = o.Attached
					}
				}
			}
		case o.Every > 0:
			s.nextUse[k] = o.Start
		default:
			s.uses[k] = o.Uses
		}
	}

	s.foldNext, s.foldLeft, s.foldOn = make([]float64, len(f.Folded)), make([]float64, len(f.Folded)), make([]bool, len(f.Folded))

	begin := func(at float64) {
		next := at
		if hasHands {
			next += s.actionTime(&st) + f.Delay
		}

		acting = s.choose(at, next)
		if acting >= 0 {
			hitAt = at + f.Others[acting].Action
		} else {
			for k, fo := range f.Folded {
				for s.foldNext[k] <= at+1e-12 {
					s.foldLeft[k] = fo.Count
					s.foldNext[k] += fo.Cycle
				}

				s.foldOn[k] = s.foldLeft[k] >= 1-1e-9
				if s.foldOn[k] {
					s.foldLeft[k]--
				}
			}

			st = f.State(s.now())
			hitAt = at + s.actionTime(&st)
		}
	}

	if hasHands {
		begin(0)
	}

	steps := int(math.Ceil(f.Cap / s.step))

	for k := 1; k <= steps; k++ {
		now := float64(k) * s.step
		s.clockNow = now

		for i := range s.flasks {
			fl := &s.flasks[i]
			if !fl.AlwaysOn && fl.Gain > 0 {
				fl.charges = math.Min(fl.Max, fl.charges+fl.Gain*s.step)
			}
		}

		// Damage over time in the state of the step that just passed; none while immune.
		dot := s.ailmentDot(now - s.step)
		if s.dotOn {
			dot += st.Dot
		}

		if now-s.step < s.immuneTill {
			dot = 0
		}

		guarded := 0.0
		for i := range s.on {
			if s.on[i] && f.Timed[i].Guard > 0 {
				guarded += math.Max(0, s.guardLeft[i])
			}
		}

		s.pool = math.Max(s.pool, math.Min(f.Pool+guarded, s.pool+s.regen()*s.step))
		s.lifeBand()

		if dot > 0 {
			s.guard(dot*s.step, now)
			s.pool -= dot * s.step
			if s.pool <= 0 {
				return Outcome{Killed: true, Seconds: now, Actions: s.actions}
			}

			s.phaseOver(now)
			s.lifeBand()
		}

		s.flaskTick(now)
		s.tickTimed(now)
		s.tickCounts(now)
		st = f.State(s.now())

		for k := range s.nextUse {
			for now >= s.nextUse[k] {
				at := s.nextUse[k]
				s.nextUse[k] += f.Others[k].Every

				if s.strike(&st, k, at) {
					return Outcome{Killed: true, Seconds: at, Actions: s.actions}
				}

				st = f.State(s.now())
			}

			for j := range s.goesOff[k] {
				for now >= s.goesOff[k][j] && s.goesOff[k][j] <= s.offAt[k][j]+1e-12 {
					at := s.goesOff[k][j]
					s.goesOff[k][j] += f.Others[k].Every

					if s.strike(&st, k, at) {
						return Outcome{Killed: true, Seconds: at, Actions: s.actions}
					}

					st = f.State(s.now())
				}
			}
		}

		// Actions keep their own schedule so a late tick does not push the next one.
		if now >= startAt {
			at := startAt
			startAt = math.Inf(1)
			begin(at)
		}

		if now >= hitAt && acting >= 0 {
			at := hitAt

			if f.Others[acting].Brand {
				s.place(acting, at)
			} else if s.strike(&st, acting, at) {
				return Outcome{Killed: true, Seconds: at, Actions: s.actions}
			}

			st = f.State(s.now())

			if f.Delay > 0 {
				hitAt = math.Inf(1)
				startAt = at + f.Delay
			} else {
				begin(at)
			}
		}

		if now >= hitAt {
			at := hitAt
			s.actions++
			s.dotOn = true
			s.clock = at

			immune := at < s.immuneTill
			if immune {
				saved := s.live
				s.swing(&st)
				s.live = saved
				s.dirty = true
			} else {
				hits, culls := s.swing(&st)
				for i, d := range hits {
					if at < s.immuneTill {
						break
					}

					s.pool -= d
					s.guard(d, at)

					if s.pool <= 0 || (s.floor() == 0 && culls[i] > 0 && s.pool <= culls[i]*f.Life) {
						return Outcome{Killed: true, Seconds: at, Actions: s.actions}
					}

					s.phaseOver(at)
				}

				s.build(s.landedLast)
				s.remember(at)
				s.countHit(at, s.landedLast, s.critsLast)
			}

			s.countUse(at)

			s.lifeBand()
			s.flaskTick(now)
			st = f.State(s.now())

			if f.Delay > 0 {
				hitAt = math.Inf(1)
				startAt = at + f.Delay
			} else {
				begin(at)
			}
		}
	}

	return Outcome{Seconds: f.Cap, Actions: s.actions}
}

// remember turns the recently conditions on after an action at at that landed a hit or a crit.
func (s *sim) remember(at float64) {
	for k, r := range s.f.Recent {
		if (r.OnCrit && s.critLast) || (!r.OnCrit && !r.OnKill && s.landed) {
			s.lastOn[k] = at
		}
	}
}

// give adds n to count k at at; p is how much of a whole gain it was.
func (s *sim) give(k int, at, n, p float64) {
	c := &s.counts[k]
	f := s.f.Counts[k]

	if n <= 0 {
		return
	}

	if f.Each {
		c.gains = append(c.gains, gained{at, n})
		c.v = s.liveCount(k, at)
	} else {
		c.v = math.Min(f.Cap, c.v+n)
	}

	c.chance += p
	if c.chance >= 1-1e-9 {
		c.gainedAt = at
		c.chance -= math.Floor(c.chance + 1e-9)
	}
}

func (s *sim) liveCount(k int, at float64) float64 {
	f := s.f.Counts[k]
	n := 0.0

	for _, g := range s.counts[k].gains {
		if at < g.at+f.Duration-1e-9 {
			n += g.n
		}
	}

	return math.Min(f.Cap, f.Floor+n)
}

// trial is what times events with chance p of per each give, and how much of a whole gain that was: the
// expected parts, or rolls.
func (s *sim) trial(per, p, times float64) (float64, float64) {
	if s.rng == nil {
		return per * p * times, p * times * math.Min(1, per)
	}

	got := 0.0
	for range int(math.Round(times)) {
		if s.roll() < p {
			got += per
		}
	}

	return got, got
}

// countHit gives every count what an action that landed landed hits and crits crits gives.
func (s *sim) countHit(at, landed, crits float64) {
	for k, f := range s.f.Counts {
		c := &s.counts[k]

		if f.PerLanded > 0 && landed > 0 && at >= c.landedBack-1e-12 {
			times := landed
			if f.LandedCooldown > 0 {
				times = math.Min(1, landed)
				if s.rng != nil {
					times = 1
				}
			}

			n, p := s.trial(f.PerLanded, f.LandedChance, times)
			if f.LandedCooldown > 0 && (s.rng == nil || n > 0) {
				c.landedBack = at + f.LandedCooldown
			}

			s.give(k, at, n, p)
		}

		if f.PerCrit > 0 && crits > 0 {
			n, p := s.trial(f.PerCrit, f.CritChance, crits)
			s.give(k, at, n, p)
		}

		if f.PerNonCrit > 0 && landed-crits > 0 {
			n, p := s.trial(f.PerNonCrit, f.NonCritChance, landed-crits)
			s.give(k, at, n, p)
		}
	}
}

func (s *sim) countUse(at float64) {
	for k, f := range s.f.Counts {
		if f.PerUse > 0 {
			n, p := s.trial(f.PerUse, f.UseChance, 1)
			s.give(k, at, n, p)
		}
	}
}

// tickCounts moves every count over the step that ends at now.
func (s *sim) tickCounts(now float64) {
	for k, f := range s.f.Counts {
		c := &s.counts[k]

		if f.PerSecond > 0 {
			if c.acc += f.PerSecond * s.step; c.acc >= 1-1e-9 {
				whole := math.Floor(c.acc + 1e-9)
				c.acc -= whole
				s.give(k, now, whole, whole)
			}
		}

		if f.DecayRate > 0 && now > c.gainedAt+f.DecayDelay {
			lost := f.DecayRate * math.Min(s.step, now-c.gainedAt-f.DecayDelay)
			c.v = math.Max(f.Floor, c.v-lost)
		}

		switch {
		case f.Duration > 0 && f.Each:
			c.v = s.liveCount(k, now)
		case f.Duration > 0 && now >= c.gainedAt+f.Duration-1e-9:
			c.v = f.Floor
			c.chance = 0
		}
	}
}
