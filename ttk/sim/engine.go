package sim

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"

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
	// LowLifeFraction is where the low-life band starts, drawn as a level; 0 draws none.
	LowLifeFraction float64
	// HoldMask toggles are held at HoldValue for the whole fight instead of being simulated.
	HoldMask  State
	HoldValue State
}

// ConfigState is the state Config asserts: every toggle on.
func (s *Scenario) ConfigState() State {
	return State(1)<<len(s.Toggles) - 1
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

// share is one state's part of a moment: its weight, and the damage dealt in it.
type share struct {
	state int
	w     float64
	dmg   float64
}

type segment struct {
	t0, t1    float64
	delay     bool
	dotDamage float64
	pool0     float64
	mix       []share
}

type hitRec struct {
	t        float64
	hand     int
	kind     result.HitKind
	damage   float64
	expected float64
	pool     float64
	action   int
	mix      []share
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

type engine struct {
	sc     *Scenario
	lookup Lookup
	mode   Mode
	rng    *rand.Rand
	light  bool

	tr    *Trace
	index map[State]int
	tg    []toggleRun
	t     float64
	pool  float64
	dotOn bool
	hand  int
}

const eps = 1e-12

// Run plays one fight. A sampled run is reproducible from its seed.
func Run(sc *Scenario, lookup Lookup, mode Mode, seed uint32) (*Trace, error) {
	return run(sc, lookup, mode, seed, false)
}

func run(sc *Scenario, lookup Lookup, mode Mode, seed uint32, light bool) (*Trace, error) {
	e := &engine{
		sc: sc, lookup: lookup, mode: mode, light: light,
		tr:    &Trace{Mode: mode, Seed: seed, PoolDamage: sc.PoolDamage},
		index: map[State]int{},
		pool:  sc.PoolDamage,
	}
	if mode == Sampled {
		e.rng = rand.New(rand.NewPCG(uint64(seed), uint64(seed)^0x9e3779b97f4a7c15)) //nolint:gosec // a seeded simulation must replay
	}

	if err := e.loop(); err != nil {
		return nil, err
	}

	return e.tr, nil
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
	var (
		base      State
		uncertain []int
	)

	ps := make([]float64, len(e.tg))

	for i := range e.tg {
		ps[i] = e.tg[i].pOn()

		switch {
		case ps[i] >= 1-1e-12:
			base = base.With(i, true)
		case ps[i] > 1e-12:
			uncertain = append(uncertain, i)
		}
	}

	if len(uncertain) > MaxUncertain {
		sort.SliceStable(uncertain, func(a, b int) bool { return math.Abs(ps[uncertain[a]]-0.5) < math.Abs(ps[uncertain[b]]-0.5) })

		for _, i := range uncertain[MaxUncertain:] {
			if ps[i] >= 0.5 {
				base = base.With(i, true)
			}
		}

		uncertain = uncertain[:MaxUncertain]
	}

	if len(uncertain) > 0 {
		e.tr.Blended = true
	}

	m := &moment{}

	for combo := range 1 << len(uncertain) {
		s, w := base, 1.0

		for k, i := range uncertain {
			if combo&(1<<k) != 0 {
				s = s.With(i, true)
				w *= ps[i]
			} else {
				w *= 1 - ps[i]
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

// advance moves the clock to t, dealing damage over time; it reports a death on the way.
func (e *engine) advance(t float64, m *moment, delay bool) bool {
	dt := t - e.t
	if dt <= 0 {
		return false
	}

	rate := 0.0
	if e.dotOn {
		rate = m.sum(func(o *Outputs) float64 { return o.RestDPS })
	}

	end := t
	died := false

	if rate > 0 && e.pool-rate*dt <= 0 {
		end = e.t + e.pool/rate
		died = true
	}

	dmg := rate * (end - e.t)
	if died {
		dmg = e.pool
	}

	if !e.light {
		mix := make([]share, len(m.mix))
		for i, s := range m.mix {
			mix[i] = share{state: s.state, w: s.w}
			if rate > 0 {
				mix[i].dmg = dmg * s.w * m.outs[i].RestDPS / rate
			}
		}

		e.tr.segments = append(e.tr.segments, segment{t0: e.t, t1: end, delay: delay, dotDamage: dmg, pool0: e.pool, mix: mix})
	}

	e.gain(end - e.t)
	e.pool -= dmg
	e.t = end

	if died {
		e.pool = 0
	}

	return died
}

func (e *engine) roll(h *Hand, crit bool) float64 {
	ratio := 1.0
	if blend := h.CritChanceFraction*h.CritDamage + (1-h.CritChanceFraction)*h.NonCritDamage; blend > 0 {
		ratio = h.AverageHitDamage / blend
	}

	if len(h.Types) == 0 {
		switch {
		case crit && h.CritDamage > 0:
			return h.CritDamage * ratio
		case !crit && h.NonCritDamage > 0:
			return h.NonCritDamage * ratio
		default:
			return h.AverageHitDamage
		}
	}

	d := 0.0

	for _, ty := range h.Types {
		avg := ty.HitAverageDamage
		if crit {
			avg = ty.CritAverageDamage
		}

		mid := (ty.MinDamage + ty.MaxDamage) / 2
		if mid <= 0 {
			d += avg

			continue
		}

		d += avg * (ty.MinDamage + e.rng.Float64()*(ty.MaxDamage-ty.MinDamage)) / mid
	}

	return d * ratio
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
			hits = append(hits, oneHit{result.HitCrit, e.roll(h, true), hi})
			e.tr.Hits++

			if e.chance(o.FlaskChargeOnCritFraction) {
				e.gainCrit(1)
			}
		default:
			hits = append(hits, oneHit{result.HitNormal, e.roll(h, false), hi})
			e.tr.Hits++
		}
	}

	return hits
}

// hit lands one action; it reports a death.
func (e *engine) hit(m *moment, action int) bool {
	turn := e.hand
	o := m.first()
	hands := o.actionHands(turn)
	expected := m.sum(func(o *Outputs) float64 { return o.ExpectedTurnDamage(turn) })
	e.hand++
	e.tr.Actions++

	var hits []oneHit

	if e.mode == Expected {
		hits = []oneHit{{result.HitNormal, expected, hands[0]}}
		e.tr.Hits++
		e.gainCrit(m.sum(func(o *Outputs) float64 { return o.critCharges(turn) }))
	} else {
		for _, hi := range hands {
			hits = e.swing(o, hi, hits)
		}

		if len(hits) == 0 {
			hits = append(hits, oneHit{result.HitMiss, 0, hands[0]})
		}
	}

	e.dotOn = true
	dead := false
	cull := m.sum(func(o *Outputs) float64 { return o.CullFraction })

	for k, one := range hits {
		if dead {
			break
		}

		exp := 0.0
		if k == 0 {
			exp = expected
		}

		e.pool -= one.dmg
		if e.pool <= 0 {
			e.tr.Overkill = -e.pool
			e.pool = 0
			dead = true
		} else if cull > 0 && e.pool <= cull*e.sc.LifeDamage {
			e.tr.Culled = e.pool
			e.tr.CullSeconds = e.t
			e.pool = 0
			dead = true
		}

		if !e.light {
			mix := make([]share, len(m.mix))
			for i, s := range m.mix {
				mix[i] = share{state: s.state, w: s.w, dmg: one.dmg * s.w}
				if e.mode == Expected && expected > 0 {
					mix[i].dmg = one.dmg * s.w * m.outs[i].ExpectedTurnDamage(turn) / expected
				}
			}

			e.tr.hits = append(e.tr.hits, hitRec{t: e.t, hand: one.hand, kind: one.kind, damage: one.dmg, expected: exp, pool: e.pool, action: action, mix: mix})
		}
	}

	return dead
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

	// The next hit lands one action time after its action starts; delay is the wait before an action starts.
	nextHit := math.Inf(1)
	actionStart := 0.0
	inDelay := false

	if hasHands {
		nextHit = e.actionSeconds(m)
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

		if e.advance(next, m, inDelay) {
			e.tr.Killed = true

			break
		}

		e.t = next

		if e.t >= e.sc.CapSeconds-eps {
			break
		}

		if inDelay && e.t >= actionStart-eps {
			inDelay = false
			e.settle()

			if m, err = e.moment(); err != nil {
				return err
			}

			nextHit = e.t + e.actionSeconds(m)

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

			if e.hit(m, e.tr.Actions) {
				e.tr.Killed = true

				break
			}

			if e.sc.ActionDelaySeconds > 0 {
				inDelay = true
				actionStart = e.t + e.sc.ActionDelaySeconds
			} else {
				nextHit = e.t + e.actionSeconds(m)
			}

			continue
		}

		e.settle()
	}

	e.finish(firstDot)

	return nil
}

func (e *engine) finish(firstDot float64) {
	tr := e.tr
	tr.EndSeconds = e.t
	tr.EndPool = e.pool

	if !tr.Killed {
		tr.EndSeconds = e.sc.CapSeconds
		e.t = tr.EndSeconds
	}

	tr.FirstDotSeconds = math.Max(0, firstDot)

	for i := range e.tg {
		e.closeInterval(i)
	}
}
