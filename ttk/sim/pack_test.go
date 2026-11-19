package sim

import (
	"math"
	"testing"

	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/ttk/simref"
)

// packOf is a pack of count enemies of one kind, the fight against one of them being req.
func packOf(req *Request, count, targets int) *PackRequest {
	return &PackRequest{
		Run: "pack", Kinds: []PackKind{{Label: "Enemy", Count: count, Request: req}}, TargetsPerAction: targets,
		Reference: req.Reference, Mode: req.Mode, Seed: req.Seed, Samples: req.Samples, Columns: req.Columns,
	}
}

// packScenario is a short fight with a flask, damage over time and a cull, so a pack's player and enemy sides
// both have something to keep apart.
func packScenario() (Scenario, *StaticLookup) {
	base := withCull(withDot(synth(1000, 0.3, 0.9, 0.2), 300), 0.1)
	sc := Scenario{PoolDamage: 9000, LifeDamage: 8000, CapSeconds: 600, Warm: true, Bands: true, LowLifeFraction: 0.5,
		Toggles: []Toggle{flask("flask", 2, 10, 30, 1)}}
	states := map[State]*Outputs{}

	for _, band := range []Band{BandNormal, BandFull, BandLow} {
		states[State(0).WithBand(band)] = scaledOut(base, 0.8)
		states[State(0).WithBand(band).With(0, true)] = base
	}

	return sc, &StaticLookup{States: states}
}

// A pack of one is the fight against that one enemy, averaged and sampled.
func TestPackOfOneIsTheFight(t *testing.T) {
	sc, lk := packScenario()
	req := request(sc, lk)

	for _, mode := range []Mode{Expected, Sampled} {
		one, err := Run(&req.Scenario, lk, mode, 11)
		if err != nil {
			t.Fatal(err)
		}

		pk, err := runPack(packOf(req, 1, 3), mode, 11, false)
		if err != nil {
			t.Fatal(err)
		}

		mt := pk.Merged
		if mt.EndSeconds != one.EndSeconds || mt.LethalSeconds != one.LethalSeconds || mt.Actions != one.Actions || mt.Hits != one.Hits || len(mt.hits) != len(one.hits) {
			t.Fatalf("mode %d: pack of one dead %v lethal %v, %d actions %d hits; the fight %v %v, %d %d", mode, mt.EndSeconds, mt.LethalSeconds, mt.Actions, mt.Hits, one.EndSeconds, one.LethalSeconds, one.Actions, one.Hits)
		}

		for i := range one.hits {
			if mt.hits[i].damage != one.hits[i].damage || mt.hits[i].pool != one.hits[i].pool {
				t.Fatalf("mode %d: hit %d differs: %+v against %+v", mode, i, mt.hits[i], one.hits[i])
			}
		}
	}
}

// With as many targets as enemies, a pack of one kind dies in the time one of them does; with one target per
// action, each enemy takes one fight's time in turn, since the hit that kills one carries nothing to the next.
func TestPackLimits(t *testing.T) {
	base := synth(1000, 0.25, 1, 0)
	sc := Scenario{PoolDamage: 4500, LifeDamage: 4500, CapSeconds: 600, Warm: true}
	lk := &StaticLookup{Default: base}
	req := request(sc, lk)

	one, err := Run(&req.Scenario, lk, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		count, targets int
		want           float64
	}{{6, 6, one.EndSeconds}, {6, 9, one.EndSeconds}, {6, 1, 6 * one.EndSeconds}, {6, 2, 3 * one.EndSeconds}, {5, 2, 3 * one.EndSeconds}} {
		pk, err := runPack(packOf(req, c.count, c.targets), Expected, 0, false)
		if err != nil {
			t.Fatal(err)
		}

		if !pk.Merged.Killed || math.Abs(pk.Merged.EndSeconds-c.want) > 1e-9 || pk.Merged.LethalSeconds != pk.Merged.EndSeconds {
			t.Errorf("%d enemies, %d targets: dead %v lethal %v, want %v", c.count, c.targets, pk.Merged.EndSeconds, pk.Merged.LethalSeconds, c.want)
		}

		if last := pk.Alive[len(pk.Alive)-1]; last.Value != 0 || len(pk.Alive) != c.count+1 {
			t.Errorf("%d enemies, %d targets: alive %+v", c.count, c.targets, pk.Alive)
		}
	}
}

