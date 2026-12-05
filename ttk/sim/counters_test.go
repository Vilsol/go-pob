package sim

import (
	"fmt"
	"math"
	"testing"

	"github.com/Vilsol/go-pob/ttk/gains"
	"github.com/Vilsol/go-pob/ttk/simref"
)

// countCase is a ruled count on a synthetic skill whose hit grows by a tenth per count.
type countCase struct {
	name   string
	rule   gains.Rule
	floor  int
	config int
	cap    int
	crit   float64
	hit    float64
	action float64
	ref    simref.Count
}

func countCases() []countCase {
	return []countCase{
		{
			name: "charges on crit, all expire", floor: 0, config: 3, cap: 3, crit: 0.4, hit: 1, action: 0.5,
			rule: gains.Rule{Gains: []gains.Gain{{Event: gains.OnCrit, Amount: 1, ChanceFraction: 0.5}}, Loss: gains.LossAllExpire, DurationSeconds: 1.3},
			ref:  simref.Count{Cap: 3, PerCrit: 1, CritChance: 0.5, Duration: 1.3},
		},
		{
			name: "stacks on hit, each expires", floor: 0, config: 15, cap: 15, crit: 0.1, hit: 0.9, action: 0.37,
			rule: gains.Rule{Gains: []gains.Gain{{Event: gains.OnLanded, Amount: 1, ChanceFraction: 0.6}}, Loss: gains.LossEachExpires, DurationSeconds: 2.1},
			ref:  simref.Count{Cap: 15, PerLanded: 1, LandedChance: 0.6, Duration: 2.1, Each: true},
		},
		{
			name: "rage on crit, decaying", floor: 0, config: 30, cap: 30, crit: 0.1, hit: 0.8, action: 0.29,
			rule: gains.Rule{Gains: []gains.Gain{{Event: gains.OnCrit, Amount: 5, ChanceFraction: 1, CooldownSeconds: 0}}, Loss: gains.LossDecay, DecayDelaySeconds: 1.1, DecayPerSecond: 7},
			ref:  simref.Count{Cap: 30, PerCrit: 5, CritChance: 1, DecayDelay: 1.1, DecayRate: 7},
		},
		{
			name: "charges on non-crit, all expire", floor: 1, config: 4, cap: 5, crit: 0.35, hit: 0.85, action: 0.31,
			rule: gains.Rule{Gains: []gains.Gain{{Event: gains.OnNonCrit, Amount: 1, ChanceFraction: 0.3}}, Loss: gains.LossAllExpire, DurationSeconds: 1.7},
			ref:  simref.Count{Cap: 5, Floor: 1, PerNonCrit: 1, NonCritChance: 0.3, Duration: 1.7},
		},
		{
			name: "a fraction of a charge per use, all expire", floor: 0, config: 3, cap: 3, crit: 0.1, hit: 0.9, action: 0.27,
			rule: gains.Rule{Gains: []gains.Gain{{Event: gains.OnUse, Amount: 0.3, ChanceFraction: 1}}, Loss: gains.LossAllExpire, DurationSeconds: 0.7},
			ref:  simref.Count{Cap: 3, PerUse: 0.3, UseChance: 1, Duration: 0.7},
		},
		{
			name: "stages per second", floor: 1, config: 8, cap: 8, crit: 0.2, hit: 1, action: 0.41,
			rule: gains.Rule{Gains: []gains.Gain{{Event: gains.PerSecond, Amount: 2.3, ChanceFraction: 1}}},
			ref:  simref.Count{Cap: 8, Floor: 1, PerSecond: 2.3},
		},
		{
			name: "count on use with a landed cooldown", floor: 0, config: 6, cap: 6, crit: 0.3, hit: 0.7, action: 0.23,
			rule: gains.Rule{Gains: []gains.Gain{
				{Event: gains.OnUse, Amount: 1, ChanceFraction: 0.25},
				{Event: gains.OnLanded, Amount: 1, ChanceFraction: 1, CooldownSeconds: 0.53},
			}, Loss: gains.LossAllExpire, DurationSeconds: 0.9},
			ref: simref.Count{Cap: 6, PerUse: 1, UseChance: 0.25, PerLanded: 1, LandedChance: 1, LandedCooldown: 0.53, Duration: 0.9},
		},
	}
}

func countOutputs(c countCase, n int) *Outputs {
	return synth(1000*(1+0.1*float64(n)), c.action, c.hit, c.crit)
}

func (c countCase) scenario(pool float64, warm bool) (Scenario, *StaticLookup) {
	states := map[State]*Outputs{}
	for n := 0; n <= c.cap; n++ {
		states[State(0).WithStack(0, n)] = countOutputs(c, n)
	}

	rule := c.rule
	sc := Scenario{
		PoolDamage: pool, LifeDamage: pool, CapSeconds: 600, Warm: warm,
		Stacks: []StackRamp{{ID: "stacks:test", Label: "Test count", Config: c.config, Cap: c.cap, Floor: c.floor, Rule: &rule}},
	}

	return sc, &StaticLookup{States: states}
}

