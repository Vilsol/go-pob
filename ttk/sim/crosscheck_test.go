package sim

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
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
	if rng.IntN(3) == 0 {
		base = withDot(base, u(0.1, 1)*base.HitDPS)
	}

	if rng.IntN(3) == 0 {
		base = withCull(base, u(0.05, 0.2))
	}

	if chance {
		base.FlaskChargeOnCritFraction = u(0.3, 1)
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

	states := map[State]*Outputs{}
	for st := range State(1) << nf {
		f := 1.0
		for i := range nf {
			if !st.On(i) {
				f *= scales[i]
			}
		}

		states[st] = scaledOut(base, f)
	}

	seconds := u(3, 20)
	if long {
		seconds = u(100, 300)
	}

	sc.PoolDamage = base.DPS() * seconds
	sc.LifeDamage = sc.PoolDamage * u(0.7, 1)

	g := generated{name: fmt.Sprintf("seed %d", seed), sc: sc, lookup: &StaticLookup{States: states}, chance: chance}
	g.ref = reference(&sc, states)

	return g
}

// reference restates a scenario for the reference simulator.
func reference(sc *Scenario, states map[State]*Outputs) simref.Fight {
	f := simref.Fight{Pool: sc.PoolDamage, Life: sc.LifeDamage, Cap: sc.CapSeconds, Delay: sc.ActionDelaySeconds, Reaction: sc.ReactionSeconds, Warm: sc.Warm}

	for _, t := range sc.Toggles {
		f.Flasks = append(f.Flasks, simref.Flask{Duration: t.DurationSeconds, Used: t.ChargesUsed, Max: t.ChargesMax, Gain: t.GainPerSecond, GainMod: t.GainMod, NotConsume: t.NotConsumeFraction, AlwaysOn: t.AlwaysOn()})
	}

	f.State = func(up []bool) simref.State {
		var s State

		for i, on := range up {
			if on {
				s = s.With(i, true)
			}
		}

		o := states[s]
		out := simref.State{Dot: o.RestDPS, Cull: o.CullFraction, ChargeOnCrit: o.FlaskChargeOnCritFraction, Simultaneous: o.SimultaneousHands, SimultaneousAction: o.SimultaneousSeconds}

		for _, h := range o.Hands {
			rh := simref.Hand{Action: h.ActionSeconds, HitsPerAction: h.HitsPerAction, HitChance: h.HitChanceFraction, CritChance: h.CritChanceFraction, AverageHit: h.AverageHitDamage, NonCrit: h.NonCritDamage, Crit: h.CritDamage}
			for _, r := range h.Types {
				rh.Rolls = append(rh.Rolls, simref.Roll{Min: r.MinDamage, Max: r.MaxDamage, HitAverage: r.HitAverageDamage, CritAverage: r.CritAverageDamage})
			}

			out.Hands = append(out.Hands, rh)
		}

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

// Gate 5: on long fights the constant-rate solver agrees with the timeline.
func TestConstantRateAgreesOnLongFights(t *testing.T) {
	const tolerance = 0.01

	for seed := uint64(100); seed < 116; seed++ {
		g := generate(seed, true, seed%2 == 0)

		tr, err := Run(&g.sc, g.lookup, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		cr, err := ConstantRate(&g.sc, g.lookup)
		if err != nil {
			t.Fatal(err)
		}

		t.Logf("%s: timeline %.3f s, constant rate %.3f s (%+.2f%%)", g.name, tr.EndSeconds, cr, (cr/tr.EndSeconds-1)*100)

		if math.Abs(cr/tr.EndSeconds-1) > tolerance {
			t.Errorf("%s: constant rate %.3f s against the timeline's %.3f s", g.name, cr, tr.EndSeconds)
		}
	}
}

// expectedTolerance is how far the averaged fight may sit from the sampled mean with no chance-driven
// state: four standard errors, plus one action and half the action damage's squared coefficient of
// variation in actions, the renewal overshoot of a sum of random hits crossing the pool.
func expectedTolerance(g generated, se float64) float64 {
	o := g.lookup.States[g.sc.ConfigState()]
	cv2 := 0.0

	for _, h := range o.Hands {
		mean := h.ExpectedActionDamage()
		second := h.HitChanceFraction * h.HitsPerAction * ((1-h.CritChanceFraction)*h.NonCritDamage*h.NonCritDamage + h.CritChanceFraction*h.CritDamage*h.CritDamage)
		cv2 = math.Max(cv2, second/(mean*mean)-1)
	}

	return 4*se + (1+cv2/2)*actionSeconds(g)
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
	g := generate(42, false, true)
	req := func() *Request { return request(g.sc, g.lookup) }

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
