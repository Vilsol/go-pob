package sim

import (
	"math"
	"testing"

	"github.com/Vilsol/go-pob/ttk/result"
)

// The phases' convergence case: damage over time only, so the kill time is exact. The first phase takes 40%
// of the pool, the boss is immune for 5 s, and with recovery it heals through the window too.
func TestPhasesConverge(t *testing.T) {
	const pool, rate = 1e6, 1000.0

	burn := &StaticLookup{Default: &Outputs{Skill: "Burn", RestDPS: rate, Rest: []Source{{"Damage over time", rate}}, CombinedDPS: rate, CullMultiplier: 1}}
	phases := []Phase{{Name: "One", PoolFraction: 0.4, ImmuneSeconds: 5}, {Name: "Two", PoolFraction: 0.6}}

	for _, regen := range []float64{0, 100} {
		sc := Scenario{PoolDamage: pool, LifeDamage: pool, CapSeconds: 1e4, Phases: phases, RegenPerSecond: regen}

		tr, err := Run(&sc, burn, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		one := 0.4 * pool / (rate - regen)
		two := (0.6*pool + 5*regen) / (rate - regen)

		if want := one + 5 + two; !tr.Killed || !near(tr.EndSeconds, want, 1e-12) {
			t.Fatalf("regen %v: dead at %v, want %v", regen, tr.EndSeconds, want)
		}

		if len(tr.Phases) != 2 || !near(tr.Phases[0].EndSeconds, one, 1e-12) || !near(tr.Phases[1].StartSeconds, one+5, 1e-12) {
			t.Fatalf("regen %v: phases %+v", regen, tr.Phases)
		}

		if want := regen * tr.EndSeconds; !near(tr.Added+1, want+1, 1e-12) {
			t.Fatalf("regen %v: recovered %v, want %v", regen, tr.Added, want)
		}
	}
}

// A hit that takes a phase past its share loses the rest; hits during the immune window deal nothing; the
// account gives the window to the encounter and the lost part to whole hits.
func TestPhaseEndsAndImmuneWindow(t *testing.T) {
	sc := Scenario{PoolDamage: 10000, LifeDamage: 10000, CapSeconds: 600, Phases: []Phase{{Name: "One", PoolFraction: 0.45, ImmuneSeconds: 2, Source: "test"}, {Name: "Two", PoolFraction: 0.55}}}
	s := mustSimulate(t, request(sc, &StaticLookup{Default: synth(1000, 0.5, 1, 0)}))
	f := s.Result().Averaged

	if !f.Killed || f.DeadSeconds != 7 {
		t.Fatalf("dead at %v, want 7", f.DeadSeconds)
	}

	if got := rowSeconds(f.Dead, CauseImmune); !near(got, 2, 1e-12) {
		t.Fatalf("immune row %v, want 2", got)
	}

	if got, want := partSeconds(f.Dead, CauseWhole, result.TermOverkill), 1000/f.Dead.RotationDPS; !near(got, want, 1e-9) {
		t.Fatalf("whole hits %v, want %v (500 lost at the phase end, 500 at the kill)", got, want)
	}

	if len(f.Buckets) != 2 || f.Buckets[0].Label != "One" || f.Buckets[0].EndSeconds != 4.5 {
		t.Fatalf("buckets %+v", f.Buckets)
	}

	var immune, phase bool

	for _, a := range f.Annotations {
		immune = immune || (a.Kind == result.AnnotationImmune && a.StartSeconds == 2.5 && a.EndSeconds == 4.5)
		phase = phase || a.Kind == result.AnnotationPhase
	}

	if !immune || !phase {
		t.Fatalf("annotations %+v", f.Annotations)
	}

	for _, m := range f.Overview.HitMarks {
		if m.TimeSeconds > 2.5 && m.TimeSeconds < 4.5 && m.Damage != 0 {
			t.Fatalf("a hit at %v during the immune window dealt %v", m.TimeSeconds, m.Damage)
		}
	}

	if math.IsNaN(rowSeconds(f.Dead, CauseRecovery)) {
		t.Fatal("no recovery row")
	}
}

func partSeconds(a result.Account, cause string, term result.Term) float64 {
	v := 0.0

	for _, r := range a.Rows {
		if r.Cause != cause {
			continue
		}

		for _, p := range r.Parts {
			if p.Term == term {
				v += p.Seconds
			}
		}
	}

	return v
}
