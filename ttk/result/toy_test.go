package result

import (
	"fmt"
	"math"
	"math/rand/v2"
)

// The toy below is NOT the engine. It is a constant-damage stepper that fills
// a Result consistently, so fixtures satisfy the validator's identities: fixed
// expected damage per action, misses and crits drawn from a seeded generator,
// optional poison, flask cycle, phase with an immune window, regeneration, cull
// and a pack hit target by target. Its numbers mean nothing about any build.

type toyKind struct {
	label string
	pool  float64
	count int
}

type toySpec struct {
	name, label string
	kind        EncounterKind
	areaLevel   int
	start       StartState
	tags        []string
	skill       string

	action, hit                     float64
	hitChance, critChance, critMult float64
	poisonFraction, poisonSeconds   float64
	flaskUp, flaskDown, flaskLoss   float64
	regen                           float64
	phaseFraction, immuneSeconds    float64
	cullFraction                    float64
	barrier                         float64
	capSeconds                      float64
	sidebarRatio                    float64
	kinds                           []toyKind
	targets                         int
	warmStacks                      bool

	columns, samples int
	seed             uint32
	exact            bool
	spread           SpreadForm
	scale            float64
}

const timeEps = 1e-9

type toyPoison struct{ rate, expRate, end float64 }

type toyEnemy struct {
	kind                    int
	pool, max               float64
	dead                    bool
	deadAt, lethalAt        float64
	poisons                 []toyPoison
	phased                  bool
	immuneUntil             float64
	added, culled, overkill float64
	neverDealt              float64
}

type toyAction struct {
	t                                        float64
	state, targets                           int
	dealt, expected, committed, expCommitted float64
}

type toyDelivery struct {
	t0, t1 float64
	enemy  int
	source string
	damage float64
	expDmg float64
}

type toyPoint struct{ t, poolB, poolA, comB, comA float64 }

type toyStates struct {
	index map[string]int
	list  []VisitedState
}

type toyRun struct {
	s       *toySpec
	rng     *rand.Rand
	reg     *toyStates
	quiet   bool
	enemies []toyEnemy
	t       float64
	n       int

	actions    []toyAction
	deliveries []toyDelivery
	points     []toyPoint
	marks      []HitMark
	stackSteps []Step
	phaseAt    float64
	immuneEnd  float64
	cullAt     float64
	cullCross  float64
	end        float64
	killed     bool
	lethal     float64
	alive      []Step
}

func (s *toySpec) normalHit() float64 {
	return 1 / (s.hitChance * (1 + s.critChance*(s.critMult-1)))
}

func (s *toySpec) steadyStacks() int {
	if s.poisonFraction == 0 {
		return 0
	}

	return int(math.Round(s.poisonSeconds/s.action)) - 1
}

func (s *toySpec) scaleOr1() float64 {
	if s.scale == 0 {
		return 1
	}

	return s.scale
}

func newToyRun(s *toySpec, rng *rand.Rand, reg *toyStates) *toyRun {
	r := &toyRun{s: s, rng: rng, reg: reg}

	for ki, k := range s.kinds {
		for range k.count {
			r.enemies = append(r.enemies, toyEnemy{kind: ki, pool: k.pool, max: k.pool})
		}
	}

	if s.warmStacks && s.poisonFraction > 0 {
		e := s.hit * s.scaleOr1()
		for j := 1; j <= s.steadyStacks(); j++ {
			rate := s.poisonFraction * e / s.poisonSeconds
			r.enemies[0].poisons = append(r.enemies[0].poisons, toyPoison{rate: rate, expRate: rate, end: float64(j) * s.action})
		}
	}

	r.alive = []Step{{TimeSeconds: 0, Value: float64(len(r.enemies))}}

	return r
}

func (r *toyRun) clone() *toyRun {
	c := &toyRun{s: r.s, quiet: true, t: r.t}
	for _, e := range r.enemies {
		e.poisons = append([]toyPoison(nil), e.poisons...)
		c.enemies = append(c.enemies, e)
	}

	return c
}

func (r *toyRun) totals() (float64, float64) {
	pool, pending := 0.0, 0.0
	for _, e := range r.enemies {
		if e.dead {
			continue
		}

		pool += e.pool
		for _, p := range e.poisons {
			pending += p.rate * (p.end - r.t)
		}
	}

	return pool, pending
}

func (r *toyRun) stacks() int {
	n := 0
	for _, p := range r.enemies[0].poisons {
		if p.end > r.t+timeEps {
			n++
		}
	}

	return n
}

func (r *toyRun) flaskOn(t float64) bool {
	s := r.s

	return s.flaskDown == 0 || math.Mod(t, s.flaskUp+s.flaskDown) < s.flaskUp
}

func (r *toyRun) immune(e *toyEnemy) bool { return e.immuneUntil > r.t+timeEps }

