package calculator

import (
	"math"
	"testing"

	"github.com/Vilsol/go-pob/data"
)

type perHitTables struct{ pass, global map[string]float64 }

func (p perHitTables) get(key string) float64 {
	if v, ok := p.pass[key]; ok {
		return v
	}
	return p.global[key]
}

func perHitTablesFor(t *testing.T, file string) (perHitTables, perHitTables) {
	t.Helper()
	m := GetMiscCalculator(parseCorpusBuild(t, file))
	tables := func(env *Environment) perHitTables {
		if mh := env.Player.OutputTable[OutTableMainHand]; len(mh) > 0 {
			return perHitTables{mh, env.Player.Output}
		}
		return perHitTables{env.Player.Output, env.Player.Output}
	}
	return tables(m.Base()), tables(m.Calc(&CalcOverride{PerHitOutputs: true}))
}

// blendAilment is calcAilmentDamage (CalcOffence.lua:4377-4387) over one instance from a non-crit and one
// from a crit, each read at roll r between its min and max.
func blendAilment(p perHitTables, ailment string, critChance, r float64) float64 {
	fromHit := p.get(ailment+"ChanceOnHit") * (1 - critChance/100)
	fromCrit := p.get(ailment+"ChanceOnCrit") * critChance / 100
	hit := p.get(ailment+"DPSFromHitMin") + (p.get(ailment+"DPSFromHitMax")-p.get(ailment+"DPSFromHitMin"))*r
	crit := p.get(ailment+"DPSFromCritMin") + (p.get(ailment+"DPSFromCritMax")-p.get(ailment+"DPSFromCritMin"))*r
	return hit*fromHit/(fromHit+fromCrit) + crit*fromCrit/(fromHit+fromCrit)
}

func requirePerHitAilment(t *testing.T, base, out perHitTables, ailment, dps string) {
	t.Helper()
	if _, ok := base.pass[ailment+"DPSFromHitMin"]; ok {
		t.Fatalf("%sDPSFromHitMin is emitted without the override", ailment)
	}
	if out.get(dps) <= 0 || out.get(dps) >= data.DotDpsCap {
		t.Fatalf("REFUSING: %s %v; the test needs an uncapped %s", dps, out.get(dps), ailment)
	}
	if c := out.get("CritChance"); c <= 0 || c >= 100 || out.get(ailment+"DPSFromCritMax") <= 0 || out.get(ailment+"DPSFromHitMax") <= out.get(ailment+"DPSFromHitMin") {
		t.Fatalf("REFUSING: crit %v, %s from crit max %v, from hit %v to %v; the test needs crits and a roll range", c, ailment,
			out.get(ailment+"DPSFromCritMax"), out.get(ailment+"DPSFromHitMin"), out.get(ailment+"DPSFromHitMax"))
	}
}

// TestPerHitBleedInstance: CalcOffence.lua:4614-4643: the averaged bleed blends the crit and non-crit
// sources at ailmentCritChance = 100 * (1 - (1 - crit)^max(stackPotential, 1)), reads each at the roll
// average, and multiplies by min(stacks, maxStacks).
func TestPerHitBleedInstance(t *testing.T) {
	t.Parallel()
	base, out := perHitTablesFor(t, "0167-slayer-cyclone.xml")
	requirePerHitAilment(t, base, out, "Bleed", "BaseBleedDPS")
	critChance := 100 * (1 - math.Pow(1-out.get("CritChance")/100, max(out.get("BleedStackPotential"), 1)))
	want := blendAilment(out, "Bleed", critChance, out.get("BleedRollAverage")/100) * min(out.get("BleedStacks"), out.get("BleedStacksMax"))
	if got := out.get("BaseBleedDPS"); !near(got, want) {
		t.Fatalf("BaseBleedDPS %v, want the per-hit instances recombined %v", got, want)
	}
}

// TestPerHitPoisonInstance: CalcOffence.lua:4887-4914: one poison blends the crit and non-crit sources at
// the hit's crit chance, each read at the mean of its min and max.
func TestPerHitPoisonInstance(t *testing.T) {
	t.Parallel()
	base, out := perHitTablesFor(t, "0068-reliquarian-poisonous-concoction-of-bouncing.xml")
	requirePerHitAilment(t, base, out, "Poison", "PoisonDPS")
	want := blendAilment(out, "Poison", out.get("CritChance"), 0.5)
	if got := out.get("PoisonDPS"); !near(got, want) {
		t.Fatalf("PoisonDPS %v, want the per-hit instances recombined %v", got, want)
	}
}

// TestPerHitIgniteInstance: CalcOffence.lua:5227-5260: the averaged ignite blends at
// ailmentCritChance = 100 * (1 - (1 - crit)^max(1, igniteStacks)), reads each source at the roll average,
// and multiplies by min(igniteStacks, maxStacks).
func TestPerHitIgniteInstance(t *testing.T) {
	t.Parallel()
	base, out := perHitTablesFor(t, "0100-elementalist-penance-brand-6.xml")
	requirePerHitAilment(t, base, out, "Ignite", "IgniteDPS")
	stacks := out.get("IgniteStacks")
	critChance := 100 * (1 - math.Pow(1-out.get("CritChance")/100, max(1, stacks)))
	want := blendAilment(out, "Ignite", critChance, out.get("IgniteRollAverage")/100) * min(stacks, out.get("IgniteStacksMax"))
	if got := out.get("IgniteDPS"); !near(got, want) {
		t.Fatalf("IgniteDPS %v, want the per-hit instances recombined %v", got, want)
	}
}

// TestPerHitIgniteStacks: CalcOffence.lua:5074-5086: igniteStacks = HitChance/100 * igniteChance *
// dpsMultiplier * IgniteDuration * (HitSpeed or Speed) with no cooldown, and IgniteStackPotential is
// igniteStacks / maxStacks.
func TestPerHitIgniteStacks(t *testing.T) {
	t.Parallel()
	base, out := perHitTablesFor(t, "0006-elementalist-storm-burst.xml")
	if _, ok := base.global["IgniteStacks"]; ok {
		t.Fatal("IgniteStacks is emitted without the override")
	}
	if _, ok := out.pass["Cooldown"]; ok {
		t.Fatal("REFUSING: the skill has a cooldown")
	}
	crit := out.get("CritChance") / 100
	chance := out.get("IgniteChanceOnHit")/100*(1-crit) + out.get("IgniteChanceOnCrit")/100*crit
	speed := out.global["HitSpeed"]
	if speed == 0 {
		speed = out.global["Speed"]
	}
	want := out.get("HitChance") / 100 * chance * out.get("DpsMultiplier") * out.global["IgniteDuration"] * speed
	if want <= 0 {
		t.Fatal("REFUSING: no ignite rate")
	}
	got := out.global["IgniteStacks"]
	if !near(got, want) {
		t.Fatalf("IgniteStacks %v, want %v", got, want)
	}
	if potential := out.global["IgniteStackPotential"] * out.global["IgniteStacksMax"]; !near(got, potential) {
		t.Fatalf("IgniteStacks %v, want IgniteStackPotential * IgniteStacksMax %v", got, potential)
	}
}
