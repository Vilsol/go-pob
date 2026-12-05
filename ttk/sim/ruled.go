package sim

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/gains"
	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/utils"
)

// RuledTrack is a ruled count's track and cause.
func RuledTrack(family string) string { return "stacks:" + family }

var ruledLabels = map[string]string{
	"power": "Power charges", "frenzy": "Frenzy charges", "endurance": "Endurance charges",
	"rage": "Rage", "wither": "Withered stacks", "stages": "Skill stages",
}

// pobWhy is why Path of Building cannot say how a family's count changes in a fight; a family no rule reaches
// leads its reason with it.
var pobWhy = map[string]string{
	"power":     "Path of Building models no source that gains a charge",
	"frenzy":    "Path of Building models no source that gains a charge",
	"endurance": "Path of Building models no source that gains a charge",
	"rage":      "Path of Building has rage on hit, kill or crit only as a flag, with no rate",
	"wither":    "Path of Building gives the effect of a stack and the most there can be, not the rate a hit or cast applies one",
	"stages":    "Path of Building has a stage gain rate only for Blight and Penance Brand of Dissipation in their sustained part",
}

// notSimulatedID is the owned row id of a state left at Config's option value.
func notSimulatedID(option string) string {
	for _, n := range notSimulated {
		for _, o := range n.options {
			if o == option {
				return n.id + ":" + option
			}
		}
	}

	return "stacks:" + option
}

// mainGem is the main skill's socket group and gem index, 0-based, as GemStages indexes them.
func mainGem(b *pob.PathOfBuilding, env *calculator.Environment) (int, int, bool) {
	ms := env.Player.MainSkill
	if ms == nil || ms.ActiveEffect == nil || ms.ActiveEffect.SrcInstance == nil || len(b.Skills.SkillSets) == 0 {
		return 0, 0, false
	}

	g := b.Build.MainSocketGroup - 1
	set := b.Skills.SkillSets[b.ActiveSkillSetIndex()]

	if g < 0 || g >= len(set.Skills) {
		return 0, 0, false
	}

	for i, gem := range set.Skills[g].Gems {
		if gem.SkillID == ms.ActiveEffect.SrcInstance.SkillID {
			return g, i, true
		}
	}

	return 0, 0, false
}

// ruledFamily is one family Config asserts above its least, with how a count reaches the calc.
type ruledFamily struct {
	counter gains.Counter
	config  int
	option  string
	assert  func(n int, ov *calculator.CalcOverride)
	player  bool
	worth   float64
}

func chargeAssert(kind string) func(n int, ov *calculator.CalcOverride) {
	title := strings.ToUpper(kind[:1]) + kind[1:]

	return func(n int, ov *calculator.CalcOverride) {
		ov.ConfigInputs = append(ov.ConfigInputs, pob.Input{Name: "use" + title + "Charges", Boolean: utils.Ptr(n > 0)})
		if n > 0 {
			ov.ConfigInputs = append(ov.ConfigInputs, pob.Input{Name: "override" + title + "Charges", Number: utils.Ptr(float64(n))})
		}
	}
}

func optionAssert(option string) func(n int, ov *calculator.CalcOverride) {
	return func(n int, ov *calculator.CalcOverride) {
		if n == 0 {
			ov.ZeroCounts = append(ov.ZeroCounts, option)

			return
		}

		ov.ConfigInputs = append(ov.ConfigInputs, pob.Input{Name: option, Number: utils.Ptr(float64(n))})
	}
}

// ruledFamilies are the families Config asserts above their least in the build's Config state.
func ruledFamilies(b *pob.PathOfBuilding, env *calculator.Environment) []ruledFamily {
	src := gains.Read(b, env)
	out := env.Player.Output

	var fs []ruledFamily

	for _, kind := range []string{"power", "frenzy", "endurance"} {
		title := strings.ToUpper(kind[:1]) + kind[1:]
		fs = append(fs, ruledFamily{counter: gains.Charges(kind, src), config: int(math.Round(out[title+"Charges"])), option: "use" + title + "Charges", assert: chargeAssert(kind), player: true})
	}

	fs = append(fs, ruledFamily{counter: gains.Rage(src), config: int(math.Round(out["Rage"])), option: "multiplierRage", assert: optionAssert("multiplierRage"), player: true})

	if out["WitherEffectStack"] > 0 {
		wither := gains.Wither(src)
		if v, err := strconv.ParseFloat(configInputs(b)["multiplierWitheredStackCount"], 64); err == nil {
			fs = append(fs, ruledFamily{counter: wither, config: min(int(math.Round(v)), wither.Cap), option: "multiplierWitheredStackCount", assert: optionAssert("multiplierWitheredStackCount")})
		}
	}

	if out["StagesMax"] > 0 {
		if g, i, ok := mainGem(b, env); ok {
			fs = append(fs, ruledFamily{
				counter: gains.Stages(src), config: int(math.Round(out["StageCount"])), player: true,
				assert: func(n int, ov *calculator.CalcOverride) {
					ov.GemStages = append(ov.GemStages, calculator.GemStage{SocketGroup: g, Gem: i, Stages: max(n, 1)})
				},
			})
		}
	}

	kept := fs[:0]
	for _, f := range fs {
		if f.config > f.counter.Floor {
			kept = append(kept, f)
		}
	}

	return kept
}