func (r *toyRun) state(targets int) int {
	sig := []OwnedValue{}
	if r.s.flaskDown > 0 {
		sig = append(sig, OwnedValue{Owned: "flask", Value: b2f(r.flaskOn(r.t))})
	}

	if r.s.poisonFraction > 0 {
		sig = append(sig, OwnedValue{Owned: "poison", Value: float64(r.stacks())})
	}

	if r.s.phaseFraction > 0 {
		sig = append(sig, OwnedValue{Owned: "immune", Value: b2f(r.immune(&r.enemies[0]))})
	}

	if len(r.enemies) > 1 {
		sig = append(sig, OwnedValue{Owned: "targets", Value: float64(targets)})
	}

	if r.reg == nil {
		return 0
	}

	key := fmt.Sprint(sig)
	if i, ok := r.reg.index[key]; ok {
		return i
	}

	s := r.s
	e := r.expectedHit()
	dps := e * (1 + s.poisonFraction*float64(r.stacks())/math.Max(1, float64(s.steadyStacks()))) / s.action
	if s.phaseFraction > 0 && r.immune(&r.enemies[0]) {
		dps = 0
	}

	r.reg.index[key] = len(r.reg.list)
	r.reg.list = append(r.reg.list, VisitedState{Signature: sig, Calc: CalcSummary{
		HitDamage:          e * s.normalHit(),
		CritChanceFraction: s.critChance,
		HitChanceFraction:  s.hitChance,
		DPS:                dps,
	}})

	return r.reg.index[key]
}

func b2f(b bool) float64 {
	if b {
		return 1
	}

	return 0
}

func (r *toyRun) expectedHit() float64 {
	e := r.s.hit * r.s.scaleOr1()
	if !r.flaskOn(r.t) {
		e *= 1 - r.s.flaskLoss
	}

	return e
}

func (r *toyRun) point(before bool) {
	if r.quiet {
		return
	}

	pool, pending := r.totals()
	if before {
		r.points = append(r.points, toyPoint{t: r.t, poolB: pool, comB: pool - pending})

		return
	}

	p := &r.points[len(r.points)-1]
	p.poolA, p.comA = pool, pool-pending
}

func (r *toyRun) allDead() bool {
	for _, e := range r.enemies {
		if !e.dead {
			return false
		}
	}

	return true
}

// run steps the fight to its end; without actions it only lets committed damage land.
func (r *toyRun) run(actions bool) {
	s := r.s
	r.point(true)

	if s.barrier > 0 && actions {
		r.enemies[0].pool += s.barrier
		r.enemies[0].added += s.barrier
	}

	r.point(false)

	limit := s.capSeconds
	if !actions {
		limit = math.Inf(1)
	}

	for !r.allDead() {
		next := float64(r.n+1) * s.action
		if !actions {
			next = math.Inf(1)
		}

		tn := math.Min(next, limit)
		pending := false

		for i := range r.enemies {
			e := &r.enemies[i]
			if e.dead {
				continue
			}

			dot := 0.0
			for _, p := range e.poisons {
				if p.end > r.t+timeEps {
					pending = true
					tn = math.Min(tn, p.end)
					dot += p.rate
				}
			}

			if r.immune(e) {
				tn = math.Min(tn, e.immuneUntil)
				dot = 0
			}

			net := s.regen - dot
			if net < 0 {
				tn = math.Min(tn, r.t+e.pool/-net)
				if s.phaseFraction > 0 && !e.phased && e.pool > s.phaseFraction*e.max {
					tn = math.Min(tn, r.t+(e.pool-s.phaseFraction*e.max)/-net)
				}
			}

			if net > 0 && e.pool < e.max {
				tn = math.Min(tn, r.t+(e.max-e.pool)/net)
			}
		}

		if !actions && !pending {
			return
		}

		r.advance(tn)

		if r.allDead() {
			break
		}

		if r.t >= limit-timeEps {
			r.point(false)

			break
		}

		if actions && r.t >= next-timeEps {
			r.n++
			r.act()
		}

		r.point(false)
	}

	if r.allDead() {
		r.killed = true
		for _, e := range r.enemies {
			r.end = math.Max(r.end, e.deadAt)
		}

		r.point(false)
	} else {
		r.end = r.t
	}
}

func (r *toyRun) advance(tn float64) {
	s := r.s
	dt := tn - r.t

	for i := range r.enemies {
		e := &r.enemies[i]
		if e.dead {
			continue
		}

		dot, exp := 0.0, 0.0
		for _, p := range e.poisons {
			if p.end > r.t+timeEps {
				dot += p.rate
				exp += p.expRate
			}
		}

		if r.immune(e) {
			e.neverDealt += dot * dt
			dot, exp = 0, 0
		}

		delivered := dot * dt
		net := s.regen - dot

		switch {
		case net > 0 && e.pool >= e.max:
			e.added += delivered
		case net > 0:
			grow := net * dt
			if e.max-e.pool-grow <= timeEps*e.max {
				grow = e.max - e.pool
			}

			e.added += grow + delivered
			e.pool += grow
		default:
			e.added += s.regen * dt
			if e.pool+net*dt <= timeEps*e.max {
				delivered = e.pool + s.regen*dt
				e.pool = 0
			} else {
				e.pool += net * dt
			}
		}

		if s.phaseFraction > 0 && !e.phased && e.pool <= s.phaseFraction*e.max*(1+timeEps) {
			e.phased = true
			e.immuneUntil = tn + s.immuneSeconds
			r.phaseAt, r.immuneEnd = tn, tn+s.immuneSeconds
		}

		if delivered > 0 && !r.quiet {
			r.deliveries = append(r.deliveries, toyDelivery{t0: r.t, t1: tn, enemy: i, source: "Poison", damage: delivered, expDmg: exp * dt})
		}
	}

	r.t = tn

	for i := range r.enemies {
		e := &r.enemies[i]
		if !e.dead && e.pool <= 0 {
			r.kill(i)
		}

		kept := e.poisons[:0]
		for _, p := range e.poisons {
			if p.end > r.t+timeEps {
				kept = append(kept, p)
			}
		}

		e.poisons = kept
	}

	r.stackStep()
	r.point(true)
}

