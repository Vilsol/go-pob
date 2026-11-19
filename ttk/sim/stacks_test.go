package sim

import (
	"math"
	"testing"

	"github.com/Vilsol/go-pob/ttk/result"
)

// impaleLookup: hits of 1000 every 0.5 s, and impale damage of 100 a second per stack on the enemy.
func impaleLookup() *StaticLookup {
	states := map[State]*Outputs{}

	for n := range 6 {
		o := synth(1000, 0.5, 1, 0)
		if n > 0 {
			o = withDot(o, 100*float64(n))
			o.Rest[0].Name = "Impale"
		}

		states[State(0).WithStack(0, n)] = o
	}

	return &StaticLookup{States: states}
}

func impaleScenario(pool float64, warm bool) Scenario {
	return Scenario{
		PoolDamage: pool, LifeDamage: pool, CapSeconds: 600, Warm: warm,
		Stacks: []StackRamp{{ID: TrackImpale, Label: "Impale stacks", Config: 5, Cap: 5, PerLanded: 1, Source: "Impale"}},
	}
}

// The stack ramp's convergence case: cold, the count grows by one a landed hit to its cap, after which the
// rate is Config's; warm, it is Config's from the start. Exact with whole hits and a constant rate per count.
func TestImpaleRampConverges(t *testing.T) {
	const pool = 100000

	for _, warm := range []bool{false, true} {
		sc := impaleScenario(pool, warm)

		tr, err := Run(&sc, impaleLookup(), Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		// Damage by the k-th hit (at 0.5 k): 1000 k, plus impale damage of 100 n a second over each half second.
		dealt, k := 0.0, 0
		for dealt < pool {
			k++
			dealt += 1000

			if dealt >= pool {
				break
			}

			n := 5
			if !warm {
				n = min(k, 5)
			}

			if dealt+50*float64(n) >= pool {
				break
			}

			dealt += 50 * float64(n)
		}

		if !tr.Killed || tr.Actions != k {
			t.Fatalf("warm %v: %d actions, want %d", warm, tr.Actions, k)
		}

		if !warm {
			want := []float64{0, 1, 2, 3, 4, 5}
			steps := tr.Stacks[0]

			for i, w := range want {
				if steps[i].Value != w || !near(steps[i].TimeSeconds+1, 0.5*float64(i)+1, 1e-12) {
					t.Fatalf("stack steps %+v", steps)
				}
			}

			if tr.StackCaps[0] != 2.5 {
				t.Fatalf("cap reached at %v, want 2.5", tr.StackCaps[0])
			}
		}
	}

	cold := mustSimulate(t, request(impaleScenario(pool, false), impaleLookup()))
	warm := mustSimulate(t, request(impaleScenario(pool, true), impaleLookup()))

	// Cold: 5 + 4 + 3 + 2 + 1 stack-halves short of Config's, 15 × 50 damage over R.
	r := cold.Result().Reference.RotationDPS
	if got, want := rowSeconds(cold.Result().Averaged.Dead, TrackImpale), 15*50/r; !near(got, want, 1e-9) {
		t.Fatalf("cold impale row %v, want %v", got, want)
	}

	if got := rowSeconds(warm.Result().Averaged.Dead, TrackImpale); math.Abs(got) > 1e-12 {
		t.Fatalf("warm impale row %v, want 0", got)
	}

	lv := cold.Result().Levers
	if len(lv.StackCaps) != 1 || lv.StackCaps[0].CapSeconds != 2.5 || lv.FlippedStart != result.StartWarm || lv.FlippedDeadSeconds > cold.Result().Averaged.DeadSeconds {
		t.Fatalf("levers %+v", lv)
	}
}

// On a committed impale build the calc reads each count: none drops the impale damage, fewer deal less.
func TestImpaleCountsReachTheCalc(t *testing.T) {
	req, err := Prepare(loadBuild(t, committedBuild("3.xml")), testSetup())
	if err != nil {
		t.Fatal(err)
	}

	if len(req.Scenario.Stacks) != 1 {
		t.Fatalf("stack ramps %+v", req.Scenario.Stacks)
	}

	impale := func(n int) float64 {
		o, err := req.Lookup.Outputs(req.Scenario.ConfigState().WithStack(0, n))
		if err != nil {
			t.Fatal(err)
		}

		for _, r := range o.Rest {
			if r.Name == "Impale" {
				return r.DPS
			}
		}

		return 0
	}

	most := req.Scenario.Stacks[0].Cap
	full, some, none := impale(most), impale(2), impale(0)
	t.Logf("%s: impale %.6g at %d stacks, %.6g at 2, %.6g at none", req.Skill, full, most, some, none)

	if none != 0 || some <= 0 || some >= full {
		t.Fatalf("impale %v at %d, %v at 2, %v at none", full, most, some, none)
	}
}

// A cold fight on a committed impale build builds its impales, and its account says what that cost.
func TestImpaleBuildRampsInAFight(t *testing.T) {
	req, err := Prepare(loadBuild(t, committedBuild("3.xml")), Setup{Encounter: result.Encounter{Name: "Test boss", Start: result.StartCold}, Enemy: testBoss(3e7), Mode: result.ModeFull, Seed: 4, Samples: 30, Columns: 60})
	if err != nil {
		t.Fatal(err)
	}

	r := mustSimulate(t, req).Result()
	row := rowSeconds(r.Averaged.Dead, TrackImpale)

	t.Logf("%s: dead %.3f s, impale ramp %.3f s, cap at %.3f s", req.Skill, r.Averaged.DeadSeconds, row, r.Levers.StackCaps[0].CapSeconds)

	if row <= 0 || r.Levers.StackCaps[0].CapSeconds <= 0 || r.Levers.FlippedDeadSeconds > r.Averaged.DeadSeconds {
		t.Fatalf("impale row %v, levers %+v", row, r.Levers)
	}
}
