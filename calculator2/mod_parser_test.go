package calculator2

import (
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/moddb"
)

// Expected mods are rows of PoB-PoE2's shipped src/Data/ModCache.lua.
func TestParseModMatchesPoBRows(t *testing.T) {
	type want struct {
		name  string
		typ   mod.Type
		value float64
		flags mod.MFlag
		extra string
	}
	cases := map[string]want{
		"+10% to Chaos Resistance":                               {"ChaosResist", mod.TypeBase, 10, 0, ""},
		"+65 to maximum Life":                                    {"Life", mod.TypeBase, 65, 0, ""},
		"+5% to Block chance":                                    {"BlockChance", mod.TypeBase, 5, 0, ""},
		"10% increased Thorns damage":                            {"Damage", mod.TypeIncrease, 10, ModFlagThorns, ""},
		"+100 to Deflection Rating per 50 missing Energy Shield": {"DeflectionRating", mod.TypeBase, 100, 0, "per 50 missing Energy Shield"},
	}
	for line, w := range cases {
		mods, extra := ParseMod(line)
		if len(mods) != 1 {
			t.Errorf("%q: %d mods, want 1", line, len(mods))
			continue
		}
		m := mods[0]
		if m.Name() != w.name || m.Type() != w.typ || m.Value().Float() != w.value || m.Flags() != w.flags || len(m.Tags()) != 0 {
			t.Errorf("%q: got %s %s %v f%d tags %d, want %s %s %v f%d", line, m.Name(), m.Type(), m.Value().Float(), m.Flags(), len(m.Tags()), w.name, w.typ, w.value, w.flags)
		}
		if strings.TrimSpace(extra) != w.extra {
			t.Errorf("%q: remainder %q, want %q", line, extra, w.extra)
		}
	}

	// PoB caches {nil, line}: no form matches a range text.
	if mods, extra := ParseMod("(2-3)% increased Movement Speed"); mods != nil || strings.TrimSpace(extra) != "(2-3)% increased Movement Speed" {
		t.Errorf("range text: got %d mods, remainder %q", len(mods), extra)
	}
}

// Expected payloads are PoB-PoE2's src/Data/ModCache.lua rows; the scaled value is ScaleAddMod's
// floor for a "level" key (ModStore.lua 99-100) at 200% increased rune effect.
func TestParseModGemPropertyPayload(t *testing.T) {
	cases := map[string]mod.GemProperty{
		"+2 to Level of all Skills with an Intelligence requirement": {Key: "level", Value: 2, KeyOfScaledMod: "value", GemRequirements: map[string]float64{"reqInt": 1}},
		"+2 to Level of all Skills with a Dexterity requirement":     {Key: "level", Value: 2, KeyOfScaledMod: "value", GemRequirements: map[string]float64{"reqDex": 1}},
		"+3 to Level of all Spell Skills":                            {Key: "level", Value: 3, KeyOfScaledMod: "value"},
	}
	for key, w := range cases {
		line := key
		mods, _ := ParseMod(line)
		if cached, _ := ModCache(line); len(cached) == 1 {
			if g, ok := cached[0].Value().ValueList.(mod.GemProperty); !ok || len(g.GemRequirements) != len(w.GemRequirements) || g.KeyOfScaledMod != w.KeyOfScaledMod {
				t.Errorf("%q: cached %+v, want %+v", line, cached[0].Value().ValueList, w)
			}
		} else {
			t.Errorf("%q: the shipped cache gives %d mods, want 1", line, len(cached))
		}
		if len(mods) != 1 {
			t.Fatalf("%q: %d mods, want 1", line, len(mods))
		}
		g, ok := mods[0].Value().ValueList.(mod.GemProperty)
		if !ok {
			t.Fatalf("%q: value %T, want mod.GemProperty", line, mods[0].Value().ValueList)
		}
		if g.Key != w.Key || g.Value != w.Value || g.KeyOfScaledMod != w.KeyOfScaledMod || len(g.GemRequirements) != len(w.GemRequirements) {
			t.Errorf("%q: got %+v, want %+v", line, g, w)
		}
		for k, v := range w.GemRequirements {
			if g.GemRequirements[k] != v {
				t.Errorf("%q: gemRequirements[%s] = %v, want %v", line, k, g.GemRequirements[k], v)
			}
		}
	}

	for name, parse := range map[string]func(string) ([]mod.Mod, string){"parser": ParseMod, "cache": ModCache} {
		mods, _ := parse("+3 to Level of all Spell Skills")
		if len(mods) != 1 {
			t.Fatalf("%s: %d mods, want 1", name, len(mods))
		}
		var scaled []mod.Mod
		scaleAddMod(&scaled, mods[0], 2)
		if g := scaled[0].Value().ValueList.(mod.GemProperty); g.Value != 6 {
			t.Errorf("%s, scaled by 2: value %v, want 6", name, g.Value)
		}
	}
}

