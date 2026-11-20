package sim

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/ttk/simref"
)

// generated is a scenario drawn from a seed, in both the engine's and the reference's terms.
type generated struct {
	name   string
	sc     Scenario
	lookup *StaticLookup
	ref    simref.Fight
	chance bool
}

// generate draws a scenario. chance adds the chance-driven flask inputs (not consuming charges, charges on crit).
func generate(seed uint64, long, chance bool) generated {
	rng := rand.New(rand.NewPCG(seed, seed*7+1)) //nolint:gosec // generated test scenarios
	u := func(lo, hi float64) float64 { return lo + rng.Float64()*(hi-lo) }

	base := synth(u(500, 2000), u(0.15, 0.6), u(0.75, 1), u(0, 0.6))
	if rng.IntN(2) == 0 {
		base = withRolls(base, u(-0.24, 0.24), u(0.85, 1), u(1, 1.2))
	}
	if rng.IntN(3) == 0 {
		base = withDot(base, u(0.1, 1)*base.HitDPS)
	}

	if rng.IntN(3) == 0 {
		base = withCull(base, u(0.05, 0.2))
	}

	if chance {
		base.FlaskChargeOnCritFraction = u(0.3, 1)
	}

	if rng.IntN(2) == 0 {
		kind, strongest := Poison, 0
		if !long && rng.IntN(2) == 0 {
			kind, strongest = Ignite, 1
		}

		nc := base.Hands[0].NonCritDamage
		lo := nc * u(0.05, 0.15)
		base = withAilment(base, kind, strongest, u(2, 6), u(0.2, 1), u(0.5, 1.5), lo, lo*u(1, 2))
	}

	nf := rng.IntN(3)
	sc := Scenario{CapSeconds: 3000}

	if rng.IntN(3) == 0 {
		sc.ActionDelaySeconds = u(0.02, 0.2)
	}

	if rng.IntN(2) == 0 {
		sc.ReactionSeconds = u(0.05, 0.5)
	}

	sc.Warm = rng.IntN(2) == 0
	scales := make([]float64, nf)

	for i := range nf {
		t := flask(fmt.Sprintf("flask-%d", i), u(2, 8), u(10, 40), 0, u(0.5, 4))
		t.ChargesMax = t.ChargesUsed * u(1.2, 3)

		if chance {
			t.NotConsumeFraction = u(0.1, 0.4)
			t.GainMod = u(1, 2)
		}

		sc.Toggles = append(sc.Toggles, t)
		scales[i] = u(0.5, 0.95)
	}

	// Life bands: full and low life scale the damage when the bands are owned.
	bandScale := map[Band]float64{BandNormal: 1, BandFull: 1, BandLow: 1}
	if rng.IntN(2) == 0 {
		sc.Bands, sc.LowLifeFraction = true, 0.5
		bandScale[BandFull], bandScale[BandLow] = u(1, 1.5), u(1, 1.8)
	}

	// A timed enemy state: a cycle that changes the damage taken, or a guard that returns.
	timedScale := 1.0

	switch rng.IntN(4) {
	case 0:
		p := u(3, 12)
		sc.Timed = []Timed{{ID: "mod:cycle", Label: "Cycle", PeriodSeconds: p, ActiveSeconds: p * u(0.2, 0.7)}}
		timedScale = u(0.4, 1.6)
	case 1:
		sc.Timed = []Timed{{ID: "mod:guard", Label: "Guard", Guard: true, GuardDamage: base.DPS() * u(0.5, 3), ReturnSeconds: u(2, 8)}}
	}

	// A stack ramp: each count on the enemy adds damage over time.
	counts, perStack := 1, 0.0
	if rng.IntN(3) == 0 {
		counts, perStack = 2+rng.IntN(5), u(0.02, 0.1)*base.HitDPS
		sc.Stacks = []StackRamp{{ID: "stacks:test", Label: "Test stacks", Config: counts - 1, Cap: counts - 1, PerLanded: u(0.5, 1.5)}}
	}

	states := map[State]*Outputs{}
	for st := range State(1) << nf {
		f := 1.0
		for i := range nf {
			if !st.On(i) {
				f *= scales[i]
			}
		}

		for band, bf := range bandScale {
			for n := range counts {
				o := base
				if perStack > 0 {
					o = withDot(base, base.RestDPS+perStack*float64(n))
				}

				states[st.WithBand(band).WithStack(0, n)] = scaledOut(o, f*bf)
				states[st.WithBand(band).WithStack(0, n).WithTimed(0, true)] = scaledOut(o, f*bf*timedScale)
			}
		}
	}

	seconds := u(3, 20)
	if long {
		seconds = u(100, 300)
	}

	sc.PoolDamage = base.DPS() * seconds
	sc.LifeDamage = sc.PoolDamage * u(0.7, 1)

	// Boss phases with immune windows, and recovery.
	if rng.IntN(3) == 0 {
		first := u(0.2, 0.6)
		sc.Phases = []Phase{{Name: "One", PoolFraction: first, ImmuneSeconds: u(0.5, 3)}, {Name: "Two", PoolFraction: 1 - first}}

		if rng.IntN(2) == 0 {
			sc.RegenPerSecond = u(0.02, 0.1) * base.DPS()
		}
	}

	g := generated{name: fmt.Sprintf("seed %d", seed), sc: sc, lookup: &StaticLookup{States: states}, chance: chance}
	g.ref = reference(&sc, states)

	return g
}

