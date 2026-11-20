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

var perHitKeyRe = regexp.MustCompile(`^(FullDPS\d|Flask\d|Tincture\d|CullPercent(Regular|Critical)$|FlaskChargeOnCritChance$|IgniteStacks$|DpsMultiplier$|TotalCrit(Min|Max)$|.+BuffUpTimeRatio$|.+StoredUses$|.+DPSFrom(Hit|Crit)|WitherEffectStack$|WitheredStackMax$|StagesMax$|StageCount$|GeneralsCry(Cooldown|MirageCount|MirageSpawnTime)$|SacredWisps|ExplodePercentage$|CorpseExplosionLife)`)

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

// TestPerHitFullDPSKind: Calcs.lua:186-187 list a minion's DPS, :225 a mirage's as "<name> (Mirage)", :262 the skill's
// own; the skill's own entry is used by the totem, trap or mine its flags place, or by a trigger when skillData.triggered
// (CalcOffence.lua:518-521) set skillFlags.triggered; the totals :314-359 append are not skills.
func TestPerHitFullDPSKind(t *testing.T) {
	t.Parallel()
	seen := map[string]int{}
	for _, file := range []string{"0001-necromancer-unknown.xml", "0299-pathfinder-toxic-rain-8.xml", "0344-assassin-icicle-mine-of-fanning.xml", "0185-hierophant-kinetic-fusillade.xml"} {
		m := GetMiscCalculator(parseCorpusBuild(t, file))
		if _, ok := m.Base().Player.OutputStrings["FullDPS0Kind"]; ok {
			t.Fatalf("%s: FullDPS0Kind is emitted without the override", file)
		}
		env := m.Calc(&CalcOverride{PerHitOutputs: true})
		for i, entry := range env.Player.SkillDPS {
			prefix := "FullDPS" + strconv.Itoa(i)
			kind := env.Player.OutputStrings[prefix+"Kind"]
			seen[kind]++
			_, triggerRate := env.Player.Output[prefix+"SkillTriggerRate"]
			switch {
			case strings.HasSuffix(entry.Name, " (Mirage)") != (kind == "mirage"):
				t.Errorf("%s: %s %q is kind %q", file, prefix, entry.Name, kind)
			case kind == "player" && triggerRate:
				t.Errorf("%s: %s %q has a trigger rate but is kind player", file, prefix, entry.Name)
			case (kind == "mine") != (env.Player.Output[prefix+"MineLayingTime"] > 0), (kind == "totem") != (env.Player.Output[prefix+"TotemPlacementTime"] > 0):
				t.Errorf("%s: %s %q is kind %q against its placement time", file, prefix, entry.Name, kind)
			case strings.HasPrefix(entry.Name, "Full ") || strings.HasPrefix(entry.Name, "Best ") || strings.HasSuffix(entry.Name, "Blood DPS"):
				if kind != "rollup" {
					t.Errorf("%s: total %s %q is kind %q", file, prefix, entry.Name, kind)
				}
			case !slices.Contains([]string{"minion", "mirage", "totem", "trap", "mine", "triggered", "brand", "player"}, kind):
				t.Errorf("%s: %s %q has kind %q", file, prefix, entry.Name, kind)
			}
		}
	}
	for _, kind := range []string{"minion", "mirage", "totem", "mine", "triggered", "player", "rollup"} {
		if seen[kind] == 0 {
			t.Errorf("REFUSING: no Full DPS entry of kind %s in %v", kind, seen)
		}
	}
}
