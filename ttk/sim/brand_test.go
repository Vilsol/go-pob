package sim

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/ttk/simref"
)

// brandOutputs is a main skill of 1000 a hit every 0.25 s beside a brand: a 0.5 s cast, each copy activating 2.3
// times a second for 3000, attached for duration seconds after its cast lands (0: until it is replaced).
func brandOutputs(copies, duration float64) *Outputs {
	o := synth(1000, 0.25, 1, 0)
	o.Skills = []SkillUse{{
		Name: "Brand", Role: RoleBrand, DPS: 6900 * copies, UsesPerSecond: 2.3 * copies, DamagePerUse: 3000,
		ActionSeconds: 0.5, StoredUses: 1, Brands: copies, DurationSeconds: duration,
	}}

	return o
}

// The brand's convergence identity: against unlimited life each copy keeps its activation clock while its casts keep
// it attached, so the brand runs at the calc's DPS, and the main skill loses exactly the share of the time the casts
// take. R = brand DPS + main DPS x (1 - cast share).
//
// One copy attached for 4 s: the cast that keeps it on starts at the last action boundary from which the main skill's
// next action would leave too little time, 3.5 s after it landed; so every 4 s hold one 0.5 s cast and fourteen main
// actions, a cast share of 1/8. A brand attached until it is replaced is cast once, at the start.
func TestBrandRotationConverges(t *testing.T) {
	for _, c := range []struct {
		name             string
		copies, duration float64
		warm             bool
		share            float64
	}{
		{"one copy, 4 s, cold", 1, 4, false, 0.125},
		{"one copy, 4 s, warm", 1, 4, true, 0.125},
		{"one copy, attached until replaced", 1, 0, false, 0},
		{"two copies, 4 s", 2, 4, false, -1},
		{"three copies, 2.6 s", 3, 2.6, false, -1},
	} {
		lk := &StaticLookup{Default: brandOutputs(c.copies, c.duration)}

		r, err := rotationRun(Scenario{Rotation: true, Warm: c.warm}, lk, 0, 600)
		if err != nil {
			t.Fatal(err)
		}

		brand, share := r.others[0], r.casts[0]
		t.Logf("%s: brand %.12g (calc %g), main %.12g, cast share %.12g, R %.12g", c.name, brand, 6900*c.copies, r.hits, share, r.total)

		if !near(brand, 6900*c.copies, 1e-12) {
			t.Errorf("%s: the brand runs at %v, the calc's %v", c.name, brand, 6900*c.copies)
		}

		if c.share >= 0 && math.Abs(share-c.share) > 1e-12 {
			t.Errorf("%s: casts take %v of the time, want %v", c.name, share, c.share)
		}

		// No more casts than the uptime needs: each copy is recast at most one main action before it comes off.
		if lo, hi := c.copies*0.5/c.duration, c.copies*0.5/(c.duration-0.25); c.duration > 0 && (share < lo-1e-12 || share > hi+1e-12) {
			t.Errorf("%s: casts take %v of the time, outside [%v, %v]", c.name, share, lo, hi)
		}

		if want := 6900*c.copies + 4000*(1-share); !near(r.total, want, 1e-12) || !near(r.hits, 4000*(1-share), 1e-12) {
			t.Errorf("%s: R %v (main %v), the identity gives %v (main %v)", c.name, r.total, r.hits, want, 4000*(1-share))
		}
	}
}

