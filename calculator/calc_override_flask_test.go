package calculator

import (
	"math"
	"strconv"
	"testing"

	"github.com/Vilsol/go-pob/mod"
)

// TestPerHitFlaskFigures: ItemsTab.lua:4778 sums FlaskDuration; :4942 is a utility flask's duration
// flaskData.duration * (1 + durInc / 100); :4953 charges used flaskData.chargesUsed * (1 + usedInc / 100);
// :4894 gainMod = flaskData.gainMod * (1 + FlaskChargesGained / 100); :4900-4925 charges generated per
// second times gainMod. CalcPerform.lua:1726 scales a flask's mods by 1 + (FlaskEffect + local effect) / 100.
func TestPerHitFlaskFigures(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0041-pathfinder-vaal-fireball.xml"))
	if _, ok := m.Base().Player.Output["FlaskChargeOnCritChance"]; ok {
		t.Fatal("FlaskChargeOnCritChance is emitted without the override")
	}
	env := m.Calc(&CalcOverride{PerHitOutputs: true})
	out := env.Player.Output
	db := env.ModDB
	durInc := db.Sum(mod.TypeIncrease, nil, "FlaskDuration")
	usedInc := db.Sum(mod.TypeIncrease, nil, "FlaskChargesUsed")
	gainInc := db.Sum(mod.TypeIncrease, nil, "FlaskChargesGained")
	if durInc == 0 || usedInc == 0 {
		t.Fatalf("REFUSING: FlaskDuration %v, FlaskChargesUsed %v; the test needs both scaled", durInc, usedInc)
	}
	effectInc := db.Sum(mod.TypeIncrease, playerActorCfg, "FlaskEffect")
	utility := 0
	for _, item := range env.Flasks {
		n, ok := env.flaskSlotMap[item]
		if !ok {
			t.Fatalf("REFUSING: %s has no flask slot", item.Title)
		}
		key := "Flask" + strconv.Itoa(n)
		fd := item.FlaskData
		if item.Base.Flask.Life == 0 && item.Base.Flask.Mana == 0 {
			utility++
			if got, want := out[key+"Duration"], fd["duration"]*(1+durInc/100); !near(got, want) {
				t.Errorf("%sDuration %v, want %v", key, got, want)
			}
			gen := db.Sum(mod.TypeBase, nil, "FlaskChargesGenerated") + db.Sum(mod.TypeBase, nil, "UtilityFlaskChargesGenerated")
			if gen == 0 {
				t.Fatal("REFUSING: no charges generated per second")
			}
			if got, want := out[key+"ChargesGenerated"], gen*fd["gainMod"]*(1+gainInc/100); !near(got, want) {
				t.Errorf("%sChargesGenerated %v, want %v", key, got, want)
			}
		}
		if got, want := out[key+"ChargesUsed"], fd["chargesUsed"]*(1+usedInc/100); !near(got, want) {
			t.Errorf("%sChargesUsed %v, want %v", key, got, want)
		}
		if got, want := out[key+"ChargesMax"], fd["chargesMax"]; got != want || want == 0 {
			t.Errorf("%sChargesMax %v, want %v", key, got, want)
		}
		gainMod := fd["gainMod"] * (1 + gainInc/100)
		if got := out[key+"GainMod"]; !near(got, gainMod) {
			t.Errorf("%sGainMod %v, want %v", key, got, gainMod)
		}
		if item.Rarity != RarityMagic && item.BaseName != "Iron Flask" && item.BaseName != "Granite Flask" {
			if got, want := out[key+"EffectMod"], 1+(effectInc+fd["effectInc"])/100; !near(got, want) {
				t.Errorf("%sEffectMod %v, want %v", key, got, want)
			}
		}
		if _, ok := out[key+"EffectMod"]; !ok {
			t.Errorf("%sEffectMod missing", key)
		}
	}
	if utility == 0 {
		t.Fatal("REFUSING: no active utility flask")
	}
	if got, want := out["FlaskChargeOnCritChance"], math.Min(100, db.Sum(mod.TypeBase, nil, "FlaskChargeOnCritChance")); got != want {
		t.Errorf("FlaskChargeOnCritChance %v, want %v", got, want)
	}
}

// TestPerHitTinctureEffectMod: CalcPerform.lua:1894-1900 scales a tincture's mods by
// floor((1 + (TinctureEffect + local effect [+ MagicTinctureEffect]) / 100) * (1 + quality / 100) * 100) / 100.
func TestPerHitTinctureEffectMod(t *testing.T) {
	t.Parallel()
	build := parseCorpusBuild(t, "0141-berserker-flicker-strike-of-power.xml")
	m := GetMiscCalculator(build)
	env := m.Calc(&CalcOverride{PerHitOutputs: true})
	if len(env.Tinctures) != 1 {
		t.Fatalf("REFUSING: %d tinctures; the test needs one", len(env.Tinctures))
	}
	item := env.Tinctures[0]
	text := map[int]string{}
	for _, it := range build.Items.Items {
		text[it.ID] = it.Text
	}
	slot := ""
	for _, s := range build.Items.ItemSets[activeItemSetIndex(build.Items)].Slots {
		if p := PeekItem(text[s.ItemID]); s.Active && p != nil && p.Type == "Tincture" {
			slot = s.Name
		}
	}
	if len(slot) != len("Flask 1") {
		t.Fatalf("REFUSING: tincture slot %q", slot)
	}
	inc := env.ModDB.Sum(mod.TypeIncrease, playerActorCfg, "TinctureEffect") + item.TinctureData["effectInc"]
	if item.Rarity == RarityMagic {
		inc += env.ModDB.Sum(mod.TypeIncrease, playerActorCfg, "MagicTinctureEffect")
	}
	quality := 0.0
	if item.Quality != nil {
		quality = float64(*item.Quality)
	}
	want := math.Floor((1+inc/100)*(1+quality/100)*100) / 100
	if want == 1 {
		t.Fatal("REFUSING: the tincture's effect is unscaled")
	}
	key := "Tincture" + slot[len("Flask "):] + "EffectMod"
	if got := env.Player.Output[key]; got != want {
		t.Fatalf("%s %v, want %v", key, got, want)
	}
	if _, ok := m.Base().Player.Output[key]; ok {
		t.Fatalf("%s is emitted without the override", key)
	}
}
