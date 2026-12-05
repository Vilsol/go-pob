package sim

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/ttk/gains"
	"github.com/Vilsol/go-pob/ttk/result"
)

// Scenario is one fight's setup as the timeline sees it. The enemy's defences live in the Lookup.
type Scenario struct {
	PoolDamage float64
	// LifeDamage is the enemy's maximum life: cull and the life bands are fractions of it.
	LifeDamage         float64
	CapSeconds         float64
	ActionDelaySeconds float64
	ReactionSeconds    float64
	Warm               bool
	Toggles            []Toggle
	// LowLifeFraction of maximum life is where the low-life band starts.
	LowLifeFraction float64
	// Stacks are counts on the enemy built hit by hit: none at a cold start, Config's at a warm one.
	Stacks []StackRamp
	// Phases split the pool; none is one phase. RegenPerSecond is pool the enemy recovers each second.
	Phases         []Phase
	RegenPerSecond float64
	// Timed are enemy states monster mods switch on and off.
	Timed []Timed
	// Recent are the "recently" conditions the fight owns: off at a cold start, Config's at a warm one.
	Recent []Recent
	// Folded are the effects the calc averages over their uptime that the fight schedules instead.
	Folded []Folded
	// Rotation schedules the Full DPS skills besides the main one by priority; without it only the main skill acts.
	Rotation bool
	// Bands: the enemy's life band is owned, full life while its life is full and low life at or below
	// LowLifeFraction, as it falls and as it recovers; ConfigBand is the band Config asserts.
	Bands      bool
	ConfigBand Band
	// HoldMask's owned values are held at HoldValue's for the whole fight instead of being simulated.
	HoldMask  State
	HoldValue State
	// noCooldownReaction presses cooldown skills the moment a use is back: the run the reaction time's cost is
	// measured against.
	noCooldownReaction bool
}

// ConfigState is the state Config asserts: every toggle on, the life band and the stack counts Config sets.
func (s *Scenario) ConfigState() State {
	st := (State(1)<<len(s.Toggles) - 1).WithBand(s.ConfigBand)
	for k, r := range s.Stacks {
		st = st.WithStack(k, r.Config)
	}

	for k, r := range s.Recent {
		st = st.WithRecent(k, r.Config)
	}

	for k := range s.Folded {
		st = st.WithFolded(k, FoldedAveraged)
	}

	return st
}

// StackRamp is a count on the enemy each landed hit adds to, up to a cap.
type StackRamp struct {
	ID, Label string
	// Option is the Config input that asserts the count; Config the count it asserts, Cap the most there can be.
	Option      string
	Config, Cap int
	// PerLanded is what one landed hit adds.
	PerLanded float64
	// Source is the rest source the stacks deal.
	Source string
	// Rule, when set, says when the count changes in place of PerLanded; Player marks a count on the player.
	Rule   *gains.Rule
	Player bool
	// Floor is the least the count is: a cold start begins there.
	Floor int
	// Assert, when set, tells the calc count n in place of Option.
	Assert func(n int, ov *calculator.CalcOverride)
}

type Mode int

const (
	Expected Mode = iota
	Sampled
)

// Blend bounds of the averaged fight's chance-driven toggles (section 3.3 of the design).
const (
	// MaxBranches is how many charge histories one toggle keeps; past it the two closest merge.
	MaxBranches = 16
	// MaxUncertain is how many toggles may be neither surely on nor surely off at one event: at most
	// 2^MaxUncertain states are weighted. Past it the toggles nearest certainty snap to their likelier value.
	MaxUncertain = 3
)

// Interval is a time a toggle was on, off or, in the averaged fight, on with a probability.
type Interval struct {
	StartSeconds float64
	EndSeconds   float64
	// OnFraction is 1 on, 0 off, between them the chance the toggle is on.
	OnFraction float64
	Reason     result.Reason
}

// share is one state's part of a moment: its weight, the damage dealt in it, and of that the steady rate's
// part (a segment) or the damage its ailments committed (a hit).
type share struct {
	state  int
	w      float64
	dmg    float64
	steady float64
	commit float64
}

type segment struct {
	t0, t1    float64
	delay     bool
	dotDamage float64
	// steady is the part dealt at the calc's steady rate; ail the parts dealt by ailment instances.
	steady float64
	ail    [ailmentKinds]float64
	pool0  float64
	// pend0 and pend1 are the damage committed but not yet dealt at the segment's ends.
	pend0, pend1 float64
	// immune: the enemy could not be damaged; added is the pool it recovered.
	immune bool
	added  float64
	mix    []share
}

type hitRec struct {
	t        float64
	hand     int
	kind     result.HitKind
	damage   float64
	expected float64
	pool     float64
	// commit is the damage the ailments this hit applied will deal; pending what is committed after it.
	commit float64
	// overkill is what the hit dealt past the pool or a phase's end; culled the pool its cull removed.
	overkill float64
	culled   float64
	pending  float64
	action   int
	// skill is the rotation entry that dealt the hit: 0 the main skill; unit the copy of a brand that activated.
	skill int
	unit  int
	mix   []share
}

func dominant(mix []share) int {
	best := 0
	for i := range mix {
		if mix[i].w > mix[best].w {
			best = i
		}
	}

	return mix[best].state
}

