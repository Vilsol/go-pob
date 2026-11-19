package sim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/utils"
)

// TTK_FIXTURES_RECORD=1 rewrites the engine's results under the result package's testdata/engine from committed
// builds. The fixtures directly in testdata are frozen copies the page's tests pin; this test never writes them.
const recordEnv = "TTK_FIXTURES_RECORD"

const (
	fixtureBuild = "10.xml"
	bossBuild    = "1.xml"
)

func fixturePath(name string) string {
	return filepath.Join("..", "result", "testdata", "engine", name+".json")
}

// fixtureEnemy evades often enough for the sampled fights to miss.
func fixtureEnemy(life float64) Enemy {
	e := testBoss(life)
	e.Evasion = utils.Ptr(25000.0)

	return e
}

func fixtureRun(t *testing.T, name string, setup Setup) *result.Result {
	t.Helper()

	return fixtureRunOn(t, fixtureBuild, name, setup)
}

func fixtureRunOn(t *testing.T, build, name string, setup Setup) *result.Result {
	t.Helper()

	b := loadBuild(t, committedBuild(build))
	setup.Run, setup.Mode, setup.Seed = name, result.ModeFull, 1

	req, err := Prepare(b, setup)
	if err != nil {
		t.Fatal(err)
	}

	s, err := Simulate(req, Options{})
	if err != nil {
		t.Fatal(err)
	}

	return s.Result()
}

// configRate reads the build's Config-state rate and one action's damage against the fixture enemy.
func configRate(t *testing.T) (float64, float64) {
	t.Helper()

	req, err := Prepare(loadBuild(t, committedBuild(fixtureBuild)), Setup{Encounter: result.Encounter{Name: "probe"}, Enemy: fixtureEnemy(1e7)})
	if err != nil {
		t.Fatal(err)
	}

	o, err := req.Lookup.Outputs(req.Scenario.ConfigState())
	if err != nil {
		t.Fatal(err)
	}

	return o.DPS(), o.ExpectedTurnDamage(0)
}

func engineFixtures(t *testing.T) map[string]*result.Result {
	t.Helper()

	rate, action := configRate(t)
	boss := func(name string) result.Encounter {
		return result.Encounter{Name: name, Kind: result.KindBoss, Start: result.StartCold, Enemy: result.EnemyRef{ID: "custom", AreaLevel: 84}}
	}

	out := map[string]*result.Result{}

	pool := 1.6 * action
	out["two-hit"] = fixtureRun(t, "two-hit", Setup{Encounter: boss("Custom monster, two hits"), Enemy: fixtureEnemy(pool)})

	// Four minutes once flask downtime is in: scale the pool by one averaged run.
	long := rate * 240
	first := fixtureRun(t, "four-minute", Setup{Encounter: boss("Custom pinnacle, long fight"), Enemy: fixtureEnemy(long), Samples: 60})
	long *= 240 / first.Averaged.DeadSeconds
	out["four-minute"] = fixtureRun(t, "four-minute", Setup{Encounter: boss("Custom pinnacle, long fight"), Enemy: fixtureEnemy(long), Samples: 60})

	life := rate * 20
	out["ranged"] = fixtureRun(t, "ranged", Setup{
		Encounter: boss("Custom boss, life known as a range"), Enemy: fixtureEnemy(life),
		Life:         &LifeRange{Low: 0.75 * life, Nominal: life, High: 1.5 * life, Why: "two readings of the life tables disagree", Settle: "an in-game kill-time test"},
		EnergyShield: &LifeRange{Low: 0, Nominal: 0.1 * life, High: 0.2 * life, Why: "the energy shield constant is read from PoB, not checked in game", Settle: "the boss's energy shield bar in game"},
	})

	out["not-killed"] = fixtureRun(t, "not-killed", Setup{Encounter: boss("Custom enemy beyond the cap"), Enemy: fixtureEnemy(rate * 2000)})

	// No stock boss's sheet entry has phases yet, so this boss carries its own: half the pool, then 4 s immune.
	// A poison build, so the fight is lethal before it is dead.
	out["boss"] = fixtureRunOn(t, bossBuild, "boss", Setup{
		Encounter: boss("Custom boss with two phases"), Enemy: fixtureEnemy(1.5e7), Samples: 60,
		Phases: []Phase{
			{Name: "Phase 1", PoolFraction: 0.5, ImmuneSeconds: 4, Source: "the fixture's own phases"},
			{Name: "Phase 2", PoolFraction: 0.5, Source: "the fixture's own phases"},
		},
	})

	pack, err := PreparePack(loadBuild(t, committedBuild(fixtureBuild)), Setup{
		Encounter: result.Encounter{Name: "Custom pack of nine", Enemy: result.EnemyRef{ID: "custom", AreaLevel: 83}}, Run: "pack", Mode: result.ModeFull, Seed: 1,
	}, []PackMember{
		{Label: "Brute", Enemy: fixtureEnemy(2.5 * action), Count: 6},
		{Label: "Shaman", Enemy: fixtureEnemy(4 * action), Count: 3},
	}, 3)
	if err != nil {
		t.Fatal(err)
	}

	ps, err := SimulatePack(pack, Options{})
	if err != nil {
		t.Fatal(err)
	}

	out["pack"] = ps.Result()
	out["map"] = fixtureMap(t, pack, action, rate)

	return out
}

