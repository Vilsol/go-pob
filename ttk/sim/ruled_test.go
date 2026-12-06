package sim

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/ttk/result"
)

// ruledRun is a warm fight against unlimited life with every owned value held at Config's but the ruled counts,
// which run their rules: its main skill's long-run rates, and each ruled count's least.
func ruledRun(t *testing.T, req *Request, seconds float64) (rates, map[string]float64) {
	t.Helper()

	sc := req.Scenario
	sc.Warm, sc.Rotation = true, false
	sc.PoolDamage, sc.LifeDamage, sc.CapSeconds = unlimitedPool, unlimitedPool, seconds
	sc.HoldMask, sc.HoldValue = sc.HoldEverything(), sc.ConfigState()

	for k, r := range sc.Stacks {
		if r.ruled() {
			sc.HoldMask = sc.HoldMask.WithStack(k, 0)
		}
	}

	o, err := req.Lookup.Outputs(sc.ConfigState())
	if err != nil {
		t.Fatal(err)
	}

	tr, err := Run(&sc, req.Lookup, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	least := map[string]float64{}

	for k, r := range sc.Stacks {
		if !r.ruled() {
			continue
		}

		least[r.ID] = math.Inf(1)
		for _, st := range tr.Stacks[k] {
			least[r.ID] = math.Min(least[r.ID], st.Value)
		}
	}

	var main []hitRec

	for _, h := range tr.hits {
		if h.skill == 0 {
			main = append(main, h)
		}
	}

	tr.hits = main

	r, err := mainRates(tr, o, 0)
	if err != nil {
		t.Fatal(err)
	}

	return r, least
}

// Gate 1 for each ruled count on a build: a warm fight whose rule sustains Config's count converges to the
// calc's DPS at that count. sustains names the builds whose rule must sustain it.
func ruledConverges(t *testing.T, path string, sustains map[string]bool) {
	t.Helper()

	req, err := Prepare(loadBuild(t, path), testSetup())
	if err != nil {
		t.Fatal(err)
	}

	r, least := ruledRun(t, req, 120)
	name := filepath.Base(path)

	if len(least) == 0 {
		t.Fatalf("%s: no ruled count", name)
	}

	for _, st := range req.Scenario.Stacks {
		if !st.ruled() {
			continue
		}

		held := least[st.ID] >= float64(st.Config)-1e-9
		t.Logf("%s %s: Config %d, least %.3f over 120 s; hits %.9g against the calc's %.9g (%+.2e)", name, st.ID, st.Config, least[st.ID], r.hits, r.o.HitDPS, r.hits/r.o.HitDPS-1)

		if sustains[st.ID] && !held {
			t.Errorf("%s %s: the rule does not sustain Config's %d (least %.3f)", name, st.ID, st.Config, least[st.ID])
		}

		if held && math.Abs(r.hits/r.o.HitDPS-1) > convergenceTolerance {
			t.Errorf("%s %s: sustained, but hits %.9g against the calc's %.9g", name, st.ID, r.hits, r.o.HitDPS)
		}
	}
}

func TestRuledChargesConvergeOnCommittedBuilds(t *testing.T) {
	for name, sustains := range map[string]map[string]bool{
		"16.xml": {RuledTrack("power"): true},
		"13.xml": {RuledTrack("frenzy"): true},
		"12.xml": {},
		"11.xml": {},
		"5.xml":  {},
	} {
		ruledConverges(t, committedBuild(name), sustains)
	}
}

// The other families sit on corpus builds: rage on melee hits, withered stacks every second, power charges for
// mana spent, Cyclone of Tumult's stages.
func TestRuledCountsConvergeOnCorpusBuilds(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "corpus-"+raw.LatestVersion)
	if _, err := os.Stat(dir); err != nil {
		t.Skip("no local corpus")
	}

	for name, sustains := range map[string]map[string]bool{
		"0018-berserker-heavy-strike.xml":             {RuledTrack("rage"): true},
		"0005-occultist-vaal-double-strike.xml":       {RuledTrack("wither"): true},
		"0036-elementalist-incinerate-of-venting.xml": {},
		"0215-slayer-cyclone-of-tumult.xml":           {RuledTrack("stages"): true},
	} {
		ruledConverges(t, filepath.Join(dir, name), sustains)
	}
}