// Cold start: the first activation lands one activation time after the cast lands; warm: the brand is attached at
// the start and the main skill acts first.
func TestBrandColdAndWarmStart(t *testing.T) {
	for _, warm := range []bool{false, true} {
		sc := Scenario{PoolDamage: 1e6, LifeDamage: 1e6, CapSeconds: 5, Rotation: true, Warm: warm}

		tr, err := Run(&sc, &StaticLookup{Default: brandOutputs(1, 4)}, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		first := map[int]float64{0: -1, 1: -1}
		for _, h := range tr.hits {
			if first[h.skill] < 0 {
				first[h.skill] = h.t
			}
		}

		wantBrand, wantMain := 0.5+1/2.3, 0.75
		if warm {
			wantBrand, wantMain = 1/2.3, 0.25
		}

		if math.Abs(first[1]-wantBrand) > 1e-12 || math.Abs(first[0]-wantMain) > 1e-12 {
			t.Errorf("warm %v: first activation at %v, first main hit at %v; want %v and %v", warm, first[1], first[0], wantBrand, wantMain)
		}

		if len(tr.casts) == 0 || tr.casts[0].reason != map[bool]result.Reason{false: result.ReasonNotBuilt, true: result.ReasonNone}[warm] {
			t.Errorf("warm %v: casts %+v", warm, tr.casts)
		}
	}
}

// Gate 4 for brands: the reference simulator casts, refreshes and lets go off the same brands, beside a cooldown
// skill and an independent one, cold and warm, with an action delay and a flask.
func TestBrandAgreesWithTheReference(t *testing.T) {
	others := func(copies, duration float64) []SkillUse {
		return append(brandOutputs(copies, duration).Skills, rotationOutputs().Skills[:2]...)
	}

	for _, c := range []struct {
		sc               Scenario
		copies, duration float64
	}{
		{Scenario{PoolDamage: 600000, LifeDamage: 600000, CapSeconds: 600, Rotation: true}, 1, 4},
		{Scenario{PoolDamage: 900000, LifeDamage: 900000, CapSeconds: 600, Rotation: true, Warm: true}, 2, 3.1},
		{Scenario{PoolDamage: 800000, LifeDamage: 700000, CapSeconds: 600, Rotation: true, ActionDelaySeconds: 0.04, ReactionSeconds: 0.13}, 3, 2.6},
		{Scenario{PoolDamage: 200000, LifeDamage: 200000, CapSeconds: 600, Rotation: true, Toggles: []Toggle{flask("a", 3, 20, 40, 4)}}, 2, 0},
	} {
		states := map[State]*Outputs{0: brandOutputs(c.copies, c.duration)}
		if len(c.sc.Toggles) > 0 {
			states[1] = brandOutputs(c.copies, c.duration)
			states[0] = scaledOut(brandOutputs(c.copies, c.duration), 0.7)
		}

		for _, o := range states {
			o.Skills = scaledSkills(others(c.copies, c.duration), o.Hands[0].NonCritDamage/1000)
		}

		g := generated{name: "brand", sc: c.sc, lookup: &StaticLookup{States: states}}
		g.ref = reference(&g.sc, states)

		tr, err := Run(&g.sc, g.lookup, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		ref := simref.Expected(&g.ref, refStep)
		t.Logf("%g copies, %g s: averaged %.4f s (%d actions, %d casts), reference %.4f s (%d actions)", c.copies, c.duration, tr.EndSeconds, tr.Actions, len(tr.casts), ref.Seconds, ref.Actions)

		if len(tr.casts) == 0 || ref.Killed != tr.Killed || math.Abs(ref.Seconds-tr.EndSeconds) > 2*refStep || ref.Actions != tr.Actions {
			t.Errorf("averaged fight %v (%d actions) against the reference's %v (%d actions)", tr.EndSeconds, tr.Actions, ref.Seconds, ref.Actions)
		}
	}
}

// The identity on corpus builds whose Full DPS has a brand beside the main skill: the brand runs at the calc's DPS
// and the main skill's hits lose exactly the share of the time its casts take; Penance Brand stays attached until it
// is replaced, so it is cast once and the main skill keeps all of its rate. Read from the local corpus when it is
// there.
func TestBrandConvergesOnBuilds(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "corpus-"+raw.LatestVersion)
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("no corpus at %s", dir)
	}

	for _, c := range []struct {
		name    string
		recasts bool
	}{
		{"0280-elementalist-fireball.xml", false},
		{"1387-elementalist-herald-of-thunder-3.xml", false},
		{"1393-hierophant-flameblast-of-celerity-5.xml", true},
	} {
		req, err := Prepare(loadBuild(t, filepath.Join(dir, c.name)), testSetup())
		if err != nil {
			t.Fatal(err)
		}

		r, err := rotationRun(req.Scenario, req.Lookup, req.Scenario.ConfigState(), rotationSeconds)
		if err != nil {
			t.Fatal(err)
		}

		share, brands := 0.0, 0

		for k, s := range r.o.Skills {
			share += r.casts[k]

			if s.Role != RoleBrand {
				continue
			}

			brands++

			t.Logf("%s: %s %.10g, the calc's %.10g; cast share %.6g", c.name, s.Name, r.others[k], s.DPS, r.casts[k])

			if !near(r.others[k], s.DPS, 1e-9) {
				t.Errorf("%s: %s runs at %v, the calc's %v", c.name, s.Name, r.others[k], s.DPS)
			}
		}

		t.Logf("%s: main hits %.10g, the identity's %.10g", c.name, r.hits, r.o.HitDPS*(1-share))

		if brands == 0 || (share > 0) != c.recasts {
			t.Errorf("%s: %d brands, cast share %v", c.name, brands, share)
		}

		if !near(r.hits, r.o.HitDPS*(1-share), 1e-9) {
			t.Errorf("%s: the main skill's hits run at %v, the identity gives %v", c.name, r.hits, r.o.HitDPS*(1-share))
		}
	}
}