// ruledCounts are the counted states the fight runs by rule, at most room of them, the ones worth most in the calc
// first; and an owned row for each family Config asserts, simulated or kept at Config's value with why.
func ruledCounts(b *pob.PathOfBuilding, misc *calculator.MiscCalculator, env *calculator.Environment, room int) ([]StackRamp, []result.OwnedState) {
	fs := ruledFamilies(b, env)
	cfgOut := Extract(env)
	cfgDPS := cfgOut.DPS()

	var (
		run   []ruledFamily
		owned []result.OwnedState
	)

	row := func(f ruledFamily, why string) result.OwnedState {
		id := RuledTrack(f.counter.Family)
		if f.option != "" {
			id = notSimulatedID(f.option)
		}

		return result.OwnedState{
			ID: id, Label: ruledLabels[f.counter.Family], ConfigOption: f.option,
			ConfigValue: strconv.Itoa(f.config), Why: pobWhy[f.counter.Family] + "; " + why,
		}
	}

	for _, f := range fs {
		c := f.counter

		switch {
		case len(c.Rule.Gains) == 0:
			why := "the build has no source of it that this version reads and that acts in a fight against one enemy"
			if len(c.Idle) > 0 {
				why += "; it carries " + strings.Join(c.Idle, "; ")
			}

			owned = append(owned, row(f, why))

			continue
		case f.config > MaxStackCount:
			owned = append(owned, row(f, fmt.Sprintf("Config's count, %d, is past the %d a state can carry", f.config, MaxStackCount)))

			continue
		}

		// A count past what a state carries is never asked for: Config's count is below it.
		c.Cap = min(c.Cap, MaxStackCount)
		f.counter = c

		ov := calculator.CalcOverride{PerHitOutputs: true}
		f.assert(c.Floor, &ov)
		bareOut := Extract(misc.Calc(&ov))
		bare := bareOut.DPS()

		if f.worth = cfgDPS - bare; math.Abs(f.worth) <= 1e-9*math.Max(1, cfgDPS) {
			owned = append(owned, row(f, "its count changes nothing in this build's calc"))

			continue
		}

		run = append(run, f)
	}

	sort.SliceStable(run, func(a, b int) bool { return math.Abs(run[a].worth) > math.Abs(run[b].worth) })

	var ramps []StackRamp

	for k, f := range run {
		c := f.counter
		if k >= room {
			owned = append(owned, row(f, fmt.Sprintf("a fight's state carries %d counts, and the ones worth more in the calc took them", MaxStackTypes)))

			continue
		}

		rule := c.Rule
		id := RuledTrack(c.Family)
		ramps = append(ramps, StackRamp{
			ID: id, Label: ruledLabels[c.Family], Option: f.option, Config: f.config, Cap: c.Cap, Floor: c.Floor,
			Rule: &rule, Player: f.player, Assert: f.assert,
		})

		label := ruledLabels[c.Family] + " by rule: " + strings.Join(c.Sources, "; ")
		if len(c.Idle) > 0 {
			label += "; never acting here: " + strings.Join(c.Idle, "; ")
		}

		owned = append(owned, result.OwnedState{ID: id, Label: label, Simulated: true, ConfigOption: f.option, ConfigValue: strconv.Itoa(f.config), Track: id})
	}

	return ramps, owned
}

// holdRuled holds every ruled count at Config's value: a pack runs no rule in this version.
func holdRuled(req *Request) {
	sc := &req.Scenario
	held := map[string]bool{}

	for k, r := range sc.Stacks {
		if r.ruled() {
			sc.HoldMask = sc.HoldMask.WithStack(k, 1)
			sc.HoldValue = sc.HoldValue.WithStack(k, r.Config)
			held[r.ID] = true
		}
	}

	for i := range req.Owned {
		if o := &req.Owned[i]; held[o.ID] {
			o.Simulated, o.Track = false, ""
			o.Why = "a pack keeps it at Config's value in this version; a fight against one enemy runs its rule"
		}
	}
}

// ruledMeans sets each ruled count's mean over the fight on its owned row.
func ruledMeans(sc *Scenario, tr *Trace, owned []result.OwnedState) {
	for k, r := range sc.Stacks {
		if !r.ruled() || k >= len(tr.Stacks) || tr.EndSeconds <= 0 {
			continue
		}

		steps := tr.Stacks[k]
		sum := 0.0

		for j, st := range steps {
			end := tr.EndSeconds
			if j+1 < len(steps) {
				end = steps[j+1].TimeSeconds
			}

			sum += st.Value * math.Max(0, end-st.TimeSeconds)
		}

		mean := sum / tr.EndSeconds

		for i := range owned {
			if owned[i].ID == r.ID && owned[i].Simulated {
				owned[i].SimulatedMeanValue = &mean
			}
		}
	}
}
