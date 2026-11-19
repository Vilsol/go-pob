package sim

import (
	"math"
	"testing"

	"github.com/Vilsol/go-pob/ttk/result"
)

// synth is a hit skill the way the calc would report it: one damage type rolling 0.8 to 1.2 of its
// average, crits at 2.5 times.
func synth(nonCrit, actionSeconds, hitChance, critChance float64) *Outputs {
	h := Hand{
		ActionSeconds:      actionSeconds,
		HitsPerAction:      1,
		HitChanceFraction:  hitChance,
		CritChanceFraction: critChance,
		NonCritDamage:      nonCrit,
		CritDamage:         2.5 * nonCrit,
		Types:              []TypeRoll{{MinDamage: 0.8 * nonCrit, MaxDamage: 1.2 * nonCrit, HitAverageDamage: nonCrit, CritAverageDamage: 2.5 * nonCrit}},
	}
	h.AverageHitDamage = h.NonCritDamage*(1-critChance) + h.CritDamage*critChance
	h.TotalDPS = h.ExpectedActionDamage() / actionSeconds

	return &Outputs{Skill: "Test Strike", Hands: []Hand{h}, HitDPS: h.TotalDPS, CullMultiplier: 1, CombinedDPS: h.TotalDPS}
}

func withDot(o *Outputs, dps float64) *Outputs {
	c := *o
	c.RestDPS = dps
	c.Rest = []Source{{Name: "Damage over time", DPS: dps}}
	c.CombinedDPS = c.HitDPS + dps

	return &c
}

func withCull(o *Outputs, fraction float64) *Outputs {
	c := *o
	c.CullFraction = fraction
	c.CullMultiplier = 1 / (1 - fraction)
	c.CombinedDPS = c.DPS() * c.CullMultiplier

	return &c
}

func scaledOut(o *Outputs, f float64) *Outputs {
	l := &scaled{inner: &StaticLookup{Default: o}, factor: f}
	c, _ := l.Outputs(0)

	return c
}

// request wraps a scenario in a request with references taken from the Config state.
func request(sc Scenario, lookup Lookup) *Request {
	o, err := lookup.Outputs(sc.ConfigState())
	if err != nil {
		panic(err)
	}

	ref := Reference{
		SidebarDPS: o.CombinedDPS, SidebarLabel: "Combined DPS", ConfigDPS: o.CombinedDPS,
		RotationDPS: o.DPS(), CulledRotationDPS: o.DPS() * o.CullMultiplier,
	}

	return &Request{
		Run: "test", Scenario: sc, Lookup: lookup, Reference: ref, Skill: o.Skill, Mode: result.ModeFull,
		Seed: 7, Samples: 60, Columns: 40,
	}
}

func flask(id string, duration, used, capacity, gain float64) Toggle {
	return Toggle{ID: id, Label: id, Slot: id, Kind: KindFlask, DurationSeconds: duration, ChargesUsed: used, ChargesMax: capacity, GainPerSecond: gain, GainMod: 1}
}

func mustSimulate(t *testing.T, req *Request) *Session {
	t.Helper()

	s, err := Simulate(req, Options{})
	if err != nil {
		t.Fatal(err)
	}

	if err := result.Validate(s.Result()); err != nil {
		t.Fatalf("result fails the validator:\n%v", err)
	}

	return s
}

func near(a, b, rel float64) bool {
	return math.Abs(a-b) <= rel*math.Max(math.Abs(a), math.Abs(b))
}