// Trace is one fight as the timeline ran it.
type Trace struct {
	Mode Mode
	Seed uint32

	States  []State
	Outputs []*Outputs

	Killed      bool
	EndSeconds  float64
	PoolDamage  float64
	EndPool     float64
	Overkill    float64
	Culled      float64
	CullSeconds float64
	Actions     int
	Hits        int
	// Blended is set when a chance-driven toggle was neither surely on nor off at some event.
	Blended bool

	segments []segment
	hits     []hitRec
	// Toggles[i] partitions [0, EndSeconds] into intervals of one on fraction.
	Toggles [][]Interval
	// Expiries and refills of each toggle on its likeliest history, for the levers.
	Expiries [][]float64
	Refills  [][]float64
	// FirstDotSeconds is when damage that is not a hit started.
	FirstDotSeconds float64
	// Bands partitions [0, EndSeconds] by the enemy's life band when the band is owned.
	Bands []BandSpan
	// LethalSeconds is when the damage committed reached the pool; 0 if it never did.
	LethalSeconds float64
	// CommittedNeverDealt is ailment damage still pending at death.
	CommittedNeverDealt float64
	// Instances is each ailment's count of live instances as steps (expected counts in the averaged fight).
	Instances [ailmentKinds][]result.Step
	// Stacks is each stack ramp's count as steps; StackCaps when it reached its cap, 0 if it did not.
	Stacks    [][]result.Step
	StackCaps []float64
	// StackReasons gives each step of a ruled count why it is where it is.
	StackReasons [][]result.Reason
	// Phases as the fight ran them; Added is pool the enemy recovered; PhaseReset is committed ailment
	// damage phases ended before it was dealt.
	Phases     []PhaseSpan
	Added      float64
	PhaseReset float64
	drops      []dropRec
	// Timed partitions [0, EndSeconds] into each timed state's on and off stretches; Recent each recently
	// condition's, by its chance of being on.
	Timed  [][]Interval
	Recent [][]Interval
	// Folded partitions [0, EndSeconds] into each folded effect's on and off stretches.
	Folded [][]Interval
	adds   []addRec
	// waits are the reaction times before a cooldown skill whose use is back is pressed.
	waits []result.Span
	// casts are the brands' casts and attached the times each copy of a brand was attached.
	casts    []brandCast
	attached []brandSpan
}

// BandSpan is a time the enemy spent in one life band.
type BandSpan struct {
	StartSeconds, EndSeconds float64
	Band                     Band
}

var ErrNoDamage = errors.New("the build deals no damage in the state Config asserts")

// branch is one charge history of a toggle with its probability; a deterministic toggle has one.
type branch struct {
	w       float64
	on      bool
	endsAt  float64
	pressAt float64 // >= 0 when a press is scheduled
	charges float64
	reason  result.Reason
}

type toggleRun struct {
	spec   *Toggle
	held   bool
	heldOn bool
	// split: the averaged fight follows both outcomes of a press that may not consume charges.
	split  bool
	br     []branch
	since  float64
	last   float64
	reason result.Reason
}

func (tg *toggleRun) pOn() float64 {
	if tg.held {
		if tg.heldOn {
			return 1
		}

		return 0
	}

	p := 0.0
	for _, b := range tg.br {
		if b.on {
			p += b.w
		}
	}

	return p
}

// likeliest is the index of the heaviest branch.
func (tg *toggleRun) likeliest() int {
	best := 0
	for i := range tg.br {
		if tg.br[i].w > tg.br[best].w {
			best = i
		}
	}

	return best
}

// foe is one enemy's side of a fight: its pool, its life band, what is on it, and its trace. A fight against one
// enemy has one; a pack runs one per enemy against the same player.
type foe struct {
	sc     *Scenario
	lookup Lookup
	tr     *Trace
	index  map[State]int
	pool   float64
	dotOn  bool

	band      Band
	bandSince float64
	// bandMoved is when the band last changed and bandMoves how often it changed then: where the rates on either
	// side of a threshold point at it, the band changes at most twice at one instant and then holds.
	bandMoved float64
	bandMoves int
	// slideLife, when above 0, is the threshold life rests at: the lower band's recovery stops there.
	slideLife float64
	stacks    []float64
	cnt       []counterRun

	phase       int
	immuneUntil float64
	timed       []timedRun

	ail [ailmentKinds]ailmentRun
}

type engine struct {
	foe

	mode  Mode
	rng   *rand.Rand
	light bool

	// noPending skips committed damage: a run read only for its pool line.
	noPending bool

	tg   []toggleRun
	t    float64
	hand int

	// skills are the rotation's other skills as the fight's first state reports them; others their runs.
	skills []SkillUse
	others []otherRun

	recent []recentRun
	folded []foldRun
}

const eps = 1e-12

// Run plays one fight. A sampled run is reproducible from its seed.
func Run(sc *Scenario, lookup Lookup, mode Mode, seed uint32) (*Trace, error) {
	return run(sc, lookup, mode, seed, false)
}

// runPool plays a fight for its pool line only, without committed damage.
func runPool(sc *Scenario, lookup Lookup, mode Mode, seed uint32) (*Trace, error) {
	return runWith(sc, lookup, mode, seed, false, true)
}

func run(sc *Scenario, lookup Lookup, mode Mode, seed uint32, light bool) (*Trace, error) {
	return runWith(sc, lookup, mode, seed, light, false)
}

func runWith(sc *Scenario, lookup Lookup, mode Mode, seed uint32, light, noPending bool) (*Trace, error) {
	e := &engine{
		foe:  newFoe(sc, lookup, mode, seed),
		mode: mode, light: light, noPending: noPending,
	}
	if mode == Sampled {
		e.rng = newRNG(seed)
	}

	if err := e.loop(); err != nil {
		return nil, err
	}

	return e.tr, nil
}

func newRNG(seed uint32) *rand.Rand {
	return rand.New(rand.NewPCG(uint64(seed), uint64(seed)^0x9e3779b97f4a7c15)) //nolint:gosec // a seeded simulation must replay
}

func newFoe(sc *Scenario, lookup Lookup, mode Mode, seed uint32) foe {
	return foe{sc: sc, lookup: lookup, tr: &Trace{Mode: mode, Seed: seed, PoolDamage: sc.PoolDamage}, index: map[State]int{}, pool: sc.PoolDamage}
}

func (e *engine) outputs(s State) (int, *Outputs, error) {
	if i, ok := e.index[s]; ok {
		return i, e.tr.Outputs[i], nil
	}

	o, err := e.lookup.Outputs(s)
	if err != nil {
		return 0, nil, err
	}

	e.index[s] = len(e.tr.States)
	e.tr.States = append(e.tr.States, s)
	e.tr.Outputs = append(e.tr.Outputs, o)

	return e.index[s], o, nil
}

