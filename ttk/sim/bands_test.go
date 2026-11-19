package sim

import (
	"math"
	"testing"

	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/ttk/simref"
)

// bandLookup deals damage over time only, at rate times the band's factor.
func bandLookup(rate float64, factor map[Band]float64) *StaticLookup {
	states := map[State]*Outputs{}
	for band, f := range factor {
		states[State(0).WithBand(band)] = &Outputs{Skill: "Burn", RestDPS: rate * f, Rest: []Source{{"Damage over time", rate * f}}, CombinedDPS: rate * f, CullMultiplier: 1}
	}

	return &StaticLookup{States: states}
}

// The life bands' convergence case: damage over time only, so the kill time is exact. The energy shield
// goes on full life, life down to half on neither, the rest on low life.
func TestLifeBandsConverge(t *testing.T) {
	const life, es, rate = 1e6, 2e5, 1000.0

	sc := Scenario{PoolDamage: life + es, LifeDamage: life, CapSeconds: 1e4, Bands: true, LowLifeFraction: 0.5}
	tr, err := Run(&sc, bandLookup(rate, map[Band]float64{BandFull: 3, BandNormal: 1, BandLow: 2}), Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	full, normal, low := es/(3*rate), life/2/rate, life/2/(2*rate)
	if want := full + normal + low; !tr.Killed || !near(tr.EndSeconds, want, 1e-12) {
		t.Fatalf("dead at %v, want %v", tr.EndSeconds, want)
	}

	want := []BandSpan{{0, full, BandFull}, {full, full + normal, BandNormal}, {full + normal, full + normal + low, BandLow}}
	if len(tr.Bands) != len(want) {
		t.Fatalf("bands %+v, want %+v", tr.Bands, want)
	}

	for i, sp := range tr.Bands {
		if sp.Band != want[i].Band || !near(sp.StartSeconds+1, want[i].StartSeconds+1, 1e-12) || !near(sp.EndSeconds, want[i].EndSeconds, 1e-12) {
			t.Fatalf("band %d %+v, want %+v", i, sp, want[i])
		}
	}
}

// A hit skill's first hit lands on full life; the band then follows the pool and never returns.
func TestFirstHitLandsOnFullLife(t *testing.T) {
	base := synth(1000, 0.25, 1, 0)
	sc := Scenario{PoolDamage: 20000, LifeDamage: 20000, CapSeconds: 600, Bands: true, LowLifeFraction: 0.5}
	lk := &StaticLookup{States: map[State]*Outputs{
		State(0).WithBand(BandFull): scaledOut(base, 2), State(0).WithBand(BandNormal): base, State(0).WithBand(BandLow): scaledOut(base, 1.5),
	}}

	tr, err := Run(&sc, lk, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	if tr.hits[0].damage != 2000 || tr.hits[1].damage != 1000 {
		t.Fatalf("first hits %v and %v, want 2000 on full life then 1000", tr.hits[0].damage, tr.hits[1].damage)
	}

	// 2000 + 8 × 1000 reaches half life; then 1500 a hit for the last 10000.
	if want := 0.25 * (1 + 8 + math.Ceil(10000.0/1500)); !tr.Killed || !near(tr.EndSeconds, want, 1e-12) {
		t.Fatalf("dead at %v after %d actions, want %v", tr.EndSeconds, tr.Actions, want)
	}
}

// Gate 8 for the life bands: the deficit of every state whose band differs from Config's goes to the life band row.
func TestLifeBandsTakeTheirDeficit(t *testing.T) {
	base := synth(1000, 0.25, 1, 0.2)
	sc := Scenario{PoolDamage: 60000, LifeDamage: 50000, CapSeconds: 600, Bands: true, LowLifeFraction: 0.5}
	lk := &StaticLookup{States: map[State]*Outputs{
		State(0).WithBand(BandFull): scaledOut(base, 0.7), State(0).WithBand(BandNormal): base, State(0).WithBand(BandLow): scaledOut(base, 1.3),
	}}

	s := mustSimulate(t, request(sc, lk))
	r := s.Result()
	acc := r.Averaged.Dead

	want := 0.0
	for _, su := range acc.States {
		if r.States[su.State].Signature[0].Value != float64(BandNormal) {
			want += su.Seconds - su.ExpectedDamage/acc.RotationDPS
		}
	}

	got := math.NaN()

	for _, row := range acc.Rows {
		if row.Cause != CauseBands {
			continue
		}

		for _, p := range row.Parts {
			if p.Term == result.TermDeficit {
				got = p.Seconds
			}
		}

		if len(row.Spans) != 2 {
			t.Fatalf("life band spans %+v, want the full and the low stretch", row.Spans)
		}
	}

	if want == 0 || !near(got, want, 1e-9) {
		t.Fatalf("life band deficit %v, want %v", got, want)
	}

	var tracks int

	for _, tk := range r.Averaged.Tracks {
		if tk.Owned == CauseBands && tk.Group == result.TrackEnemy && tk.UptimeFraction > 0 {
			tracks++
		}
	}

	if tracks != 2 {
		t.Fatalf("%d life band tracks with time in them, want 2", tracks)
	}

	h, err := s.Hold(CauseBands)
	if err != nil {
		t.Fatal(err)
	}

	if h.SavedSeconds == 0 {
		t.Fatalf("holding the life band at Config's changed nothing: %+v", h)
	}
}

// Gate 1 per life band on a committed build whose damage depends on the enemy being on full life: held in
// each band, the long-run rate is that band's calc DPS, and the calc tells the bands apart.
func TestLifeBandsConvergeOnACommittedBuild(t *testing.T) {
	b := loadBuild(t, committedBuild("5.xml"))

	req, err := Prepare(b, Setup{Encounter: result.Encounter{Name: "unlimited"}, Enemy: testBoss(1e9)})
	if err != nil {
		t.Fatal(err)
	}

	dps := map[Band]float64{}

	for _, band := range []Band{BandFull, BandNormal, BandLow} {
		s := req.Scenario.ConfigState().WithBand(band)

		r, err := longRun(req.Scenario, req.Lookup, s, 120)
		if err != nil {
			t.Fatal(err)
		}

		dps[band] = r.o.DPS()

		if math.Abs(r.total/r.o.DPS()-1) > convergenceTolerance {
			t.Errorf("%s: rate %v, calc %v", band, r.total, r.o.DPS())
		}
	}

	t.Logf("%s: full life %+.4f against neither, low life %+.4f", req.Skill, dps[BandFull]/dps[BandNormal]-1, dps[BandLow]/dps[BandNormal]-1)

	if dps[BandFull] <= dps[BandNormal]*1.01 {
		t.Fatalf("the calc does not see the full-life band: %v against %v", dps[BandFull], dps[BandNormal])
	}
}

// An enemy that recovers between hits climbs back out of low life, and its next hit lands on neither band: the
// band follows life up as well as down, as the reference has it. A band held once entered kills sooner here, since
// hits on low life deal half again as much.
func TestRecoveryLeavesLowLife(t *testing.T) {
	base := synth(1000, 1, 1, 0)
	sc := Scenario{PoolDamage: 10000, LifeDamage: 10000, CapSeconds: 600, Bands: true, LowLifeFraction: 0.5, RegenPerSecond: 770}
	states := map[State]*Outputs{
		State(0).WithBand(BandFull): base, State(0).WithBand(BandNormal): base, State(0).WithBand(BandLow): scaledOut(base, 1.5),
	}

	tr, err := Run(&sc, &StaticLookup{States: states}, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	back := false
	for i := 1; i < len(tr.Bands); i++ {
		back = back || (tr.Bands[i-1].Band == BandLow && tr.Bands[i].Band == BandNormal)
	}

	if !back {
		t.Fatalf("the enemy never left low life: %+v", tr.Bands)
	}

	ref := simref.Expected(new(reference(&sc, states)), refStep)
	if ref.Killed != tr.Killed || math.Abs(ref.Seconds-tr.EndSeconds) > 2*refStep || ref.Actions != tr.Actions {
		t.Fatalf("averaged fight %v (%d actions) against the reference's %v (%d actions)", tr.EndSeconds, tr.Actions, ref.Seconds, ref.Actions)
	}
}

// Recovery under a guard: the guard takes the damage over time while life recovers, up to full life and no
// further. These reference seeds have a guard, recovery and an ailment; they disagreed while recovery could lift life
// past its maximum by the damage the guard absorbed.
func TestRecoveryStopsAtFullLifeUnderAGuard(t *testing.T) {
	for _, seed := range []uint64{112, 266, 286} {
		g := generate(seed, seed%4 == 0, seed%3 == 0)

		tr, err := Run(&g.sc, g.lookup, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		ref := simref.Expected(&g.ref, refStep)
		if ref.Killed != tr.Killed || math.Abs(ref.Seconds-tr.EndSeconds) > 2*refStep || ref.Actions != tr.Actions {
			t.Errorf("seed %d: averaged fight %v (%d actions) against the reference's %v (%d actions)", seed, tr.EndSeconds, tr.Actions, ref.Seconds, ref.Actions)
		}
	}
}

// Damage over time that beats recovery on full life and loses to it below: life rests at its maximum, the two rates
// pointing at the threshold from either side. The band settles instead of switching at one instant for ever.
func TestBandSettlesWhereRatesMeet(t *testing.T) {
	sc := Scenario{PoolDamage: 1e4, LifeDamage: 1e4, CapSeconds: 30, Bands: true, LowLifeFraction: 0.5, RegenPerSecond: 2000}

	tr, err := Run(&sc, bandLookup(1000, map[Band]float64{BandFull: 3, BandNormal: 1, BandLow: 1}), Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	if tr.Killed || tr.EndSeconds != 30 || tr.EndPool < 1e4-1e-6 {
		t.Fatalf("killed %v at %v with %v left; life should rest at its maximum", tr.Killed, tr.EndSeconds, tr.EndPool)
	}

	// The same at the low-life threshold: life rests at it on low life.
	sc = Scenario{PoolDamage: 9500, LifeDamage: 1e4, CapSeconds: 30, Bands: true, LowLifeFraction: 0.9, RegenPerSecond: 1500}

	tr, err = Run(&sc, bandLookup(1000, map[Band]float64{BandFull: 3, BandNormal: 3, BandLow: 1}), Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	if tr.Killed || !near(tr.EndPool, 9000, 1e-9) || tr.Bands[len(tr.Bands)-1].Band != BandLow {
		t.Fatalf("killed %v at %v with %v left in %v; life should rest at the low-life threshold", tr.Killed, tr.EndSeconds, tr.EndPool, tr.Bands)
	}
}