// A cold fight on a committed charge build builds its charges by rule, and the account says what not having
// them yet cost.
func TestRuledChargesBuildInAColdFight(t *testing.T) {
	req, err := Prepare(loadBuild(t, committedBuild("11.xml")), Setup{Encounter: result.Encounter{Name: "Test boss", Start: result.StartCold}, Enemy: testBoss(3e7), Mode: result.ModeFull, Seed: 4, Samples: 30, Columns: 60})
	if err != nil {
		t.Fatal(err)
	}

	r := mustSimulate(t, req).Result()
	id := RuledTrack("power")
	row := rowSeconds(r.Averaged.Dead, id)

	var mean *float64

	for _, o := range r.Owned {
		if o.ID == id && o.Simulated {
			mean = o.SimulatedMeanValue
		}
	}

	if mean == nil || row <= 0 || *mean >= 3 {
		t.Fatalf("power charge row %v s, mean %v", row, mean)
	}

	t.Logf("%s: dead %.3f s, power charges below Config's for %.3f s, mean %.3f of 3", req.Skill, r.Averaged.DeadSeconds, row, *mean)
}

// Cyclone of Tumult gains a stage every 400 ms of channelling by its own stat: a cold fight reaches its most at
// (most - 1) × 0.4 s.
func TestRuledStagesRampAtTheSkillsInterval(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "corpus-"+raw.LatestVersion, "0215-slayer-cyclone-of-tumult.xml")
	if _, err := os.Stat(path); err != nil {
		t.Skip("no local corpus")
	}

	req, err := Prepare(loadBuild(t, path), testSetup())
	if err != nil {
		t.Fatal(err)
	}

	sc := req.Scenario
	sc.CapSeconds = 10

	tr, err := Run(&sc, req.Lookup, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	for k, r := range sc.Stacks {
		if r.ID != RuledTrack("stages") {
			continue
		}

		want := float64(r.Cap-1) * 0.4
		t.Logf("stages %d to %d, at their most at %.6f s (steps %v)", r.Floor, r.Cap, tr.StackCaps[k], tr.Stacks[k])

		if math.Abs(tr.StackCaps[k]-want) > 1e-9 || tr.Stacks[k][0].Value != 1 {
			t.Fatalf("stages at their most at %v s, want %v; steps %v", tr.StackCaps[k], want, tr.Stacks[k])
		}

		return
	}

	t.Fatal("no stage count")
}

// countingLookup notes the states asked for while on.
type countingLookup struct {
	Lookup
	seen map[State]bool
	on   bool
	new  int
}

func (l *countingLookup) Outputs(s State) (*Outputs, error) {
	if !l.seen[s] {
		l.seen[s] = true

		if l.on {
			l.new++
		}
	}

	return l.Lookup.Outputs(s)
}

// The 200 sampled fights of a run pay at most one calc per state no earlier fight of the run visited: a count's
// states are calculated once per run, through the run's cache, however many fights visit them.
func TestRuledCountsPayOneCalcPerStatePerRun(t *testing.T) {
	for _, name := range []string{"11.xml", "16.xml", "13.xml"} {
		cache := NewCache()

		req, err := Prepare(loadBuild(t, committedBuild(name)), Setup{
			Encounter: result.Encounter{Name: "Test boss", Start: result.StartCold}, Enemy: testBoss(3e7),
			Mode: result.ModeFull, Seed: 7, Samples: 200, Columns: 120, Cache: cache,
		})
		if err != nil {
			t.Fatal(err)
		}

		lk := &countingLookup{Lookup: req.Lookup, seen: map[State]bool{}}
		req.Lookup = lk

		var start, end int

		if _, err := Simulate(req, Options{Progress: func(p result.Progress) {
			switch {
			case p.Phase == result.PhaseAveraged:
				lk.on, start = true, cache.Calcs()
			case p.Phase == result.PhaseSampled && p.SamplesDone == p.SamplesTotal && lk.on:
				lk.on, end = false, cache.Calcs()
			}
		}}); err != nil {
			t.Fatal(err)
		}

		t.Logf("%s: the sampled fights visited %d new states and paid %d calcs", name, lk.new, end-start)

		if end-start > lk.new {
			t.Errorf("%s: %d calcs for %d new states", name, end-start, lk.new)
		}
	}
}
