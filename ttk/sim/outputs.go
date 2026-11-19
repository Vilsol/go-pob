package sim

import (
	"math"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/mod"
)

// TypeRoll is one damage type of a hit: the calc's non-crit range and both averages.
type TypeRoll struct {
	MinDamage         float64
	MaxDamage         float64
	HitAverageDamage  float64
	CritAverageDamage float64
}

// Hand is one way the skill lands its hits; an attack dual wielding alternates two.
type Hand struct {
	ActionSeconds float64
	// HitsPerAction is the calc's DPS multiplier times its quantity multiplier.
	HitsPerAction      float64
	HitChanceFraction  float64
	CritChanceFraction float64
	// AverageHitDamage is the calc's crit-blended damage of one landed hit.
	AverageHitDamage float64
	NonCritDamage    float64
	CritDamage       float64
	Types            []TypeRoll
	// TotalDPS is the calc's hit DPS of this hand, for the convergence check.
	TotalDPS float64
}

// ExpectedActionDamage is one action's expected hit damage.
func (h *Hand) ExpectedActionDamage() float64 {
	return h.AverageHitDamage * h.HitChanceFraction * h.HitsPerAction
}

// Source is a named share of the damage the timeline does not split into hits.
type Source struct {
	Name string
	DPS  float64
}

// Outputs is what the timeline reads from one calc of one state. Nothing here is computed by the timeline.
type Outputs struct {
	Skill string
	Hands []Hand
	// SimultaneousHands: every action swings both hands at once, at the skill's combined speed.
	SimultaneousHands   bool
	SimultaneousSeconds float64
	// HitDPS is the calc's hit DPS (TotalDPS); RestDPS is everything else it counts, before cull.
	HitDPS  float64
	RestDPS float64
	Rest    []Source
	// CullFraction of maximum life; CullMultiplier is how the calc folded it into its DPS.
	CullFraction   float64
	CullMultiplier float64
	// CombinedDPS is the calc's figure with cull; FullDPS sums the Full DPS skills, 0 when unused.
	CombinedDPS float64
	FullDPS     float64
	// FlaskChargeOnCritFraction is the chance a crit gives each flask a charge.
	FlaskChargeOnCritFraction float64
	// ShowAverage marks a skill whose calc reports damage per use, not a rate; the timeline refuses it.
	ShowAverage bool
}

// DPS is the calc's rate without cull: what the timeline's long-run rate must equal.
func (o *Outputs) DPS() float64 { return o.HitDPS + o.RestDPS }

var damageTypes = []string{"Physical", "Lightning", "Cold", "Fire", "Chaos"}

func or1(v float64) float64 {
	if v == 0 {
		return 1
	}

	return v
}

func hand(out map[string]float64, quantity float64) Hand {
	speed := out["HitSpeed"]
	if speed == 0 {
		speed = out["Speed"]
	}

	h := Hand{
		HitsPerAction:      or1(out["DpsMultiplier"]) * quantity,
		HitChanceFraction:  out["HitChance"] / 100,
		CritChanceFraction: out["CritChance"] / 100,
		AverageHitDamage:   out["AverageHit"],
		TotalDPS:           out["TotalDPS"],
	}
	if speed > 0 {
		h.ActionSeconds = 1 / speed
	}

	for _, t := range damageTypes {
		r := TypeRoll{
			MinDamage:         out[t+"Min"],
			MaxDamage:         out[t+"Max"],
			HitAverageDamage:  out[t+"HitAverage"],
			CritAverageDamage: out[t+"CritAverage"],
		}
		h.NonCritDamage += r.HitAverageDamage
		h.CritDamage += r.CritAverageDamage

		if r.HitAverageDamage > 0 || r.CritAverageDamage > 0 {
			h.Types = append(h.Types, r)
		}
	}

	return h
}

// Extract reads the timeline's view of one calc. It needs PerHitOutputs on the override.
func Extract(env *calculator.Environment) Outputs {
	p := env.Player
	out := p.Output
	o := Outputs{
		HitDPS:         out["TotalDPS"],
		CombinedDPS:    out["CombinedDPS"],
		FullDPS:        out["FullDPS"],
		CullFraction:   out["CullPercent"] / 100,
		CullMultiplier: or1(out["CullMultiplier"]),
	}

	if ms := p.MainSkill; ms != nil {
		if ms.ActiveEffect != nil && ms.ActiveEffect.GrantedEffect != nil {
			o.Skill = ms.ActiveEffect.GrantedEffect.Name()
		}

		o.ShowAverage = ms.SkillData != nil && ms.SkillData.ShowAverage
		o.SimultaneousHands = ms.SkillData != nil && ms.SkillData.DoubleHitsWhenDualWielding
	}

	quantity := or1(out["QuantityMultiplier"])

	for _, t := range []calculator.OutTable{calculator.OutTableMainHand, calculator.OutTableOffHand} {
		if ht := p.OutputTable[t]; ht != nil && ht["TotalDPS"] > 0 {
			if h := hand(ht, quantity); h.ActionSeconds > 0 {
				o.Hands = append(o.Hands, h)
			}
		}
	}

	o.SimultaneousHands = o.SimultaneousHands && len(o.Hands) > 1
	if o.SimultaneousHands {
		speed := out["HitSpeed"]
		if speed == 0 {
			speed = out["Speed"]
		}

		o.SimultaneousSeconds = 1 / speed
	}

	if len(o.Hands) == 0 && o.HitDPS > 0 {
		if h := hand(out, quantity); h.ActionSeconds > 0 {
			o.Hands = append(o.Hands, h)
		}
	}

	// Cull and the enemy's reserved life multiply the calc's figure last; the timeline counts both on the pool.
	pre := o.CombinedDPS / (o.CullMultiplier * or1(out["ReservationDpsMultiplier"]))
	o.RestDPS = math.Max(0, pre-o.HitDPS)

	if o.RestDPS > 0 {
		dot := math.Min(out["TotalDotDPS"], o.RestDPS)
		impale := math.Min(out["ImpaleDPS"], o.RestDPS-dot)

		for _, s := range []Source{{"Damage over time", dot}, {"Impale", impale}, {"Other", o.RestDPS - dot - impale}} {
			if s.DPS > o.RestDPS*1e-12 {
				o.Rest = append(o.Rest, s)
			}
		}
	}

	o.FlaskChargeOnCritFraction = math.Min(100, env.ModDB.Sum(mod.TypeBase, nil, "FlaskChargeOnCritChance")) / 100

	return o
}
