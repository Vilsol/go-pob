package calculator

import (
	"testing"

	"github.com/Vilsol/go-pob/data"
	"github.com/Vilsol/go-pob/mod"
)

func activeSkillNamed(env *Environment, name string) *ActiveSkill {
	for _, as := range env.Player.ActiveSkillList {
		if r := as.ActiveEffect.GrantedEffect.Raw.GetActiveSkill(); r != nil && r.DisplayedName == name {
			return as
		}
	}
	return nil
}

// TestPerHitSacredWispsFigures: CalcMirages.lua:297-299 read the wisps' cast chance, count and summons per trigger from
// Summon Sacred Wisps; :316 folds the chance into the copied skill's Speed as MORE (chance - 100).
func TestPerHitSacredWispsFigures(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0270-warden-elemental-hit-of-the-spectrum.xml"))
	if mi := m.Base().Player.MainSkill.Mirage; mi == nil {
		t.Fatal("REFUSING: the main skill has no wisps")
	} else if _, ok := mi.Output["SacredWispsCastChance"]; ok {
		t.Fatal("SacredWispsCastChance is emitted without the override")
	}
	env := m.Calc(&CalcOverride{PerHitOutputs: true})
	main, wisps := env.Player.MainSkill, activeSkillNamed(env, "Summon Sacred Wisps")
	if wisps == nil {
		t.Fatal("REFUSING: no Summon Sacred Wisps")
	}
	out := main.Mirage.Output
	for key, want := range map[string]float64{
		"SacredWispsCastChance": wisps.SkillModList.Sum(mod.TypeBase, main.SkillCfg, "SacredWispsChance"),
		"SacredWispsMaxCount":   wisps.SkillModList.Sum(mod.TypeBase, main.SkillCfg, "SacredWispsMaxCount"),
		"SacredWispsSummoned":   2 + wisps.SkillModList.Sum(mod.TypeBase, wisps.SkillCfg, "SacredWispsSummoned"),
	} {
		if want <= 0 || out[key] != want {
			t.Errorf("%s %v, want %v", key, out[key], want)
		}
	}
	if out["SacredWispsCastChance"] >= 100 {
		t.Fatalf("REFUSING: a cast chance of %v folds nothing", out["SacredWispsCastChance"])
	}
	if env.Player.OutputStrings["FullDPS0Kind"] != "mirage" || env.Player.Output["FullDPS0SacredWispsCastChance"] != out["SacredWispsCastChance"] {
		t.Errorf("FullDPS0Kind %q, FullDPS0SacredWispsCastChance %v", env.Player.OutputStrings["FullDPS0Kind"], env.Player.Output["FullDPS0SacredWispsCastChance"])
	}
}

// TestPerHitGeneralsCryFigures: CalcMirages.lua:371-395 take General's Cry's cooldown, add one mirage per
// GeneralsCryDoubleMaxCount as QuantityMultiplier, and give them 0.3 s plus 0.2 s per mirage (1 s more when
// channelled), rounded to 2 places; :399-400 fold 1 / max(cooldown, attack time) into the skill's DPS.
func TestPerHitGeneralsCryFigures(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0188-champion-generals-cry.xml"))
	if _, ok := m.Base().Player.Output["GeneralsCryCooldown"]; ok {
		t.Fatal("GeneralsCryCooldown is emitted without the override")
	}
	env := m.Calc(&CalcOverride{PerHitOutputs: true})
	out := env.Player.Output
	gc := activeSkillNamed(env, "General's Cry")
	if gc == nil || !env.Player.MainSkill.SkillData.TriggeredByGeneralsCry {
		t.Fatal("REFUSING: the main skill is not used by General's Cry")
	}
	count := 0.0
	for _, v := range gc.SkillModList.Tabulate(mod.TypeBase, env.Player.MainSkill.SkillCfg, "GeneralsCryDoubleMaxCount") {
		count += v.Mod.Value().Float()
	}
	spawn := 0.3 + 0.2*count
	if env.Player.MainSkill.SkillTypes[data.SkillTypeChannel] {
		spawn++
	}
	for key, want := range map[string]float64{
		"GeneralsCryCooldown":        calcSkillCooldown(gc.SkillModList, gc.SkillCfg, gc.SkillData),
		"GeneralsCryMirageCount":     count,
		"GeneralsCryMirageSpawnTime": luaRound(spawn, 2),
	} {
		if want <= 0 || out[key] != want {
			t.Errorf("%s %v, want %v", key, out[key], want)
		}
	}
	if out["QuantityMultiplier"] != count {
		t.Errorf("QuantityMultiplier %v, mirage count %v", out["QuantityMultiplier"], count)
	}
	if env.Player.OutputStrings["FullDPS0Kind"] != "mirage" || out["FullDPS0GeneralsCryCooldown"] != out["GeneralsCryCooldown"] {
		t.Errorf("FullDPS0Kind %q, FullDPS0GeneralsCryCooldown %v", env.Player.OutputStrings["FullDPS0Kind"], out["FullDPS0GeneralsCryCooldown"])
	}
}