// moment is the distribution over states now, with each state's outputs.
type moment struct {
	mix  []share
	outs []*Outputs
}

func (m *moment) sum(f func(o *Outputs) float64) float64 {
	v := 0.0
	for i, s := range m.mix {
		v += s.w * f(m.outs[i])
	}

	return v
}

func (m *moment) first() *Outputs { return m.outs[0] }

func (e *engine) moment() (*moment, error) {
	// A dimension the averaged fight is unsure of: on with probability p.
	type unsure struct {
		p  float64
		on func(State) State
	}

	var uncertain []unsure

	base := State(0).WithBand(e.band)
	for k := range e.timed {
		base = base.WithTimed(k, e.timed[k].active)
	}

	for k := range e.folded {
		base = base.WithFolded(k, e.foldedValue(k))
	}

	for i := range e.tg {
		p := e.tg[i].pOn()

		switch {
		case p >= 1-1e-12:
			base = base.With(i, true)
		case p > 1e-12:
			uncertain = append(uncertain, unsure{p, func(s State) State { return s.With(i, true) }})
		}
	}

	for k := range e.recent {
		switch p := e.recentP(k); {
		case p >= 1-1e-12:
			base = base.WithRecent(k, true)
		case p > 1e-12:
			uncertain = append(uncertain, unsure{p, func(s State) State { return s.WithRecent(k, true) }})
		}
	}

	if len(uncertain) > MaxUncertain {
		sort.SliceStable(uncertain, func(a, b int) bool { return math.Abs(uncertain[a].p-0.5) < math.Abs(uncertain[b].p-0.5) })

		for _, u := range uncertain[MaxUncertain:] {
			if u.p >= 0.5 {
				base = u.on(base)
			}
		}

		uncertain = uncertain[:MaxUncertain]
	}

	if len(uncertain) > 0 {
		e.tr.Blended = true
	}

	// An expected stack count between two whole counts blends the two, linearly in the count.
	for k, c := range e.stacks {
		whole := math.Floor(c + 1e-9)
		base = base.WithStack(k, int(whole))

		if f := c - whole; f > 1e-9 {
			uncertain = append(uncertain, unsure{f, func(s State) State { return s.WithStack(k, int(whole)+1) }})
		}
	}

	m := &moment{}

	for combo := range 1 << len(uncertain) {
		s, w := base, 1.0

		for k, u := range uncertain {
			if combo&(1<<k) != 0 {
				s = u.on(s)
				w *= u.p
			} else {
				w *= 1 - u.p
			}
		}

		si, o, err := e.outputs(s)
		if err != nil {
			return nil, err
		}

		m.mix = append(m.mix, share{state: si, w: w})
		m.outs = append(m.outs, o)
	}

	return m, nil
}

// landed adds hits that landed to every stack ramp, up to its cap.
func (e *engine) landed(n float64) {
	defer e.counterEvent(gains.OnLanded, n)

	for k := range e.stacks {
		r := &e.sc.Stacks[k]
		if r.ruled() || e.sc.HoldMask.Stack(k) != 0 || e.stacks[k] >= float64(r.Cap) {
			continue
		}

		e.stacks[k] = math.Min(float64(r.Cap), e.stacks[k]+n*r.PerLanded)

		if !e.light {
			e.tr.Stacks[k] = append(e.tr.Stacks[k], result.Step{TimeSeconds: e.t, Value: e.stacks[k]})
		}

		if e.stacks[k] >= float64(r.Cap) {
			e.tr.StackCaps[k] = e.t
		}
	}
}

func (e *engine) chance(p float64) bool {
	return e.rng.Float64() < p
}

// press uses a branch's flask; in the averaged fight a press that may not consume charges splits the branch.
func (e *engine) press(i int, b *branch) *branch {
	tg := &e.tg[i]
	used := tg.spec.ChargesUsed
	keep := tg.spec.NotConsumeFraction

	var extra *branch

	heavy := b.w >= 0.5

	switch {
	case e.mode == Sampled:
		if e.chance(keep) {
			used = 0
		}
	case tg.split:
		spared := *b
		spared.w = b.w * keep
		b.w *= 1 - keep
		extra = &spared
	default:
		used *= 1 - keep
	}

	if e.t > 0 && heavy {
		e.tr.Refills[i] = append(e.tr.Refills[i], e.t)
	}

	for _, x := range []*branch{b, extra} {
		if x == nil {
			continue
		}

		x.on = true
		x.endsAt = e.t + tg.spec.DurationSeconds
		x.pressAt = -1
		x.reason = result.ReasonNone
	}

	b.charges = math.Max(0, b.charges-used)

	return extra
}

func (e *engine) start() {
	e.startFoe()
	e.startPlayer()
}

// startFoe readies the enemy's side: its phases, timed states, life band and stacks.
func (e *engine) startFoe() {
	if len(e.sc.Phases) > 0 {
		e.tr.Phases = []PhaseSpan{{Name: e.sc.Phases[0].Name}}
	}

	e.startTimed()

	e.bandMoved = -1

	if e.sc.Bands {
		e.band = e.bandOf(e.pool)
		if !e.bandsMove() {
			e.band = e.sc.HoldValue.Band()
		}
	}

	e.stacks = make([]float64, len(e.sc.Stacks))
	e.tr.Stacks = make([][]result.Step, len(e.sc.Stacks))
	e.tr.StackCaps = make([]float64, len(e.sc.Stacks))
	e.tr.StackReasons = make([][]result.Reason, len(e.sc.Stacks))

	for k, r := range e.sc.Stacks {
		switch {
		case e.sc.HoldMask.Stack(k) != 0:
			e.stacks[k] = float64(e.sc.HoldValue.Stack(k))
		case e.sc.Warm:
			e.stacks[k] = float64(r.Config)
		}

		if !e.light {
			e.tr.Stacks[k] = []result.Step{{TimeSeconds: 0, Value: e.stacks[k]}}
		}
	}

	e.startCounters()

	for k := range e.sc.Stacks {
		if !e.light {
			e.tr.Stacks[k][0].Value = e.stacks[k]
			e.tr.StackReasons[k] = []result.Reason{e.cnt[k].reason}
		}
	}
}

