package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Vilsol/go-pob/builds"
	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/result"
)

// brandBuild is a corpus build whose Full DPS is almost all Penance Brand beside a Flame Surge main skill.
const brandBuild = "0280-elementalist-fireball.xml"

// TestBrandBuildFights runs the brand build against a tier 16 map boss, the Config page's enemy and Uber Elder through
// the engine. The brand is on the timeline: the rotation's rate holds Penance Brand at the calc's rate, and every
// fight is killed. TTK_FIXTURES_RECORD=1 writes the results beside the engine's other fixtures. Read from the local
// corpus when it is there.
func TestBrandBuildFights(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "corpus-"+raw.LatestVersion, brandBuild)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("no corpus build %s", path)
	}

	if err := gameData(); err != nil {
		t.Fatal(err)
	}

	b, err := builds.ParseBuild(data)
	if err != nil {
		t.Fatal(err)
	}

	mapBoss := tierSixteen("Tier 16 map boss", "unique", enemy.Encounter{})
	mapBoss.Enemy.MapBoss = new(bool)
	*mapBoss.Enemy.MapBoss = true

	sm := NewSim(simTables)
	r := NewRunner(sm, raw.LatestVersion)

	for _, c := range []struct {
		file  string
		saved enemy.Encounter
	}{{"brand-map-boss", mapBoss}, {"brand-config-enemy", ConfigEnemy()}, {"brand-uber-elder", uberElder()}} {
		calcs, start := sm.cache.Calcs(), time.Now()
		res, _ := simRunToEnd(t, r, b, c.saved, result.ModeAveraged)
		t.Logf("%s: %d calcs, %v", c.saved.Name, sm.cache.Calcs()-calcs, time.Since(start).Round(time.Millisecond))

		if err := result.Validate(res); err != nil {
			t.Fatalf("%s: the result fails the validator:\n%v", c.saved.Name, err)
		}

		f := res.Averaged
		flat := f.PoolDamage / res.Reference.SidebarDPS
		t.Logf("%s: pool %.0f, %s %.0f, against it %.0f, rotation %.0f; killed %v at %.2f s, flat %.3f s, vs flat %.2f",
			c.saved.Name, f.PoolDamage, res.Reference.SidebarLabel, res.Reference.SidebarDPS, res.Reference.ConfigDPS, res.Reference.RotationDPS,
			f.Killed, f.DeadSeconds, flat, f.DeadSeconds/flat)

		for _, row := range f.Dead.Rows {
			t.Logf("  %-34s %+9.3f s", row.Label, row.Seconds)

			for _, p := range row.Parts {
				if len(row.Parts) > 1 {
					t.Logf("      %-70s %+9.3f s", p.Label, p.Seconds)
				}
			}
		}

		for _, e := range res.Rotation {
			if e.Role == result.RoleBrand && !nearly(e.ScheduledDPS, e.CalcDPS, 1e-9) {
				t.Errorf("%s: %s scheduled at %v, the calc's %v", c.saved.Name, e.Skill, e.ScheduledDPS, e.CalcDPS)
			}
		}

		if !f.Killed {
			t.Errorf("%s: not killed in %v s", c.saved.Name, f.EndSeconds)
		}

		if os.Getenv("TTK_FIXTURES_RECORD") == "1" {
			out, err := json.MarshalIndent(res, "", " ")
			if err != nil {
				t.Fatal(err)
			}

			name := filepath.Join("..", "result", "testdata", "engine", c.file+".json")
			if err := os.WriteFile(name, append(out, '\n'), 0o600); err != nil {
				t.Fatal(fmt.Errorf("write %s: %w", name, err))
			}
		}
	}
}

func nearly(a, b, rel float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}

	m := a
	if b > m {
		m = b
	}

	return d <= rel*m
}
