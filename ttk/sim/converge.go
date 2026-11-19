package sim

import "math"

// unlimitedPool stands for a target that never dies inside the cap.
const unlimitedPool = 1e300

// rates are a long run's damage rates in one held state.
type rates struct {
	hits, total float64
	// ail is each instanced ailment's rate.
	ail [ailmentKinds]float64
	o   *Outputs
}

// longRun holds state s for the whole fight against an unlimited pool and measures the timeline's
// damage rate between a hit once the longest ailment has had its duration to build up, so instances are
// at their steady count, and the last hit that completes a full cycle of hands.
func longRun(sc Scenario, lookup Lookup, s State, seconds float64) (rates, error) {
	o, err := lookup.Outputs(s)
	if err != nil {
		return rates{}, err
	}

	ramp := 0.0
	for _, a := range o.Ailments {
		ramp = math.Max(ramp, a.DurationSeconds)
	}

	sc.PoolDamage, sc.LifeDamage, sc.CapSeconds = unlimitedPool, unlimitedPool, seconds+ramp
	sc.HoldMask, sc.HoldValue = sc.HoldEverything(), s

	tr, err := Run(&sc, lookup, Expected, 0)
	if err != nil {
		return rates{}, err
	}

	if len(tr.hits) == 0 {
		dot := 0.0
		for _, sg := range tr.segments {
			dot += sg.dotDamage
		}

		return rates{total: dot / tr.EndSeconds, o: o}, nil
	}

	cycle := len(o.Hands)
	if o.SimultaneousHands {
		cycle = 1
	}

	// Actions, not hit records: an action of simultaneous hands writes one record per hit.
	var firsts []int

	for i, h := range tr.hits {
		if (i == 0 || h.action != tr.hits[i-1].action) && h.t >= tr.hits[0].t+ramp {
			firsts = append(firsts, i)
		}
	}

	lastAction := (len(firsts) - 1) / cycle * cycle
	last := len(tr.hits) - 1

	if lastAction+1 < len(firsts) {
		last = firsts[lastAction+1] - 1
	}

	t0, t1 := tr.hits[firsts[0]].t, tr.hits[last].t

	hits := 0.0
	for _, h := range tr.hits[firsts[min(1, len(firsts)-1)] : last+1] {
		hits += h.damage
	}

	dot := 0.0

	var ail [ailmentKinds]float64

	for _, sg := range tr.segments {
		lo, hi := math.Max(sg.t0, t0), math.Min(sg.t1, t1)
		if hi > lo {
			f := (hi - lo) / (sg.t1 - sg.t0)
			dot += sg.dotDamage * f

			for k := range ail {
				ail[k] += sg.ail[k] * f / (t1 - t0)
			}
		}
	}

	return rates{hits: hits / (t1 - t0), total: (hits + dot) / (t1 - t0), ail: ail, o: o}, nil
}
