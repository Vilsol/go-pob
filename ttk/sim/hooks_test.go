package sim

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/utils"
)

// The flask figures are the calc's own, per slot, not a reading of the mod list.
func TestFlaskFiguresComeFromTheCalc(t *testing.T) {
	b := loadBuild(t, committedBuild("1.xml"))
	env := calculator.GetMiscCalculator(b).Calc(&calculator.CalcOverride{PerHitOutputs: true})
	out := env.Player.Output

	toggles, _ := Toggles(b, env)
	flasks := 0

	for _, tg := range toggles {
		if tg.Kind != KindFlask {
			continue
		}

		flasks++
		key := "Flask" + strings.TrimPrefix(tg.Slot, "Flask ")

		for name, want := range map[string]float64{
			"Duration": tg.DurationSeconds, "ChargesMax": tg.ChargesMax, "ChargesUsed": tg.ChargesUsed, "GainMod": tg.GainMod,
			"NotConsumeChance": tg.NotConsumeFraction * 100,
			"ChargesGenerated": tg.GainPerSecond - out[key+"ChargesGeneratedEmptySlots"],
		} {
			if got := out[key+name]; got != want {
				t.Errorf("%s: %s%s is %v, the toggle has %v", tg.Label, key, name, got, want)
			}
		}

		if tg.DurationSeconds <= 0 || tg.ChargesUsed <= 0 {
			t.Errorf("%s: duration %v, charges used %v", tg.Label, tg.DurationSeconds, tg.ChargesUsed)
		}
	}

	if flasks == 0 {
		t.Fatal("1.xml has no simulated flask: the case checks nothing")
	}

	t.Logf("%d flasks read from %s outputs", flasks, strconv.Itoa(len(toggles)))
}

// A cold start's first state is the calc with no impale on the enemy, asserted at zero, not one stack's calc
// with the impale damage taken out.
func TestNoImpaleIsTheCalcAtZero(t *testing.T) {
	b := loadBuild(t, committedBuild("3.xml"))

	req, err := Prepare(b, testSetup())
	if err != nil {
		t.Fatal(err)
	}

	zero := req.Scenario.ConfigState().WithStack(0, 0)

	got, err := req.Lookup.Outputs(zero)
	if err != nil {
		t.Fatal(err)
	}

	l := req.Lookup.(*CalcLookup)
	ov := l.override(zero)
	ov.ZeroCounts, ov.ConfigInputs = nil, append(ov.ConfigInputs, pob.Input{Name: "multiplierImpalesOnEnemy", Number: utils.Ptr(0.0)})
	want := Extract(l.misc.Calc(&ov))
	want.keepSteady(l.steady)

	t.Logf("%s at no impale: %.10g, the calc at zero %.10g", req.Skill, got.DPS(), want.DPS())

	if got.DPS() != want.DPS() || got.HitDPS != want.HitDPS {
		t.Fatalf("no impale: DPS %v (hits %v), the calc at zero %v (hits %v)", got.DPS(), got.HitDPS, want.DPS(), want.HitDPS)
	}
}

// critCull is a synth hit with a regular cull and a critical cull, the calc's fold of the two in CullFraction.
func critCull(critChance float64) *Outputs {
	o := withCull(synth(1000, 0.5, 1, critChance), 0.1)
	o.CullRegularFraction, o.CullCriticalFraction = 0.05, 0.3

	return o
}

// A sampled hit culls at the regular cull and a sampled crit at the critical cull; the averaged fight keeps the
// calc's fold. With every hit a crit the kill is at the critical cull, with none at the regular cull.
func TestCriticalCullIsPerHit(t *testing.T) {
	for _, c := range []struct {
		crit, at float64
	}{{1, 0.3}, {0, 0.05}} {
		o := critCull(c.crit)
		sc := Scenario{PoolDamage: 100000, LifeDamage: 100000, CapSeconds: 600}

		tr, err := Run(&sc, &StaticLookup{Default: o}, Sampled, 5)
		if err != nil {
			t.Fatal(err)
		}

		hit := o.Hands[0].NonCritDamage * (1 - c.crit) * 1.2
		hit += o.Hands[0].CritDamage * c.crit * 1.2

		if !tr.Killed || tr.Culled <= 0 || tr.Culled > c.at*sc.LifeDamage || tr.Culled < c.at*sc.LifeDamage-hit {
			t.Fatalf("crit chance %v: culled %v of a pool with cull at %v", c.crit, tr.Culled, c.at*sc.LifeDamage)
		}

		avg, err := Run(&sc, &StaticLookup{Default: o}, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		if avg.Culled > o.CullFraction*sc.LifeDamage || avg.Culled < o.CullFraction*sc.LifeDamage-o.Hands[0].AverageHitDamage {
			t.Fatalf("crit chance %v: the averaged fight culled %v, its fold is at %v", c.crit, avg.Culled, o.CullFraction*sc.LifeDamage)
		}
	}
}

// The reference simulator culls the same way: sampled means agree on a fight with half the hits crits.
func TestCriticalCullAgreesWithTheReference(t *testing.T) {
	o := critCull(0.5)
	sc := Scenario{PoolDamage: 60000, LifeDamage: 60000, CapSeconds: 600}
	g := generated{name: "critical cull", sc: sc, lookup: &StaticLookup{States: map[State]*Outputs{0: o}}}
	g.ref = reference(&g.sc, g.lookup.States)

	m1, se1 := sampleMean(g, 400, 3)
	m2, se2 := refMean(g, 400, 3000)
	z := math.Abs(m1-m2) / math.Hypot(se1, se2)

	t.Logf("sampled mean %.4f ± %.4f, reference %.4f ± %.4f (z %.2f)", m1, se1, m2, se2, z)

	if z > 4 {
		t.Fatalf("sampled means differ by %.2f standard errors", z)
	}
}

// What Path of Building cannot ramp stays at Config's value, and the "simulated here" list says why: wither has an
// effect per stack and a maximum but no rate, rage gain is a flag, and no source gains a charge.
func TestNotSimulatedStatesSayWhy(t *testing.T) {
	req, err := Prepare(loadBuild(t, committedBuild("3.xml")), testSetup())
	if err != nil {
		t.Fatal(err)
	}

	for option, why := range map[string]string{
		"multiplierWitheredStackCount": "not the rate a hit or cast applies one",
		"multiplierRage":               "Config's count, 100, is past the 63 a state can carry",
		"usePowerCharges":              "no source that gains a charge",
	} {
		found := false

		for _, o := range req.Owned {
			if o.ConfigOption == option {
				found = true

				if o.Simulated || !strings.Contains(o.Why, why) {
					t.Errorf("%s: simulated %v, %q does not say %q", option, o.Simulated, o.Why, why)
				}
			}
		}

		if !found {
			t.Errorf("%s is not in the list", option)
		}
	}

	pack, err := PreparePack(loadBuild(t, committedBuild("3.xml")), testSetup(), []PackMember{{Label: "Brute", Enemy: testBoss(1e6), Count: 3}}, 2)
	if err != nil {
		t.Fatal(err)
	}

	// Every state left unsimulated says why, and no simulated one carries a reason.
	for _, o := range append(req.Owned, pack.Owned...) {
		if o.Simulated == (o.Why != "") {
			t.Errorf("%s %q: simulated %v, why %q", o.ID, o.Label, o.Simulated, o.Why)
		}
	}
}
