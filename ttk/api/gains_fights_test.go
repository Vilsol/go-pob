package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/builds"
	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/result"
)

// TTK_GAINS_FIGHTS="<corpus build> ..." runs each build against a tier 16 map boss and Uber Elder through the
// engine and prints the kill time, the time against the sidebar's rate, the account's rows and the owned counts.
func TestGainsFights(t *testing.T) {
	names := strings.Fields(os.Getenv("TTK_GAINS_FIGHTS"))
	if len(names) == 0 {
		t.Skip("set TTK_GAINS_FIGHTS to the corpus builds to fight")
	}

	if err := gameData(); err != nil {
		t.Fatal(err)
	}

	mapBoss := tierSixteen("Tier 16 map boss", "unique", enemy.Encounter{})
	mapBoss.Enemy.MapBoss = new(bool)
	*mapBoss.Enemy.MapBoss = true

	for _, name := range names {
		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "corpus-"+raw.LatestVersion, name))
		if err != nil {
			t.Fatal(err)
		}

		b, err := builds.ParseBuild(data)
		if err != nil {
			t.Fatal(err)
		}

		r := NewRunner(NewSim(simTables), raw.LatestVersion)

		for _, saved := range []enemy.Encounter{mapBoss, uberElder()} {
			res, _ := simRunToEnd(t, r, b, saved, result.ModeAveraged)
			if err := result.Validate(res); err != nil {
				t.Fatalf("%s %s: the result fails the validator:\n%v", name, saved.Name, err)
			}

			f := res.Averaged
			flat := f.PoolDamage / res.Reference.SidebarDPS
			t.Logf("FIGHT %s | %s | killed %v at %.3f s | flat %.3f s | vs flat %.2f", name, saved.Name, f.Killed, f.DeadSeconds, flat, f.DeadSeconds/flat)

			for _, row := range f.Dead.Rows {
				t.Logf("ROW %s | %s | %-40s %+9.3f s", name, saved.Name, row.Label, row.Seconds)
			}

			for _, o := range res.Owned {
				if o.SimulatedMeanValue != nil {
					t.Logf("COUNT %s | %s | %s Config %s mean %.3f", name, saved.Name, o.ID, o.ConfigValue, *o.SimulatedMeanValue)
				}
			}
		}
	}
}