func mustSimulatePack(t *testing.T, req *PackRequest) *PackSession {
	t.Helper()

	s, err := SimulatePack(req, Options{})
	if err != nil {
		t.Fatal(err)
	}

	if err := result.Validate(s.Result()); err != nil {
		t.Fatalf("result fails the validator:\n%v", err)
	}

	return s
}

// A pack's result validates: one ledger per enemy, the account's first row on pool over (rate times targets),
// the empty slots' row, kills per second on the pack's lethal time.
func TestPackResultValidates(t *testing.T) {
	sc, lk := packScenario()
	req := request(sc, lk)
	r := mustSimulatePack(t, packOf(req, 5, 3)).Result()

	if len(r.Averaged.Ledgers) != 5 || r.Pack.Count != 5 || r.Pack.KillsPerSecond <= 0 || r.Median == nil {
		t.Fatalf("ledgers %d, pack %+v", len(r.Averaged.Ledgers), r.Pack)
	}

	pool := 5 * sc.PoolDamage
	for _, row := range r.Averaged.Dead.Rows {
		t.Logf("%-12s %8.4f s", row.Cause, row.Seconds)

		if row.Cause == CauseSidebar && !near(row.Seconds, pool/(3*r.Reference.SidebarDPS), 1e-12) {
			t.Errorf("first row %v, want pool over three times the sidebar's rate %v", row.Seconds, pool/(3*r.Reference.SidebarDPS))
		}
	}
}

// Gate 4 for packs: the reference steps the same packs on its own clock, each enemy's death within its step in the
// averaged fight, the sampled kill times' means within sampling error. Generated scenarios the reference's pack
// runs (flasks, life bands, damage over time, cull, delays; no ailments, ramps, timed states or phases).
func TestPackAgreesWithTheReference(t *testing.T) {
	checked := 0

	for seed := uint64(1); checked < 8 && seed < 200; seed++ {
		g := generate(seed, false, false)
		cfg := g.lookup.States[g.sc.ConfigState()]

		if len(g.sc.Timed) > 0 || len(g.sc.Phases) > 0 || len(g.sc.Stacks) > 0 || len(cfg.Ailments) > 0 {
			continue
		}

		checked++
		count, targets := 3+int(seed%4), 1+int(seed%3)
		req := packOf(request(g.sc, g.lookup), count, targets)

		pt, err := runPack(req, Expected, 0, false)
		if err != nil {
			t.Fatal(err)
		}

		ref := simref.Pack(&g.ref, count, targets, refStep, 0)

		for j, tr := range pt.Foes {
			if tr.Killed != (ref.Deaths[j] > 0) || math.Abs(tr.EndSeconds-ref.Deaths[j]) > 2*refStep && tr.Killed {
				t.Errorf("seed %d, %d enemies, %d targets: enemy %d dead %v, the reference's %v", seed, count, targets, j, tr.EndSeconds, ref.Deaths[j])
			}
		}

		const n = 150

		mine, theirs := make([]float64, 0, n), make([]float64, 0, n)

		for i := range n {
			p, err := runPack(req, Sampled, seedOf(uint32(seed), i), true) //nolint:gosec // a small test seed
			if err != nil {
				t.Fatal(err)
			}

			mine = append(mine, p.Merged.EndSeconds)
			theirs = append(theirs, simref.Pack(&g.ref, count, targets, sampledStep, seed*1000+uint64(i)+1).Seconds) //nolint:gosec // i is a run index
		}

		m1, sd1 := meanSD(mine)
		m2, sd2 := meanSD(theirs)
		z := math.Abs(m1-m2) / math.Hypot(sd1, sd2) * math.Sqrt(n)

		t.Logf("seed %d, %d enemies, %d targets: averaged %.4f vs %.4f s; sampled %.4f vs %.4f s (z %.2f)", seed, count, targets, pt.Merged.EndSeconds, ref.Seconds, m1, m2, z)

		if z > 4 {
			t.Errorf("seed %d: sampled means differ by %.2f standard errors", seed, z)
		}
	}
}