// reference restates a scenario for the reference simulator.
func reference(sc *Scenario, states map[State]*Outputs) simref.Fight {
	f := simref.Fight{Pool: sc.PoolDamage, Life: sc.LifeDamage, Cap: sc.CapSeconds, Delay: sc.ActionDelaySeconds, Reaction: sc.ReactionSeconds, Warm: sc.Warm, Bands: sc.Bands, LowLife: sc.LowLifeFraction}

	for _, r := range sc.Stacks {
		f.Ramps = append(f.Ramps, simref.Ramp{Cap: float64(r.Cap), Warm: float64(r.Config), PerLanded: r.PerLanded})
	}

	for _, p := range sc.Phases {
		f.Phases = append(f.Phases, simref.Phase{Share: p.PoolFraction, Immune: p.ImmuneSeconds})
	}

	f.Regen = sc.RegenPerSecond

	for _, r := range sc.Recent {
		f.Recent = append(f.Recent, simref.Recently{OnCrit: r.OnCrit, OnKill: r.OnKill, Warm: r.Config})
	}

	for _, fo := range sc.Folded {
		f.Folded = append(f.Folded, simref.Folded{Count: fo.Count * fo.Uses, Cycle: fo.CycleSeconds})
	}

	for _, tm := range sc.Timed {
		f.Timed = append(f.Timed, simref.Timed{Period: tm.PeriodSeconds, Active: tm.ActiveSeconds, Guard: tm.GuardDamage, Return: tm.ReturnSeconds, Regen: tm.RegenPerSecond})
	}

	for _, t := range sc.Toggles {
		f.Flasks = append(f.Flasks, simref.Flask{Duration: t.DurationSeconds, Used: t.ChargesUsed, Max: t.ChargesMax, Gain: t.GainPerSecond, GainMod: t.GainMod, NotConsume: t.NotConsumeFraction, AlwaysOn: t.AlwaysOn()})
	}

	if cfg := states[sc.ConfigState()]; sc.Rotation && cfg != nil {
		for _, u := range cfg.Skills {
			o := simref.Other{Action: u.ActionSeconds, Cooldown: u.CooldownSeconds, Uses: u.StoredUses}
			switch u.Role {
			case RoleIndependent:
				o.Every = 1 / u.UsesPerSecond
				o.Start = u.PlacementSeconds + o.Every
			case RoleSpam:
				o.Uses = 0
			case RoleBrand:
				o.Brand, o.Copies, o.Attached, o.Every = true, int(u.Brands), u.DurationSeconds, u.Brands/u.UsesPerSecond
			}

			f.Others = append(f.Others, o)
		}
	}

	memo := map[State]simref.State{}

	var whole func(s State) simref.State

	f.State = func(now simref.Now) simref.State {
		s := State(0).WithBand([]Band{simref.Normal: BandNormal, simref.FullLife: BandFull, simref.LowLife: BandLow}[now.Band])
		for k, on := range now.Timed {
			s = s.WithTimed(k, on)
		}

		for i, on := range now.Up {
			if on {
				s = s.With(i, true)
			}
		}

		for k, on := range now.Recent {
			s = s.WithRecent(k, on)
		}

		for k, on := range now.Folded {
			s = s.WithFolded(k, boolInt(on))
		}

		// A fractional count blends the two whole counts' damage over time; nothing else differs between them.
		if len(now.Stacks) == 0 {
			return whole(s)
		}

		n := math.Floor(now.Stacks[0] + 1e-9)
		st := whole(s.WithStack(0, int(n)))

		if frac := now.Stacks[0] - n; frac > 1e-9 {
			st.Dot += frac * (whole(s.WithStack(0, int(n)+1)).Dot - st.Dot)
		}

		return st
	}

	whole = func(s State) simref.State {
		if st, ok := memo[s]; ok {
			return st
		}

		o := states[s]
		out := simref.State{Dot: o.SteadyDPS(), Cull: o.CullFraction, RegularCull: o.CullRegularFraction, CriticalCull: o.CullCriticalFraction, ChargeOnCrit: o.FlaskChargeOnCritFraction, Simultaneous: o.SimultaneousHands, SimultaneousAction: o.SimultaneousSeconds}

		for _, u := range o.Skills {
			out.OtherDamage = append(out.OtherDamage, u.DamagePerUse)
		}

		for _, h := range o.Hands {
			rh := simref.Hand{Action: h.ActionSeconds, HitsPerAction: h.HitsPerAction, HitChance: h.HitChanceFraction, CritChance: h.CritChanceFraction, AverageHit: h.AverageHitDamage, NonCrit: h.NonCritDamage, Crit: h.CritDamage, CritMin: h.TotalCritMin, CritMax: h.TotalCritMax}
			for _, r := range h.Types {
				rh.Rolls = append(rh.Rolls, simref.Roll{Min: r.MinDamage, Max: r.MaxDamage, HitAverage: r.HitAverageDamage, CritAverage: r.CritAverageDamage})
			}

			for _, a := range o.Ailments {
				ah := a.Hands[len(out.Hands)]
				rh.Ailments = append(rh.Ailments, simref.Ailment{
					Kind: int(a.Kind), Duration: a.DurationSeconds, PerHit: ah.PerHit, PerCrit: ah.PerCrit, Strongest: a.MaxActive,
					HitMin: ah.HitMin, HitMax: ah.HitMax, CritMin: ah.CritMin, CritMax: ah.CritMax,
				})
			}

			out.Hands = append(out.Hands, rh)
		}

		memo[s] = out

		return out
	}

	return f
}