// startPlayer readies the player's side: the recently conditions and the toggles, pressed at the start.
func (e *engine) startPlayer() {
	e.startRecent()
	e.startFolded()

	n := len(e.sc.Toggles)
	e.tg = make([]toggleRun, n)
	e.tr.Toggles = make([][]Interval, n)
	e.tr.Expiries = make([][]float64, n)
	e.tr.Refills = make([][]float64, n)

	for i := range e.sc.Toggles {
		spec := &e.sc.Toggles[i]
		tg := &e.tg[i]
		tg.spec = spec

		switch {
		case e.sc.HoldMask.On(i):
			tg.held, tg.heldOn = true, e.sc.HoldValue.On(i)
		case spec.AlwaysOn():
			tg.held, tg.heldOn = true, true
		default:
			tg.split = e.mode == Expected && spec.NotConsumeFraction > 0 && spec.NotConsumeFraction < 1
			b := branch{w: 1, pressAt: -1, charges: spec.ChargesUsed}

			if e.sc.Warm {
				b.charges = spec.ChargesMax
			}

			tg.br = []branch{b}
			if extra := e.press(i, &tg.br[0]); extra != nil {
				tg.br = append(tg.br, *extra)
			}
		}

		tg.last = tg.pOn()
	}
}

func (tg *toggleRun) ready(b *branch) bool { return b.charges >= tg.spec.ChargesUsed-1e-9 }

// nextToggle is the earliest toggle event after now.
func (e *engine) nextToggle() float64 {
	next := math.Inf(1)

	for i := range e.tg {
		tg := &e.tg[i]
		if tg.held {
			continue
		}

		for k := range tg.br {
			b := &tg.br[k]

			switch {
			case b.on:
				next = math.Min(next, b.endsAt)
			case b.pressAt >= 0:
				next = math.Min(next, b.pressAt)
			case tg.ready(b):
				next = math.Min(next, e.t)
			case tg.spec.GainPerSecond > 0:
				next = math.Min(next, e.t+(tg.spec.ChargesUsed-b.charges)/tg.spec.GainPerSecond)
			}
		}
	}

	return next
}

func (e *engine) gain(dt float64) {
	for i := range e.tg {
		tg := &e.tg[i]
		if tg.held || tg.spec.GainPerSecond <= 0 {
			continue
		}

		for k := range tg.br {
			tg.br[k].charges = math.Min(tg.spec.ChargesMax, tg.br[k].charges+tg.spec.GainPerSecond*dt)
		}
	}
}

func (e *engine) gainCrit(charges float64) {
	if charges <= 0 {
		return
	}

	for i := range e.tg {
		tg := &e.tg[i]
		if tg.held {
			continue
		}

		for k := range tg.br {
			tg.br[k].charges = math.Min(tg.spec.ChargesMax, tg.br[k].charges+charges*tg.spec.GainMod)
		}
	}
}

// settle fires every toggle event due now, then merges and bounds the branches and notes the on fraction.
func (e *engine) settle() {
	for i := range e.tg {
		tg := &e.tg[i]
		if tg.held {
			continue
		}

		var born []branch

		for k := range tg.br {
			b := &tg.br[k]

			if b.on && b.endsAt <= e.t+eps {
				b.on = false
				b.reason = result.ReasonExpired

				if b.w >= 0.5 {
					e.tr.Expiries[i] = append(e.tr.Expiries[i], e.t)
				}
			}

			if !b.on && b.pressAt < 0 && tg.ready(b) {
				b.pressAt = e.t + e.sc.ReactionSeconds
				if e.sc.ReactionSeconds > 0 {
					b.reason = result.ReasonReaction
				}
			}

			if !b.on && b.pressAt >= 0 && b.pressAt <= e.t+eps {
				if extra := e.press(i, b); extra != nil {
					born = append(born, *extra)
				}
			}
		}

		tg.br = merge(append(tg.br, born...), tg.spec)
		e.note(i)
	}
}

// note closes the toggle's interval when its on fraction or its reason changes.
func (e *engine) note(i int) {
	tg := &e.tg[i]
	p := tg.pOn()
	reason := result.ReasonNone

	if p < 1-1e-12 && len(tg.br) > 0 {
		weights := map[result.Reason]float64{}
		for _, b := range tg.br {
			if !b.on {
				weights[b.reason] += b.w
			}
		}

		for _, r := range []result.Reason{result.ReasonExpired, result.ReasonReaction} {
			if weights[r] > weights[reason] {
				reason = r
			}
		}
	}

	if math.Abs(p-tg.last) <= 1e-12 && reason == tg.reason {
		return
	}

	e.closeInterval(i)
	tg.last, tg.reason = p, reason
}

func (e *engine) closeInterval(i int) {
	tg := &e.tg[i]
	if e.t > tg.since+eps {
		e.tr.Toggles[i] = append(e.tr.Toggles[i], Interval{StartSeconds: tg.since, EndSeconds: e.t, OnFraction: tg.last, Reason: tg.reason})
	}

	tg.since = e.t
}

// merge joins branches with one future and keeps at most MaxBranches, merging the closest pair.
func merge(br []branch, spec *Toggle) []branch {
	if len(br) <= 1 {
		return br
	}

	out := br[:0:0]

	for _, b := range br {
		joined := false

		for k := range out {
			o := &out[k]
			if o.on == b.on && math.Abs(o.endsAt-b.endsAt) < 1e-9 && math.Abs(o.pressAt-b.pressAt) < 1e-9 && math.Abs(o.charges-b.charges) < 1e-9 {
				o.w += b.w
				joined = true

				break
			}
		}

		if !joined && b.w > 0 {
			out = append(out, b)
		}
	}

	scale := math.Max(spec.ChargesUsed, 1)

	for len(out) > MaxBranches {
		bi, bj, best := -1, -1, math.Inf(1)

		for i := range out {
			for j := i + 1; j < len(out); j++ {
				a, b := &out[i], &out[j]
				if a.on != b.on || (a.pressAt < 0) != (b.pressAt < 0) {
					continue
				}

				d := math.Abs(a.charges-b.charges)/scale + math.Abs(a.endsAt-b.endsAt) + math.Abs(a.pressAt-b.pressAt)
				if d < best {
					bi, bj, best = i, j, d
				}
			}
		}

		if bi < 0 {
			break
		}

		a, b := out[bi], out[bj]
		w := a.w + b.w
		heavier := a
		if b.w > a.w {
			heavier = b
		}

		heavier.w = w
		heavier.charges = (a.w*a.charges + b.w*b.charges) / w
		heavier.endsAt = (a.w*a.endsAt + b.w*b.endsAt) / w
		heavier.pressAt = (a.w*a.pressAt + b.w*b.pressAt) / w
		out[bi] = heavier
		out = append(out[:bj], out[bj+1:]...)
	}

	return out
}

