package sim

import (
	"testing"

	"github.com/Vilsol/go-pob/ttk/result"
)

// The levers of a long fight read off the averaged fight: 41 hits of 1000 every 0.25 s kill 40500. 1.25% more
// damage kills in 40, 1.22% less still kills in 41, and a culling hit at 10% of life ends it after 37.
func TestLeversOfALongFight(t *testing.T) {
	sc := Scenario{PoolDamage: 40500, LifeDamage: 40500, CapSeconds: 600}
	s := mustSimulate(t, request(sc, &StaticLookup{Default: synth(1000, 0.25, 1, 0)}))
	r := s.Result()
	lv := r.Levers

	if r.Hits.Exact || r.Averaged.Actions != 41 {
		t.Fatalf("exact %v, %d actions", r.Hits.Exact, r.Averaged.Actions)
	}

	if len(lv.Breakpoints) == 0 || !near(lv.Breakpoints[0].MoreDamageFraction, 40500.0/40000-1, 1e-6) || lv.Breakpoints[0].ToSeconds != 10 {
		t.Fatalf("breakpoints %+v", lv.Breakpoints)
	}

	if !near(lv.SlackFraction, 1-40500.0/41000, 1e-6) {
		t.Fatalf("slack %v, want %v", lv.SlackFraction, 1-40500.0/41000)
	}

	if !near(lv.CullingSavedSeconds, 1, 1e-12) {
		t.Fatalf("a culling hit saves %v s, want 1", lv.CullingSavedSeconds)
	}

	for _, row := range r.Averaged.Dead.Rows {
		if row.Kind == "" {
			t.Errorf("row %s has no kind", row.Cause)
		}
	}

	if lv.FlippedStart != result.StartWarm || lv.FlippedSavedSeconds != 0 {
		t.Fatalf("flipped %s saves %v", lv.FlippedStart, lv.FlippedSavedSeconds)
	}
}

// The enemy's values that differ from Config's are listed with the option each replaces.
func TestEnemyDifferences(t *testing.T) {
	b := loadBuild(t, committedBuild("1.xml"))

	req, err := Prepare(b, testSetup())
	if err != nil {
		t.Fatal(err)
	}

	cfg := configInputs(b)
	if len(req.EnemyDiffs) == 0 {
		t.Fatal("no enemy value differs from Config")
	}

	for _, d := range req.EnemyDiffs {
		t.Logf("%-22s %-22s config %q encounter %v", d.Label, d.ConfigOption, cfg[d.ConfigOption], d.EncounterValue)

		if !d.ConfigDefault && d.ConfigValue == d.EncounterValue {
			t.Errorf("%s does not differ: %v", d.Label, d.ConfigValue)
		}

		if d.ConfigOption != "" && d.ConfigDefault != (cfg[d.ConfigOption] == "") {
			t.Errorf("%s: default %v, Config has %q", d.Label, d.ConfigDefault, cfg[d.ConfigOption])
		}
	}
}

// A brushed window's ghosts are a baseline run's lines at the window's own columns: against itself they are the
// window's own least pool and committed damage; against a run with half the damage they sit above it, and the
// window validates.
func TestWindowGhostsFollowTheBaseline(t *testing.T) {
	sc := Scenario{PoolDamage: 60000, LifeDamage: 60000, CapSeconds: 600}
	strong := mustSimulate(t, request(sc, &StaticLookup{Default: synth(1000, 0.25, 1, 0)}))
	weak := mustSimulate(t, request(sc, &StaticLookup{Default: synth(500, 0.25, 1, 0)}))

	f := strong.Result().Averaged
	q := result.TraceQuery{Fight: result.FightRef{Run: "test", Kind: result.FightAveraged}, StartSeconds: 2, EndSeconds: 9, Columns: 28}

	self, err := strong.WindowWithBaseline(q, strong)
	if err != nil {
		t.Fatal(err)
	}

	for k := range self.Columns {
		if self.GhostPoolDamage[k] != self.PoolMinDamage[k] || self.GhostCommittedDamage[k] != self.CommittedMinDamage[k] {
			t.Fatalf("column %d: ghost %v / %v against itself, the window's %v / %v", k, self.GhostPoolDamage[k], self.GhostCommittedDamage[k], self.PoolMinDamage[k], self.CommittedMinDamage[k])
		}
	}

	w, err := strong.WindowWithBaseline(q, weak)
	if err != nil {
		t.Fatal(err)
	}

	if err := result.ValidateWindow(strong.Result(), f, &w); err != nil {
		t.Fatalf("window fails the validator:\n%v", err)
	}

	above := 0

	for k := range w.Columns {
		if w.GhostPoolDamage[k] < w.PoolMinDamage[k] {
			t.Fatalf("column %d: the weaker baseline's pool %v is below this run's %v", k, w.GhostPoolDamage[k], w.PoolMinDamage[k])
		}

		if w.GhostPoolDamage[k] > w.PoolMaxDamage[k] {
			above++
		}
	}

	if above == 0 {
		t.Fatal("the weaker baseline's ghost never sits above this run's pool")
	}
}
