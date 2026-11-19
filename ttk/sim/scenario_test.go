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

// withRolls makes a synth hand lucky or unlucky by luck (a share of its range) and gives crits their own range.
func withRolls(o *Outputs, luck, critLow, critHigh float64) *Outputs {
	c := *o
	h := c.Hands[0]
	ty := h.Types[0]
	ty.HitAverageDamage = (ty.MinDamage+ty.MaxDamage)/2 + luck*(ty.MaxDamage-ty.MinDamage)
	h.TotalCritMin, h.TotalCritMax = 2.5*ty.MinDamage*critLow, 2.5*ty.MaxDamage*critHigh
	ty.CritAverageDamage = (h.TotalCritMin+h.TotalCritMax)/2 + luck*(h.TotalCritMax-h.TotalCritMin)
	h.Types = []TypeRoll{ty}
	h.NonCritDamage, h.CritDamage = ty.HitAverageDamage, ty.CritAverageDamage
	h.AverageHitDamage = h.NonCritDamage*(1-h.CritChanceFraction) + h.CritDamage*h.CritChanceFraction
	h.TotalDPS = h.ExpectedActionDamage() / h.ActionSeconds
	c.Hands = []Hand{h}
	c.HitDPS, c.CombinedDPS = h.TotalDPS, h.TotalDPS

	return &c
}

// withAilment gives a synth hand an ailment: strongest 0 stacks every instance (its steady figure is then
// exact), otherwise its steady figure counts every instance and only stands in for the calc's.
func withAilment(o *Outputs, kind AilmentKind, strongest int, duration, perHit, perCrit, lo, hi float64) *Outputs {
	c := *o
	h := c.Hands[0]
	ah := AilmentHand{PerHit: perHit, PerCrit: perCrit, HitMin: lo, HitMax: hi, CritMin: 1.5 * lo, CritMax: 1.5 * hi}
	perLanded := (1-h.CritChanceFraction)*perHit*(lo+hi)/2 + h.CritChanceFraction*perCrit*1.5*(lo+hi)/2
	steady := h.HitsPerAction * h.HitChanceFraction / h.ActionSeconds * duration * perLanded
	c.Ailments = []Ailment{{Kind: kind, DurationSeconds: duration, MaxActive: strongest, SteadyDPS: steady, Hands: []AilmentHand{ah}}}
	c.RestDPS += steady
	c.Rest = append(append([]Source(nil), c.Rest...), Source{Name: kind.String(), DPS: steady})
	c.CombinedDPS += steady * c.CullMultiplier

	return &c
}

func withDot(o *Outputs, dps float64) *Outputs {
	c := *o
	c.RestDPS = dps
	c.Rest = []Source{{Name: "Damage over time", DPS: c.SteadyDPS()}}

	for _, a := range c.Ailments {
		c.Rest = append(c.Rest, Source{Name: a.Kind.String(), DPS: a.SteadyDPS})
	}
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
