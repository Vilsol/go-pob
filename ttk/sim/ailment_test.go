package sim

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/ttk/result"
)

// The averaged fight's strongest-instance integral against closed forms: k certain instances uniform on
// [lo, hi] have a strongest of lo + (hi - lo) k / (k + 1); one present with chance p alone deals p times its mean.
func TestExpectedStrongestInstance(t *testing.T) {
	for _, k := range []int{1, 2, 5, 20} {
		order := make([]instance, k)
		for i := range order {
			order[i] = instance{end: float64(k - i), w: 1, lo: 100, hi: 300}
		}

		got := expectedTop(order, 1)(k - 1)
		if want := 100 + 200*float64(k)/float64(k+1); math.Abs(got/want-1) > 1e-3 {
			t.Errorf("%d instances: strongest %v, want %v", k, got, want)
		}

		// The two strongest of k: E[max] + E[second] = lo + w (2k - 1) / (k + 1).
		if k >= 2 {
			got2 := expectedTop(order, 2)(k - 1)
			if want := 2*100 + 200*float64(2*k-1)/float64(k+1); math.Abs(got2/want-1) > 1e-3 {
				t.Errorf("%d instances: two strongest %v, want %v", k, got2, want)
			}
		}
	}

	if got := expectedTop([]instance{{end: 1, w: 0.3, lo: 50, hi: 50}}, 1)(0); math.Abs(got-15) > 1e-12 {
		t.Errorf("one instance with chance 0.3 at 50: %v, want 15", got)
	}
}

// ailmentRates measures each instanced ailment of a build's Config state at its steady count.
func ailmentRates(t *testing.T, name string) ([]Ailment, rates, string) {
	t.Helper()

	req, err := Prepare(loadBuild(t, committedBuild(name)), testSetup())
	if err != nil {
		t.Fatal(err)
	}

	s := req.Scenario.ConfigState()

	r, err := longRun(req.Scenario, req.Lookup, s, 120)
	if err != nil {
		t.Fatal(err)
	}

	return r.o.Ailments, r, req.Skill
}

// The instance model's convergence case per ailment on the committed builds that carry one: an ailment a
// build runs as instances deals the calc's figure at its steady count; one it keeps at the calc's rate says by
// how much its instances miss. Poison stacks without limit and converges exactly.
func TestAilmentInstancesConverge(t *testing.T) {
	names := make([]string, 0, 16)
	for i := 1; i <= 16; i++ {
		names = append(names, fmt.Sprintf("%d.xml", i))
	}

	sort.Strings(names)

	instancedOn := map[AilmentKind]int{}

	for _, n := range names {
		req, err := Prepare(loadBuild(t, committedBuild(n)), testSetup())
		if err != nil {
			t.Fatal(err)
		}

		for _, c := range req.Ailments {
			t.Logf("%-6s %-22s %-6s instanced %-5v: instances %.6g, calc %.6g (%+.3e)", n, req.Skill, c.Kind, c.Instanced, c.InstanceDPS, c.CalcDPS, c.GapFraction)

			if c.Instanced {
				instancedOn[c.Kind]++
			}

			if c.Kind == Poison && math.Abs(c.GapFraction) > convergenceTolerance {
				t.Errorf("%s: poison instances deal %v against the calc's %v", n, c.InstanceDPS, c.CalcDPS)
			}
		}

		ails, r, _ := ailmentRates(t, n)
		for _, a := range ails {
			if gap := r.ail[a.Kind]/a.SteadyDPS - 1; math.Abs(gap) > ailmentTolerance {
				t.Errorf("%s: %s runs as instances %+.3e off the calc", n, a.Kind, gap)
			}
		}
	}

	if instancedOn[Poison] < 1 || instancedOn[Ignite] < 2 {
		t.Errorf("instanced on %v builds", instancedOn)
	}
}

// poisonOnly is a slow hit that applies one poison of 50 a second for 10 seconds.
func poisonOnly() *Outputs {
	o := synth(100, 10, 1, 0)
	o.Hands[0].Types = nil
	o.RestDPS = 50
	o.Rest = []Source{{"Poison", 50}}
	o.CombinedDPS += 50
	o.Ailments = []Ailment{{Kind: Poison, DurationSeconds: 10, SteadyDPS: 50, Hands: []AilmentHand{{PerHit: 1, PerCrit: 1, HitMin: 50, HitMax: 50, CritMin: 50, CritMax: 50}}}}

	return o
}

// Committed damage: the first hit commits its whole poison, so the fight is lethal at that hit and dead when
// the poison has dealt the rest; on a smaller pool the poison outlives the enemy.
func TestPoisonCommitsAhead(t *testing.T) {
	for _, c := range []struct {
		pool, lethal, dead, never float64
	}{{550, 10, 19, 50}, {300, 10, 14, 300}, {1200, 20, 30, 0}} {
		sc := Scenario{PoolDamage: c.pool, LifeDamage: c.pool, CapSeconds: 600}
		s := mustSimulate(t, request(sc, &StaticLookup{Default: poisonOnly()}))
		f := s.Result().Averaged

		if !near(f.LethalSeconds, c.lethal, 1e-12) || !near(f.DeadSeconds, c.dead, 1e-12) || !near(f.Ledgers[0].CommittedNeverDealtDamage, c.never, 1e-9) {
			t.Errorf("pool %v: lethal %v dead %v never dealt %v, want %v %v %v", c.pool, f.LethalSeconds, f.DeadSeconds, f.Ledgers[0].CommittedNeverDealtDamage, c.lethal, c.dead, c.never)
		}

		if f.Lethal == nil || f.Lethal.EndSeconds != f.LethalSeconds {
			t.Fatalf("pool %v: no lethal account", c.pool)
		}

		// The committed line reaches zero at lethal.
		if got := f.Overview.CommittedMinDamage[len(f.Overview.CommittedMinDamage)-1]; got != 0 {
			t.Errorf("pool %v: committed line ends at %v", c.pool, got)
		}
	}
}

