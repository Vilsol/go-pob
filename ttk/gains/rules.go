package gains

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Counter is one counted state with its rule, as a build carries it.
type Counter struct {
	// Family is "power", "frenzy", "endurance", "rage", "wither" or "stages".
	Family string
	Rule   Rule
	Cap    int
	Floor  int
	// Sources name each gain the rule has, and Idle the sources the build carries that never fire in a fight
	// against one enemy, with why.
	Sources []string
	Idle    []string
}

// Families are the counted states the rules cover, in the order they are offered.
var Families = []string{"power", "frenzy", "endurance", "rage", "wither", "stages"}

// line is a mod line form: its pattern, and what a match gives (nil when it never fires in a single fight).
type line struct {
	re   *regexp.Regexp
	gain func(b *Build, m []string) *Gain
	idle string
}

func num(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)

	return v
}

func pct(s string) float64 { return num(s) / 100 }

// chargeLines are the mod lines that gain a charge of the named kind, by the line's own wording.
func chargeLines(kind string) []line {
	k := `an? ` + kind + ` charge`

	return []line{
		{re: regexp.MustCompile(`(?i)^(\d+)% chance to gain ` + k + ` on critical strike$`), gain: func(_ *Build, m []string) *Gain {
			return &Gain{Event: OnCrit, Amount: 1, ChanceFraction: pct(m[1])}
		}},
		{re: regexp.MustCompile(`(?i)^gain ` + k + ` on critical strike$`), gain: func(_ *Build, _ []string) *Gain {
			return &Gain{Event: OnCrit, Amount: 1, ChanceFraction: 1}
		}},
		{re: regexp.MustCompile(`(?i)^(\d+)% chance to gain ` + k + ` on melee critical strike$`), gain: func(b *Build, m []string) *Gain {
			if !b.Melee {
				return nil
			}

			return &Gain{Event: OnCrit, Amount: 1, ChanceFraction: pct(m[1])}
		}},
		{re: regexp.MustCompile(`(?i)^(\d+)% chance to gain ` + k + ` on non-critical strike$`), gain: func(_ *Build, m []string) *Gain {
			return &Gain{Event: OnNonCrit, Amount: 1, ChanceFraction: pct(m[1])}
		}},
		{re: regexp.MustCompile(`(?i)^gain ` + k + ` on non-critical strike$`), gain: func(_ *Build, _ []string) *Gain {
			return &Gain{Event: OnNonCrit, Amount: 1, ChanceFraction: 1}
		}},
		{re: regexp.MustCompile(`(?i)^(\d+)% chance to gain ` + k + ` on hit$`), gain: func(_ *Build, m []string) *Gain {
			return &Gain{Event: OnLanded, Amount: 1, ChanceFraction: pct(m[1])}
		}},
		{re: regexp.MustCompile(`(?i)^gain ` + k + ` every (\d+(?:\.\d+)?) seconds$`), gain: func(_ *Build, m []string) *Gain {
			return &Gain{Event: PerSecond, Amount: 1 / num(m[1]), ChanceFraction: 1}
		}},
		{re: regexp.MustCompile(`(?i)^gain ` + k + ` every second if you haven't lost ` + kind + ` charges recently$`), gain: func(_ *Build, _ []string) *Gain {
			return &Gain{Event: PerSecond, Amount: 1, ChanceFraction: 1}
		}},
		{re: regexp.MustCompile(`(?i)^gain ` + k + ` after spending a total of (\d+) mana$`), gain: func(b *Build, m []string) *Gain {
			if b.Output["ManaCost"] <= 0 {
				return nil
			}

			return &Gain{Event: OnUse, Amount: b.Output["ManaCost"] / num(m[1]), ChanceFraction: 1}
		}},
		{re: regexp.MustCompile(`(?i)^(?:(\d+)% chance to )?gain ` + k + ` on kill`), idle: "on kill: the fight has one enemy"},
		{re: regexp.MustCompile(`(?i)^(?:(\d+)% chance to )?gain ` + k + ` on killing`), idle: "on kill: the fight has one enemy"},
		{re: regexp.MustCompile(`(?i)^(?:(\d+)% chance to )?gain ` + k + ` when you (?:block|are hit)`), idle: "when hit or blocking: the fight has no enemy hits"},
		{re: regexp.MustCompile(`(?i)^gain ` + k + ` every second if you've been hit recently$`), idle: "when hit: the fight has no enemy hits"},
		{re: regexp.MustCompile(`(?i)^(\d+)% chance to gain ` + k + ` when you stun`), idle: "on stun: the fight has no stun"},
	}
}

