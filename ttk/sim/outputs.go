package sim

import (
	"math"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/ttk/result"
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
	// TotalCritMin and TotalCritMax are the calc's range of a crit summed over types; 0 when not reported.
	TotalCritMin float64
	TotalCritMax float64
	// TotalDPS is the calc's hit DPS of this hand, for the convergence check.
	TotalDPS float64
}

// rolls are one landed hit's damage types as rolls, crit or not. A crit's range is each type's range scaled
// so the types sum to the calc's crit totals; without them, by the type's crit average over its average.
func (h *Hand) rolls(crit bool) []Roll {
	out := make([]Roll, 0, len(h.Types))

	var lo, hi float64

	for _, t := range h.Types {
		lo += t.MinDamage
		hi += t.MaxDamage
	}

	for _, t := range h.Types {
		if !crit {
			out = append(out, NewRoll(t.MinDamage, t.MaxDamage, t.HitAverageDamage))

			continue
		}

		switch {
		case h.TotalCritMax > 0 && lo > 0 && hi > 0:
			out = append(out, NewRoll(t.MinDamage*h.TotalCritMin/lo, t.MaxDamage*h.TotalCritMax/hi, t.CritAverageDamage))
		case t.HitAverageDamage > 0:
			k := t.CritAverageDamage / t.HitAverageDamage
			out = append(out, NewRoll(t.MinDamage*k, t.MaxDamage*k, t.CritAverageDamage))
		default:
			out = append(out, NewRoll(t.CritAverageDamage, t.CritAverageDamage, t.CritAverageDamage))
		}
	}

	return out
}

// blendRatio rescales rolled hits to the calc's average hit when its parts do not sum to it.
func (h *Hand) blendRatio() float64 {
	if blend := h.CritChanceFraction*h.CritDamage + (1-h.CritChanceFraction)*h.NonCritDamage; blend > 0 {
		return h.AverageHitDamage / blend
	}

	return 1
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
	// CullRegularFraction culls on any landed hit, CullCriticalFraction on a crit: the two the calc folds into
	// CullFraction by the chance of a crit in a second. Both 0 when the calc did not report them.
	CullRegularFraction  float64
	CullCriticalFraction float64
	// CombinedDPS is the calc's figure with cull; FullDPS sums the Full DPS skills, 0 when unused.
	CombinedDPS float64
	FullDPS     float64
	// FlaskChargeOnCritFraction is the chance a crit gives each flask a charge.
	FlaskChargeOnCritFraction float64
	// ShowAverage marks a skill whose calc reports damage per use, not a rate; the timeline refuses it.
	ShowAverage bool
	// Ailments the timeline runs as instances; their steady figures are inside RestDPS.
	Ailments []Ailment
	// ImpaleStacksMax is the most impales the calc lets the enemy carry.
	ImpaleStacksMax float64
	// Skills are the Full DPS skills besides the main one, in the calc's order; none without Full DPS.
	Skills []SkillUse
	// RollUps are Full DPS's ailment and damage over time totals; MainOutsideFullDPS is set when the main skill's
	// socket group is not in Full DPS; FullPreCullDPS is Full DPS before its cull.
	RollUps            []RollUp
	MainOutsideFullDPS bool
	FullPreCullDPS     float64
}

// RollUp is one of Full DPS's totals of ailments or damage over time, and the part of it the main skill's own
// figures deal on the timeline.
type RollUp struct {
	Name, Source   string
	DPS, Delivered float64
}

// cullAt is the cull a landed hit of this kind has, a share of maximum life: the regular cull on any hit and the
// critical cull on a crit. Without the two from the calc, every hit has the calc's folded figure.
func (o *Outputs) cullAt(kind result.HitKind) float64 {
	switch {
	case o.CullRegularFraction == 0 && o.CullCriticalFraction == 0:
		return o.CullFraction
	case kind == result.HitMiss:
		return 0
	case kind == result.HitCrit:
		return math.Max(o.CullRegularFraction, o.CullCriticalFraction)
	default:
		return o.CullRegularFraction
	}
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
		TotalCritMin:       out["TotalCritMin"],
		TotalCritMax:       out["TotalCritMax"],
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
		HitDPS:               out["TotalDPS"],
		CombinedDPS:          out["CombinedDPS"],
		FullDPS:              out["FullDPS"],
		CullFraction:         out["CullPercent"] / 100,
		CullMultiplier:       or1(out["CullMultiplier"]),
		CullRegularFraction:  out["CullPercentRegular"] / 100,
		CullCriticalFraction: out["CullPercentCritical"] / 100,
	}

	if ms := p.MainSkill; ms != nil {
		if ms.ActiveEffect != nil && ms.ActiveEffect.GrantedEffect != nil {
			o.Skill = ms.ActiveEffect.GrantedEffect.Name()
		}

		o.ShowAverage = ms.SkillData != nil && ms.SkillData.ShowAverage
		o.SimultaneousHands = ms.SkillData != nil && ms.SkillData.DoubleHitsWhenDualWielding
	}

	quantity := or1(out["QuantityMultiplier"])

	var tables []map[string]float64

	for _, t := range []calculator.OutTable{calculator.OutTableMainHand, calculator.OutTableOffHand} {
		if ht := p.OutputTable[t]; ht != nil && ht["TotalDPS"] > 0 {
			if h := hand(ht, quantity); h.ActionSeconds > 0 {
				o.Hands = append(o.Hands, h)
				tables = append(tables, ht)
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
			tables = append(tables, out)
		}
	}

	// Cull and the enemy's reserved life multiply the calc's figure last; the timeline counts both on the pool.
	pre := o.CombinedDPS / (o.CullMultiplier * or1(out["ReservationDpsMultiplier"]))
	o.RestDPS = math.Max(0, pre-o.HitDPS)

	if o.RestDPS > 0 {
		readAilments(&o, out, tables)

		dot := math.Min(out["TotalDotDPS"], o.RestDPS)
		impale := math.Min(out["ImpaleDPS"], o.RestDPS-dot)
		left := dot

		for i := range o.Ailments {
			a := &o.Ailments[i]
			a.SteadyDPS = math.Min(a.SteadyDPS, left)
			left -= a.SteadyDPS
			o.Rest = append(o.Rest, Source{Name: a.Kind.String(), DPS: a.SteadyDPS})
		}

		for _, s := range []Source{{"Damage over time", left}, {"Impale", impale}, {"Other", o.RestDPS - dot - impale}} {
			if s.DPS > o.RestDPS*1e-12 {
				o.Rest = append(o.Rest, s)
			}
		}
	}

	readSkills(&o, env)

	o.FlaskChargeOnCritFraction = math.Min(100, env.ModDB.Sum(mod.TypeBase, nil, "FlaskChargeOnCritChance")) / 100
	if out["ImpaleDPS"] > 0 {
		o.ImpaleStacksMax = out["ImpaleStacksMax"]
	}

	return o
}