// The 9% line is PoB-PoE2's modLib.parseMod; the 10% line its shipped ModCache.lua row.
func TestParseModExplodeOnCriticalKill(t *testing.T) {
	for line, want := range map[string]ExplodeMod{
		"Causes Enemies to Explode on Critical kill, for 9% of their Life as Physical Damage":  {Type: "Physical", Value: 100, Amount: 9, KeyOfScaledMod: "value"},
		"Causes Enemies to Explode on Critical kill, for 10% of their Life as Physical Damage": {Type: "Physical", Value: 100, Amount: 10, KeyOfScaledMod: "value"},
	} {
		mods, extra := WithParser(ParseMod)(line)
		if len(mods) != 2 || strings.TrimSpace(extra) != "" {
			t.Fatalf("%q: %d mods, remainder %q", line, len(mods), extra)
		}
		if got, ok := mods[0].Value().ValueList.(ExplodeMod); mods[0].Name() != "ExplodeMod" || !ok || got != want {
			t.Errorf("%q: %s %+v, want ExplodeMod %+v", line, mods[0].Name(), mods[0].Value().ValueList, want)
		}
		if mods[1].Name() != "CanExplode" || mods[1].Type() != mod.TypeFlag {
			t.Errorf("%q: second mod %s %s, want CanExplode FLAG", line, mods[1].Name(), mods[1].Type())
		}
	}
}

// ExtraCurse carries the curse's skill id; expected values are PoB-PoE2's modLib.parseMod.
func TestParseModExtraCurseSkillID(t *testing.T) {
	for line, want := range map[string]mod.ExtraCurse{
		"You are Cursed with Level 10 Vulnerability":       {SkillID: "VulnerabilityPlayer", Level: 10, ApplyToPlayer: true},
		"You are Cursed with Despair":                      {SkillID: "DespairPlayer", Level: 1, ApplyToPlayer: true},
		"Grants Level 20 Despair Curse Aura during Effect": {SkillID: "DespairPlayer", Level: 20},
	} {
		mods, _ := WithParser(ParseMod)(line)
		if len(mods) != 1 {
			t.Fatalf("%q: %d mods", line, len(mods))
		}
		if got, ok := mods[0].Value().ValueList.(mod.ExtraCurse); !ok || got != want {
			t.Errorf("%q: %+v, want %+v", line, mods[0].Value().ValueList, want)
		}
	}
}