// chargeGems are the main skill's gem stats that gain a charge, as percent chances.
var chargeGems = map[string][]struct {
	stat  string
	event Event
	idle  string
}{
	"power": {
		{"add_power_charge_on_critical_strike_%", OnCrit, ""},
		{"chance_to_gain_power_charge_on_rare_or_unique_enemy_hit_%", OnLanded, ""},
		{"chance_to_grant_power_charge_on_death_%", "", "on the cursed enemy's death: the fight has one enemy"},
	},
	"frenzy": {
		{"add_frenzy_charge_on_skill_hit_%", OnLanded, ""},
		{"chance_to_gain_frenzy_charge_on_killing_frozen_enemy_%", "", "on kill: the fight has one enemy"},
		{"add_frenzy_charge_on_kill_%_chance", "", "on kill: the fight has one enemy"},
	},
	"endurance": {
		{"gain_endurance_charge_on_melee_stun", "", "on stun: the fight has no stun"},
	},
}

func (b *Build) scan(lines []line, rule *Rule, c *Counter) {
	for _, l := range b.Lines {
		text := strings.ReplaceAll(l.Text, "&apos;", "'")

		for _, f := range lines {
			m := f.re.FindStringSubmatch(text)
			if m == nil {
				continue
			}

			if f.idle != "" {
				c.Idle = append(c.Idle, fmt.Sprintf("%s (%s): %s", text, l.From, f.idle))

				break
			}

			if g := f.gain(b, m); g != nil {
				g.Source = text + " (" + l.From + ")"
				rule.Gains = append(rule.Gains, *g)
			}

			break
		}
	}
}

// Charges is the rule for power, frenzy or endurance charges: a gain refreshes every charge of the kind, and they
// all expire the calc's charge duration after the last gain.
func Charges(kind string, b *Build) Counter {
	title := strings.ToUpper(kind[:1]) + kind[1:]
	c := Counter{
		Family: kind,
		Cap:    int(math.Round(b.Output[title+"ChargesMax"])),
		Floor:  int(math.Round(b.Output[title+"ChargesMin"])),
		Rule:   Rule{Loss: LossAllExpire, DurationSeconds: b.Output[title+"ChargesDuration"]},
	}

	b.scan(chargeLines(kind), &c.Rule, &c)

	for _, g := range chargeGems[kind] {
		v, ok := b.Gem(g.stat)
		if !ok || v <= 0 {
			continue
		}

		if g.idle != "" {
			c.Idle = append(c.Idle, fmt.Sprintf("gem stat %s %g%%: %s", g.stat, v, g.idle))

			continue
		}

		c.Rule.Gains = append(c.Rule.Gains, Gain{Event: g.event, Amount: 1, ChanceFraction: math.Min(1, v/100), Source: "gem stat " + g.stat})
	}

	return c.sources()
}

var rageLines = []line{
	{re: regexp.MustCompile(`(?i)^gain (\d+) rage on melee hit$`), gain: func(b *Build, m []string) *Gain {
		if !b.Melee {
			return nil
		}

		return &Gain{Event: OnLanded, Amount: num(m[1]), ChanceFraction: 1}
	}},
	{re: regexp.MustCompile(`(?i)^gain (\d+) rage on (?:attack )?hit$`), gain: func(b *Build, m []string) *Gain {
		if !b.Attack {
			return nil
		}

		return &Gain{Event: OnLanded, Amount: num(m[1]), ChanceFraction: 1}
	}},
	{re: regexp.MustCompile(`(?i)^gain (\d+) rage when hit by an enemy$`), idle: "when hit: the fight has no enemy hits"},
	{re: regexp.MustCompile(`(?i)^gain (\d+) rage when you kill`), idle: "on kill: the fight has one enemy"},
}

// Rage is the rule for rage: gained on hit, lost at the calc's inherent loss rate once the calc's delay passes
// without a gain, and regenerated at the calc's rate.
func Rage(b *Build) Counter {
	c := Counter{
		Family: "rage",
		Cap:    int(math.Round(b.Output["MaximumRage"])),
		Rule:   Rule{Loss: LossDecay, DecayDelaySeconds: b.Output["InherentRageLossDelay"], DecayPerSecond: b.Output["InherentRageLoss"]},
	}

	b.scan(rageLines, &c.Rule, &c)

	if v, ok := b.Gem("gain_x_rage_on_attack_hit"); ok && v > 0 && b.Attack {
		cd, _ := b.Gem("support_rage_gain_rage_on_melee_hit_cooldown_ms")
		c.Rule.Gains = append(c.Rule.Gains, Gain{Event: OnLanded, Amount: v, ChanceFraction: 1, CooldownSeconds: cd / 1000, Source: "gem stat gain_x_rage_on_attack_hit"})
	}

	if r := b.Output["RageRegen"]; r > 0 {
		c.Rule.Gains = append(c.Rule.Gains, Gain{Event: PerSecond, Amount: r, ChanceFraction: 1, Source: "the calc's RageRegen"})
	}

	return c.sources()
}