func (c countCase) reference(pool float64, warm bool) simref.Fight {
	ref := c.ref
	ref.Warm = float64(c.config)

	hand := func(n int) simref.Hand {
		h := countOutputs(c, n).Hands[0]
		rh := simref.Hand{Action: h.ActionSeconds, HitsPerAction: h.HitsPerAction, HitChance: h.HitChanceFraction, CritChance: h.CritChanceFraction, AverageHit: h.AverageHitDamage, NonCrit: h.NonCritDamage, Crit: h.CritDamage}

		for _, r := range h.Types {
			rh.Rolls = append(rh.Rolls, simref.Roll{Min: r.MinDamage, Max: r.MaxDamage, HitAverage: r.HitAverageDamage, CritAverage: r.CritAverageDamage})
		}

		return rh
	}

	return simref.Fight{
		Pool: pool, Life: pool, Cap: 600, Warm: warm, Counts: []simref.Count{ref},
		State: func(now simref.Now) simref.State {
			// A count between two whole ones blends their hits by the fraction, as the averaged fight does.
			v := now.Counts[0]
			lo := int(math.Floor(v + 1e-9))
			h := hand(lo)

			if f := v - float64(lo); f > 1e-9 {
				hi := hand(lo + 1)
				h.AverageHit += f * (hi.AverageHit - h.AverageHit)
			}

			return simref.State{Hands: []simref.Hand{h}}
		},
	}
}

// Each ruled count agrees with the reference: the averaged fight within the reference's clock, sampled means
// within sampling error, cold and warm.
func TestRuledCountsAgreeWithTheReference(t *testing.T) {
	const (
		pool = 60000
		n    = 300
	)

	for _, c := range countCases() {
		for _, warm := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s warm %v", c.name, warm), func(t *testing.T) {
				t.Parallel()

				sc, lookup := c.scenario(pool, warm)
				ref := c.reference(pool, warm)

				tr, err := Run(&sc, lookup, Expected, 0)
				if err != nil {
					t.Fatal(err)
				}

				want := simref.Expected(&ref, refStep)

				xs, ys := make([]float64, 0, n), make([]float64, 0, n)

				for i := range n {
					s, err := Run(&sc, lookup, Sampled, seedOf(7, i))
					if err != nil {
						t.Fatal(err)
					}

					xs = append(xs, s.EndSeconds)
					ys = append(ys, simref.Sampled(&ref, sampledStep, uint64(9000+i)).Seconds) //nolint:gosec // a run index
				}

				m1, sd1 := meanSD(xs)
				m2, sd2 := meanSD(ys)
				z := math.Abs(m1-m2) / math.Hypot(sd1, sd2) * math.Sqrt(n)

				t.Logf("averaged %.4f s (%d actions) vs %.4f s (%d); sampled %.4f vs %.4f (z %.2f); steps %d",
					tr.EndSeconds, tr.Actions, want.Seconds, want.Actions, m1, m2, z, len(tr.Stacks[0]))

				if !tr.Killed || tr.Actions != want.Actions || math.Abs(tr.EndSeconds-want.Seconds) > 2*refStep {
					t.Errorf("averaged fight %v s, %d actions; the reference's %v s, %d actions", tr.EndSeconds, tr.Actions, want.Seconds, want.Actions)
				}

				if z > 4 {
					t.Errorf("sampled means differ by %.2f standard errors", z)
				}
			})
		}
	}
}

// Gate 1 for a ruled count: a warm fight whose rule sustains Config's count keeps it, so every hit deals the
// calc's damage at that count and the long-run rate is the calc's.
func TestSustainedCountConvergesToTheCalc(t *testing.T) {
	c := countCase{
		name: "charges on every hit", config: 3, cap: 3, crit: 0.2, hit: 1, action: 0.5,
		rule: gains.Rule{Gains: []gains.Gain{{Event: gains.OnLanded, Amount: 1, ChanceFraction: 1}}, Loss: gains.LossAllExpire, DurationSeconds: 1.3},
	}

	sc, lookup := c.scenario(unlimitedPool, true)
	sc.CapSeconds = 120

	tr, err := Run(&sc, lookup, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	cfg := lookup.States[sc.ConfigState()]
	dealt := 0.0

	for _, h := range tr.hits {
		dealt += h.damage
	}

	rate := dealt / (float64(tr.Actions) * c.action)
	t.Logf("rate %.9g against the calc's %.9g at %d; %d actions, count steps %v", rate, cfg.DPS(), c.config, tr.Actions, tr.Stacks[0])

	if math.Abs(rate/cfg.DPS()-1) > convergenceTolerance || len(tr.Stacks[0]) != 1 {
		t.Fatalf("rate %v against %v; count steps %v", rate, cfg.DPS(), tr.Stacks[0])
	}
}
