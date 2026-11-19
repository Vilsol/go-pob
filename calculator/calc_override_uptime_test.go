package calculator

import (
	"math"
	"slices"
	"testing"

	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/utils"
)

var exertingCries = []string{"Ancestral", "Infernal", "Intimidating", "Rallying", "Seismic", "Battlemage"}

// TestOverrideUptimeExertedAttacks: CalcOffence.lua:2617-2815 set each exerting warcry's uptime to
// min(100, min((exerts / Speed) / (cooldown + cast time), 1) * 100 * stored uses), sum them into
// GlobalWarcryUptimeRatio, and :2870-2873 take ExertedAttackUptimeRatio as their maximum; :2884 adds the
// uptime-scaled exert mods only when that maximum is above 0.
func TestOverrideUptimeExertedAttacks(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0018-berserker-heavy-strike.xml"))
	base := m.Base().Player.Output
	out := m.Calc(&CalcOverride{PerHitOutputs: true}).Player.Output
	var cries []string
	for _, c := range exertingCries {
		if _, ok := base[c+"UpTimeRatio"]; ok {
			cries = append(cries, c)
		}
	}
	if len(cries) < 2 || base["ExertedAttackUptimeRatio"] <= 0 || base["ExertedAttackUptimeRatio"] >= 100 {
		t.Fatalf("REFUSING: cries %v, exerted uptime %v", cries, base["ExertedAttackUptimeRatio"])
	}
	for _, c := range cries {
		if c == "Battlemage" {
			continue
		}
		uses := out[c+"StoredUses"]
		want := math.Min(100, math.Min((out[c+"ExertsCount"]/out["Speed"])/(out[c+"CryCooldown"]+out[c+"CryCastTime"]), 1)*100*uses)
		if uses < 1 || !near(out[c+"UpTimeRatio"], want) {
			t.Errorf("%sUpTimeRatio %v with %v stored uses, want %v", c, out[c+"UpTimeRatio"], uses, want)
		}
	}

	asserted := map[string]float64{}
	sum, most := 0.0, 0.0
	for i, c := range cries {
		v := float64(10 + 20*i)
		asserted[c+"UpTimeRatio"] = v
		sum += v
		most = max(most, v)
	}
	got := m.Calc(&CalcOverride{Uptimes: asserted}).Player.Output
	if got["ExertedAttackUptimeRatio"] != most || got["GlobalWarcryUptimeRatio"] != sum {
		t.Fatalf("ExertedAttackUptimeRatio %v, GlobalWarcryUptimeRatio %v, want %v and %v", got["ExertedAttackUptimeRatio"], got["GlobalWarcryUptimeRatio"], most, sum)
	}

	off := map[string]float64{}
	for _, c := range cries {
		off[c+"UpTimeRatio"] = 0
	}
	noneEnv := m.Calc(&CalcOverride{Uptimes: off})
	none := noneEnv.Player.Output
	hit := func(env *Environment) float64 { return env.Player.OutputTable[OutTableMainHand]["AverageHit"] }
	if none["ExertedAttackUptimeRatio"] != 0 || hit(noneEnv) >= hit(m.Base()) || hit(noneEnv) == 0 {
		t.Fatalf("ExertedAttackUptimeRatio %v, AverageHit %v -> %v with every cry off, want 0 and a smaller hit",
			none["ExertedAttackUptimeRatio"], hit(m.Base()), hit(noneEnv))
	}
	if _, ok := none["ExertedAttackHitEffect"]; ok {
		t.Fatal("ExertedAttackHitEffect is set with every cry off; CalcOffence.lua:2884 skips the exert mods")
	}
}

