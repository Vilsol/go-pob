package sim

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Vilsol/go-pob/ttk/result"
)

// What runs cost: TTK_COST=<build>[,<build>] times, per build, one full single-enemy run (200 samples), one full
// pack of twenty (three targets per action) and a ranking of the whole tree, each with a cache of its own, and
// reports calcs and wall time. Opt-in: it is a timing, to run alone on a quiet machine.
func TestRunCost(t *testing.T) {
	spec := os.Getenv("TTK_COST")
	if spec == "" {
		t.Skip("TTK_COST unset")
	}

	for _, name := range strings.Split(spec, ",") {
		b := loadBuild(t, committedBuild(name))

		start := time.Now()
		cache := NewCache()

		req, err := Prepare(b, Setup{Encounter: result.Encounter{Name: "Test boss"}, Enemy: testBoss(5e7), Cache: cache, Mode: result.ModeFull, Seed: 1, Samples: 200})
		if err != nil {
			t.Fatal(err)
		}

		prep := cache.Calcs()

		if _, err := Simulate(req, Options{}); err != nil {
			t.Fatal(err)
		}

		t.Logf("%s single enemy: %d calcs (%d in Prepare), %v", name, cache.Calcs(), prep, time.Since(start))

		_, action := configRateOf(t, req)
		start = time.Now()
		cache = NewCache()

		pack, err := PreparePack(b, Setup{Encounter: result.Encounter{Name: "Pack"}, Cache: cache, Mode: result.ModeFull, Seed: 1, Samples: 200},
			[]PackMember{{Label: "Brute", Enemy: packMonster("Brute", 3*action, 30), Count: 20}}, 3)
		if err != nil {
			t.Fatal(err)
		}

		ps, err := SimulatePack(pack, Options{})
		if err != nil {
			t.Fatal(err)
		}

		t.Logf("%s pack of twenty: %d calcs, %v, %.2f kills a second", name, cache.Calcs(), time.Since(start), ps.Result().Pack.KillsPerSecond)

		start = time.Now()
		whatIfs := TreeWhatIfs(b, 0)

		rk, err := Rank(req, whatIfs, RankOptions{})
		if err != nil {
			t.Fatal(err)
		}

		t.Logf("%s ranking of the tree: %d what-ifs, %d calcs, %v (timeline)", name, len(whatIfs), rk.Calcs, time.Since(start))
	}
}

func configRateOf(t *testing.T, req *Request) (float64, float64) {
	t.Helper()

	o, err := req.Lookup.Outputs(req.Scenario.ConfigState())
	if err != nil {
		t.Fatal(err)
	}

	return o.DPS(), o.ExpectedTurnDamage(0)
}