// refStep is the reference's clock for the averaged fight; sampledStep the coarser one its sampled means use.
const (
	refStep     = 1e-4
	sampledStep = 1e-3
)

func sampleMean(g generated, n int, seed uint32) (float64, float64) {
	xs := make([]float64, 0, n)

	for i := range n {
		tr, err := Run(&g.sc, g.lookup, Sampled, seedOf(seed, i))
		if err != nil {
			panic(err)
		}

		xs = append(xs, tr.EndSeconds)
	}

	m, sd := meanSD(xs)

	return m, sd / math.Sqrt(float64(n))
}

func refMean(g generated, n int, seed uint64) (float64, float64) {
	xs := make([]float64, 0, n)

	for i := range n {
		xs = append(xs, simref.Sampled(&g.ref, sampledStep, seed+uint64(i)).Seconds) //nolint:gosec // i is a run index
	}

	m, sd := meanSD(xs)

	return m, sd / math.Sqrt(float64(n))
}

// actionSeconds is the config state's time between actions, the discreteness of a kill time.
func actionSeconds(g generated) float64 {
	o := g.lookup.States[g.sc.ConfigState()]

	return turnsSeconds(o, g.sc.ActionDelaySeconds)
}

// Gate 4: the reference simulator, written separately, agrees with the engine on generated scenarios:
// the averaged fight within the reference's clock step on every event, the sampled means within sampling error.
func TestReferenceSimulatorAgrees(t *testing.T) {
	const n = 200

	for seed := uint64(1); seed <= 16; seed++ {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			referenceAgrees(t, seed, n)
		})
	}
}

