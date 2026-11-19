package sim

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/ttk/simref"
)

// foldedLookup is a skill whose empowered actions deal twice: folded effect 0 on doubles every hit, off keeps it,
// Config's average is linear in the uptime.
func foldedLookup(f Folded) *StaticLookup {
	base := synth(1000, 0.25, 1, 0)

	return &StaticLookup{States: map[State]*Outputs{
		State(0).WithFolded(0, 0):              base,
		State(0).WithFolded(0, 1):              scaledOut(base, 2),
		State(0).WithFolded(0, FoldedAveraged): scaledOut(base, 1+f.UptimeFraction),
	}}
}

// A folded effect's schedule: three empowered actions in every 2-s cycle of eight actions is the calc's 3/8 uptime,
// so a fight of whole cycles deals the averaged rate exactly, and the reference schedules the same.
func TestFoldedEffectConverges(t *testing.T) {
	f := Folded{ID: FoldedTrack("test"), Label: "Test exert", Key: "TestUpTimeRatio", Count: 3, CycleSeconds: 2, Uses: 1, UptimeFraction: 3.0 / 8}
	sc := Scenario{PoolDamage: unlimitedPool, LifeDamage: unlimitedPool, CapSeconds: 200.1, Folded: []Folded{f}}
	lk := foldedLookup(f)

	tr, err := Run(&sc, lk, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	cfg, _ := lk.Outputs(sc.ConfigState())
	if got := tr.damageIn(0, 200) / 200; !near(got, cfg.DPS(), 1e-12) {
		t.Fatalf("200 s of whole cycles deal %v a second, the calc's average %v", got, cfg.DPS())
	}

	on := 0.0
	for _, iv := range tr.Folded[0] {
		on += iv.OnFraction * (math.Min(iv.EndSeconds, 200) - math.Min(iv.StartSeconds, 200))
	}

	if !near(on, 75, 1e-9) {
		t.Fatalf("on for %v s of the first 200, want 75", on)
	}

	sc.PoolDamage, sc.LifeDamage = 1.3e5, 1.3e5

	tr, err = Run(&sc, lk, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	ref := simref.Expected(new(reference(&sc, lk.States)), refStep)
	if ref.Killed != tr.Killed || math.Abs(ref.Seconds-tr.EndSeconds) > 2*refStep || ref.Actions != tr.Actions {
		t.Fatalf("averaged fight %v (%d actions) against the reference's %v (%d actions)", tr.EndSeconds, tr.Actions, ref.Seconds, ref.Actions)
	}

	req := request(sc, lk)
	r := mustSimulate(t, req).Result()

	for _, row := range r.Averaged.Dead.Rows {
		if row.Cause == f.ID {
			t.Logf("%s: %.4f s over %d stretches off", row.Label, row.Seconds, row.Repeats)
		}
	}
}

// The convergence case on builds that use them: the timeline's long-run hit rate with the effect scheduled, every
// other owned state held at Config's, equals the calc's average over the uptime, within one cycle's empowered
// actions over the fight and the calc's own departure from linear in the uptime, which this reports. Read from the
// local corpus when it is there.
func TestFoldedEffectsConvergeOnBuilds(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "corpus-"+raw.LatestVersion)
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("no corpus at %s", dir)
	}

	for _, name := range []string{"0065-chieftain-tectonic-slam.xml", "0069-berserker-boneshatter.xml", "0040-trickster-exsanguinate-of-transmission.xml"} {
		b := loadBuild(t, filepath.Join(dir, name))

		req, err := Prepare(b, Setup{Encounter: result.Encounter{Name: "unlimited"}, Enemy: testBoss(1e9)})
		if err != nil {
			t.Fatal(err)
		}

		sc := req.Scenario
		for _, o := range req.Owned {
			if o.Track != "" && len(o.ID) > 7 && o.ID[:7] == "folded:" || len(o.ID) > 15 && o.ID[:15] == "folded-averaged" {
				t.Logf("%s: owned %q simulated %v (%s)", name, o.Label, o.Simulated, o.ConfigValue)
			}
		}

		if len(sc.Folded) == 0 {
			if name == "0040-trickster-exsanguinate-of-transmission.xml" {
				// Its hits come at 0.36 a second and its casts at 1.97: the calc's pact uptimes count casts.
				said := false
				for _, o := range req.Owned {
					said = said || strings.Contains(o.Label, "counts its empowered uses at the cast rate")
				}

				if !said {
					t.Errorf("%s: the pacts stay averaged without the reason", name)
				}

				continue
			}

			t.Fatalf("%s: no folded effect kept", name)
		}

		const seconds = 7200

		sc.PoolDamage, sc.LifeDamage, sc.CapSeconds, sc.Rotation = unlimitedPool, unlimitedPool, seconds, false
		sc.HoldValue = sc.ConfigState()
		sc.HoldMask = sc.HoldEverything()

		for k := range sc.Folded {
			sc.HoldMask = sc.HoldMask.WithFolded(k, 0)
		}

		tr, err := Run(&sc, req.Lookup, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		hits := 0.0
		for _, h := range tr.hits {
			hits += h.damage
		}

		rate := hits / seconds
		cfg, err := req.Lookup.Outputs(sc.ConfigState())
		if err != nil {
			t.Fatal(err)
		}

		// The linear average: each effect's own on and off calcs weighted by its uptime, the others at Config's.
		lin, bound := cfg.HitDPS, 0.0
		for k, f := range sc.Folded {
			off, _ := req.Lookup.Outputs(sc.ConfigState().WithFolded(k, 0))
			on, _ := req.Lookup.Outputs(sc.ConfigState().WithFolded(k, 1))
			lin += off.HitDPS + f.UptimeFraction*(on.HitDPS-off.HitDPS) - cfg.HitDPS
			bound += (f.Count*f.Uses + 1) * math.Abs(on.HitDPS-off.HitDPS) * turnsSeconds(cfg, 0) / seconds
			t.Logf("%s: %s uptime %.4f, %g a use every %.3f s", name, f.Label, f.UptimeFraction, f.Count*f.Uses, f.CycleSeconds)
		}

		t.Logf("%s: timeline %.6g, linear %.6g (%+.2e), calc %.6g (calc against linear %+.2e), bound %.2e", name, rate, lin, rate/lin-1, cfg.HitDPS, cfg.HitDPS/lin-1, bound/lin)

		if math.Abs(rate-lin) > bound {
			t.Errorf("%s: the timeline's %v against the uptime average %v, beyond %v", name, rate, lin, bound)
		}
	}
}
