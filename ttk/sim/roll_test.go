package sim

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/Vilsol/go-pob/ttk/result"
)

func testSetup() Setup {
	return Setup{Encounter: result.Encounter{Name: "unlimited"}, Enemy: testBoss(1e9)}
}

// Every roll keeps the calc's average: plain, lucky, extremely lucky, unlucky, and past what luck reaches.
func TestRollKeepsTheCalcAverage(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // a seeded test

	for _, c := range []struct{ lo, hi, avg float64 }{
		{100, 200, 150}, {100, 200, 165}, {100, 200, 170}, {100, 200, 140}, {100, 200, 128}, {100, 200, 190}, {50, 50, 50}, {0, 0, 30},
	} {
		r := NewRoll(c.lo, c.hi, c.avg)
		if !near(r.Mean(), c.avg, 1e-12) {
			t.Errorf("%+v: mean %v", c, r.Mean())
		}

		// The mean read off the distribution: lo + the integral of the chance to deal more.
		integral, steps := r.Min(), 20000
		for i := range steps {
			x := r.Min() + (r.Max()-r.Min())*(float64(i)+0.5)/float64(steps)
			integral += (1 - r.CDF(x)) * (r.Max() - r.Min()) / float64(steps)
		}

		if !near(integral, c.avg, 1e-6) {
			t.Errorf("%+v: the distribution's mean is %v", c, integral)
		}

		const n = 200000

		var sum, sq float64

		for range n {
			v, pos := r.Sample(rng)
			if v < r.Min()-1e-9 || v > r.Max()+1e-9 || pos < 0 || pos > 1 {
				t.Fatalf("%+v: sample %v at %v outside [%v, %v]", c, v, pos, r.Min(), r.Max())
			}

			sum += v
			sq += v * v
		}

		mean := sum / n
		se := math.Sqrt(math.Max(sq/n-mean*mean, 0) / n)

		if math.Abs(mean-c.avg) > 4*se+1e-9 {
			t.Errorf("%+v: sampled mean %v ± %v", c, mean, se)
		}
	}
}

// critHand is a hand whose crit range is wider than its non-crit range times the crit multiplier.
func critHand() Hand {
	h := Hand{
		ActionSeconds: 0.5, HitsPerAction: 1, HitChanceFraction: 1, CritChanceFraction: 0.5,
		Types:        []TypeRoll{{MinDamage: 100, MaxDamage: 200, HitAverageDamage: 150, CritAverageDamage: 450}},
		TotalCritMin: 250, TotalCritMax: 650,
		NonCritDamage: 150, CritDamage: 450,
	}
	h.AverageHitDamage = 300
	h.TotalDPS = 600

	return h
}

// Crits roll over the calc's crit totals, not over the non-crit range scaled; the exact table rolls the same.
func TestCritsRollOverTheCritTotals(t *testing.T) {
	h := critHand()
	e := &engine{rng: rand.New(rand.NewPCG(3, 4))} //nolint:gosec // a seeded test
	lo, hi, sum := math.Inf(1), 0.0, 0.0

	const n = 100000

	for range n {
		d, _ := e.roll(&h, true)
		lo, hi, sum = math.Min(lo, d), math.Max(hi, d), sum+d
	}

	if lo > 252 || hi < 648 || lo < 250 || hi > 650 {
		t.Fatalf("crits rolled over [%v, %v], want [250, 650]", lo, hi)
	}

	if math.Abs(sum/n-450) > 2 {
		t.Fatalf("crit mean %v, want 450", sum/n)
	}

	g := grid{delta: 1, cells: 1000}
	dist := g.hitDist(&h, true)
	below := 0.0

	for i := range 351 {
		below += dist[i]
	}

	if want := h.rolls(true)[0].CDF(350.5); math.Abs(below-want) > 1e-3 {
		t.Fatalf("the exact table puts %v of crits at 350 or less, the roll %v", below, want)
	}
}

// The exact hits-to-kill table agrees with sampled fights of a short kill with lucky rolls.
func TestExactTableMatchesSampledKills(t *testing.T) {
	h := critHand()
	h.Types[0].HitAverageDamage = 170
	h.NonCritDamage = 170
	h.AverageHitDamage = 0.5*170 + 0.5*450
	h.HitChanceFraction = 0.9
	o := &Outputs{Skill: "Test Strike", Hands: []Hand{h}, HitDPS: h.ExpectedActionDamage() / h.ActionSeconds, CullMultiplier: 1}
	o.CombinedDPS = o.HitDPS
	sc := Scenario{PoolDamage: 1200, LifeDamage: 1200, CapSeconds: 60}
	s := mustSimulate(t, request(sc, &StaticLookup{Default: o}))

	table := s.Result().Hits
	if !table.Exact {
		t.Fatal("no exact table")
	}

	const n = 20000

	counts := map[int]float64{}

	for i := range n {
		tr, err := Run(&sc, &StaticLookup{Default: o}, Sampled, seedOf(5, i))
		if err != nil {
			t.Fatal(err)
		}

		counts[tr.Actions]++
	}

	for _, oc := range table.Outcomes {
		got := counts[oc.Hits] / n
		p := oc.ProbabilityFraction

		if math.Abs(got-p) > 4*math.Sqrt(p*(1-p)/n)+0.003 {
			t.Errorf("%d hits: exact %.4f, sampled %.4f", oc.Hits, p, got)
		}
	}
}

// Gate 1 in sampled mode on committed builds: rolled hits, crits and misses keep the calc's hit DPS.
func TestSampledRateConvergesOnCommittedBuilds(t *testing.T) {
	for _, name := range []string{"3.xml", "7.xml", "16.xml"} {
		b := loadBuild(t, committedBuild(name))

		req, err := Prepare(b, testSetup())
		if err != nil {
			t.Fatal(err)
		}

		sc := req.Scenario
		sc.PoolDamage, sc.LifeDamage, sc.CapSeconds = unlimitedPool, unlimitedPool, 300
		sc.HoldMask, sc.HoldValue = sc.HoldEverything(), sc.ConfigState()

		tr, err := Run(&sc, req.Lookup, Sampled, 11)
		if err != nil {
			t.Fatal(err)
		}

		o, err := req.Lookup.Outputs(sc.ConfigState())
		if err != nil {
			t.Fatal(err)
		}

		// Whole actions after the first, in batches of 50 for the sampling error.
		per := map[int]float64{}
		for _, h := range tr.hits {
			per[h.action] += h.damage
		}

		actions := len(per)
		t0, t1 := tr.hits[0].t, tr.hits[len(tr.hits)-1].t
		total := 0.0

		var batches []float64

		batch := 0.0

		for a := 1; a < actions; a++ {
			total += per[a]
			batch += per[a]

			if a%50 == 0 {
				batches = append(batches, batch)
				batch = 0
			}
		}

		_, sd := meanSD(batches)
		rate := total / (t1 - t0)
		se := sd * math.Sqrt(float64(len(batches))) / (t1 - t0)

		t.Logf("%s %s: sampled %.6g, calc %.6g (%+.2e, %.1f SE)", name, req.Skill, rate, o.HitDPS, rate/o.HitDPS-1, math.Abs(rate-o.HitDPS)/se)

		if math.Abs(rate-o.HitDPS) > 4*se {
			t.Errorf("%s: sampled hit rate %v against the calc's %v (SE %v)", name, rate, o.HitDPS, se)
		}
	}
}