// Sampled ailments: rolled instances, strongest first, keep the averaged fight's expected rate.
func TestSampledInstancesKeepTheExpectedRate(t *testing.T) {
	base := synth(1000, 0.2, 0.9, 0.4)
	for _, n := range []int{0, 1, 2} {
		o := withDot(base, 0)
		o.Rest = []Source{{"Ignite", 1}}
		o.RestDPS = 1
		o.Ailments = []Ailment{{Kind: Ignite, DurationSeconds: 3, MaxActive: n, SteadyDPS: 1, Hands: []AilmentHand{{PerHit: 0.3, PerCrit: 1, HitMin: 100, HitMax: 300, CritMin: 200, CritMax: 450}}}}

		sc := Scenario{PoolDamage: unlimitedPool, LifeDamage: unlimitedPool, CapSeconds: 400}

		avg, err := Run(&sc, &StaticLookup{Default: o}, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		rate := func(tr *Trace) float64 {
			d := 0.0
			for _, sg := range tr.segments {
				if sg.t0 >= 10 {
					d += sg.ail[Ignite]
				}
			}

			return d / (tr.EndSeconds - 10)
		}

		xs := make([]float64, 0, 20)

		for i := range 20 {
			tr, err := Run(&sc, &StaticLookup{Default: o}, Sampled, seedOf(9, i))
			if err != nil {
				t.Fatal(err)
			}

			xs = append(xs, rate(tr))
		}

		m, sd := meanSD(xs)
		se := sd / math.Sqrt(float64(len(xs)))
		t.Logf("strongest %d: averaged %.2f, sampled %.2f ± %.2f", n, rate(avg), m, se)

		if math.Abs(rate(avg)-m) > 4*se+1e-3*m {
			t.Errorf("strongest %d: averaged %v against sampled %v ± %v", n, rate(avg), m, se)
		}
	}
}

// On a committed poison build the fight is lethal before it is dead, the lethal account explains it, and the
// poison shows as its own ledger source and instance track.
func TestPoisonBuildIsLethalBeforeDead(t *testing.T) {
	b := loadBuild(t, committedBuild("1.xml"))

	req, err := Prepare(b, Setup{Encounter: result.Encounter{Name: "Test boss"}, Enemy: testBoss(3e7), Mode: result.ModeFull, Seed: 2, Samples: 40, Columns: 80})
	if err != nil {
		t.Fatal(err)
	}

	s := mustSimulate(t, req)
	f := s.Result().Averaged

	t.Logf("%s: lethal %.3f s, dead %.3f s, never dealt %.4g", req.Skill, f.LethalSeconds, f.DeadSeconds, f.Ledgers[0].CommittedNeverDealtDamage)

	if !f.Killed || f.LethalSeconds >= f.DeadSeconds || f.Lethal == nil || f.Ledgers[0].CommittedNeverDealtDamage <= 0 {
		t.Fatalf("lethal %v dead %v never dealt %v", f.LethalSeconds, f.DeadSeconds, f.Ledgers[0].CommittedNeverDealtDamage)
	}

	if s.Result().Median.LethalSeconds >= s.Result().Median.DeadSeconds {
		t.Fatalf("the median fight is lethal at %v, dead at %v", s.Result().Median.LethalSeconds, s.Result().Median.DeadSeconds)
	}

	var source, track bool

	for _, ls := range f.Ledgers[0].Sources {
		source = source || (ls.Source == "Poison" && ls.Damage > 0)
	}

	for _, tk := range f.Tracks {
		track = track || (tk.ID == AilmentTrack(Poison) && tk.Kind == result.TrackSteps && tk.MaxValue > 10)
	}

	if !source || !track {
		t.Fatalf("poison ledger source %v, instance track %v", source, track)
	}
}

// Where the calc averages the strongest bleeds or ignites from a mean count above the cap, the "simulated here" list
// states the gap in the calc's own terms: its count, its cap and its roll average, which is the expected average of
// the strongest m of k rolls, (k - (m-1)/2) / (k+1).
func TestStrongestInstancesStateTheirBound(t *testing.T) {
	seen := 0

	for _, name := range []string{"3.xml", "10.xml"} {
		b := loadBuild(t, committedBuild(name))

		req, err := Prepare(b, testSetup())
		if err != nil {
			t.Fatal(err)
		}

		for _, c := range req.Ailments {
			if c.Potential() <= 1 {
				continue
			}

			seen++
			k, m := c.Stacks, float64(c.MaxActive)

			if want := (k - (m-1)/2) / (k + 1); !near(c.RollAverageFraction, want, 1e-12) {
				t.Errorf("%s %s: roll average %v, the strongest %v of %v rolls average %v", name, c.Kind, c.RollAverageFraction, m, k, want)
			}

			terms := fmt.Sprintf("the strongest %d of %.2f at %.1f%% of their roll", c.MaxActive, c.Stacks, c.RollAverageFraction*100)
			found := false

			for _, o := range req.Owned {
				if o.ID == AilmentTrack(c.Kind) {
					said := o.Label + ": " + o.Why
					found = strings.Contains(said, terms) && strings.Contains(said, fmt.Sprintf("%+.2f", c.GapFraction*100))
					t.Logf("%s: %s", name, o.Label)
				}
			}

			if !found {
				t.Errorf("%s %s: the list does not state %q", name, c.Kind, terms)
			}
		}
	}

	if seen == 0 {
		t.Fatal("no ailment above its cap: the case checks nothing")
	}
}