// fixtureMap is the standard map over the fixture's pack, a rare and a boss.
func fixtureMap(t *testing.T, pack *PackRequest, action, rate float64) *result.Result {
	t.Helper()

	b := loadBuild(t, committedBuild(fixtureBuild))
	encounters := map[string]Encounter{"pack": {Name: "Custom pack of nine", Pack: pack}}

	for _, e := range []struct {
		id, name string
		life     float64
	}{{"rare", "Custom rare", 12 * action}, {"boss", "Custom boss", 20 * rate}} {
		req, err := Prepare(b, Setup{Encounter: result.Encounter{Name: e.name}, Enemy: fixtureEnemy(e.life)})
		if err != nil {
			t.Fatal(err)
		}

		encounters[e.id] = Encounter{Name: e.name, Request: req}
	}

	r, err := MapIndex("Standard map", StandardMap("pack", "rare", "boss"), encounters, MovementSpeed(b))
	if err != nil {
		t.Fatal(err)
	}

	return r
}

// engineRanking ranks the tree's nearest what-ifs on a boss, the best four on the timeline and the rest estimated, and
// previews the best on the boss and a pack.
func engineRanking(t *testing.T) *result.Ranking {
	t.Helper()

	b := loadBuild(t, committedBuild(fixtureBuild))
	rate, action := configRate(t)

	boss, err := Prepare(b, Setup{Encounter: result.Encounter{Name: "Custom boss"}, Enemy: fixtureEnemy(20 * rate)})
	if err != nil {
		t.Fatal(err)
	}

	whatIfs := TreeWhatIfs(b, 1)
	if len(whatIfs) > 16 {
		whatIfs = whatIfs[:16]
	}

	rk, err := Rank(boss, whatIfs, RankOptions{Top: 4})
	if err != nil {
		t.Fatal(err)
	}

	pack, err := PreparePack(b, Setup{Encounter: result.Encounter{Name: "Custom pack"}}, []PackMember{{Label: "Brute", Enemy: fixtureEnemy(2.5 * action), Count: 6}}, 3)
	if err != nil {
		t.Fatal(err)
	}

	for _, w := range whatIfs {
		if w.Label != rk.Rows[0].WhatIf {
			continue
		}

		pv, err := Preview(w, []Encounter{{Name: "Custom boss", Request: boss}, {Name: "Custom pack", Pack: pack}})
		if err != nil {
			t.Fatal(err)
		}

		rk.Previews = append(rk.Previews, pv)
	}

	return rk
}

func encodeFixture(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return nil, fmt.Errorf("encode: %w", err)
	}

	return append(b, '\n'), nil
}

// Item 9: the result package's fixtures for these forms are real engine results on a committed build.
// The check does not compare values, which follow the calc; it checks they are the engine's and validate.
func TestEngineFixtures(t *testing.T) {
	if os.Getenv(recordEnv) == "1" {
		for name, r := range engineFixtures(t) {
			if err := result.Validate(r); err != nil {
				t.Fatalf("%s fails the validator:\n%v", name, err)
			}

			data, err := encodeFixture(r)
			if err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(fixturePath(name), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}

		rk := engineRanking(t)
		if err := result.ValidateRanking(rk); err != nil {
			t.Fatalf("ranking fails the validator:\n%v", err)
		}

		data, err := encodeFixture(rk)
		if err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(fixturePath("ranking"), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	checkRankingFixture(t)

	for _, name := range []string{"two-hit", "four-minute", "ranged", "not-killed", "boss", "pack", "map"} {
		data, err := os.ReadFile(fixturePath(name))
		if err != nil {
			t.Fatal(err)
		}

		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()

		var r result.Result
		if err := dec.Decode(&r); err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if name == "map" {
			if r.Map == nil || len(r.Map.Lines) == 0 {
				t.Errorf("map is not an engine map index: %+v", r.Map)
			}

			if err := result.Validate(&r); err != nil {
				t.Errorf("%s fails the validator:\n%v", name, err)
			}

			continue
		}

		skill := map[bool]string{false: "Frost Blades", true: "Poisonous Concoction"}[name == "boss"]
		if r.Fingerprint.Engine != EngineVersion || len(r.Rotation) != 1 || r.Rotation[0].Skill != skill || (name == "pack") != (r.Pack != nil) {
			t.Errorf("%s is not an engine result on the committed build: %+v %+v", name, r.Fingerprint, r.Rotation)
		}

		if err := result.Validate(&r); err != nil {
			t.Errorf("%s fails the validator:\n%v", name, err)
		}
	}
}

// checkRankingFixture checks the recorded ranking is the engine's and validates.
func checkRankingFixture(t *testing.T) {
	t.Helper()

	data, err := os.ReadFile(fixturePath("ranking"))
	if err != nil {
		t.Fatal(err)
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	var rk result.Ranking
	if err := dec.Decode(&rk); err != nil {
		t.Fatalf("ranking: %v", err)
	}

	if rk.Solver != result.SolverTimeline || len(rk.Rows) == 0 || len(rk.Previews) != 1 {
		t.Errorf("ranking is not an engine ranking: solver %q, %d rows, %d previews", rk.Solver, len(rk.Rows), len(rk.Previews))
	}

	// The page's tests need both a row run on the timeline and an estimated one, each with its id.
	kinds := map[bool]int{}
	for _, row := range rk.Rows {
		kinds[row.Estimate]++

		if row.ID == "" {
			t.Errorf("ranking row %q has no id", row.WhatIf)
		}
	}

	if kinds[true] == 0 || kinds[false] == 0 || rk.EstimateErrorSeconds <= 0 {
		t.Errorf("ranking holds %d run and %d estimated rows, error %v", kinds[false], kinds[true], rk.EstimateErrorSeconds)
	}

	if err := result.ValidateRanking(&rk); err != nil {
		t.Errorf("ranking fails the validator:\n%v", err)
	}
}
