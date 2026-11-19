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

// TTK_FIXTURES_RECORD=1 rewrites the result package's engine-made fixtures from a committed build.
const recordEnv = "TTK_FIXTURES_RECORD"

const fixtureBuild = "10.xml"

func fixturePath(name string) string {
	return filepath.Join("..", "result", "testdata", name+".json")
}

// fixtureEnemy evades often enough for the sampled fights to miss.
func fixtureEnemy(life float64) Enemy {
	e := testBoss(life)
	e.Evasion = utils.Ptr(25000.0)

	return e
}

func fixtureRun(t *testing.T, name string, setup Setup) *result.Result {
	t.Helper()

	b := loadBuild(t, committedBuild(fixtureBuild))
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

	return out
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
	}

	for _, name := range []string{"two-hit", "four-minute", "ranged", "not-killed"} {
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

		if r.Fingerprint.Engine != EngineVersion || len(r.Rotation) != 1 || r.Rotation[0].Skill != "Frost Blades" {
			t.Errorf("%s is not an engine result on the committed build: %+v %+v", name, r.Fingerprint, r.Rotation)
		}

		if err := result.Validate(&r); err != nil {
			t.Errorf("%s fails the validator:\n%v", name, err)
		}
	}
}
