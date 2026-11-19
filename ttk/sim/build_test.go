package sim

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Vilsol/go-pob/builds"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/utils"
)

func loadBuild(t testing.TB, path string) *pob.PathOfBuilding {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	b, err := builds.ParseBuild(raw)
	if err != nil {
		t.Fatal(err)
	}

	return b
}

// testBoss is a custom enemy: a pinnacle-sized pool with ordinary boss defences.
func testBoss(life float64) Enemy {
	return Enemy{
		Name: "Test boss", Level: 84, LifeDamage: life,
		FireResist: utils.Ptr(50.0), ColdResist: utils.Ptr(50.0), LightningResist: utils.Ptr(50.0), ChaosResist: utils.Ptr(30.0),
		Armour: utils.Ptr(10000.0), Evasion: utils.Ptr(5000.0),
	}
}

func committedBuild(name string) string {
	return filepath.Join("..", "..", "testdata", "many-builds", name)
}

func TestRealBuildResultValidates(t *testing.T) {
	b := loadBuild(t, committedBuild("1.xml"))
	start := time.Now()

	req, err := Prepare(b, Setup{
		Encounter: result.Encounter{Name: "Test boss", Kind: result.KindBoss, Start: result.StartCold},
		Enemy:     testBoss(2e7), Run: "real", Mode: result.ModeFull, Seed: 1, Samples: 100, Columns: 120,
	})
	if err != nil {
		t.Fatal(err)
	}

	s, err := Simulate(req, Options{})
	if err != nil {
		t.Fatal(err)
	}

	r := s.Result()
	if err := result.Validate(r); err != nil {
		t.Fatalf("result fails the validator:\n%v", err)
	}

	t.Logf("%s: dead %.2f s, %d actions, %d states, %d calcs, %v", r.Rotation[0].Skill, r.Averaged.DeadSeconds, r.Averaged.Actions, len(r.States), req.Lookup.Calcs(), time.Since(start))
}

// Item 1: the state cache outlives a run, so the other start, holds and re-runs pay for no state twice.
func TestStateCacheOutlivesARun(t *testing.T) {
	b := loadBuild(t, committedBuild("1.xml"))
	cache := NewCache()
	setup := Setup{Encounter: result.Encounter{Name: "Test boss", Start: result.StartCold}, Enemy: testBoss(2e7), Cache: cache, Mode: result.ModeFull, Seed: 3, Samples: 50, Columns: 60}

	req, err := Prepare(b, setup)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := Simulate(req, Options{}); err != nil {
		t.Fatal(err)
	}

	cold := cache.Calcs()

	setup.Encounter.Start = result.StartWarm

	warm, err := Prepare(b, setup)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := Simulate(warm, Options{}); err != nil {
		t.Fatal(err)
	}

	again := cache.Calcs() - cold
	t.Logf("cold run %d calcs, warm run after it %d more", cold, again)

	if again >= cold {
		t.Fatalf("the warm run paid %d calcs after the cold run's %d: the cache did not carry over", again, cold)
	}

	setup.Cache = NewCache()

	fresh, err := Prepare(b, setup)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := Simulate(fresh, Options{}); err != nil {
		t.Fatal(err)
	}

	if setup.Cache.Calcs() <= again {
		t.Fatalf("a warm run on a fresh cache paid %d calcs, no more than the %d it paid after the cold run", setup.Cache.Calcs(), again)
	}
}

// Item 6: progress reports states visited and samples, a cancel stops the run, windows carry an account,
// and ranged inputs run at their bounds.
func TestRunPlumbing(t *testing.T) {
	b := loadBuild(t, committedBuild("10.xml"))
	setup := Setup{
		Encounter: result.Encounter{Name: "Ranged boss"}, Enemy: testBoss(0), Mode: result.ModeFull, Seed: 9, Samples: 40, Columns: 60,
		Life:         &LifeRange{Low: 3e7, Nominal: 4e7, High: 6e7, Why: "test", Settle: "test"},
		EnergyShield: &LifeRange{Low: 0, Nominal: 1e6, High: 2e6, Why: "test", Settle: "test"},
	}

	req, err := Prepare(b, setup)
	if err != nil {
		t.Fatal(err)
	}

	var seen []result.Progress

	s, err := Simulate(req, Options{Progress: func(p result.Progress) { seen = append(seen, p) }})
	if err != nil {
		t.Fatal(err)
	}

	r := s.Result()
	if err := result.Validate(r); err != nil {
		t.Fatalf("result fails the validator:\n%v", err)
	}

	if len(seen) == 0 || seen[0].Phase != result.PhaseAveraged || seen[0].StatesVisited == 0 || seen[len(seen)-1].SamplesDone != 40 {
		t.Fatalf("progress %+v", seen)
	}

	if r.Ranged == nil || len(r.Ranged.Inputs) != 2 || r.Ranged.AllLow.DeadSeconds >= r.Ranged.AllHigh.DeadSeconds {
		t.Fatalf("ranged %+v", r.Ranged)
	}

	for _, ref := range []result.FightRef{
		{Kind: result.FightAveraged},
		{Kind: result.FightSampled, Seed: r.Sampled.MedianSeed},
		{Kind: result.FightSampled, Seed: r.Sampled.SlowSeed},
		{Ranged: result.AllInputs, Bound: result.BoundHigh},
	} {
		w, err := s.Window(result.TraceQuery{Fight: ref, StartSeconds: 1, EndSeconds: 3, Columns: 30})
		if err != nil {
			t.Fatal(err)
		}

		if w.Account == nil || len(w.Ledgers) != 1 || len(w.PoolMinDamage) != 30 || len(w.Buckets) == 0 {
			t.Fatalf("%+v: window without its account, buckets or columns", ref)
		}

		if f := r.Averaged; ref.Ranged == "" && ref.Kind == result.FightAveraged {
			if err := result.ValidateWindow(r, f, &w); err != nil {
				t.Fatalf("%+v: the window fails the validator:\n%v", ref, err)
			}
		}

		if ref.Ranged == "" && (w.Band == nil || w.Band.Columns != 30 || w.Band.StartSeconds != 1 || w.Band.EndSeconds != 3 || w.Band.P5Damage[29] > w.Band.P95Damage[29]) {
			t.Fatalf("%+v: the band does not follow the window: %+v", ref, w.Band)
		}
	}

	stop := make(chan struct{})
	close(stop)

	cancelled, err := Simulate(req, Options{Cancel: stop})
	if err == nil || cancelled.Result().Status.Outcome != result.OutcomeCancelled {
		t.Fatalf("a cancelled run returned %v with outcome %s", err, cancelled.Result().Status.Outcome)
	}
}
