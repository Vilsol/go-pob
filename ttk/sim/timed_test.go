package sim

import (
	"context"
	"testing"

	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/storage"
	"github.com/Vilsol/go-pob/ttk/enemy/monstermods"
	"github.com/Vilsol/go-pob/ttk/result"
)

func burnStates(rate, onFactor float64) *StaticLookup {
	o := func(r float64) *Outputs {
		return &Outputs{Skill: "Burn", RestDPS: r, Rest: []Source{{"Damage over time", r}}, CombinedDPS: r, CullMultiplier: 1}
	}

	return &StaticLookup{States: map[State]*Outputs{0: o(rate), State(0).WithTimed(0, true): o(rate * onFactor)}}
}

// The timed states' convergence case, damage over time only. A cycle that halves the damage taken for 4 s of
// every 10 s: five cycles deal 8 s of damage each, and the sixth starts at half rate. A guard of 5 s of damage
// that returns 10 s after it breaks: the pool is dealt between guards.
func TestTimedStatesConverge(t *testing.T) {
	const r = 1000.0

	cycle := Scenario{PoolDamage: 41 * r, LifeDamage: 41 * r, CapSeconds: 600, Timed: []Timed{{ID: "mod:cycle", Label: "Cycle", PeriodSeconds: 10, ActiveSeconds: 4}}}

	tr, err := Run(&cycle, burnStates(r, 0.5), Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	if !tr.Killed || !near(tr.EndSeconds, 52, 1e-12) || len(tr.Timed[0]) != 11 {
		t.Fatalf("cycle: dead at %v with %d stretches, want 52 and 11", tr.EndSeconds, len(tr.Timed[0]))
	}

	guard := Scenario{PoolDamage: 30 * r, LifeDamage: 30 * r, CapSeconds: 600, Timed: []Timed{{ID: "mod:guard", Label: "Guard", Guard: true, GuardDamage: 5 * r, ReturnSeconds: 10}}}
	s := mustSimulate(t, request(guard, burnStates(r, 1)))
	f := s.Result().Averaged

	if !f.Killed || !near(f.DeadSeconds, 45, 1e-12) || !near(f.Dead.AddedDamage, 10*r, 1e-12) || f.PoolDamage != 35*r {
		t.Fatalf("guard: dead at %v, added %v, pool %v; want 45, %v, %v", f.DeadSeconds, f.Dead.AddedDamage, f.PoolDamage, 10*r, 35*r)
	}

	if got := rowSeconds(f.Dead, CauseRecovery); !near(got, 10, 1e-12) {
		t.Fatalf("guard row %v, want 10", got)
	}

	sc := cycle
	sc.PoolDamage, sc.LifeDamage, sc.CapSeconds = 1e6, 1e6, 1e4
	c := mustSimulate(t, request(sc, burnStates(r, 0.5))).Result().Averaged

	// Active 40% of the time at half rate: a fifth of the fight is the cycle's.
	if got, want := rowSeconds(c.Dead, "mod:cycle"), 0.2*c.DeadSeconds; !near(got, want, 1e-2) {
		t.Fatalf("cycle row %v, want about %v", got, want)
	}
}

var loadMods = func() func(t *testing.T) *monstermods.Tables {
	var (
		tb  *monstermods.Tables
		err error
	)

	return func(t *testing.T) *monstermods.Tables {
		t.Helper()

		if tb == nil && err == nil {
			tb, err = monstermods.Load(context.Background(), "3.30", assetcache.AssetLoaderWrapper{Storage: storage.Get()})
		}

		if err != nil {
			t.Fatal(err)
		}

		return tb
	}
}()

// Monster mods in a fight on a committed build: a resistance prefix reaches the calc, Enraging cycles as an
// enemy state, the Magma Barrier guards and is a ranged input whose low and high runs differ.
func TestMonsterModsInAFight(t *testing.T) {
	b := loadBuild(t, committedBuild("10.xml"))
	mods := []string{"MonsterModResistantToCold", "MonsterModFrenzied", "MonsterModMagmaBarrier"}
	setup := Setup{
		Encounter: result.Encounter{Name: "Rare", MonsterMods: mods, Enemy: result.EnemyRef{AreaLevel: 83}},
		Enemy:     testBoss(3e7), Mode: result.ModeFull, Seed: 5, Samples: 30, Columns: 60, MonsterMods: loadMods(t),
	}

	setup.Enemy.Level = 83

	req, err := Prepare(b, setup)
	if err != nil {
		t.Fatal(err)
	}

	plain := setup
	plain.Encounter.MonsterMods, plain.MonsterMods = nil, nil

	without, err := Prepare(b, plain)
	if err != nil {
		t.Fatal(err)
	}

	if req.Reference.RotationDPS >= without.Reference.RotationDPS {
		t.Fatalf("the cold resistance did not reach the calc: %v against %v", req.Reference.RotationDPS, without.Reference.RotationDPS)
	}

	// Enraging's damage taken reaches the calc while it is active.
	for k, tm := range req.Scenario.Timed {
		if tm.ID != "mod:MonsterModFrenzied" {
			continue
		}

		off, err := req.Lookup.Outputs(req.Scenario.ConfigState())
		if err != nil {
			t.Fatal(err)
		}

		on, err := req.Lookup.Outputs(req.Scenario.ConfigState().WithTimed(k, true))
		if err != nil {
			t.Fatal(err)
		}

		t.Logf("Enraging active: %.6g against %.6g", on.DPS(), off.DPS())

		if on.DPS() >= off.DPS() {
			t.Fatalf("Enraging active deals %v, inactive %v", on.DPS(), off.DPS())
		}
	}

	r := mustSimulate(t, req).Result()

	tracks := map[string]bool{}
	for _, tk := range r.Averaged.Tracks {
		tracks[tk.ID] = true
	}

	if !tracks["mod:MonsterModFrenzied"] || !tracks["mod:MonsterModMagmaBarrier"] {
		t.Fatalf("tracks %v", tracks)
	}

	if r.Ranged == nil {
		t.Fatalf("no ranged input for the barrier: %+v", req.Scenario.Timed)
	}

	for _, in := range r.Ranged.Inputs {
		t.Logf("%s: %v to %v, dead %.3f to %.3f s", in.Label, in.LowValue, in.HighValue, in.Low.DeadSeconds, in.High.DeadSeconds)

		if in.ID == "mod:MonsterModMagmaBarrier" && (in.LowValue != 50000 || in.HighValue != 800000 || in.SwingSeconds <= 0) {
			t.Fatalf("barrier input %+v", in)
		}
	}

	t.Logf("dead %.3f s with mods, owned %d", r.Averaged.DeadSeconds, len(r.Owned))
}

// The constant-rate solver's guard is a whole count: life falls only while the guard is down, so with damage over
// time alone (no hit to round) the fight is exact. 95 000 pool at 1000 a second drains in 95 s of down time: nine
// full 10-s windows and a tenth partial one, so ten guards of 5 s each, 145 s, on the timeline as in the solver.
func TestConstantRateCountsWholeGuards(t *testing.T) {
	sc := Scenario{PoolDamage: 95000, LifeDamage: 95000, CapSeconds: 1000, Timed: []Timed{{ID: "mod:guard", Label: "Guard", Guard: true, GuardDamage: 5000, ReturnSeconds: 10}}}
	lk := bandLookup(1000, map[Band]float64{BandNormal: 1})
	lk.Default = lk.States[0]

	tr, err := Run(&sc, lk, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	cr, err := ConstantRate(&sc, lk)
	if err != nil {
		t.Fatal(err)
	}

	if !near(tr.EndSeconds, 145, 1e-9) || !near(cr, 145, 1e-9) {
		t.Fatalf("timeline %v s, constant rate %v s, want 145 s", tr.EndSeconds, cr)
	}
}
