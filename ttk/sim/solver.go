package sim

import (
	"fmt"
	"math"
)

// Uptime is a toggle's long-run share of time on: charges spent per second cannot exceed charges
// gained, and each press waits out the reaction time.
func Uptime(t *Toggle, critChargesPerSecond, reaction float64) float64 {
	if t.AlwaysOn() {
		return 1
	}

	used := t.ChargesUsed * (1 - t.NotConsumeFraction)
	gain := t.GainPerSecond + critChargesPerSecond*t.GainMod
	cycle := t.DurationSeconds + reaction

	if gain <= 0 {
		return 0
	}

	return t.DurationSeconds / math.Max(cycle, used/gain)
}

// bankSeconds is the extra time on that a warm start's spare charges buy before the long-run share takes over.
func bankSeconds(t *Toggle, warm bool) float64 {
	used := t.ChargesUsed * (1 - t.NotConsumeFraction)
	if !warm || t.AlwaysOn() || used <= 0 {
		return 0
	}

	return t.DurationSeconds * math.Max(0, t.ChargesMax-t.ChargesUsed) / used
}

// ConstantRate is the cross-check of section 3.3 of the design: the pool above cull over a constant rate. Each
// toggle is up for its long-run share plus a warm start's spare charges, independently of the others.
func ConstantRate(sc *Scenario, lookup Lookup) (float64, error) {
	cfg, err := lookup.Outputs(sc.ConfigState())
	if err != nil {
		return 0, fmt.Errorf("config state: %w", err)
	}

	crits := 0.0
	for _, h := range cfg.Hands {
		crits += h.HitsPerAction * h.HitChanceFraction * h.CritChanceFraction * cfg.FlaskChargeOnCritFraction
	}

	if len(cfg.Hands) > 0 {
		crits /= turnsSeconds(cfg, sc.ActionDelaySeconds)
		if !cfg.SimultaneousHands {
			crits /= float64(len(cfg.Hands))
		}
	}

	steady := make([]float64, len(sc.Toggles))
	for i := range sc.Toggles {
		steady[i] = Uptime(&sc.Toggles[i], crits, sc.ReactionSeconds)
		if sc.HoldMask.On(i) {
			steady[i] = 0
			if sc.HoldValue.On(i) {
				steady[i] = 1
			}
		}
	}

	pool := sc.PoolDamage - cfg.CullFraction*sc.LifeDamage
	seconds := 0.0

	// The fight's length sets how much of it a warm start's spare charges cover: iterate to a fixed point.
	for range 50 {
		up := make([]float64, len(steady))
		for i := range steady {
			up[i] = steady[i]
			if seconds > 0 && !sc.HoldMask.On(i) {
				up[i] = math.Min(1, steady[i]+bankSeconds(&sc.Toggles[i], sc.Warm)/seconds)
			}
		}

		rate, err := mixedRate(sc, lookup, up)
		if err != nil {
			return 0, err
		}

		seconds = pool / rate
	}

	return seconds, nil
}

func mixedRate(sc *Scenario, lookup Lookup, up []float64) (float64, error) {
	rate := 0.0

	for s := range State(1) << len(sc.Toggles) {
		w := 1.0

		for i := range sc.Toggles {
			if s.On(i) {
				w *= up[i]
			} else {
				w *= 1 - up[i]
			}
		}

		if w == 0 {
			continue
		}

		o, err := lookup.Outputs(s)
		if err != nil {
			return 0, fmt.Errorf("state %b: %w", s, err)
		}

		r := o.RestDPS
		if len(o.Hands) > 0 {
			hits := 0.0
			for _, h := range o.Hands {
				hits += h.ExpectedActionDamage()
			}

			if !o.SimultaneousHands {
				hits /= float64(len(o.Hands))
			}

			r += hits / turnsSeconds(o, sc.ActionDelaySeconds)
		}

		rate += w * r
	}

	if rate <= 0 {
		return 0, fmt.Errorf("constant rate: %w", ErrNoDamage)
	}

	return rate, nil
}

// turnsSeconds is the mean time between actions over a cycle of hands.
func turnsSeconds(o *Outputs, delay float64) float64 {
	if o.SimultaneousHands {
		return o.ActionSeconds(0) + delay
	}

	sum := 0.0
	for _, h := range o.Hands {
		sum += h.ActionSeconds + delay
	}

	return sum / float64(len(o.Hands))
}
