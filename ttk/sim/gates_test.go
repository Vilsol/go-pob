package sim

import (
	"fmt"
	"math"
	"math/bits"
	"testing"

	"github.com/Vilsol/go-pob/ttk/result"
)

// Gate 3: a one-hit kill takes exactly one action time.
func TestOneHitKillTakesOneActionTime(t *testing.T) {
	sc := Scenario{PoolDamage: 500, LifeDamage: 500, CapSeconds: 60}
	tr, err := Run(&sc, &StaticLookup{Default: synth(1000, 0.37, 1, 0)}, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	if !tr.Killed || tr.EndSeconds != 0.37 || tr.Actions != 1 {
		t.Fatalf("killed %v at %v after %d actions, want 0.37 after one", tr.Killed, tr.EndSeconds, tr.Actions)
	}
}

// Gate 3: very large pools approach pool divided by DPS.
func TestLargePoolApproachesPoolOverDPS(t *testing.T) {
	o := withDot(synth(1000, 0.25, 0.9, 0.3), 700)
	prev := math.Inf(1)

	for _, pool := range []float64{1e5, 1e6, 1e7} {
		sc := Scenario{PoolDamage: pool, LifeDamage: pool, CapSeconds: 1e6}
		tr, err := Run(&sc, &StaticLookup{Default: o}, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		rel := math.Abs(tr.EndSeconds/(pool/o.DPS()) - 1)
		if rel >= prev || rel > 1e-2 {
			t.Fatalf("pool %g: dead %v, pool/DPS %v, relative gap %v after %v", pool, tr.EndSeconds, pool/o.DPS(), rel, prev)
		}

		prev = rel
	}

	if prev > 1e-4 {
		t.Fatalf("relative gap %v at the largest pool", prev)
	}
}

// Gate 3: more damage never kills slower, with flasks, cull and damage over time in play.
func TestMoreDamageNeverKillsSlower(t *testing.T) {
	base := withCull(withDot(synth(800, 0.3, 0.95, 0.4), 300), 0.1)
	off := scaledOut(base, 0.7)
	sc := Scenario{
		PoolDamage: 60000, LifeDamage: 50000, CapSeconds: 600, ReactionSeconds: 0.2,
		Toggles: []Toggle{flask("a", 4, 20, 60, 2)},
	}
	prev := math.Inf(1)

	for f := 1.0; f <= 3; f += 0.05 {
		lk := &StaticLookup{States: map[State]*Outputs{1: scaledOut(base, f), 0: scaledOut(off, f)}}

		tr, err := Run(&sc, lk, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		if !tr.Killed || tr.EndSeconds > prev+1e-12 {
			t.Fatalf("scale %v: dead %v after %v at a smaller scale", f, tr.EndSeconds, prev)
		}

		prev = tr.EndSeconds
	}
}

// Gates 2 and 8 on every run of a full simulation: the validator checks the ledger and the identity
// on the averaged and the median fight, with flasks, a delay, reaction, cull and damage over time.
func TestEveryRunValidates(t *testing.T) {
	base := withCull(withDot(synth(900, 0.28, 0.92, 0.35), 250), 0.08)
	cases := map[string]Scenario{
		"plain":      {PoolDamage: 40000, LifeDamage: 40000},
		"flasks":     {PoolDamage: 150000, LifeDamage: 120000, ReactionSeconds: 0.3, Toggles: []Toggle{flask("a", 3, 20, 60, 2), flask("b", 5, 30, 60, 1)}},
		"delay":      {PoolDamage: 30000, LifeDamage: 30000, ActionDelaySeconds: 0.1},
		"warm":       {PoolDamage: 150000, LifeDamage: 150000, Warm: true, Toggles: []Toggle{flask("a", 3, 20, 60, 2)}},
		"not-killed": {PoolDamage: 1e9, LifeDamage: 1e9, CapSeconds: 20, Toggles: []Toggle{flask("a", 3, 20, 60, 2)}},
		"two-hit":    {PoolDamage: 1500, LifeDamage: 1500},
	}

	for name, sc := range cases {
		t.Run(name, func(t *testing.T) {
			states := map[State]*Outputs{}
			for st := range State(1) << len(sc.Toggles) {
				f := 1.0
				for i := range sc.Toggles {
					if !st.On(i) {
						f *= 0.8 - 0.1*float64(i)
					}
				}

				states[st] = scaledOut(base, f)
				if name == "two-hit" {
					states[st] = withCull(synth(900, 0.28, 0.92, 0.35), 0.08)
				}
			}

			s := mustSimulate(t, request(sc, &StaticLookup{States: states}))
			r := s.Result()

			if name == "not-killed" && r.Status.Outcome != result.OutcomeNotKilled {
				t.Fatalf("outcome %s", r.Status.Outcome)
			}

			if name == "flasks" && len(r.Averaged.Dead.Splits) == 0 {
				t.Fatalf("no state with both flasks down was split")
			}

			if name == "two-hit" && !r.Hits.Exact {
				t.Fatalf("a short kill did not use the exact table")
			}
		})
	}
}

func rowSeconds(a result.Account, cause string) float64 {
	for _, r := range a.Rows {
		if r.Cause == cause {
			return r.Seconds
		}
	}

	return math.NaN()
}

// deficitOf sums the deficit of the states where every toggle in off is off.
func deficitOf(r *result.Result, a result.Account, off ...string) float64 {
	d := 0.0

	for _, s := range a.States {
		match := true

		for _, v := range r.States[s.State].Signature {
			for _, o := range off {
				if v.Owned == o && v.Value != 0 {
					match = false
				}
			}
		}

		if match {
			d += s.Seconds - s.ExpectedDamage/a.RotationDPS
		}
	}

	return d
}

// Gate 8: when exactly one owned value differs from Config, that cause takes the whole deficit.
func TestOneDifferenceTakesTheWholeDeficit(t *testing.T) {
	on := synth(1000, 0.25, 1, 0)
	sc := Scenario{PoolDamage: 200000, LifeDamage: 200000, Toggles: []Toggle{flask("a", 2, 30, 30, 5)}}
	s := mustSimulate(t, request(sc, &StaticLookup{States: map[State]*Outputs{1: on, 0: scaledOut(on, 0.5)}}))
	acc := s.Result().Averaged.Dead

	if got, want := rowSeconds(acc, "a"), deficitOf(s.Result(), acc, "a"); want <= 0 || !near(got, want, 1e-9) {
		t.Fatalf("flask row %v, deficit %v", got, want)
	}
}

// Gate 8: two effects that multiply split by their log shares.
func TestTwoMultiplyingEffectsSplitByLogShare(t *testing.T) {
	on := synth(1000, 0.25, 1, 0)
	ma, mb := 0.8, 0.5
	// Flask a refills slowly, b never: both are down together for most of the fight.
	sc := Scenario{PoolDamage: 400000, LifeDamage: 400000, Toggles: []Toggle{flask("a", 1, 30, 30, 0), flask("b", 1, 30, 30, 0)}}
	lk := &StaticLookup{States: map[State]*Outputs{
		3: on, 2: scaledOut(on, ma), 1: scaledOut(on, mb), 0: scaledOut(on, ma*mb),
	}}
	s := mustSimulate(t, request(sc, lk))
	acc := s.Result().Averaged.Dead

	if len(acc.Splits) != 1 || acc.Splits[0].Unstable {
		t.Fatalf("splits %+v", acc.Splits)
	}

	want := map[string]float64{"a": math.Log(ma) / math.Log(ma*mb), "b": math.Log(mb) / math.Log(ma*mb)}
	for _, sh := range acc.Splits[0].Shares {
		if !near(sh.ShareFraction, want[sh.Cause], 1e-9) {
			t.Fatalf("%s share %v, want %v", sh.Cause, sh.ShareFraction, want[sh.Cause])
		}
	}

	split := acc.Splits[0].DeficitSeconds
	both := deficitOf(s.Result(), acc, "a", "b")
	if !near(split, both, 1e-9) {
		t.Fatalf("split deficit %v, deficit with both off %v", split, both)
	}

	if a := rowSeconds(acc, "a"); !near(a, split*want["a"]+deficitOf(s.Result(), acc, "a")-both, 1e-9) {
		t.Fatalf("flask a row %v", a)
	}
}

// Gate 11: a hold is a real run; holding every cause at Config gives pool / R plus whole-hit overkill.
func TestHoldingEveryCauseGivesPoolOverR(t *testing.T) {
	on := synth(1000, 0.25, 0.9, 0.2)
	sc := Scenario{PoolDamage: 123456, LifeDamage: 123456, ActionDelaySeconds: 0.05, Toggles: []Toggle{flask("a", 2, 30, 30, 5)}}
	s := mustSimulate(t, request(sc, &StaticLookup{States: map[State]*Outputs{1: on, 0: scaledOut(on, 0.5)}}))

	tr, err := s.HoldAll()
	if err != nil {
		t.Fatal(err)
	}

	r := on.DPS()
	if want := (sc.PoolDamage + tr.Overkill) / r; !near(tr.EndSeconds, want, 1e-12) {
		t.Fatalf("held fight %v, pool / R + overkill / R %v", tr.EndSeconds, want)
	}

	if len(s.Result().Holds) == 0 || s.Result().Holds[0].SavedSeconds <= 0 {
		t.Fatalf("holds %+v", s.Result().Holds)
	}
}

// Flask uptime's convergence case: damage over time only, so the rate is exactly the uptime-weighted mix.
// Cold start, 4 s on, 20 charges a use, 2 a second, 1 s reaction: after the first refill at 11 s every
// cycle is 10 s with the flask up 4 of them, the reaction's charges carried into the next.
func TestFlaskUptimeConverges(t *testing.T) {
	on, off := &Outputs{RestDPS: 1000, Rest: []Source{{"Damage over time", 1000}}}, &Outputs{RestDPS: 400, Rest: []Source{{"Damage over time", 400}}}
	sc := Scenario{PoolDamage: unlimitedPool, LifeDamage: unlimitedPool, CapSeconds: 1011, ReactionSeconds: 1, Toggles: []Toggle{flask("a", 4, 20, 60, 2)}}

	tr, err := Run(&sc, &StaticLookup{States: map[State]*Outputs{1: on, 0: off}}, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	rate := tr.damageIn(11, 1011) / 1000
	if want := 0.4*1000 + 0.6*400; !near(rate, want, 1e-12) {
		t.Fatalf("rate %v over whole cycles, want %v", rate, want)
	}

	if got := len(tr.Refills[0]); got != 100 {
		t.Fatalf("%d refills in 1011 s, want 100", got)
	}
}

// Item 8: the blend weights at most 2^MaxUncertain states at any moment, however many flasks are uncertain.
func TestBlendBoundsWeightedStates(t *testing.T) {
	on := synth(1000, 0.25, 0.9, 0.5)
	on.FlaskChargeOnCritFraction = 1
	sc := Scenario{PoolDamage: 3e6, LifeDamage: 3e6, CapSeconds: 600}
	states := map[State]*Outputs{}

	for i := range 5 {
		f := flask(fmt.Sprint(i), 3+float64(i), 20, 40, 1+0.3*float64(i))
		f.NotConsumeFraction = 0.3
		sc.Toggles = append(sc.Toggles, f)
	}

	for st := range State(1) << 5 {
		states[st] = scaledOut(on, 0.6+0.08*float64(bits.OnesCount32(uint32(st))))
	}

	s := mustSimulate(t, request(sc, &StaticLookup{States: states}))
	tr := s.Averaged()

	if !tr.Blended {
		t.Fatal("no moment was blended")
	}

	widest := 0
	for _, sg := range tr.segments {
		widest = max(widest, len(sg.mix))
	}

	if widest > 1<<MaxUncertain || widest < 2 {
		t.Fatalf("a moment weighted %d states, bound %d", widest, 1<<MaxUncertain)
	}

	if !s.Result().Averaged.Tracks[1].ChanceDriven {
		t.Fatal("a blended flask's track is not marked chance-driven")
	}
}
