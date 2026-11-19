package calculator

import (
	"math"
	"testing"

	"github.com/Vilsol/go-pob/utils"
)

// TestOverrideIgniteStacks: CalcOffence.lua:5086 sets IgniteStackPotential = igniteStacks / maxStacks, and
// :5258-5265 scale IgniteDPS by min(igniteStacks, maxStacks).
func TestOverrideIgniteStacks(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "15564-elementalist-ethereal-knives.xml"))
	base := m.Base().Player.Output
	maxStacks := base["IgniteStacksMax"]
	if maxStacks < 2 || base["IgniteDPS"] <= 0 || base["IgniteStackPotential"] <= 1 {
		t.Fatalf("REFUSING: IgniteStacksMax %v, IgniteDPS %v, potential %v", maxStacks, base["IgniteDPS"], base["IgniteStackPotential"])
	}
	one := m.Calc(&CalcOverride{PerHitOutputs: true, IgniteStacks: utils.Ptr(1.0)}).Player.Output
	if one["IgniteStacks"] != 1 || one["IgniteStackPotential"] != 1/maxStacks {
		t.Fatalf("IgniteStacks %v, IgniteStackPotential %v with one asserted, want 1 and %v", one["IgniteStacks"], one["IgniteStackPotential"], 1/maxStacks)
	}
	zero := m.Calc(&CalcOverride{IgniteStacks: utils.Ptr(0.0)}).Player.Output
	if zero["IgniteDPS"] != 0 || zero["IgniteStackPotential"] != 0 {
		t.Fatalf("IgniteDPS %v, potential %v with no ignites asserted, want 0", zero["IgniteDPS"], zero["IgniteStackPotential"])
	}
	if m.Base().Player.Output["IgniteStackPotential"] != base["IgniteStackPotential"] {
		t.Fatal("base moved")
	}
}

// TestPerHitCullPercents: CalcOffence.lua:3338-3348 fold a critical cull into
// min(c, c * (1 - (1 - CritChance / 100) ^ hitRate)) with hitRate = HitChance / 100 * (HitSpeed or Speed) *
// dpsMultiplier, take the larger of it and the regular cull, and :6312-6315 multiply CombinedDPS by it.
func TestPerHitCullPercents(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0004-trickster-lightning-tendrils-of-eccentricity.xml"))
	base := m.Base().Player.Output
	out := m.Calc(&CalcOverride{PerHitOutputs: true}).Player.Output
	if _, ok := base["CullPercentCritical"]; ok {
		t.Fatal("CullPercentCritical is emitted without the override")
	}
	c := out["CullPercentCritical"]
	if c <= 0 || out["CullPercentRegular"] != 0 || base["MirageDPS"] != 0 || base["CullMultiplier"] <= 1 {
		t.Fatalf("REFUSING: critical %v, regular %v, mirage %v, multiplier %v", c, out["CullPercentRegular"], base["MirageDPS"], base["CullMultiplier"])
	}
	speed := out["HitSpeed"]
	if speed == 0 {
		speed = out["Speed"]
	}
	hitRate := out["HitChance"] / 100 * speed * out["DpsMultiplier"]
	if want := math.Min(c, c*(1-math.Pow(1-out["CritChance"]/100, hitRate))); !near(out["CullPercent"], want) || near(want, c) {
		t.Fatalf("CullPercent %v, want the folded %v (raw %v)", out["CullPercent"], want, c)
	}

	pool := m.Calc(&CalcOverride{CullOnPool: true}).Player.Output
	if pool["CullMultiplier"] != 1 || pool["CullPercent"] != base["CullPercent"] {
		t.Fatalf("CullMultiplier %v, CullPercent %v on the pool, want 1 and %v", pool["CullMultiplier"], pool["CullPercent"], base["CullPercent"])
	}
	if want := base["CombinedDPS"] / base["CullMultiplier"]; !near(pool["CombinedDPS"], want) {
		t.Fatalf("CombinedDPS %v on the pool, want %v", pool["CombinedDPS"], want)
	}
}