// "Skills share action time" holds the time brands' casts take from the main skill as its own part: with Full DPS
// the main skill and the brand summed, the whole row is the casts' part.
func TestBrandCastsInTheAccount(t *testing.T) {
	lk := &StaticLookup{Default: brandOutputs(1, 4)}
	req := request(Scenario{PoolDamage: 3e5, LifeDamage: 3e5, CapSeconds: 600, Rotation: true}, lk)
	cfg := brandOutputs(1, 4)
	full := cfg.DPS() + cfg.Skills[0].DPS
	req.Reference.SidebarDPS, req.Reference.ConfigDPS, req.Reference.Shared = full, full, true

	entries, err := scheduleRotation(&req.Scenario, lk, cfg, &req.Reference, 0)
	if err != nil {
		t.Fatal(err)
	}

	req.Rotation, req.Skills = entries, cfg.Skills
	f := mustSimulate(t, req).Result().Averaged

	for _, row := range f.Dead.Rows {
		if row.Cause != CauseRotation {
			continue
		}

		casts := 0.0
		for _, p := range row.Parts {
			if p.Label == "Brand casts take the main skill's action time" {
				casts = p.Seconds
			}
		}

		t.Logf("row %.6f s, casts %.6f s, entries %+v", row.Seconds, casts, entries)

		if casts <= 0 || !near(casts, row.Seconds, 1e-9) {
			t.Fatalf("the casts' part is %v s of the row's %v s", casts, row.Seconds)
		}

		return
	}

	t.Fatal("no rotation row")
}

// A brand's tracks: the times it is attached and its casts, the first cast tagged as not built yet at a cold start,
// and its activations as the marks of its action track.
func TestBrandTracks(t *testing.T) {
	lk := &StaticLookup{Default: brandOutputs(1, 4)}
	req := request(Scenario{PoolDamage: 2e5, LifeDamage: 2e5, CapSeconds: 600, Rotation: true}, lk)
	cfg := brandOutputs(1, 4)

	entries, err := scheduleRotation(&req.Scenario, lk, cfg, &req.Reference, 0)
	if err != nil {
		t.Fatal(err)
	}

	req.Rotation, req.Skills = entries, cfg.Skills
	f := mustSimulate(t, req).Result().Averaged

	tracks := map[string]result.Track{}
	for _, tr := range f.Tracks {
		tracks[tr.ID] = tr
	}

	attached, cast, acts := tracks[attachedTrackID(1)], tracks[castTrackID(1)], tracks[skillTrackID(1)]
	t.Logf("attached %+v\ncast %+v\nactivations %+v", attached, cast, acts)

	// Cold: attached from 0.5 s to the end of the fight, recast every 4 s.
	if want := (f.EndSeconds - 0.5) / f.EndSeconds; !near(attached.UptimeFraction, want, 1e-9) || acts.RatePerSecond <= 0 {
		t.Errorf("attached %v of the fight, want %v; activations %v a second", attached.UptimeFraction, want, acts.RatePerSecond)
	}

	for _, w := range f.Overview.Tracks {
		if w.Track != castTrackID(1) {
			continue
		}

		if len(w.Intervals) < 2 || w.Intervals[0].Reason != result.ReasonNotBuilt || w.Intervals[1].Reason != result.ReasonNone ||
			!near(w.Intervals[1].StartSeconds, 4, 1e-9) {
			t.Errorf("cast intervals %+v", w.Intervals)
		}

		return
	}

	t.Error("no cast track in the overview")
}

// A pack of one with a brand is the fight with that brand, cast for cast and hit for hit; a pack of four validates.
func TestBrandInAPack(t *testing.T) {
	lk := &StaticLookup{Default: brandOutputs(2, 3.1)}
	req := request(Scenario{PoolDamage: 4e5, LifeDamage: 4e5, CapSeconds: 600, Rotation: true}, lk)
	cfg := brandOutputs(2, 3.1)

	entries, err := scheduleRotation(&req.Scenario, lk, cfg, &req.Reference, 0)
	if err != nil {
		t.Fatal(err)
	}

	req.Rotation, req.Skills = entries, cfg.Skills

	one, err := Run(&req.Scenario, lk, Expected, 11)
	if err != nil {
		t.Fatal(err)
	}

	pk, err := runPack(packOf(req, 1, 3), Expected, 11, false)
	if err != nil {
		t.Fatal(err)
	}

	mt := pk.Merged
	if mt.EndSeconds != one.EndSeconds || mt.Actions != one.Actions || len(mt.hits) != len(one.hits) || len(mt.casts) != len(one.casts) || len(one.casts) < 2 {
		t.Fatalf("pack of one %v s, %d actions, %d hits, %d casts; the fight %v s, %d, %d, %d", mt.EndSeconds, mt.Actions, len(mt.hits), len(mt.casts), one.EndSeconds, one.Actions, len(one.hits), len(one.casts))
	}

	s := mustSimulatePack(t, packOf(req, 4, 2))
	if err := result.Validate(s.Result()); err != nil {
		t.Fatal(err)
	}
}