// steadyRate is the damage over time dealt per second now at the calc's steady rate.
func (e *engine) steadyRate(m *moment) float64 {
	if !e.dotOn {
		return 0
	}

	return m.sum(func(o *Outputs) float64 { return o.SteadyDPS() })
}

func (e *engine) ailmentRate() float64 {
	r := 0.0
	for k := range e.ail {
		r += e.ail[k].rate
	}

	return r
}

func (e *engine) pending() float64 {
	p := 0.0
	for k := range e.ail {
		p += e.ail[k].pending
	}

	return p
}

// dotRate is the damage over time dealt per second now.
func (e *engine) dotRate(m *moment) float64 {
	return e.steadyRate(m) + e.ailmentRate()
}

// nextExpiry is when the next ailment instance ends.
func (e *engine) nextExpiry() float64 {
	next := math.Inf(1)
	for k := range e.ail {
		next = math.Min(next, e.ail[k].nextExpiry())
	}

	return next
}

// evalAilments drops instances over by now and sets each ailment's rate and pending damage.
func (e *engine) evalAilments() {
	for k := range e.ail {
		a := &e.ail[k]
		if len(a.live) == 0 && a.rate == 0 && a.pending == 0 {
			continue
		}

		a.expire(e.t)
		a.eval(e.t, !e.light && !e.noPending)

		if e.light {
			continue
		}

		n := 0.0
		for _, in := range a.live {
			n += in.w
		}

		steps := e.tr.Instances[k]
		if len(steps) == 0 || math.Abs(steps[len(steps)-1].Value-n) > 1e-12 {
			if len(steps) > 0 && steps[len(steps)-1].TimeSeconds == e.t {
				steps[len(steps)-1].Value = n
			} else {
				e.tr.Instances[k] = append(steps, result.Step{TimeSeconds: e.t, Value: n})
			}
		}
	}
}

// lethal notes the first moment the committed damage covers the pool.
func (e *engine) lethal(at float64) {
	if e.tr.LethalSeconds > 0 || e.light {
		return
	}

	if p := e.pending(); p-e.pool >= -1e-9*math.Max(1, p) {
		e.tr.LethalSeconds = math.Max(at, eps)
	}
}

// apply adds the instances one landed hit of hand hi applies; w scales them in the averaged fight, where
// both a non-crit's and a crit's instances are added at their expected counts.
func (e *engine) apply(o *Outputs, hi int, crit bool, pos, w float64) {
	if e.immune() {
		return
	}

	for _, a := range o.Ailments {
		ah := a.Hands[hi]
		run := &e.ail[a.Kind]
		run.maxActive = a.MaxActive
		end := e.t + a.DurationSeconds

		if e.mode == Expected {
			h := &o.Hands[hi]
			landed := w * h.HitsPerAction * h.HitChanceFraction
			c := h.CritChanceFraction

			run.add(instance{end: end, w: landed * (1 - c) * ah.PerHit, lo: ah.HitMin, hi: ah.HitMax})
			run.add(instance{end: end, w: landed * c * ah.PerCrit, lo: ah.CritMin, hi: ah.CritMax})

			continue
		}

		per, lo, hi := ah.PerHit, ah.HitMin, ah.HitMax
		if crit {
			per, lo, hi = ah.PerCrit, ah.CritMin, ah.CritMax
		}

		n := math.Floor(per)
		if e.chance(per - n) {
			n++
		}

		if n > 0 {
			v := lo + (hi-lo)*pos
			run.live = append(run.live, instance{end: end, w: n, lo: v, hi: v})
		}
	}
}

// bandOf is the life band at a pool, with the pool above maximum life being energy shield and an active guard
// not being life.
func (e *engine) bandOf(pool float64) Band {
	life := pool - e.guardLeft()

	switch {
	case life <= e.sc.LowLifeFraction*e.sc.LifeDamage:
		return BandLow
	case life >= e.sc.LifeDamage:
		return BandFull
	default:
		return BandNormal
	}
}

func (e *engine) bandsMove() bool { return e.sc.Bands && e.sc.HoldMask.Band() == 0 }

// moveBand moves the life band as the enemy's life falls or recovers.
func (e *engine) moveBand(to Band) {
	if !e.bandsMove() || to == e.band {
		return
	}

	e.closeBand()
	e.band = to
	e.slideLife = 0

	if e.bandMoved < e.t-eps {
		e.bandMoves = 0
	}

	e.bandMoved = e.t
	e.bandMoves++
}

func (e *engine) closeBand() {
	if !e.sc.Bands {
		return
	}

	if e.t > e.bandSince+eps {
		e.tr.Bands = append(e.tr.Bands, BandSpan{StartSeconds: e.bandSince, EndSeconds: e.t, Band: e.band})
	}

	e.bandSince = e.t
}