func referenceAgrees(t *testing.T, seed uint64, n int) {
	t.Helper()

	{
		g := generate(seed, seed%4 == 0, seed%3 == 0)

		tr, err := Run(&g.sc, g.lookup, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		ref := simref.Expected(&g.ref, refStep)
		a := actionSeconds(g)

		// The reference spends a chance not to consume charges as its expectation; the engine blends both outcomes.
		if !g.chance && (ref.Killed != tr.Killed || math.Abs(ref.Seconds-tr.EndSeconds) > 2*refStep || ref.Actions != tr.Actions) {
			t.Errorf("%s: averaged fight %v (%d actions) against the reference's %v (%d actions)", g.name, tr.EndSeconds, tr.Actions, ref.Seconds, ref.Actions)
		}

		m1, se1 := sampleMean(g, n, uint32(seed)) //nolint:gosec // a small test seed
		m2, se2 := refMean(g, n, seed*1000)
		z := math.Abs(m1-m2) / math.Hypot(se1, se2)

		t.Logf("%s: averaged %.4f vs %.4f s; sampled mean %.4f ± %.4f vs %.4f ± %.4f (z %.2f, action %.3f s)", g.name, tr.EndSeconds, ref.Seconds, m1, se1, m2, se2, z, a)

		if z > 4 {
			t.Errorf("%s: sampled means differ by %.2f standard errors", g.name, z)
		}
	}
}

// Gate 5: on long fights the constant-rate solver agrees with the timeline: within 1%, plus the share of the
// fight one flask or enemy cycle is times the most a state changes the rate, since a fight that ends with a
// state on or off is off its long-run share by up to one cycle, plus one guard's share of the fight. The solver's flask uptime does not model charges a crit
// may give or a press may keep, so like gate 4's averaged comparison this runs without them.
func TestConstantRateAgreesOnLongFights(t *testing.T) {
	for seed := uint64(100); seed < 164; seed++ {
		g := generate(seed, true, false)

		// A guard breaks on a whole hit, at a point in the action fixed by its return time modulo the action time,
		// so each of its cycles is up to an action longer or shorter than the solver's continuous one and the
		// difference accumulates over every return: guards are checked by gate 4 and by the solver's exact case.
		if slices.ContainsFunc(g.sc.Timed, func(tm Timed) bool { return tm.Guard }) {
			continue
		}

		tr, err := Run(&g.sc, g.lookup, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		cr, err := ConstantRate(&g.sc, g.lookup)
		if err != nil {
			t.Fatal(err)
		}

		cycle, low := 0.0, 1.0
		cfg := g.lookup.States[g.sc.ConfigState()].DPS()

		for _, f := range g.sc.Toggles {
			cycle = math.Max(cycle, math.Max(f.DurationSeconds+g.sc.ReactionSeconds, f.ChargesUsed/f.GainPerSecond))
		}

		guard := 0.0

		for _, tm := range g.sc.Timed {
			cycle = math.Max(cycle, tm.PeriodSeconds)

			if tm.Guard {
				guard += tm.GuardDamage / cfg / tr.EndSeconds
				cycle = math.Max(cycle, tm.GuardDamage/cfg+tm.ReturnSeconds)
			}
		}

		for _, o := range g.lookup.States {
			low = math.Min(low, o.DPS()/cfg)
		}

		// A guard that comes back is whole: the fight ends before or after its last return.
		tolerance := 0.01 + cycle/tr.EndSeconds*(1-low) + guard

		t.Logf("%s: timeline %.3f s, constant rate %.3f s (%+.2f%%, tolerance %.2f%%)", g.name, tr.EndSeconds, cr, (cr/tr.EndSeconds-1)*100, tolerance*100)

		if math.Abs(cr/tr.EndSeconds-1) > tolerance {
			t.Errorf("%s: constant rate %.3f s against the timeline's %.3f s", g.name, cr, tr.EndSeconds)
		}
	}
}

// expectedTolerance is how far the averaged fight may sit from the sampled mean with no chance-driven
// state: four standard errors, plus one action and half the action damage's squared coefficient of
// variation in actions, the renewal overshoot of a sum of random hits crossing the pool, plus a guard's
// worth of time when one can return.
func expectedTolerance(g generated, se float64) float64 {
	o := g.lookup.States[g.sc.ConfigState()]
	cv2 := 0.0

	for _, h := range o.Hands {
		mean := h.ExpectedActionDamage()
		second := h.HitChanceFraction * h.HitsPerAction * ((1-h.CritChanceFraction)*h.NonCritDamage*h.NonCritDamage + h.CritChanceFraction*h.CritDamage*h.CritDamage)
		cv2 = math.Max(cv2, second/(mean*mean)-1)
	}

	// A guard returns or not as a whole: the averaged fight takes one side of that threshold.
	guard := 0.0

	for _, tm := range g.sc.Timed {
		if tm.Guard {
			guard += tm.GuardDamage / o.DPS()
		}
	}

	return 4*se + (1+cv2/2)*actionSeconds(g) + guard
}

// Gate 9: the averaged fight agrees with the sampled mean, with no chance-driven state and, through the
// probability blend, with flasks that may not consume charges and gain charges on crit.
func TestExpectedAgreesWithSampledMean(t *testing.T) {
	for seed := uint64(200); seed < 232; seed++ {
		g := generate(seed, seed%2 == 0, seed >= 216)

		tr, err := Run(&g.sc, g.lookup, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		m, se := sampleMean(g, 400, uint32(seed)) //nolint:gosec // a small test seed
		tol := expectedTolerance(g, se)

		t.Logf("%s: averaged %.4f s, sampled mean %.4f ± %.4f s, gap %.4f, tolerance %.4f", g.name, tr.EndSeconds, m, se, tr.EndSeconds-m, tol)

		if math.Abs(tr.EndSeconds-m) > tol {
			t.Errorf("%s: averaged %.4f s, sampled mean %.4f s, beyond %.4f", g.name, tr.EndSeconds, m, tol)
		}
	}
}

// Gate 10: the same scenario and seed give the same result bit for bit, and a fight re-run from its seed is the same fight.
func TestSameSeedSameResult(t *testing.T) {
	// Each run gets its own lookup: SplitCalcs counts the calcs a run paid for, which a shared cache would have.
	req := func() *Request {
		g := generate(42, false, true)

		return request(g.sc, g.lookup)
	}

	a, err := Simulate(req(), Options{})
	if err != nil {
		t.Fatal(err)
	}

	b, err := Simulate(req(), Options{})
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(a.Result(), b.Result()) {
		t.Fatal("two runs with one seed differ")
	}

	med, err := a.Seed(a.Result().Sampled.MedianSeed)
	if err != nil {
		t.Fatal(err)
	}

	want := *a.Result().Median
	want.Pick, want.PercentileFraction = result.PickNone, 0

	if !reflect.DeepEqual(med, want) {
		t.Fatal("the median fight re-run from its seed differs")
	}
}

// Gate 4 on scenarios where a guard comes back after the enemy reached low life: the guard is not life, so the
// enemy stays on low life while it holds, in the reference as in the engine.
func TestReferenceAgreesUnderAReturningGuard(t *testing.T) {
	for _, seed := range []uint64{34, 155, 267, 284, 365, 371} {
		g := generate(seed, false, false)

		tr, err := Run(&g.sc, g.lookup, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		ref := simref.Expected(&g.ref, refStep)
		if ref.Killed != tr.Killed || math.Abs(ref.Seconds-tr.EndSeconds) > 2*refStep || ref.Actions != tr.Actions {
			t.Errorf("seed %d: averaged fight %v (%d actions) against the reference's %v (%d actions)", seed, tr.EndSeconds, tr.Actions, ref.Seconds, ref.Actions)
		}
	}
}
