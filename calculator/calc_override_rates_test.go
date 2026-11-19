package calculator

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestPerHitFullDPSTimings: Calcs.lua:150-262 recalculate each Full DPS skill as the main skill and list it, so
// each entry's cooldown, trigger rate and placement time are that skill's own CalcOffence outputs
// (Cooldown :1324, SkillTriggerRate CalcTriggers.lua, MineLayingTime / TotemPlacementTime CalcOffence).
func TestPerHitFullDPSTimings(t *testing.T) {
	t.Parallel()
	build := parseCorpusBuild(t, "0001-necromancer-unknown.xml")
	m := GetMiscCalculator(build)
	if _, ok := m.Base().Player.Output["FullDPS0Speed"]; ok {
		t.Fatal("FullDPS0Speed is emitted without the override")
	}
	env := m.Calc(&CalcOverride{PerHitOutputs: true})
	out := env.Player.Output
	checked, trig := 0, 0
	for i, entry := range env.Player.SkillDPS {
		prefix := "FullDPS" + strconv.Itoa(i)
		rate, triggered := out[prefix+"SkillTriggerRate"]
		cooldown, hasCooldown := out[prefix+"Cooldown"]
		if !triggered && !hasCooldown {
			continue
		}
		group := -1
		for g, sk := range build.Skills.SkillSets[build.ActiveSkillSetIndex()].Skills {
			for _, gem := range sk.Gems {
				if gem.NameSpec != "" && strings.HasPrefix(entry.Name, gem.NameSpec) {
					group = g
				}
			}
		}
		if group < 0 {
			continue
		}
		var mo map[string]float64
		for active := 1; active <= 4 && mo == nil; active++ {
			alone := *build
			alone.Build.MainSocketGroup = group + 1
			alone.Skills.SkillSets = slices.Clone(build.Skills.SkillSets)
			set := &alone.Skills.SkillSets[alone.ActiveSkillSetIndex()]
			set.Skills = slices.Clone(set.Skills)
			set.Skills[group].MainActiveSkill = active
			if main := GetMiscCalculator(&alone).Base(); main.Player.MainSkill.ActiveEffect.GrantedEffect.Name() == entry.Name {
				mo = main.Player.Output
			}
		}
		if mo == nil {
			continue
		}
		if triggered && !near(rate, mo["SkillTriggerRate"]) {
			t.Errorf("%s: %sSkillTriggerRate %v, the skill as main skill %v", entry.Name, prefix, rate, mo["SkillTriggerRate"])
		}
		if hasCooldown && !near(cooldown, mo["Cooldown"]) {
			t.Errorf("%s: %sCooldown %v, the skill as main skill %v", entry.Name, prefix, cooldown, mo["Cooldown"])
		}
		if triggered && !strings.Contains(env.Player.OutputStrings[prefix+"TriggerInfo"], "Trigger") {
			t.Errorf("%s: %sTriggerInfo %q", entry.Name, prefix, env.Player.OutputStrings[prefix+"TriggerInfo"])
		}
		checked++
		if triggered {
			trig++
		}
	}
	if checked < 2 || trig < 1 {
		t.Fatalf("REFUSING: %d Full DPS entries with a cooldown or trigger rate (%d triggered) matched a socket group", checked, trig)
	}

	for file, key := range map[string]string{"0344-assassin-icicle-mine-of-fanning.xml": "MineLayingTime", "0185-hierophant-kinetic-fusillade.xml": "TotemPlacementTime"} {
		m := GetMiscCalculator(parseCorpusBuild(t, file))
		want := m.Base().Player.Output[key]
		if got := m.Calc(&CalcOverride{PerHitOutputs: true}).Player.Output["FullDPS0"+key]; want == 0 || got != want {
			t.Errorf("%s: FullDPS0%s %v, main skill %v", file, key, got, want)
		}
	}
}

// TestPerHitReachesMinions: the per-hit outputs come from CalcOffence, which also runs for the minion actor.
func TestPerHitReachesMinions(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0008-necromancer-vaal-summon-skeletons.xml"))
	if m.Base().Minion == nil {
		t.Fatal("REFUSING: no minion")
	}
	if _, ok := m.Base().Minion.OutputTable[OutTableMainHand]["TotalCritMin"]; ok {
		t.Fatal("the minion's TotalCritMin is emitted without the override")
	}
	mh := m.Calc(&CalcOverride{PerHitOutputs: true}).Minion.OutputTable[OutTableMainHand]
	if mh["TotalCritMin"] <= 0 || mh["DpsMultiplier"] <= 0 {
		t.Fatalf("minion TotalCritMin %v, DpsMultiplier %v with per-hit outputs on", mh["TotalCritMin"], mh["DpsMultiplier"])
	}
}

var perHitKeyRe = regexp.MustCompile(`^(FullDPS\d|Flask\d|Tincture\d|CullPercent(Regular|Critical)$|FlaskChargeOnCritChance$|IgniteStacks$|DpsMultiplier$|TotalCrit(Min|Max)$|.+BuffUpTimeRatio$|.+StoredUses$|.+DPSFrom(Hit|Crit))`)

// TestPlainCalcEmitsNoPerHitKey: every output the override adds sits behind PerHitOutputs.
func TestPlainCalcEmitsNoPerHitKey(t *testing.T) {
	t.Parallel()
	for _, file := range []string{"0001-necromancer-unknown.xml", "0018-berserker-heavy-strike.xml", "0040-trickster-exsanguinate-of-transmission.xml", "0041-pathfinder-vaal-fireball.xml", "0141-berserker-flicker-strike-of-power.xml"} {
		m := GetMiscCalculator(parseCorpusBuild(t, file))
		found := 0
		for label, env := range map[string]*Environment{"plain": m.Base(), "per-hit": m.Calc(&CalcOverride{PerHitOutputs: true})} {
			n := 0
			for _, out := range []map[string]float64{env.Player.Output, env.Player.OutputTable[OutTableMainHand], env.Player.OutputTable[OutTableOffHand]} {
				for k := range out {
					if perHitKeyRe.MatchString(k) && k != "StoredUses" {
						n++
						if label == "plain" {
							t.Errorf("%s: plain calc emits %s", file, k)
						}
					}
				}
			}
			if label == "per-hit" {
				found = n
			}
		}
		if found == 0 {
			t.Errorf("REFUSING: %s: the pattern matches no per-hit key", file)
		}
	}
}