func (r *toyRun) stackStep() {
	if r.quiet || r.s.poisonFraction == 0 {
		return
	}

	now := float64(r.stacks())
	if r.enemies[0].dead {
		now = 0
	}

	if len(r.stackSteps) == 0 || r.stackSteps[len(r.stackSteps)-1].Value != now {
		r.stackSteps = append(r.stackSteps, Step{TimeSeconds: r.t, Value: now})
	}
}

func (r *toyRun) kill(i int) {
	e := &r.enemies[i]
	e.dead, e.deadAt, e.pool = true, r.t, 0

	for _, p := range e.poisons {
		e.neverDealt += p.rate * (p.end - r.t)
	}

	e.poisons = nil

	if !r.quiet {
		alive := 0
		for _, o := range r.enemies {
			if !o.dead {
				alive++
			}
		}

		r.alive = append(r.alive, Step{TimeSeconds: r.t, Value: float64(alive)})
	}
}

func (r *toyRun) act() {
	s := r.s

	var hits []int
	for i := range r.enemies {
		if !r.enemies[i].dead && len(hits) < s.targets {
			hits = append(hits, i)
		}
	}

	a := toyAction{t: r.t, targets: len(hits)}
	if !r.quiet {
		a.state = r.state(len(hits))
	}

	e := r.expectedHit()
	n := e * s.normalHit()

	for _, i := range hits {
		en := &r.enemies[i]
		dealt, kind := e, HitNormal

		if r.rng != nil {
			switch u, v := r.rng.Float64(), r.rng.Float64(); {
			case u >= s.hitChance:
				dealt, kind = 0, HitMiss
			case v < s.critChance:
				dealt, kind = n*s.critMult, HitCrit
			default:
				dealt = n
			}
		}

		exp := e
		if r.immune(en) {
			dealt, exp = 0, 0
		}

		a.expected += exp
		a.expCommitted += exp * (1 + s.poisonFraction)
		a.dealt += dealt
		a.committed += dealt * (1 + s.poisonFraction)

		if dealt > 0 && !r.quiet {
			r.deliveries = append(r.deliveries, toyDelivery{t0: r.t, t1: r.t, enemy: i, source: s.skill + " hit", damage: dealt, expDmg: exp})
		}

		if dealt >= en.pool {
			en.overkill += dealt - en.pool
			en.pool = 0
		} else {
			en.pool -= dealt
		}

		if s.poisonFraction > 0 && dealt > 0 {
			en.poisons = append(en.poisons, toyPoison{
				rate:    s.poisonFraction * dealt / s.poisonSeconds,
				expRate: s.poisonFraction * exp / s.poisonSeconds,
				end:     r.t + s.poisonSeconds,
			})
		}

		if s.cullFraction > 0 && en.pool > 0 && en.pool <= s.cullFraction*en.max {
			en.culled += en.pool
			en.pool = 0
			r.cullAt = r.t
		}

		if s.cullFraction > 0 && r.cullCross == 0 && en.pool <= s.cullFraction*en.max {
			r.cullCross = r.t
		}

		if s.phaseFraction > 0 && !en.phased && en.pool > 0 && en.pool <= s.phaseFraction*en.max {
			en.phased = true
			en.immuneUntil = r.t + s.immuneSeconds
			r.phaseAt, r.immuneEnd = r.t, r.t+s.immuneSeconds
		}

		if en.pool <= 0 {
			r.kill(i)
		}

		if !r.quiet {
			pool, _ := r.totals()
			r.marks = append(r.marks, HitMark{TimeSeconds: r.t, Ordinal: r.n, Enemy: i, Kind: kind, Damage: dealt, PoolDamage: pool})
		}
	}

	r.stackStep()

	if r.quiet {
		return
	}

	r.actions = append(r.actions, a)

	if r.lethal == 0 {
		probe := r.clone()
		probe.run(false)

		if probe.allDead() {
			r.lethal = r.t
		}
	}

	for i := range r.enemies {
		en := &r.enemies[i]
		if en.lethalAt == 0 && (en.dead || r.lethal > 0 && len(r.enemies) == 1) {
			en.lethalAt = r.t
		}
	}
}
