// Package simref is a small, slow reference for the time-to-kill timeline: it steps a fixed clock instead
// of jumping between events, and shares no code with the engine it checks.
package simref

import (
	"math"
	"math/rand/v2"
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
}

// State is what the skill does while the flasks are as given.
type State struct {
	Hands []Hand
	// Simultaneous hands all swing each action, which takes SimultaneousAction seconds.
	Simultaneous       bool
	SimultaneousAction float64
	Dot                float64
	// Cull kills a hit target at this fraction of its maximum life.
	Cull float64
	// ChargeOnCrit is the chance a crit gives every flask a charge.
	ChargeOnCrit float64
}

// Flask is an owned on-or-off state with charges.
type Flask struct {
	Duration, Used, Max, Gain, GainMod, NotConsume float64
	AlwaysOn                                       bool
}

// Fight is one encounter. State maps the flasks that are up to what the skill does.
type Fight struct {
	Pool, Life, Cap, Delay, Reaction float64
	Warm                             bool
	Flasks                           []Flask
	State                            func(up []bool) State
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

func (s *sim) up() []bool {
	out := make([]bool, len(s.flasks))
	for i := range s.flasks {
		out[i] = s.flasks[i].up
	}

	return out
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

func (s *sim) hitDamage(h *Hand, crit bool) float64 {
	scale := 1.0
	if blend := h.CritChance*h.Crit + (1-h.CritChance)*h.NonCrit; blend > 0 {
		scale = h.AverageHit / blend
	}

	if len(h.Rolls) == 0 {
		if crit && h.Crit > 0 {
			return h.Crit * scale
		}

		if !crit && h.NonCrit > 0 {
			return h.NonCrit * scale
		}

		return h.AverageHit
	}

	total := 0.0

	for _, r := range h.Rolls {
		avg := r.HitAverage
		if crit {
			avg = r.CritAverage
		}

		mid := (r.Min + r.Max) / 2
		if mid <= 0 {
			total += avg

			continue
		}

		total += avg * (r.Min + s.roll()*(r.Max-r.Min)) / mid
	}

	return total * scale
}

// swing returns one action's damage, rolled hit by hit, landing on the pool in order.
func (s *sim) swing(st *State) []float64 {
	var hands []*Hand

	if st.Simultaneous {
		for i := range st.Hands {
			hands = append(hands, &st.Hands[i])
		}
	} else {
		hands = []*Hand{&st.Hands[s.turn%len(st.Hands)]}
	}

	s.turn++

	if s.rng == nil {
		sum := 0.0
		for _, h := range hands {
			sum += h.AverageHit * h.HitChance * h.HitsPerAction
			s.critCharges(h.HitsPerAction * h.HitChance * h.CritChance * st.ChargeOnCrit)
		}

		return []float64{sum}
	}

	var out []float64

	for _, h := range hands {
		n := int(math.Floor(h.HitsPerAction))
		if s.roll() < h.HitsPerAction-float64(n) {
			n++
		}

		for range n {
			if s.roll() >= h.HitChance {
				out = append(out, 0)

				continue
			}

			crit := s.roll() < h.CritChance
			out = append(out, s.hitDamage(h, crit))

			if crit && s.roll() < st.ChargeOnCrit {
				s.critCharges(1)
			}
		}
	}

	return out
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

	st := f.State(s.up())
	hasHands := len(st.Hands) > 0
	s.dotOn = !hasHands
	hitAt := math.Inf(1)
	startAt := math.Inf(1)

	if hasHands {
		hitAt = s.actionTime(&st)
	}

	steps := int(math.Ceil(f.Cap / s.step))

	for k := 1; k <= steps; k++ {
		now := float64(k) * s.step

		for i := range s.flasks {
			fl := &s.flasks[i]
			if !fl.AlwaysOn && fl.Gain > 0 {
				fl.charges = math.Min(fl.Max, fl.charges+fl.Gain*s.step)
			}
		}

		// Damage over time in the state of the step that just passed.
		if s.dotOn && st.Dot > 0 {
			s.pool -= st.Dot * s.step
			if s.pool <= 0 {
				return Outcome{Killed: true, Seconds: now, Actions: s.actions}
			}
		}

		s.flaskTick(now)
		st = f.State(s.up())

		// Actions keep their own schedule so a late tick does not push the next one.
		if now >= startAt {
			at := startAt
			startAt = math.Inf(1)
			hitAt = at + s.actionTime(&st)
		}

		if now >= hitAt {
			at := hitAt
			s.actions++
			s.dotOn = true

			for _, d := range s.swing(&st) {
				s.pool -= d
				if s.pool <= 0 || (st.Cull > 0 && s.pool <= st.Cull*f.Life) {
					return Outcome{Killed: true, Seconds: at, Actions: s.actions}
				}
			}

			s.flaskTick(now)
			st = f.State(s.up())

			if f.Delay > 0 {
				hitAt = math.Inf(1)
				startAt = at + f.Delay
			} else {
				hitAt = at + s.actionTime(&st)
			}
		}
	}

	return Outcome{Seconds: f.Cap, Actions: s.actions}
}