var (
	witherOnHit  = regexp.MustCompile(`(?i)^(?:(\d+)% chance to )?inflict withered for (\d+) seconds on hit$`)
	witherSecond = regexp.MustCompile(`(?i)^every second, inflict withered on nearby enemies for (\d+) seconds$`)
	witherSlower = regexp.MustCompile(`(?i)^withered you inflict expires (\d+)% slower$`)
)

// Wither is the rule for withered stacks on the enemy: each lasts its source's duration, longer by the build's
// "expires slower" lines read as an expiry rate as Path of Building reads them for debuffs; at most the calc's
// maximum count.
func Wither(b *Build) Counter {
	c := Counter{Family: "wither", Cap: int(math.Round(b.Output["WitheredStackMax"])), Rule: Rule{Loss: LossEachExpires}}

	rate := 1.0
	for _, l := range b.Lines {
		if m := witherSlower.FindStringSubmatch(l.Text); m != nil {
			rate -= pct(m[1])
		}
	}

	durations := map[float64]bool{}

	add := func(g Gain, seconds float64) {
		durations[seconds] = true
		c.Rule.DurationSeconds = math.Max(c.Rule.DurationSeconds, seconds/math.Max(rate, 0.01))
		c.Rule.Gains = append(c.Rule.Gains, g)
	}

	for _, l := range b.Lines {
		if m := witherOnHit.FindStringSubmatch(l.Text); m != nil {
			chance := 1.0
			if m[1] != "" {
				chance = pct(m[1])
			}

			add(Gain{Event: OnLanded, Amount: 1, ChanceFraction: chance, Source: l.Text + " (" + l.From + ")"}, num(m[2]))
		}

		if m := witherSecond.FindStringSubmatch(l.Text); m != nil {
			add(Gain{Event: PerSecond, Amount: 1, ChanceFraction: 1, Source: l.Text + " (" + l.From + ")"}, num(m[1]))
		}
	}

	if v, ok := b.Gem("withered_on_hit_chance_%"); ok && v > 0 {
		ms, _ := b.Gem("support_withered_base_duration_ms")
		add(Gain{Event: OnLanded, Amount: 1, ChanceFraction: math.Min(1, v/100), Source: "gem stats withered_on_hit_chance_% and support_withered_base_duration_ms"}, ms/1000)
	}

	// The sources' durations differ only rarely; the rule keeps the longest, and says so.
	if len(durations) > 1 {
		c.Idle = append(c.Idle, "sources with different durations: every stack lasts the longest")
	}

	return c.sources()
}

// Stages is the rule for the main skill's stages where the skill's own stats give the gain interval: one stage
// every interval while it channels, which it does for the whole fight; the first stage from the start.
func Stages(b *Build) Counter {
	c := Counter{Family: "stages", Cap: int(math.Round(b.Output["StagesMax"])), Floor: 1}

	if ms, ok := b.Gem("cyclone_gain_stage_every_x_ms_while_channelling"); ok && ms > 0 {
		c.Rule.Gains = append(c.Rule.Gains, Gain{Event: PerSecond, Amount: 1000 / ms, ChanceFraction: 1, Source: "gem stat cyclone_gain_stage_every_x_ms_while_channelling"})
	}

	return c.sources()
}

func (c Counter) sources() Counter {
	for _, g := range c.Rule.Gains {
		c.Sources = append(c.Sources, describe(g))
	}

	return c
}

func describe(g Gain) string {
	what := map[Event]string{OnLanded: "a landed hit", OnCrit: "a crit", OnNonCrit: "a landed non-crit", OnUse: "a use", PerSecond: "a second"}[g.Event]
	s := fmt.Sprintf("%.3g per %s", g.Amount, what)

	if g.ChanceFraction < 1 {
		s = fmt.Sprintf("%.3g at %.3g%% per %s", g.Amount, 100*g.ChanceFraction, what)
	}

	if g.CooldownSeconds > 0 {
		s += fmt.Sprintf(", at most every %g s", g.CooldownSeconds)
	}

	return s + ": " + g.Source
}
