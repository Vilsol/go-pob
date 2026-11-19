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

	floor := cfg.CullFraction * sc.LifeDamage
	parts := []struct {
		band   Band
		amount float64
	}{{sc.ConfigBand, sc.PoolDamage - floor}}

	// Owned bands: the pool above maximum life is taken on full life, the rest down to low life on neither.
	if sc.Bands {
		low := sc.LowLifeFraction * sc.LifeDamage
		parts = parts[:0]

		for _, p := range []struct {
			band   Band
			hi, lo float64
		}{{BandFull, sc.PoolDamage, sc.LifeDamage}, {BandNormal, sc.LifeDamage, low}, {BandLow, low, floor}} {
			if sc.HoldMask.Band() != 0 {
				p.band = sc.HoldValue.Band()
			}

			if amount := math.Min(p.hi, sc.PoolDamage) - math.Max(p.lo, floor); amount > 0 {
				parts = append(parts, struct {
					band   Band
					amount float64
				}{p.band, amount})
			}
		}
	}

	seconds := 0.0

	// The fight's length sets how much of it a warm start's spare charges cover: iterate to a fixed point.
	for range 50 {
		up := make([]float64, len(steady), len(steady)+len(sc.Timed))
		for i := range steady {
			up[i] = steady[i]
			if seconds > 0 && !sc.HoldMask.On(i) {
				up[i] = math.Min(1, steady[i]+bankSeconds(&sc.Toggles[i], sc.Warm)/seconds)
			}
		}

		next, rate := 0.0, 0.0
		up = append(up, timedUp(sc, cfg.DPS())...)
		regen := sc.RegenPerSecond

		for k, tm := range sc.Timed {
			regen += up[len(sc.Toggles)+k] * tm.RegenPerSecond
		}

		rates := make([]float64, len(parts))
		poolSeconds := 0.0

		for i, p := range parts {
			r, err := mixedRate(sc, lookup, up, p.band)
			if err != nil {
				return 0, err
			}

			rates[i] = r
			next += p.amount / (r - regen)
			poolSeconds += p.amount / (r - regen)
			rate = r
		}

		// Guards: the first is part of the pool, and one comes back each time it breaks and returns. Each is
		// taken in each life band for that band's share of the fight.
		for _, tm := range sc.Timed {
			if tm.Guard && poolSeconds > 0 {
				next += guardSeconds(tm, parts, rates, regen, poolSeconds)
			}
		}

		// Each phase's immune window, and what the enemy recovers in it.
		for i, p := range sc.Phases {
			if i < len(sc.Phases)-1 {
				next += p.ImmuneSeconds * (1 + sc.RegenPerSecond/(rate-sc.RegenPerSecond))
			}
		}

		// Instanced ailments start from none: each loses half its duration at its steady rate.
		for _, a := range cfg.Ailments {
			next += a.SteadyDPS * a.DurationSeconds / 2 / rate
		}

		// A cold stack ramp spends one count's worth of landed hits at each count below Config's.
		ramp, err := rampSeconds(sc, lookup, up, rate)
		if err != nil {
			return 0, err
		}

		next += ramp

		seconds = next
	}

	return seconds, nil
}

// guardSeconds is what a returning guard adds to a fight whose life takes drain seconds with no guard up. Life can
// only fall while the guard is down, and the guard is down for ReturnSeconds each time it breaks, so the guards
// taken are a whole count: one, and one more for every down window the fight outlasts. While a guard holds, the
// enemy recovers, and that life too is drained once it breaks.
func guardSeconds(tm Timed, parts []struct {
	band   Band
	amount float64
}, rates []float64, regen, drain float64,
) float64 {
	per, up := 0.0, 0.0

	for i, p := range parts {
		w := p.amount / (rates[i] - regen) / drain
		per += tm.GuardDamage * w / (rates[i] - regen)
		up += tm.GuardDamage * w / rates[i]
	}

	if tm.ReturnSeconds <= 0 {
		return math.Inf(1)
	}

	guards := 1.0
	for drain+guards*(per-up) > guards*tm.ReturnSeconds {
		guards++
	}

	return guards * per
}