// nextBand is when the enemy's life, changing at vel per second, enters the next band, and that band.
func (e *engine) nextBand(vel float64) (float64, Band) {
	if !e.bandsMove() || vel == 0 {
		return math.Inf(1), e.band
	}

	life := e.pool - e.guardLeft()
	low := e.sc.LowLifeFraction * e.sc.LifeDamage

	var (
		gap, threshold float64
		to, lower      Band
	)

	switch {
	case vel < 0 && e.band == BandFull:
		gap, to, lower, threshold = life-e.sc.LifeDamage, BandNormal, BandNormal, e.sc.LifeDamage
	case vel < 0 && e.band == BandNormal:
		gap, to, lower, threshold = life-low, BandLow, BandLow, low
	case vel > 0 && e.band == BandLow:
		gap, to, lower, threshold = low-life, BandNormal, BandLow, low
	case vel > 0 && e.band == BandNormal:
		if e.slideLife > 0 {
			return math.Inf(1), e.band
		}

		gap, to, lower, threshold = e.sc.LifeDamage-life, BandFull, BandNormal, e.sc.LifeDamage
	default:
		return math.Inf(1), e.band
	}

	at := e.t + math.Max(0, gap)/math.Abs(vel)

	// The rates on both sides point at the threshold: life rests on it in the lower band.
	if at <= e.t+eps && e.bandMoved >= e.t-eps && e.bandMoves >= 2 {
		if e.band != lower {
			e.closeBand()
			e.band = lower
		}

		e.slideLife = threshold

		return math.Inf(1), e.band
	}

	return at, to
}

// lifeVelocity is how fast the enemy's life changes now: damage over time comes off an active guard first,
// recovery adds to life.
func (e *engine) lifeVelocity(m *moment) float64 {
	dot := e.dotRate(m)
	if e.immune() {
		dot = e.ailmentRate()
	}

	if e.guardLeft() > 0 {
		dot = 0
	}

	return e.sc.RegenPerSecond + e.timedRegen() - dot
}

// advance moves the clock to t, dealing damage over time; it reports a death on the way.
func (e *engine) advance(t float64, m *moment, delay bool) bool {
	dt := t - e.t
	if dt <= 0 {
		return false
	}

	steady := e.steadyRate(m)
	immune := e.immune()

	if immune {
		steady = 0
	}

	rate := steady + e.ailmentRate()
	regen := e.sc.RegenPerSecond + e.timedRegen()
	net := rate - regen
	end := t
	died, phased := false, false

	if floor := e.floor(); net > 0 && e.pool-net*dt <= floor {
		end = e.t + (e.pool-floor)/net
		died, phased = floor == 0, floor > 0
	}

	span := end - e.t
	dmg := rate * span
	// Recovery stops at full life; damage an active guard takes does not lower life.
	guard := e.guardLeft()
	top := e.sc.PoolDamage
	if e.slideLife > 0 {
		top = e.slideLife
	}

	added := math.Max(0, math.Min(regen*span, top-(e.pool-guard)+math.Max(0, dmg-guard)))
	scale := 1.0

	if died {
		scale = (e.pool + added) / dmg
		dmg = e.pool + added
	}

	pend0 := e.pending()

	// Steady damage alone moves the committed line: a crossing inside the segment is lethal, in the last phase.
	if net := steady - regen; net > 0 && e.tr.LethalSeconds == 0 && !e.light && e.floor() == 0 {
		if left := e.pool - pend0; left > 0 && left <= net*span {
			e.tr.LethalSeconds = e.t + left/net
		}
	}

	var ail [ailmentKinds]float64

	ailTotal := 0.0

	for k := range e.ail {
		ail[k] = e.ail[k].rate * span * scale
		ailTotal += ail[k]
	}

	if !e.light {
		mix := make([]share, len(m.mix))
		for i, s := range m.mix {
			st := 0.0
			if steady > 0 && e.dotOn {
				st = steady * span * scale * s.w * m.outs[i].SteadyDPS() / steady
			}

			mix[i] = share{state: s.state, w: s.w, dmg: st + ailTotal*s.w, steady: st}
		}

		e.tr.segments = append(e.tr.segments, segment{
			t0: e.t, t1: end, delay: delay, dotDamage: dmg, steady: dmg - ailTotal, ail: ail, pool0: e.pool,
			pend0: pend0, pend1: math.Max(0, pend0-ailTotal), immune: immune, added: added, mix: mix,
		})
	}

	e.pool += added - dmg
	e.tr.Added += added
	e.t = end

	for k := range e.ail {
		e.ail[k].pending = math.Max(0, e.ail[k].pending-ail[k])
	}

	e.spendGuard(dmg)

	if died {
		e.pool = 0
	}

	if phased {
		e.pool = e.floor()
		e.endPhase()
	}

	return died
}

// roll draws one landed hit's damage and, for its ailments, where its plain draws fell in its range.
func (e *engine) roll(h *Hand, crit bool) (float64, float64) {
	ratio := h.blendRatio()

	if len(h.Types) == 0 {
		switch {
		case crit && h.CritDamage > 0:
			return h.CritDamage * ratio, 0.5
		case !crit && h.NonCritDamage > 0:
			return h.NonCritDamage * ratio, 0.5
		default:
			return h.AverageHitDamage, 0.5
		}
	}

	var d, at, span float64

	for _, r := range h.rolls(crit) {
		v, u := r.Sample(e.rng)
		d += v
		at += u * (r.Max() - r.Min())
		span += r.Max() - r.Min()
	}

	pos := 0.5
	if span > 0 {
		pos = at / span
	}

	return d * ratio, pos
}

// actionHands are the hands one action swings: every hand when they hit at once, else the next in turn.
func (o *Outputs) actionHands(turn int) []int {
	if o.SimultaneousHands {
		out := make([]int, len(o.Hands))
		for i := range out {
			out[i] = i
		}

		return out
	}

	return []int{turn % len(o.Hands)}
}

// ActionSeconds is the wind-up of the action at this turn.
func (o *Outputs) ActionSeconds(turn int) float64 {
	if !o.SimultaneousHands {
		return o.Hands[turn%len(o.Hands)].ActionSeconds
	}

	return o.SimultaneousSeconds
}

// ExpectedTurnDamage is the expected hit damage of the action at this turn.
func (o *Outputs) ExpectedTurnDamage(turn int) float64 {
	d := 0.0
	for _, i := range o.actionHands(turn) {
		d += o.Hands[i].ExpectedActionDamage()
	}

	return d
}