// One enemy against three targets per action: two slots stay empty the whole fight, so the empty slots' row is two
// thirds of it, and the rest of the account is the single fight's over three times its rates.
func TestEmptySlotsTakeTheirShare(t *testing.T) {
	sc := Scenario{PoolDamage: 4500, LifeDamage: 4500, CapSeconds: 600, Warm: true}
	req := request(sc, &StaticLookup{Default: synth(1000, 0.25, 1, 0)})
	f := mustSimulatePack(t, packOf(req, 1, 3)).Result().Averaged

	for _, row := range f.Dead.Rows {
		if row.Cause == CauseTargets {
			if !near(row.Seconds, 2*f.DeadSeconds/3, 1e-12) || row.Kind != result.CauseKindTargets || len(row.Spans) != 1 {
				t.Fatalf("empty slots %v s (%s, %d spans), want two thirds of %v", row.Seconds, row.Kind, len(row.Spans), f.DeadSeconds)
			}

			return
		}
	}

	t.Fatal("no row for empty slots")
}

// packMonster is an ordinary map monster: a small pool with ordinary defences.
func packMonster(name string, life, resist float64) Enemy {
	return Enemy{
		Name: name, Level: 83, LifeDamage: life,
		FireResist: new(resist), ColdResist: new(resist), LightningResist: new(resist), ChaosResist: new(resist * 0.5),
		Armour: new(5000.0), Evasion: new(3000.0),
	}
}

// A pack of two kinds on a committed build validates, each kind with its own hits-to-kill table.
func TestRealPackValidates(t *testing.T) {
	b := loadBuild(t, committedBuild(fixtureBuild))

	req, err := PreparePack(b, Setup{Encounter: result.Encounter{Name: "Two kinds"}, Mode: result.ModeFull, Seed: 1, Samples: 60, Columns: 60},
		[]PackMember{{Label: "Goatman", Enemy: packMonster("Goatman", 4e4, 30), Count: 6}, {Label: "Shaman", Enemy: packMonster("Shaman", 7e4, 40), Count: 3}}, 3)
	if err != nil {
		t.Fatal(err)
	}

	r := mustSimulatePack(t, req).Result()
	t.Logf("%s: pack dead %.3f s, lethal %.3f s, %.2f kills/s, %d actions, %d states; kinds' expected hits %.2f and %.2f",
		r.Rotation[0].Skill, r.Averaged.DeadSeconds, r.Averaged.LethalSeconds, r.Pack.KillsPerSecond, r.Averaged.Actions, len(r.States), r.Pack.Kinds[0].Hits.ExpectedHits, r.Pack.Kinds[1].Hits.ExpectedHits)

	if r.Encounter.Kind != result.KindPack || r.Encounter.Start != result.StartWarm || len(r.Pack.Kinds) != 2 {
		t.Fatalf("encounter %+v, %d kinds", r.Encounter, len(r.Pack.Kinds))
	}
}

// "Killed recently" in a pack: each kill turns it on for four seconds, so the enemies after the first die faster
// while it holds, as the reference has it; and a fight against one enemy never has it on, since its kill ends it.
func TestKilledRecentlyInAPack(t *testing.T) {
	base := synth(1000, 0.3, 1, 0)
	kill := recentConditions[2]
	sc := Scenario{PoolDamage: 3500, LifeDamage: 3500, CapSeconds: 600, Recent: []Recent{kill}}
	states := map[State]*Outputs{0: base, State(0).WithRecent(0, true): scaledOut(base, 2)}
	req := request(sc, &StaticLookup{States: states})
	ref := reference(&req.Scenario, states)

	pt, err := runPack(packOf(req, 4, 1), Expected, 0, false)
	if err != nil {
		t.Fatal(err)
	}

	got := simref.Pack(&ref, 4, 1, refStep, 0)

	for j, tr := range pt.Foes {
		t.Logf("enemy %d dead at %.4f s, the reference's %.4f s", j, tr.EndSeconds, got.Deaths[j])

		if math.Abs(tr.EndSeconds-got.Deaths[j]) > 2*refStep {
			t.Errorf("enemy %d dead at %v, the reference's %v", j, tr.EndSeconds, got.Deaths[j])
		}
	}

	// The first enemy takes four hits; the next three take two each while the kill before holds the condition on.
	if want := 0.3 * (4 + 2 + 2 + 2); !near(pt.Merged.EndSeconds, want, 1e-12) {
		t.Fatalf("pack dead at %v, want %v", pt.Merged.EndSeconds, want)
	}

	one, err := Run(&req.Scenario, req.Lookup, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	for _, iv := range one.Recent[0] {
		if iv.OnFraction > 0 {
			t.Fatalf("one enemy's fight has the condition on: %+v", iv)
		}
	}
}