// Expected mods are the shipped src/Data/ModCache.lua row for Bloodbarrier's block line.
func TestParseModBloodbarrierCorruptedBlood(t *testing.T) {
	line := "Inflict Corrupted Blood for 5 seconds on Block, dealing 50% of your maximum Life as Physical damage per second"
	mods, extra := ParseMod(line)
	if len(mods) != 4 || strings.TrimSpace(extra) != "" {
		t.Fatalf("%d mods, remainder %q, want 4 and none", len(mods), extra)
	}
	skill, ok := mods[0].Value().ValueList.(mod.ExtraSkill)
	if !ok || mods[0].Name() != "ExtraSkill" || skill.SkillID != "BloodbarrierPlayer" || skill.Level != 1 || !skill.NoSupports || skill.SkillName != "Bloodbarrier" {
		t.Errorf("ExtraSkill: %s %+v", mods[0].Name(), mods[0].Value().ValueList)
	}
	want := []mod.ExtraSkillStat{
		{Key: "unique_blood_barrier_applies_x_stacks_of_corrupted_blood_on_block", Value: float64(1)},
		{Key: "base_skill_effect_duration", Value: float64(5000)},
		{Key: "base_physical_damage_%_of_maximum_life_to_deal_per_minute", Value: float64(50)},
	}
	for i, w := range want {
		m := mods[i+1]
		got, ok := m.Value().ValueList.(mod.ExtraSkillStat)
		if !ok || m.Name() != "ExtraSkillStat" || got != w || len(m.Tags()) != 1 {
			t.Errorf("mod %d: %s %+v tags %d, want %+v with a SkillId tag", i+1, m.Name(), m.Value().ValueList, len(m.Tags()), w)
		}
	}
}

// Expected mods are the shipped src/Data/ModCache.lua rows for Integrated Efficiency: a FLAG whose
// value is the per-gem number CalcOffence reads back.
func TestParseModIntegratedEfficiencyFlags(t *testing.T) {
	cases := map[string]struct {
		name  string
		value float64
	}{
		"Skills deal 20% increased Damage per Connected Red Support Gem":               {"SkillDamageIncreasedPerRedSupport", 20},
		"Skills have 6% increased Skill Speed per Connected Green Support Gem":         {"SkillSpeedIncreasedPerGreenSupport", 6},
		"Skills have 20% increased Critical Hit Chance per Connected Blue Support Gem": {"SkillCritChanceIncreasedPerBlueSupport", 20},
	}
	for line, w := range cases {
		parsed, extra := ParseMod(line)
		cached, _ := ModCache(line)
		for label, mods := range map[string][]mod.Mod{"parsed": parsed, "cached": cached} {
			if len(mods) != 1 {
				t.Errorf("%s %q: %d mods (remainder %q), want 1", label, line, len(mods), extra)
				continue
			}
			m := mods[0]
			if m.Name() != w.name || m.Type() != mod.TypeFlag || !m.Value().Flag() || m.Value().Float() != w.value {
				t.Errorf("%s %q: got %s %s flag %v value %v, want %s FLAG %v", label, line, m.Name(), m.Type(), m.Value().Flag(), m.Value().Float(), w.name, w.value)
			}
		}
	}
}

// ModStore:ScaleAddMod scales a table value's mod: a quarter of Grip of Kulemak's "-10% to Fire
// Resistance" grant is m_modf(round(-2.5, 2)), the -2 PoB-PoE2 records for a 25% Ring Bonus Effect.
func TestScaleAddModScalesLuaTableMod(t *testing.T) {
	mods, _ := ParseMod("Abyssal Wasting also applies -10% to Fire Resistance")
	if len(mods) != 1 {
		t.Fatalf("parsed %d mods", len(mods))
	}
	db := moddb.NewModDB()
	db.Rules = kernelRules
	db.ScaleAddMod(mods[0], 0.25, false)
	got := db.List(nil, "AbyssalWastingAlsoGrants")
	if len(got) != 1 {
		t.Fatalf("listed %d values", len(got))
	}
	inner := got[0].(LuaTable)["mod"].(mod.Mod)
	if v := inner.Value().Float(); v != -2 {
		t.Errorf("scaled FireResist: PoB-PoE2 -2, ours %v", v)
	}
	if v := mods[0].Value().ValueList.(LuaTable)["mod"].(mod.Mod).Value().Float(); v != -10 {
		t.Errorf("the parsed mod changed to %v", v)
	}
}