func (o *Outputs) critCharges(turn int) float64 {
	c := 0.0
	for _, i := range o.actionHands(turn) {
		h := &o.Hands[i]
		c += h.HitsPerAction * h.HitChanceFraction * h.CritChanceFraction * o.FlaskChargeOnCritFraction
	}

	return c
}

type oneHit struct {
	kind result.HitKind
	dmg  float64
	hand int
}

func (e *engine) swing(o *Outputs, hi int, hits []oneHit) []oneHit {
	h := &o.Hands[hi]
	n := int(math.Floor(h.HitsPerAction))

	if e.chance(h.HitsPerAction - float64(n)) {
		n++
	}

	for range n {
		switch {
		case !e.chance(h.HitChanceFraction):
			hits = append(hits, oneHit{result.HitMiss, 0, hi})
		case e.chance(h.CritChanceFraction):
			d, pos := e.roll(h, true)
			hits = append(hits, oneHit{result.HitCrit, d, hi})
			e.tr.Hits++
			e.apply(o, hi, true, pos, 1)

			if e.chance(o.FlaskChargeOnCritFraction) {
				e.gainCrit(1)
			}
		default:
			d, pos := e.roll(h, false)
			hits = append(hits, oneHit{result.HitNormal, d, hi})
			e.tr.Hits++
			e.apply(o, hi, false, pos, 1)
		}
	}

	return hits
}

// hit lands one action; it reports a death.
func (e *engine) hit(m *moment, action int) bool {
	turn := e.hand
	e.hand++
	e.tr.Actions++

	dead, landed, crit := e.strike(m, turn, action)
	if !dead && (landed > 0 || crit > 0) {
		e.recentHit(landed, crit)
	}

	if !dead {
		e.counterEvent(gains.OnUse, 1)
	}

	return dead
}

// strike lands the action at turn on the enemy; it reports a death and, when a recently condition is owned, the
// chances the action landed a hit and a crit on it.
func (e *engine) strike(m *moment, turn, action int) (bool, float64, float64) {
	o := m.first()
	hands := o.actionHands(turn)
	expected := m.sum(func(o *Outputs) float64 { return o.ExpectedTurnDamage(turn) })

	var hits []oneHit

	pend0 := e.pending()

	if e.mode == Expected {
		hits = []oneHit{{result.HitNormal, expected, hands[0]}}
		e.tr.Hits++
		e.gainCrit(m.sum(func(o *Outputs) float64 { return o.critCharges(turn) }))

		for i, sh := range m.mix {
			for _, hi := range m.outs[i].actionHands(turn) {
				e.apply(m.outs[i], hi, false, 0.5, sh.w)
			}
		}
	} else {
		for _, hi := range hands {
			hits = e.swing(o, hi, hits)
		}

		if len(hits) == 0 {
			hits = append(hits, oneHit{result.HitMiss, 0, hands[0]})
		}
	}

	e.dotOn = true
	immune := e.immune()

	e.evalAilments()
	commit := e.pending() - pend0

	switch {
	case immune:
	case e.mode == Expected:
		e.landed(m.sum(func(o *Outputs) float64 {
			n := 0.0
			for _, hi := range o.actionHands(turn) {
				n += o.Hands[hi].HitsPerAction * o.Hands[hi].HitChanceFraction
			}

			return n
		}))
	default:
		n := 0
		for _, h := range hits {
			if h.kind != result.HitMiss {
				n++
			}
		}

		e.landed(float64(n))
	}

	if !immune {
		crits := critsLanded(e.mode, m, hits, turn)
		e.counterEvent(gains.OnCrit, crits)
		e.counterEvent(gains.OnNonCrit, hitsLanded(e.mode, m, hits, turn)-crits)
	}

	dead := e.land(m, hits, expected, commit, func(o *Outputs) float64 { return o.ExpectedTurnDamage(turn) }, action, 0)

	var landed, crit float64

	if !dead && !immune && len(e.recent) > 0 {
		if e.mode == Expected {
			for i, sh := range m.mix {
				l, c := actionChances(m.outs[i], turn)
				landed += sh.w * l
				crit += sh.w * c
			}
		} else {
			for _, h := range hits {
				landed = math.Max(landed, boolFrac(h.kind != result.HitMiss))
				crit = math.Max(crit, boolFrac(h.kind == result.HitCrit))
			}
		}
	}

	return dead, landed, crit
}

// land takes one action's hits off the pool in order; part is a state's expected damage of the action, skill
// its rotation entry. It reports a death.
func (e *engine) land(m *moment, hits []oneHit, expected, commit float64, part func(o *Outputs) float64, action, skill int) bool {
	dead := false
	cull := m.sum(func(o *Outputs) float64 { return o.CullFraction })

	if e.immune() {
		expected = 0

		for k := range hits {
			hits[k].dmg = 0
		}
	}

	if e.floor() > 0 {
		cull = 0
	}

	for k, one := range hits {
		if dead {
			break
		}

		exp := 0.0
		if k == 0 {
			exp = expected
		}

		if e.immune() {
			one.dmg = 0
		}

		over, culled := 0.0, 0.0
		e.pool -= one.dmg
		e.spendGuard(one.dmg)

		if floor := e.floor(); floor > 0 && e.pool <= floor {
			over = floor - e.pool
			e.pool = floor
			e.endPhase()
			e.moveBand(e.bandOf(e.pool))
		} else if e.pool <= 0 {
			over = -e.pool
			e.tr.Overkill = over
			e.pool = 0
			dead = true
		} else if c := e.cullOf(m, one.kind, cull); c > 0 && e.pool <= c*e.sc.LifeDamage {
			e.tr.Culled = e.pool
			e.tr.CullSeconds = e.t
			culled = e.pool
			e.pool = 0
			dead = true
		} else if one.dmg > 0 {
			e.moveBand(e.bandOf(e.pool))
		}

		c := 0.0
		if k == 0 {
			c = commit
		}

		if !e.light {
			mix := make([]share, len(m.mix))
			for i, s := range m.mix {
				mix[i] = share{state: s.state, w: s.w, dmg: one.dmg * s.w, commit: c * s.w}
				if e.mode == Expected && expected > 0 {
					mix[i].dmg = one.dmg * s.w * part(m.outs[i]) / expected
				}
			}

			e.tr.hits = append(e.tr.hits, hitRec{t: e.t, hand: one.hand, kind: one.kind, damage: one.dmg, expected: exp, pool: e.pool, commit: c, overkill: over, culled: culled, pending: e.pending(), action: action, skill: skill, mix: mix})
		}

		if e.floor() == 0 {
			e.lethal(e.t)
		}
	}

	return dead
}