// rampSeconds is the time cold stack ramps lose against Config's counts: at each count below Config's, the
// rate it misses over the time the landed hits take to add one.
func rampSeconds(sc *Scenario, lookup Lookup, up []float64, rate float64) (float64, error) {
	if sc.Warm {
		return 0, nil
	}

	cfg, err := lookup.Outputs(sc.ConfigState())
	if err != nil || len(cfg.Hands) == 0 {
		return 0, err
	}

	landed := 0.0
	for _, h := range cfg.Hands {
		landed += h.HitsPerAction * h.HitChanceFraction
	}

	if !cfg.SimultaneousHands {
		landed /= float64(len(cfg.Hands))
	}

	perSecond := landed / turnsSeconds(cfg, sc.ActionDelaySeconds)
	lost := 0.0

	for k, r := range sc.Stacks {
		if sc.HoldMask.Stack(k) != 0 {
			continue
		}

		full, err := mixedRateAt(sc, lookup, up, sc.ConfigBand, k, r.Config)
		if err != nil {
			return 0, err
		}

		for n := range r.Config {
			at, err := mixedRateAt(sc, lookup, up, sc.ConfigBand, k, n)
			if err != nil {
				return 0, err
			}

			lost += (full - at) / (perSecond * r.PerLanded)
		}
	}

	return lost / rate, nil
}

// timedUp is each timed state's long-run share of time on: a cycle's active share, a guard's share of the time
// it takes to break against its time away.
func timedUp(sc *Scenario, rate float64) []float64 {
	out := make([]float64, len(sc.Timed))

	for k, tm := range sc.Timed {
		switch {
		case sc.HoldMask.Timed(k):
			out[k] = boolFrac(sc.HoldValue.Timed(k))
		case tm.Guard:
			broken := tm.GuardDamage / rate
			out[k] = broken / (broken + tm.ReturnSeconds)
		case tm.PeriodSeconds > 0:
			out[k] = math.Min(1, tm.ActiveSeconds/tm.PeriodSeconds)
		default:
			out[k] = 1
		}
	}

	return out
}

func mixedRate(sc *Scenario, lookup Lookup, up []float64, band Band) (float64, error) {
	return mixedRateAt(sc, lookup, up, band, -1, 0)
}

// mixedRateAt is the uptime-weighted rate with stack ramp k at count n (k -1 keeps every ramp at Config's).
func mixedRateAt(sc *Scenario, lookup Lookup, up []float64, band Band, k, n int) (float64, error) {
	rate := 0.0

	nt := len(sc.Toggles)

	for t := range State(1) << (nt + len(sc.Timed)) {
		s := (t & (State(1)<<nt - 1)).WithBand(band)
		for j := range sc.Timed {
			s = s.WithTimed(j, t.On(nt+j))
		}

		// A recently condition is on in the long run while hits land; a kill, which ends the fight, never turns one on.
		for j, r := range sc.Recent {
			s = s.WithRecent(j, (!sc.HoldMask.Recent(j) && !r.OnKill) || (sc.HoldMask.Recent(j) && sc.HoldValue.Recent(j)))
		}

		// A folded effect averages over its uptime in the long run, as the calc does.
		for j := range sc.Folded {
			s = s.WithFolded(j, FoldedAveraged)
			if sc.HoldMask.Folded(j) != 0 {
				s = s.WithFolded(j, sc.HoldValue.Folded(j))
			}
		}

		for j, r := range sc.Stacks {
			s = s.WithStack(j, r.Config)
			if sc.HoldMask.Stack(j) != 0 {
				s = s.WithStack(j, sc.HoldValue.Stack(j))
			}
		}

		if k >= 0 {
			s = s.WithStack(k, n)
		}

		w := 1.0

		for i := range nt + len(sc.Timed) {
			if t.On(i) {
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

		r := o.SteadyDPS()
		share, others := rotationShare(sc, o)

		// Instanced ailments follow the hits, which a delay slows.
		for _, a := range o.Ailments {
			r += share * a.SteadyDPS * turnsSeconds(o, 0) / turnsSeconds(o, sc.ActionDelaySeconds)
		}

		if len(o.Hands) > 0 {
			hits := 0.0
			for _, h := range o.Hands {
				hits += h.ExpectedActionDamage()
			}

			if !o.SimultaneousHands {
				hits /= float64(len(o.Hands))
			}

			r += share * hits / turnsSeconds(o, sc.ActionDelaySeconds)
		}

		r += others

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

// rotationShare is the main skill's share of action time under the priority rotation and the other skills'
// rate: each cooldown skill once per its cooldown and the reaction time, independent skills at their own rate.
func rotationShare(sc *Scenario, o *Outputs) (float64, float64) {
	if !sc.Rotation {
		return 1, 0
	}

	share, rate := 1.0, 0.0

	for _, u := range o.Skills {
		switch u.Role {
		case RoleIndependent:
			rate += u.DPS
		case RoleCooldown:
			period := math.Max(u.CooldownSeconds+sc.ReactionSeconds, u.ActionSeconds+sc.ActionDelaySeconds)
			share -= (u.ActionSeconds + sc.ActionDelaySeconds) / period
			rate += u.DamagePerUse / period
		}
	}

	return math.Max(0, share), rate
}
