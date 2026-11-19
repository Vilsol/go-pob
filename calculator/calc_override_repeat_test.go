package calculator

import (
	"math"
	"testing"

	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/utils"
)

// TestOverrideRepeatIndex: CalcOffence.lua:820-903 add, for the final use in "FINAL" mode, RepeatPerRepeatDamage times
// (Repeats - 1) and the Repeat<N>Damage of use N + 1 as Damage MORE; use k of the repeats takes (k - 1) and use k's
// numbered mod in their place, and the first use none of them, as "NONE" mode does.
func TestOverrideRepeatIndex(t *testing.T) {
	t.Parallel()
	words := map[float64]string{2: "One", 3: "Two", 4: "Three"}
	for _, file := range []string{"0005-occultist-vaal-double-strike.xml", "0029-inquisitor-spark-of-the-nova.xml"} {
		m := GetMiscCalculator(parseCorpusBuild(t, file))
		base := m.Base()
		repeats := base.Player.Output["Repeats"]
		ms := base.Player.MainSkill
		if repeats < 3 {
			t.Fatalf("REFUSING: %s repeats %v times", file, repeats)
		}
		hit := func(o *CalcOverride) (float64, float64) {
			env := m.Calc(o)
			if mh := env.Player.OutputTable[OutTableMainHand]; mh != nil && env.Player.Output["AverageHit"] == 0 {
				return mh["AverageHit"], env.Player.Output["TotalDPS"]
			}
			return env.Player.Output["AverageHit"], env.Player.Output["TotalDPS"]
		}
		mode := func(v string) *CalcOverride {
			return &CalcOverride{ConfigInputs: []pob.Input{{Name: "repeatMode", String: utils.Ptr(v)}}}
		}
		finalHit, finalDPS := hit(mode("FINAL"))
		noneHit, _ := hit(mode("NONE"))
		if finalHit == noneHit || noneHit == 0 {
			t.Fatalf("REFUSING: %s: the final use hits as the first", file)
		}
		if lastHit, lastDPS := hit(&CalcOverride{RepeatIndex: int(repeats)}); lastHit != finalHit || lastDPS != finalDPS {
			t.Errorf("%s: use %v hits %v at %v DPS, FINAL mode %v at %v", file, repeats, lastHit, lastDPS, finalHit, finalDPS)
		}
		if firstHit, _ := hit(&CalcOverride{RepeatIndex: 1}); !near(firstHit, noneHit) {
			t.Errorf("%s: use 1 hits %v, NONE mode %v", file, firstHit, noneHit)
		}
		for k := 2.0; k < repeats; k++ {
			factor := 1.0
			for _, v := range ms.SkillModList.Tabulate(mod.TypeMore, ms.SkillCfg, "RepeatPerRepeatDamage") {
				factor *= 1 + v.Mod.Value().Float()*(k-1)/100
			}
			for _, v := range ms.SkillModList.Tabulate(mod.TypeMore, ms.SkillCfg, "Repeat"+words[k]+"Damage") {
				factor *= 1 + v.Mod.Value().Float()/100
			}
			more := func(o *CalcOverride) float64 {
				ms := m.Calc(o).Player.MainSkill
				return ms.SkillModList.More(ms.SkillCfg, "Damage")
			}
			if got, want := more(&CalcOverride{RepeatIndex: int(k)}), more(mode("NONE"))*factor; factor == 1 || !near(got, want) {
				t.Errorf("%s: use %v has Damage MORE %v, want the first use's times %v = %v", file, k, got, factor, want)
			}
			if midHit, _ := hit(&CalcOverride{RepeatIndex: int(k)}); math.Abs(midHit/(noneHit*factor)-1) > 1e-5 {
				t.Errorf("%s: use %v hits %v, want about the first use's %v * %v", file, k, midHit, noneHit, factor)
			}
		}
		if got := m.Base().Player.Output["TotalDPS"]; got != base.Player.Output["TotalDPS"] {
			t.Fatalf("%s: base moved", file)
		}
	}
}