// cullOf is the cull of one hit: the averaged fight's blended figure, a sampled hit's by its kind.
func (e *engine) cullOf(m *moment, kind result.HitKind, blended float64) float64 {
	if e.mode == Expected || blended == 0 {
		return blended
	}

	return m.first().cullAt(kind)
}

func (e *engine) actionSeconds(m *moment) float64 {
	turn := e.hand

	return m.sum(func(o *Outputs) float64 { return o.ActionSeconds(turn) })
}

func (e *engine) loop() error {
	e.start()
	e.settle()

	m, err := e.moment()
	if err != nil {
		return err
	}

	hasHands := len(m.first().Hands) > 0
	if !hasHands {
		e.dotOn = true

		if m.sum(func(o *Outputs) float64 { return o.RestDPS }) <= 0 {
			return fmt.Errorf("averaged fight: %w", ErrNoDamage)
		}
	}

	e.startOthers(m.first())

	// The next hit lands one action time after its action starts; delay is the wait before an action starts.
	// acting is the rotation's skill of the action under way: -1 the main skill.
	nextHit := math.Inf(1)
	actionStart := 0.0
	inDelay := false
	acting := -1

	begin := func() {
		acting = e.pick(e.actionSeconds(m) + e.sc.ActionDelaySeconds)
		if acting >= 0 {
			nextHit = e.t + e.skills[acting].ActionSeconds
		} else {
			e.empower()
			nextHit = e.t + e.actionSeconds(m)
		}
	}

	if hasHands {
		begin()
	}

	firstDot := -1.0
	if e.dotOn {
		firstDot = 0
	}

	for {
		if m, err = e.moment(); err != nil {
			return err
		}

		next := math.Min(e.nextToggle(), e.sc.CapSeconds)
		if inDelay {
			next = math.Min(next, actionStart)
		} else {
			next = math.Min(next, nextHit)
		}

		was := e.band
		bandAt, bandTo := e.nextBand(e.lifeVelocity(m))

		// Life came to rest on a threshold in the lower band.
		if e.band != was {
			if m, err = e.moment(); err != nil {
				return err
			}
		}
		next = math.Min(next, math.Min(bandAt, e.nextExpiry()))
		next = math.Min(next, math.Min(e.nextTimed(), e.guardAt(e.dotRate(m))))
		next = math.Min(next, math.Min(e.nextOther(), e.nextRecent()))
		next = math.Min(next, e.nextCounter())

		if e.immune() {
			next = math.Min(next, e.immuneUntil)
		}

		t0 := e.t
		died := e.advance(next, m, inDelay)
		e.gain(e.t - t0)
		e.tickCounters(t0)

		if died {
			e.tr.Killed = true

			break
		}

		// advance stops early where a phase ends; the clock is where it stopped.
		if e.t >= bandAt-eps {
			e.moveBand(bandTo)
		}

		e.settleTimed(m)
		e.noteRecent()

		e.evalAilments()

		if e.t >= e.sc.CapSeconds-eps {
			break
		}

		if k := e.dueOther(); k >= 0 {
			e.settle()

			if m, err = e.moment(); err != nil {
				return err
			}

			if e.useOther(m, k) {
				e.tr.Killed = true

				break
			}

			continue
		}

		if inDelay && e.t >= actionStart-eps {
			inDelay = false
			e.settle()

			if m, err = e.moment(); err != nil {
				return err
			}

			begin()

			continue
		}

		if !inDelay && e.t >= nextHit-eps && hasHands {
			e.settle()

			if m, err = e.moment(); err != nil {
				return err
			}

			if firstDot < 0 {
				firstDot = e.t
			}

			var dead bool

			switch {
			case acting >= 0 && e.skills[acting].Role == RoleBrand:
				e.attach(acting)
			case acting >= 0:
				dead = e.useOther(m, acting)
			default:
				dead = e.hit(m, e.tr.Actions)
			}

			if dead {
				e.tr.Killed = true

				break
			}

			if e.sc.ActionDelaySeconds > 0 {
				inDelay = true
				actionStart = e.t + e.sc.ActionDelaySeconds
			} else {
				begin()
			}

			continue
		}

		e.settle()
	}

	e.finish(firstDot)

	return nil
}

func (e *engine) finish(firstDot float64) {
	e.finishFoe()
	e.tr.FirstDotSeconds = math.Max(0, firstDot)
	e.finishPlayer()
}

// finishFoe closes the enemy's side at the clock: its end, its pool, its committed damage and its spans.
func (e *engine) finishFoe() {
	tr := e.tr
	tr.EndSeconds = e.t
	tr.EndPool = e.pool

	if tr.Killed {
		tr.CommittedNeverDealt = e.pending()

		if tr.LethalSeconds == 0 || tr.LethalSeconds > tr.EndSeconds {
			tr.LethalSeconds = tr.EndSeconds
		}
	}

	if !tr.Killed {
		tr.EndSeconds = e.sc.CapSeconds
		e.t = tr.EndSeconds
	}

	e.closeBand()
	e.closeTimed()
}

// finishPlayer closes the toggles', recently conditions' and brands' intervals at the clock.
func (e *engine) finishPlayer() {
	e.closeBrands()

	for i := range e.tg {
		e.closeInterval(i)
	}

	for k := range e.recent {
		e.closeRecent(k)
	}

	for k := range e.folded {
		e.closeFolded(k)
	}
}
