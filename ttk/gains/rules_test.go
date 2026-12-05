package gains

import (
	"math"
	"testing"
)

func lines(texts ...string) []Line {
	out := make([]Line, 0, len(texts))
	for _, t := range texts {
		out = append(out, Line{Text: t, From: "passive Test"})
	}

	return out
}

func oneGain(t *testing.T, c Counter, want Gain) {
	t.Helper()

	if len(c.Rule.Gains) != 1 {
		t.Fatalf("gains %+v, want one", c.Rule.Gains)
	}

	g := c.Rule.Gains[0]
	if g.Event != want.Event || math.Abs(g.Amount-want.Amount) > 1e-12 || math.Abs(g.ChanceFraction-want.ChanceFraction) > 1e-12 || g.CooldownSeconds != want.CooldownSeconds {
		t.Fatalf("gain %+v, want %+v", g, want)
	}
}

func TestChargeRulesReadTheBuild(t *testing.T) {
	out := map[string]float64{"PowerChargesMax": 4, "PowerChargesMin": 1, "PowerChargesDuration": 12, "ManaCost": 15}

	c := Charges("power", &Build{Output: out, Lines: lines("25% chance to gain a Power Charge on Critical Strike", "8% chance to gain a Power Charge on Kill")})
	oneGain(t, c, Gain{Event: OnCrit, Amount: 1, ChanceFraction: 0.25})

	if c.Cap != 4 || c.Floor != 1 || c.Rule.Loss != LossAllExpire || c.Rule.DurationSeconds != 12 || len(c.Idle) != 1 {
		t.Fatalf("counter %+v", c)
	}

	oneGain(t, Charges("power", &Build{Output: out, Lines: lines("Gain a Power Charge after Spending a total of 200 Mana")}), Gain{Event: OnUse, Amount: 0.075, ChanceFraction: 1})
	oneGain(t, Charges("power", &Build{Output: out, Lines: lines("10% chance to gain a Power Charge on Non-Critical Strike")}), Gain{Event: OnNonCrit, Amount: 1, ChanceFraction: 0.1})
	oneGain(t, Charges("power", &Build{Output: out, Gems: []GemStat{{Effect: "SupportPowerChargeOnCritical", Stat: "add_power_charge_on_critical_strike_%", Value: 35}}}), Gain{Event: OnCrit, Amount: 1, ChanceFraction: 0.35})
	oneGain(t, Charges("frenzy", &Build{Output: out, Lines: lines("Gain a Frenzy Charge every 4 seconds")}), Gain{Event: PerSecond, Amount: 0.25, ChanceFraction: 1})

	// Another kind's line, or a melee line on a skill that is not melee, gives nothing.
	if c := Charges("frenzy", &Build{Output: out, Lines: lines("25% chance to gain a Power Charge on Critical Strike")}); len(c.Rule.Gains) != 0 {
		t.Fatalf("frenzy read a power charge line: %+v", c.Rule.Gains)
	}

	if c := Charges("endurance", &Build{Output: out, Lines: lines("10% chance to gain an Endurance Charge on Melee Critical Strike")}); len(c.Rule.Gains) != 0 {
		t.Fatalf("a melee crit line counted on a skill that is not melee: %+v", c.Rule.Gains)
	}
}

func TestRageRuleReadsTheBuild(t *testing.T) {
	out := map[string]float64{"MaximumRage": 30, "InherentRageLossDelay": 2, "InherentRageLoss": 10}

	c := Rage(&Build{Output: out, Melee: true, Attack: true, Lines: lines("Gain 2 Rage on Melee Hit", "Gain 3 Rage when Hit by an Enemy")})
	oneGain(t, c, Gain{Event: OnLanded, Amount: 2, ChanceFraction: 1})

	if c.Cap != 30 || c.Rule.Loss != LossDecay || c.Rule.DecayDelaySeconds != 2 || c.Rule.DecayPerSecond != 10 || len(c.Idle) != 1 {
		t.Fatalf("counter %+v", c)
	}

	if c := Rage(&Build{Output: out, Attack: true, Lines: lines("Gain 2 Rage on Melee Hit")}); len(c.Rule.Gains) != 0 {
		t.Fatalf("a melee line counted on a skill that is not melee: %+v", c.Rule.Gains)
	}
}

func TestWitherRuleReadsTheBuild(t *testing.T) {
	out := map[string]float64{"WitheredStackMax": 15}

	c := Wither(&Build{Output: out, Lines: lines("Every second, inflict Withered on nearby Enemies for 15 seconds", "Withered you Inflict expires 25% slower")})
	oneGain(t, c, Gain{Event: PerSecond, Amount: 1, ChanceFraction: 1})

	if c.Cap != 15 || c.Rule.Loss != LossEachExpires || math.Abs(c.Rule.DurationSeconds-20) > 1e-12 {
		t.Fatalf("counter %+v", c)
	}

	c = Wither(&Build{Output: out, Lines: lines("20% chance to inflict Withered for 2 seconds on Hit")})
	oneGain(t, c, Gain{Event: OnLanded, Amount: 1, ChanceFraction: 0.2})

	if c.Rule.DurationSeconds != 2 {
		t.Fatalf("duration %v", c.Rule.DurationSeconds)
	}
}

func TestStageRuleReadsTheSkillsInterval(t *testing.T) {
	b := &Build{Output: map[string]float64{"StagesMax": 5}, Gems: []GemStat{{Effect: "CycloneAltX", Stat: "cyclone_gain_stage_every_x_ms_while_channelling", Value: 400}}}

	c := Stages(b)
	oneGain(t, c, Gain{Event: PerSecond, Amount: 2.5, ChanceFraction: 1})

	if c.Cap != 5 || c.Floor != 1 || c.Rule.Loss != LossNone {
		t.Fatalf("counter %+v", c)
	}

	if c := Stages(&Build{Output: map[string]float64{"StagesMax": 10}}); len(c.Rule.Gains) != 0 {
		t.Fatalf("a skill without an interval stat got a rule: %+v", c.Rule.Gains)
	}
}