// TestOverrideUptimePact: CalcOffence.lua:2936-2943 set a pact's uptime to
// min(100, min((count / (Speed / Repeats)) / (cooldown + cast time), 1) * 100 * stored uses), and scale its
// damage by that uptime unless pactMode is MAX.
func TestOverrideUptimePact(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0040-trickster-exsanguinate-of-transmission.xml"))
	out := m.Calc(&CalcOverride{PerHitOutputs: true}).Player.Output
	const p = "Ghorr"
	uses := out[p+"StoredUses"]
	rate := out["Speed"] / out["Repeats"]
	want := math.Min(100, math.Min((out[p+"EmpoweredCount"]/rate)/(out["PactOf"+p+"Cooldown"]+out["PactOf"+p+"CastTime"]), 1)*100*uses)
	if uses < 1 || want <= 0 || want >= 100 || !near(out[p+"UpTimeRatio"], want) {
		t.Fatalf("%sUpTimeRatio %v with %v stored uses, want %v strictly inside 0-100", p, out[p+"UpTimeRatio"], uses, want)
	}
	full := m.Calc(&CalcOverride{Uptimes: map[string]float64{p + "UpTimeRatio": 100}}).Player.Output
	maxMode := m.Calc(&CalcOverride{ConfigInputs: []pob.Input{{Name: "pactMode", String: utils.Ptr("MAX")}}}).Player.Output
	if full["TotalDotDPS"] != maxMode["TotalDotDPS"] || full["TotalDotDPS"] <= out["TotalDotDPS"] {
		t.Fatalf("TotalDotDPS %v at full uptime, %v in MAX mode, %v averaged; want the first two equal and above the third",
			full["TotalDotDPS"], maxMode["TotalDotDPS"], out["TotalDotDPS"])
	}
	off := m.Calc(&CalcOverride{Uptimes: map[string]float64{p + "UpTimeRatio": 0}}).Player.Output
	if off[p+"UpTimeRatio"] != 0 || off["TotalDotDPS"] >= out["TotalDotDPS"] {
		t.Fatalf("%sUpTimeRatio %v, TotalDotDPS %v with the pact off, want 0 and below %v", p, off[p+"UpTimeRatio"], off["TotalDotDPS"], out["TotalDotDPS"])
	}
}

// TestOverrideUptimeFistOfWar: CalcOffence.lua:3008-3031 set AvgFistOfWarDamageEffect to
// 1 + FistOfWarDamageMultiplier * uptime / 100 and use it as FistOfWarDamageEffect outside MAX mode.
func TestOverrideUptimeFistOfWar(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0065-chieftain-tectonic-slam.xml"))
	base := m.Base().Player.Output
	if base["FistOfWarUptimeRatio"] <= 0 || base["FistOfWarUptimeRatio"] >= 100 || base["FistOfWarDamageMultiplier"] <= 0 {
		t.Fatalf("REFUSING: uptime %v, multiplier %v", base["FistOfWarUptimeRatio"], base["FistOfWarDamageMultiplier"])
	}
	for _, u := range []float64{0, 100} {
		env := m.Calc(&CalcOverride{Uptimes: map[string]float64{"FistOfWarUptimeRatio": u}})
		out := env.Player.Output
		want := 1 + out["FistOfWarDamageMultiplier"]*u/100
		if out["FistOfWarUptimeRatio"] != u || out["AvgFistOfWarDamageEffect"] != want {
			t.Fatalf("uptime %v: FistOfWarUptimeRatio %v, AvgFistOfWarDamageEffect %v, want %v", u, out["FistOfWarUptimeRatio"], out["AvgFistOfWarDamageEffect"], want)
		}
	}
}

// TestOverrideUptimeWarcryBuff: CalcPerform.lua:2419-2435 scale a warcry's buff mods by
// min(duration / cooldown, 1), or by 1 when warcryMode is MAX.
func TestOverrideUptimeWarcryBuff(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0018-berserker-heavy-strike.xml"))
	const name, key = "Enduring Cry", "EnduringBuffUpTimeRatio"
	values := func(env *Environment) []float64 {
		list := env.Buffs[name]
		if list == nil {
			t.Fatalf("REFUSING: no %s buff", name)
		}
		var out []float64
		for _, md := range list.Mods() {
			if v := md.Value(); v != nil && v.Type() == mod.ModValueMultiTypeFloat {
				out = append(out, v.Float())
			}
		}
		return out
	}
	out := m.Calc(&CalcOverride{PerHitOutputs: true}).Player.Output
	if u := out[key]; u <= 0 || u >= 100 {
		t.Fatalf("REFUSING: %s %v; the test needs a partial uptime", key, u)
	}
	full := values(m.Calc(&CalcOverride{Uptimes: map[string]float64{key: 100}}))
	maxMode := values(m.Calc(&CalcOverride{ConfigInputs: []pob.Input{{Name: "warcryMode", String: utils.Ptr("MAX")}}}))
	if !slices.Equal(full, maxMode) || slices.Equal(full, values(m.Base())) {
		t.Fatalf("buff values %v at full uptime, %v in MAX mode, %v averaged", full, maxMode, values(m.Base()))
	}
	nonzero := func(vs []float64) int {
		n := 0
		for _, v := range vs {
			if v != 0 {
				n++
			}
		}
		return n
	}
	offEnv := m.Calc(&CalcOverride{PerHitOutputs: true, Uptimes: map[string]float64{key: 0}})
	if off := values(offEnv); nonzero(off) >= nonzero(full) || offEnv.Player.Output[key] != 0 {
		t.Fatalf("buff values %v with the buff off (%s %v), want fewer nonzero than %v", off, key, offEnv.Player.Output[key], full)
	}
}

