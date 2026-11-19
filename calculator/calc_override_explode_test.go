package calculator

import (
	"math"
	"testing"

	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/utils"
)

// TestPerHitMonsterExplodeFigures: other.lua:6367-6384 give a single explode mod's amount as the type's percentage
// and its chance as ExplodeChance; CalcOffence.lua:1940-1946 make the explosion's base percentage * monster life / 100,
// so the hit scales with the exploding monster's life.
func TestPerHitMonsterExplodeFigures(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0267-chieftain-treeskill.xml"))
	if _, ok := m.Base().Player.Output["FireExplodePercentage"]; ok {
		t.Fatal("FireExplodePercentage is emitted without the override")
	}
	low := m.Calc(&CalcOverride{PerHitOutputs: true, EnemyLife: 20000})
	high := m.Calc(&CalcOverride{PerHitOutputs: true, EnemyLife: 100000}).Player.Output
	ms := low.Player.MainSkill
	if !ms.SkillFlags[SkillFlagMonsterExplode] || ms.SkillPart == 3 {
		t.Fatal("REFUSING: the main skill is not a single-mod monster explosion")
	}
	var want ExplodeMod
	for _, value := range ms.SkillModList.List(ms.SkillCfg, "ExplodeMod") {
		if e, ok := value.(ExplodeMod); ok {
			want = e
		}
	}
	out := low.Player.Output
	if want.Amount <= 0 || out[want.Type+"ExplodePercentage"] != want.Amount || out["ExplodeChance"] != want.Chance*100 {
		t.Errorf("%sExplodePercentage %v, ExplodeChance %v; the explode mod has %+v", want.Type, out[want.Type+"ExplodePercentage"], out["ExplodeChance"], want)
	}
	if math.Abs(high["AverageHit"]/out["AverageHit"]-5) > 1e-6 {
		t.Errorf("AverageHit %v at 100000 life, %v at 20000; want a ratio of 5", high["AverageHit"], out["AverageHit"])
	}
}

// TestPerHitCorpseExplosionFigures: CalcOffence.lua:1934-1938 add corpse life * corpseExplosionLifeMultiplier as the
// explosion's bonus damage, the corpse's life being Config's or the enemy's.
func TestPerHitCorpseExplosionFigures(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0134-chieftain-detonate-dead.xml"))
	if _, ok := m.Base().Player.Output["CorpseExplosionLife"]; ok {
		t.Fatal("CorpseExplosionLife is emitted without the override")
	}
	env := m.Calc(&CalcOverride{PerHitOutputs: true})
	if mult := env.Player.MainSkill.SkillData.CorpseExplosionLifeMultiplier; mult <= 0 || env.Player.Output["CorpseExplosionLifeMultiplier"] != mult {
		t.Fatalf("CorpseExplosionLifeMultiplier %v, skill data %v", env.Player.Output["CorpseExplosionLifeMultiplier"], mult)
	}
	if env.Player.Output["CorpseExplosionLife"] == 50000 {
		t.Fatal("REFUSING: the corpse already has 50000 life")
	}
	set := m.Calc(&CalcOverride{PerHitOutputs: true, ConfigInputs: []pob.Input{{Name: "detonateDeadCorpseLife", Number: utils.Ptr(50000.0)}}}).Player.Output
	if set["CorpseExplosionLife"] != 50000 || set["AverageHit"] == env.Player.Output["AverageHit"] {
		t.Errorf("a 50000-life corpse: CorpseExplosionLife %v, AverageHit %v (was %v)", set["CorpseExplosionLife"], set["AverageHit"], env.Player.Output["AverageHit"])
	}
}
