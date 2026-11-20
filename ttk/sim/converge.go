package sim

import "math"

// unlimitedPool stands for a target that never dies inside the cap.
const unlimitedPool = 1e300

// rates are a long run's damage rates in one held state.
type rates struct {
	hits, total float64
	// ail is each instanced ailment's rate; others each rotation skill's besides the main one, in total.
	ail    [ailmentKinds]float64
	others []float64
	// casts is the share of the main skill's window each brand's casts took; t0 and t1 bound that window.
	casts  []float64
	t0, t1 float64
	o      *Outputs
}

// longRun holds state s for the whole fight against an unlimited pool and measures the timeline's
// damage rate between a hit once the longest ailment has had its duration to build up, so instances are
// at their steady count, and the last hit that completes a full cycle of hands.
func longRun(sc Scenario, lookup Lookup, s State, seconds float64) (rates, error) {
	sc.Rotation = false

	return measure(sc, lookup, s, seconds)
}

// rotationRun is longRun with the rotation scheduled: each other skill's rate is its damage between its first
// and last use over that time, after the first.
func rotationRun(sc Scenario, lookup Lookup, s State, seconds float64) (rates, error) {
	sc.Rotation = true

	return measure(sc, lookup, s, seconds)
}

func measure(sc Scenario, lookup Lookup, s State, seconds float64) (rates, error) {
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

	var mains []hitRec

	others := make([][]hitRec, len(o.Skills))

	for _, h := range tr.hits {
		if h.skill == 0 {
			mains = append(mains, h)
		} else {
			others[h.skill-1] = append(others[h.skill-1], h)
		}
	}

	r := rates{o: o, others: make([]float64, len(o.Skills)), casts: make([]float64, len(o.Skills))}

	for k, hs := range others {
		if o.Skills[k].Role == RoleBrand {
			r.others[k] = brandRate(hs)

			continue
		}

		if len(hs) > 1 {
			d := 0.0
			for _, h := range hs[1:] {
				d += h.damage
			}

			r.others[k] = d / (hs[len(hs)-1].t - hs[0].t)
		}
	}

	tr.hits = mains
	main, err := mainRates(tr, o, ramp)

	// A cooldown skill's uses, or else a brand's casts, bound whole periods of a priority schedule: the main skill is
	// measured between them.
	bound := false

	for k, hs := range others {
		if o.Skills[k].Role == RoleCooldown && len(hs) > 2 && err == nil {
			main, bound = window(tr, o, hs[1].t, hs[len(hs)-1].t), true

			break
		}
	}

	if casts := brandCasts(tr); !bound && len(casts) > 2 && err == nil {
		main = window(tr, o, casts[1].end, casts[len(casts)-1].end)
	}

	for _, c := range tr.casts {
		if lo, hi := math.Max(c.start, main.t0), math.Min(c.end, main.t1); hi > lo && main.t1 > main.t0 {
			r.casts[c.skill] += (hi - lo) / (main.t1 - main.t0)
		}
	}

	r.hits, r.total, r.ail, r.t0, r.t1 = main.hits, main.total, main.ail, main.t0, main.t1

	for _, v := range r.others {
		r.total += v
	}

	return r, err
}

func mainRates(tr *Trace, o *Outputs, ramp float64) (rates, error) {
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

	return rates{hits: hits / (t1 - t0), total: (hits + dot) / (t1 - t0), ail: ail, o: o, t0: t0, t1: t1}, nil
}

// brandRate is a brand's rate over its activations: each copy's damage between its first and last activation,
// after the first, summed over the copies.
func brandRate(hs []hitRec) float64 {
	var byUnit [][]hitRec

	for _, h := range hs {
		for len(byUnit) <= h.unit {
			byUnit = append(byUnit, nil)
		}

		byUnit[h.unit] = append(byUnit[h.unit], h)
	}

	rate := 0.0

	for _, us := range byUnit {
		if len(us) < 2 {
			continue
		}

		d := 0.0
		for _, h := range us[1:] {
			d += h.damage
		}

		rate += d / (us[len(us)-1].t - us[0].t)
	}

	return rate
}

// brandCasts are the casts of the copy of a brand recast most often in the trace: its refreshes repeat the schedule.
func brandCasts(tr *Trace) []brandCast {
	type copyOf struct{ skill, unit int }

	by := map[copyOf][]brandCast{}

	var most copyOf

	for _, c := range tr.casts {
		k := copyOf{c.skill, c.unit}
		by[k] = append(by[k], c)

		if len(by[k]) > len(by[most]) {
			most = k
		}
	}

	return by[most]
}

// window is the trace's main skill and damage over time between t0 and t1, hits counted when t0 < t <= t1.
func window(tr *Trace, o *Outputs, t0, t1 float64) rates {
	hits, dot := 0.0, 0.0

	var ail [ailmentKinds]float64

	for _, h := range tr.hits {
		if h.t > t0 && h.t <= t1 {
			hits += h.damage
		}
	}

	for _, sg := range tr.segments {
		if lo, hi := math.Max(sg.t0, t0), math.Min(sg.t1, t1); hi > lo {
			f := (hi - lo) / (sg.t1 - sg.t0)
			dot += sg.dotDamage * f

			for k := range ail {
				ail[k] += sg.ail[k] * f / (t1 - t0)
			}
		}
	}

	return rates{hits: hits / (t1 - t0), total: (hits + dot) / (t1 - t0), ail: ail, o: o, t0: t0, t1: t1}
}
