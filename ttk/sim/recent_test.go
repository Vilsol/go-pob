package sim

import (
	"fmt"
	"math"
	"testing"

	"github.com/Vilsol/go-pob/ttk/simref"
)

// recentLookup: a hit of 1000 every 0.5 s, 1.3 times as hard while the condition is on.
func recentLookup(critChance float64) *StaticLookup {
	off := synth(1000, 0.5, 1, critChance)

	return &StaticLookup{States: map[State]*Outputs{0: off, State(0).WithRecent(0, true): scaledOut(off, 1.3)}}
}

// The hit-recently convergence case: cold, the first hit lands with the condition off and every later one with it
// on, so the long-run rate is the on state's; warm, every hit has it on.
func TestHitRecentlyConverges(t *testing.T) {
	for _, warm := range []bool{false, true} {
		sc := Scenario{PoolDamage: unlimitedPool, LifeDamage: unlimitedPool, CapSeconds: 100.25, Warm: warm, Recent: []Recent{{ID: "recent:hit", Label: "Hit recently", Option: "conditionHitRecently", Config: true}}}
		lk := recentLookup(0)

		tr, err := Run(&sc, lk, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		on := lk.States[State(0).WithRecent(0, true)].DPS()
		if rate := tr.damageIn(1, 100); !near(rate/99, on, 1e-12) {
			t.Fatalf("warm %v: rate %v, the on state's %v", warm, rate/99, on)
		}

		first := tr.hits[0].damage
		if want := map[bool]float64{false: 1000, true: 1300}[warm]; first != want {
			t.Fatalf("warm %v: first hit %v, want %v", warm, first, want)
		}

		if iv := tr.Recent[0]; len(iv) == 0 || (!warm && (iv[0].OnFraction != 0 || iv[0].EndSeconds != 0.5)) {
			t.Fatalf("warm %v: intervals %+v", warm, iv)
		}
	}
}

// The crit-recently case is chance-driven: with 30% crits every 0.5 s a hit sees the seven before it inside the past
// four seconds, so the condition is on with 1 - 0.7^7, and the averaged fight blends the two states by that chance.
func TestCritRecentlyBlends(t *testing.T) {
	sc := Scenario{PoolDamage: unlimitedPool, LifeDamage: unlimitedPool, CapSeconds: 100.25, Recent: []Recent{{ID: "recent:crit", Label: "Crit recently", Option: "conditionCritRecently", OnCrit: true}}}
	lk := recentLookup(0.3)

	tr, err := Run(&sc, lk, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	on, off := lk.States[State(0).WithRecent(0, true)].DPS(), lk.States[0].DPS()
	p := 1 - math.Pow(0.7, 7)

	if rate := tr.damageIn(10, 100) / 90; !near(rate, p*on+(1-p)*off, 1e-12) {
		t.Fatalf("rate %v, blend %v", rate, p*on+(1-p)*off)
	}

	if !tr.Blended {
		t.Fatal("the averaged fight did not blend the condition")
	}
}

// Gates 4 and 9 for the conditions: the reference agrees on the averaged fight where the condition is certain and
// on sampled means where crits drive it; the averaged fight agrees with the sampled mean.
func TestRecentAgreesWithTheReference(t *testing.T) {
	for _, c := range []struct {
		crit   float64
		onCrit bool
	}{{0, false}, {0.3, true}, {1, true}} {
		sc := Scenario{PoolDamage: 60000, LifeDamage: 60000, CapSeconds: 600, Recent: []Recent{{ID: "r", Label: "r", Option: "r", OnCrit: c.onCrit}}}
		g := generated{name: fmt.Sprint(c), sc: sc, lookup: recentLookup(c.crit)}
		g.ref = reference(&g.sc, g.lookup.States)

		tr, err := Run(&g.sc, g.lookup, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		ref := simref.Expected(&g.ref, refStep)
		m1, se1 := sampleMean(g, 400, 5)
		m2, se2 := refMean(g, 400, 5000)
		z := math.Abs(m1-m2) / math.Hypot(se1, se2)

		t.Logf("%s: averaged %.4f, reference %.4f; sampled %.4f ± %.4f, reference %.4f ± %.4f (z %.2f)", g.name, tr.EndSeconds, ref.Seconds, m1, se1, m2, se2, z)

		if c.crit != 0.3 && (math.Abs(ref.Seconds-tr.EndSeconds) > 2*refStep || ref.Actions != tr.Actions) {
			t.Errorf("%s: averaged %v (%d actions), reference %v (%d)", g.name, tr.EndSeconds, tr.Actions, ref.Seconds, ref.Actions)
		}

		if z > 4 {
			t.Errorf("%s: sampled means differ by %.2f standard errors", g.name, z)
		}

		if tol := expectedTolerance(g, se1); math.Abs(tr.EndSeconds-m1) > tol {
			t.Errorf("%s: averaged %v, sampled mean %v, beyond %v", g.name, tr.EndSeconds, m1, tol)
		}
	}
}

// A cold start's first hit lands without the condition, and the account gives that to its row.
func TestHitRecentlyAccount(t *testing.T) {
	sc := Scenario{PoolDamage: 20000, LifeDamage: 20000, CapSeconds: 600, Recent: []Recent{{ID: "recent:hit", Label: "Hit recently", Option: "conditionHitRecently", Config: true}}}
	s := mustSimulate(t, request(sc, recentLookup(0)))
	acc := s.Result().Averaged.Dead

	// The first action, 0.5 s, dealt 1000 where the reference rate deals 1300 a hit.
	r := acc.RotationDPS
	if got, want := rowSeconds(acc, "recent:hit"), 0.5-1000/r; !near(got, want, 1e-9) {
		t.Fatalf("hit recently row %v, want %v", got, want)
	}
}

// On the committed builds the conditions the calc reads are owned and reach it: on deals more than off.
func TestRecentOnCommittedBuilds(t *testing.T) {
	owned := 0

	for i := 1; i <= 16; i++ {
		req, err := Prepare(loadBuild(t, committedBuild(fmt.Sprintf("%d.xml", i))), testSetup())
		if err != nil {
			continue
		}

		for k, r := range req.Scenario.Recent {
			owned++
			cfg := req.Scenario.ConfigState()

			on, err := req.Lookup.Outputs(cfg.WithRecent(k, true))
			if err != nil {
				t.Fatal(err)
			}

			off, err := req.Lookup.Outputs(cfg.WithRecent(k, false))
			if err != nil {
				t.Fatal(err)
			}

			t.Logf("%d.xml %-24s %s (Config %v): on %.6g, off %.6g", i, req.Skill, r.Label, r.Config, on.DPS(), off.DPS())

			if on.DPS() == off.DPS() {
				t.Errorf("%d.xml: %s does not reach the calc", i, r.Label)
			}
		}
	}

	if owned == 0 {
		t.Fatal("no committed build reads a recently condition: the case checks nothing")
	}
}

// Gate 9 on a committed build whose crit-recently condition is chance-driven: the averaged fight agrees with the
// sampled mean within four standard errors and one action.
func TestCritRecentlyGate9OnABuild(t *testing.T) {
	req, err := Prepare(loadBuild(t, committedBuild("10.xml")), Setup{Encounter: testSetup().Encounter, Enemy: testBoss(1e7), Samples: 300, Seed: 11})
	if err != nil {
		t.Fatal(err)
	}

	if len(req.Scenario.Recent) == 0 {
		t.Fatal("10.xml owns no recently condition")
	}

	r := mustSimulate(t, req).Result()
	o, err := req.Lookup.Outputs(req.Scenario.ConfigState())
	if err != nil {
		t.Fatal(err)
	}

	action := turnsSeconds(o, 0)
	gap := r.Averaged.DeadSeconds - r.Sampled.MeanSeconds
	tol := 4*r.Sampled.SamplingErrorSeconds + action

	t.Logf("%s: averaged %.4f s, sampled mean %.4f ± %.4f s, gap %+.4f, tolerance %.4f", req.Skill, r.Averaged.DeadSeconds, r.Sampled.MeanSeconds, r.Sampled.SamplingErrorSeconds, gap, tol)

	if math.Abs(gap) > tol {
		t.Fatalf("averaged %v s, sampled mean %v s", r.Averaged.DeadSeconds, r.Sampled.MeanSeconds)
	}
}
