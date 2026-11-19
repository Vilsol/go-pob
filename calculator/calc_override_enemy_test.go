package calculator

import (
	"math"
	"testing"

	"github.com/Vilsol/go-pob/calculator/calclib"
	"github.com/Vilsol/go-pob/data"
	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/utils"
)

func enemyFireResistInput(v float64) pob.Input {
	return pob.Input{Name: "enemyFireResist", Number: utils.Ptr(v)}
}

// TestEnemyOverrideResistMovesHitEffMult: CalcOffence.lua:3623-3640 scales each hit by
// effMult = (1 + takenInc/100) * takenMore * (1 - (resist - pen)/100); with no pen, raising the
// overridden resist from 0 to 40 scales FireHitAverage by (100 - (40 + d)) / (100 - d), where d is
// what the build's own curses and exposure add to the enemy's fire resist.
func TestEnemyOverrideResistMovesHitEffMult(t *testing.T) {
	t.Parallel()
	build := parseCorpusBuild(t, "0280-elementalist-fireball.xml")
	m := GetMiscCalculator(build)
	before := m.Base().Player.Output["FireHitAverage"]

	zero := m.Calc(&CalcOverride{ConfigInputs: []pob.Input{enemyFireResistInput(0)}})
	forty := m.Calc(&CalcOverride{ConfigInputs: []pob.Input{enemyFireResistInput(40)}})

	skill := forty.Player.MainSkill
	if skill == nil || zero.Player.Output["FireHitAverage"] <= 0 {
		t.Fatalf("REFUSING: no fire hit (%v) to scale", zero.Player.Output["FireHitAverage"])
	}
	if pen := skill.SkillModList.Sum(mod.TypeBase, skill.SkillCfg, "FirePenetration", "ElementalPenetration"); pen != 0 {
		t.Fatalf("REFUSING: fire penetration %v; the test needs none", pen)
	}
	resist := func(env *Environment) float64 {
		db := env.Enemy.ModDB
		if inc := calclib.Mod(db, nil, "FireResist", "ElementalResist"); inc != 1 {
			t.Fatalf("REFUSING: enemy fire resist scaled by %v", inc)
		}
		return db.Sum(mod.TypeBase, nil, "FireResist", "ElementalResist")
	}
	d := resist(zero)
	if 40+d > 75 {
		t.Fatalf("REFUSING: enemy fire resist %v at 40 is over the cap", 40+d)
	}
	if got := resist(forty); got != 40+d {
		t.Fatalf("enemy fire resist %v at 40 and %v at 0; want the overridden values plus one shared offset", got, d)
	}

	want := (100 - (40 + d)) / (100 - d)
	ratio := forty.Player.Output["FireHitAverage"] / zero.Player.Output["FireHitAverage"]
	if math.Abs(ratio-want) > 1e-12 {
		t.Fatalf("FireHitAverage ratio %v, want PoB's effMult ratio %v", ratio, want)
	}
	if after := m.Base().Player.Output["FireHitAverage"]; after != before {
		t.Fatalf("base FireHitAverage moved %v -> %v", before, after)
	}
	if fresh := GetMiscCalculator(build).Base().Player.Output["FireHitAverage"]; fresh != before {
		t.Fatalf("override leaked into the build: fresh FireHitAverage %v, base %v", fresh, before)
	}
}

// TestEnemyOverrideModsReachTakenMore: CalcOffence.lua:3535 reads takenMore from the enemy modDB and
// :3623 multiplies it into the hit, so an added 50% more damage taken scales FireHitAverage by 1.5.
func TestEnemyOverrideModsReachTakenMore(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0280-elementalist-fireball.xml"))
	base := m.Base().Player.Output["FireHitAverage"]
	if base <= 0 {
		t.Fatalf("REFUSING: no fire hit (%v) to scale", base)
	}
	env := m.Calc(&CalcOverride{EnemyMods: []mod.Mod{mod.NewFloat("DamageTaken", mod.TypeMore, 50).Source("Test")}})
	if ratio := env.Player.Output["FireHitAverage"] / base; math.Abs(ratio-1.5) > 1e-12 {
		t.Fatalf("FireHitAverage ratio %v, want 1.5", ratio)
	}
}

// TestEnemyOverrideLifeReachesMonsterExplode: CalcOffence.lua:1934 takes the enemy's life from the
// monster life table, :1943 bases the explosion on it and :3835 reports AverageHit / monsterLife * 100.
func TestEnemyOverrideLifeReachesMonsterExplode(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0267-chieftain-treeskill.xml"))
	if m.Base().Player.Output["AverageHitToMonsterLifePercentage"] <= 0 {
		t.Fatal("REFUSING: the main skill is not a monster explosion")
	}
	const life = 1e6
	base := m.Base()
	tableLife := data.MonsterLifeTable[base.EnemyLevel]
	out := m.Calc(&CalcOverride{EnemyLife: life}).Player.Output
	if got, want := out["AverageHit"]/base.Player.Output["AverageHit"], life/tableLife; math.Abs(got-want) > 1e-4*want {
		t.Fatalf("AverageHit scaled by %v, want life / table life = %v", got, want)
	}
	want := out["AverageHit"] / life * 100
	if got := out["AverageHitToMonsterLifePercentage"]; math.Abs(got-want) > 1e-9*want {
		t.Fatalf("AverageHitToMonsterLifePercentage %v, want AverageHit / %v * 100 = %v", got, life, want)
	}
}
