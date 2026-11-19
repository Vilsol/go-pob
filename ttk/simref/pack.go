package simref

import (
	"math"
	"math/rand/v2"
)

// PackOutcome is when each enemy of a pack died, in the pack's order, and when the last did.
type PackOutcome struct {
	Killed  bool
	Seconds float64
	Deaths  []float64
	Actions int
}

type packFoe struct {
	pool  float64
	dotOn bool
	band  int
	dead  bool
	at    float64
}

// Pack steps a pack of count enemies of fight f's kind: each action hits the first targets living enemies, each with
// its own life band and damage over time; the flasks and the recently conditions are the player's, one for the whole
// pack, a kill turning on the ones a kill does. Seed 0 runs every hit at its expected damage, any other rolls hits per
// target. Ailments, ramps, timed states, phases and other skills are not run.
func Pack(f *Fight, count, targets int, step float64, seed uint64) PackOutcome {
	s := &sim{f: f, step: step}
	if seed != 0 {
		s.rng = rand.New(rand.NewPCG(seed, ^seed)) //nolint:gosec // a seeded simulation must replay
	}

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

	s.lastOn = make([]float64, len(f.Recent))
	for k, r := range f.Recent {
		s.lastOn[k] = math.Inf(-1)
		if f.Warm && r.Warm {
			s.lastOn[k] = 0
		}
	}

	foes := make([]packFoe, count)
	for i := range foes {
		foes[i].pool = f.Pool
		foes[i].band = band(f, f.Pool)
	}

	state := func(fo *packFoe) State {
		up := make([]bool, len(s.flasks))
		for i := range s.flasks {
			up[i] = s.flasks[i].up
		}

		recent := make([]bool, len(s.lastOn))
		for k, t := range s.lastOn {
			recent[k] = s.clockNow < t+4-1e-9
		}

		return f.State(Now{Up: up, Band: fo.band, Recent: recent})
	}

	live := func() []int {
		var out []int

		for i := range foes {
			if !foes[i].dead && len(out) < targets {
				out = append(out, i)
			}
		}

		return out
	}

	out := PackOutcome{Deaths: make([]float64, count)}
	left := count
	die := func(fo *packFoe, at float64) {
		fo.dead, fo.at = true, at
		left--

		for k, r := range f.Recent {
			if r.OnKill && left > 0 {
				s.lastOn[k] = at
			}
		}
	}

	hitAt := s.actionTime(new(state(&foes[0])))
	startAt := math.Inf(1)
	steps := int(math.Ceil(f.Cap / step))

	for k := 1; k <= steps && left > 0; k++ {
		now := float64(k) * step
		s.clockNow = now

		for i := range s.flasks {
			fl := &s.flasks[i]
			if !fl.AlwaysOn && fl.Gain > 0 {
				fl.charges = math.Min(fl.Max, fl.charges+fl.Gain*step)
			}
		}

		for i := range foes {
			fo := &foes[i]
			if fo.dead || !fo.dotOn {
				continue
			}

			fo.pool = math.Min(f.Pool, fo.pool+f.Regen*step) - state(fo).Dot*step
			if fo.pool <= 0 {
				die(fo, now)
			} else {
				fo.band = band(f, fo.pool)
			}
		}

		s.flaskTick(now)

		if now >= startAt {
			hitAt, startAt = startAt+s.actionTime(new(state(&foes[live()[0]]))), math.Inf(1)
		}

		if now < hitAt || left == 0 {
			continue
		}

		at := hitAt
		turn := s.turn
		out.Actions++
		landed, crit := false, false

		for _, i := range live() {
			fo := &foes[i]
			st := state(fo)
			fo.dotOn = true
			s.turn = turn

			hits, culls := s.swing(&st)
			landed, crit = landed || s.landed, crit || s.critLast

			for h, d := range hits {
				fo.pool -= d
				if fo.pool <= 0 || (culls[h] > 0 && fo.pool <= culls[h]*f.Life) {
					die(fo, at)

					break
				}
			}

			if !fo.dead {
				fo.band = band(f, fo.pool)
			}
		}

		s.landed, s.critLast = landed, crit
		s.remember(at)
		s.flaskTick(now)

		if left == 0 {
			break
		}

		if f.Delay > 0 {
			hitAt, startAt = math.Inf(1), at+f.Delay
		} else {
			hitAt = at + s.actionTime(new(state(&foes[live()[0]])))
		}
	}

	out.Killed = left == 0
	out.Seconds = f.Cap

	if out.Killed {
		out.Seconds = 0
	}

	for i, fo := range foes {
		out.Deaths[i] = fo.at
		if fo.dead {
			out.Seconds = math.Max(out.Seconds, fo.at)
		}
	}

	return out
}

// band is the life band at a pool, as lifeBand reads it without guards.
func band(f *Fight, pool float64) int {
	switch {
	case !f.Bands:
		return Normal
	case pool <= f.LowLife*f.Life:
		return LowLife
	case pool < f.Life:
		return Normal
	default:
		return FullLife
	}
}