// TestOverrideGemSkillPartPulse: act_int.lua:12722-12729 scale part 2 (normal pulse) by DPS MORE
// -(1 / interval) * 100 and part 3 (stronger pulse) by -(interval - 1) / interval * 100; :12762-12763 make the
// stronger pulse always crit; :12733-12740 average both into part 1.
func TestOverrideGemSkillPartPulse(t *testing.T) {
	t.Parallel()
	build := parseCorpusBuild(t, "0004-trickster-lightning-tendrils-of-eccentricity.xml")
	m := GetMiscCalculator(build)
	skill := m.Base().Player.MainSkill
	if skill.SkillPart != 1 || skill.SkillData.PulseDamage == 0 {
		t.Fatalf("REFUSING: part %d, pulse damage %v", skill.SkillPart, skill.SkillData.PulseDamage)
	}
	group := build.Build.MainSocketGroup - 1
	part := func(n int) *Environment {
		o := &CalcOverride{PerHitOutputs: true}
		for i := range build.Skills.SkillSets[build.ActiveSkillSetIndex()].Skills[group].Gems {
			o.GemSkillParts = append(o.GemSkillParts, GemSkillPart{SocketGroup: group, Gem: i, Part: n})
		}
		return m.Calc(o)
	}
	normal, stronger := part(2), part(3)
	if normal.Player.MainSkill.SkillPart != 2 || stronger.Player.MainSkill.SkillPart != 3 {
		t.Fatalf("skill parts %d and %d, want 2 and 3", normal.Player.MainSkill.SkillPart, stronger.Player.MainSkill.SkillPart)
	}
	interval := skill.SkillData.PulseInterval
	n, s := normal.Player.Output["DpsMultiplier"], stronger.Player.Output["DpsMultiplier"]
	if interval < 2 || s == 0 || !near(n/s, interval-1) {
		t.Fatalf("DpsMultiplier normal %v / stronger %v, want interval - 1 = %v", n, s, interval-1)
	}
	if c := stronger.Player.Output["CritChance"]; c != 100 {
		t.Fatalf("stronger pulse CritChance %v, want 100", c)
	}
	if stronger.Player.Output["TotalMin"] <= normal.Player.Output["TotalMin"] {
		t.Fatalf("stronger pulse TotalMin %v not above the normal %v", stronger.Player.Output["TotalMin"], normal.Player.Output["TotalMin"])
	}
	if m.Base().Player.MainSkill.SkillPart != 1 {
		t.Fatal("base skill part moved")
	}
}

// TestRepeatModeAssertsFinalRepeat: CalcOffence.lua:2522-2524 divide dpsMultiplier by Repeats when
// repeatMode is FINAL; the mode is a Config input, so ConfigInputs already asserts the final repeat.
func TestRepeatModeAssertsFinalRepeat(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0029-inquisitor-spark-of-the-nova.xml"))
	avg := m.Calc(&CalcOverride{PerHitOutputs: true}).Player.Output
	final := m.Calc(&CalcOverride{PerHitOutputs: true, ConfigInputs: []pob.Input{{Name: "repeatMode", String: utils.Ptr("FINAL")}}}).Player.Output
	if avg["Repeats"] < 2 {
		t.Fatalf("REFUSING: Repeats %v", avg["Repeats"])
	}
	if want := avg["DpsMultiplier"] / avg["Repeats"]; !near(final["DpsMultiplier"], want) {
		t.Fatalf("DpsMultiplier %v in FINAL mode, want %v / %v", final["DpsMultiplier"], avg["DpsMultiplier"], avg["Repeats"])
	}
}