// Expected mods are rows of PoB-PoE2 1.0's src/Data/ModCache.lua for the same lines.
func TestParseModLeechAmountAndRateRows(t *testing.T) {
	type want struct {
		name  string
		typ   mod.Type
		value float64
	}
	cases := map[string][]want{
		"8% increased amount of Life Leeched":  {{"LifeLeechAmount", mod.TypeIncrease, 8}},
		"10% increased amount of Mana Leeched": {{"ManaLeechAmount", mod.TypeIncrease, 10}},
		"Skills used while Readied have 30% increased amount Leeched": {
			{"LifeLeechAmount", mod.TypeIncrease, 30}, {"ManaLeechAmount", mod.TypeIncrease, 30}, {"EnergyShieldLeechAmount", mod.TypeIncrease, 30},
		},
		"Leech Life 67% less quickly":  {{"LifeLeechRate", mod.TypeMore, -67}},
		"Leech Mana 10% faster":        {{"ManaLeechRate", mod.TypeIncrease, 10}},
		"You deal no Damage over Time": {{"DealNoDamageOverTime", mod.TypeFlag, 1}},
	}
	for line, ws := range cases {
		mods, extra := ParseMod(line)
		if extra != "" || len(mods) != len(ws) {
			t.Errorf("%q: %d mods, remainder %q, want %d", line, len(mods), extra, len(ws))
			continue
		}
		for i, w := range ws {
			if m := mods[i]; m.Name() != w.name || m.Type() != w.typ || (w.typ != mod.TypeFlag && m.Value().Float() != w.value) {
				t.Errorf("%q[%d]: %s %s %v, want %s %s %v", line, i, m.Name(), m.Type(), m.Value().Float(), w.name, w.typ, w.value)
			}
		}
	}
}

// Expected mods are rows of PoB-PoE2 1.0's src/Data/ModCache.lua: the two percentages are the minimum and the
// maximum, each a PercentStat of Life.
func TestParseModThornsEqualToLife(t *testing.T) {
	mods, extra := ParseMod("Gain Physical Thorns damage equal to 8% - 12% of maximum Life")
	if extra != "" || len(mods) != 2 {
		t.Fatalf("%d mods, remainder %q", len(mods), extra)
	}
	for i, w := range []struct {
		name    string
		percent float64
	}{{"PhysicalMin", 8}, {"PhysicalMax", 12}} {
		m := mods[i]
		if m.Name() != w.name || m.Value().Float() != 1 || m.Flags() != ModFlagThorns || len(m.Tags()) != 1 {
			t.Fatalf("[%d]: %s %v f%d tags %d", i, m.Name(), m.Value().Float(), m.Flags(), len(m.Tags()))
		}
		if ps, ok := m.Tags()[0].(*mod.PercentStatTag); !ok || ps.Stat != "Life" || ps.Percent != w.percent {
			t.Errorf("[%d]: tag %+v, want PercentStat Life %v", i, m.Tags()[0], w.percent)
		}
	}
}

// Expected values are PoB-PoE2 1.0's gemIdLookup / triggeredGemIdLookup (ModParser.lua 2208-2221): a unique's
// triggered copy of a gem does not replace the gem's own id, and "Trigger X Skill on ..." names both.
func TestParseModTriggeredSkillVariant(t *testing.T) {
	mods, extra := ParseMod("Grants Skill: Level 20 Lightning Bolt")
	if extra != "" || len(mods) != 1 {
		t.Fatalf("grant: %d mods, remainder %q", len(mods), extra)
	}
	if got := mods[0].Value().List().(mod.ExtraSkill); got.SkillID != "LightningBoltPlayer" || got.Level != 20 {
		t.Errorf("grant: %+v", got)
	}
	mods, extra = ParseMod("Trigger Lightning Bolt Skill on Critical Hit")
	if extra != "" || len(mods) != 1 || mods[0].Name() != "ExtraSkillVariant" {
		t.Fatalf("variant: %d mods, remainder %q", len(mods), extra)
	}
	got := mods[0].Value().List().(LuaTable)
	if got["skillId"] != "LightningBoltPlayer" || got["variantId"] != "UniqueBreachLightningBoltPlayer" {
		t.Errorf("variant: %+v", got)
	}
}
