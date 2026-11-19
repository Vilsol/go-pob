package calculator

import (
	"math"
	"testing"

	"github.com/Vilsol/go-pob/data"
)

// perHitOutput returns the base and overridden pass tables (the main hand's for an attack) and the
// overridden global output.
func perHitOutput(t *testing.T, file string) (map[string]float64, map[string]float64, map[string]float64) {
	t.Helper()
	m := GetMiscCalculator(parseCorpusBuild(t, file))
	pass := func(env *Environment) map[string]float64 {
		if mh := env.Player.OutputTable[OutTableMainHand]; len(mh) > 0 {
			return mh
		}
		return env.Player.Output
	}
	env := m.Calc(&CalcOverride{PerHitOutputs: true})
	return pass(m.Base()), pass(env), env.Player.Output
}

func near(a, b float64) bool {
	return math.Abs(a-b) <= 1e-9*math.Max(math.Abs(a), math.Abs(b))
}

// TestPerHitDpsMultiplier: CalcOffence.lua:3845 is
// TotalDPS = AverageDamage * (HitSpeed or Speed) * skillData.dpsMultiplier * quantityMultiplier.
func TestPerHitDpsMultiplier(t *testing.T) {
	t.Parallel()
	base, out, global := perHitOutput(t, "0021-assassin-blade-flurry.xml")
	if _, ok := base["DpsMultiplier"]; ok {
		t.Fatal("DpsMultiplier is emitted without the override")
	}
	if global["QuantityMultiplier"] > 1 {
		t.Fatalf("REFUSING: quantity multiplier %v", global["QuantityMultiplier"])
	}
	speed := global["HitSpeed"]
	if speed == 0 {
		speed = global["Speed"]
	}
	if out["AverageDamage"]*speed == 0 {
		t.Fatal("REFUSING: no damage rate")
	}
	want := out["TotalDPS"] / (out["AverageDamage"] * speed)
	if near(want, 1) {
		t.Fatalf("REFUSING: the build's dpsMultiplier is 1, so the output cannot be told from a default")
	}
	if got := out["DpsMultiplier"]; !near(got, want) {
		t.Fatalf("DpsMultiplier %v, want TotalDPS / (AverageDamage * speed) = %v", got, want)
	}
}

// TestPerHitMinMaxTotals: CalcOffence.lua:3525 averages an unlucky roll as (min + max) / 2 per type;
// :3647-3661 sum the crit pass into totalCritMin/Max/Avg and the hit pass into totalHitMin/Max/Avg and
// write <Type>Min/Max (CALCS only in the Lua).
func TestPerHitMinMaxTotals(t *testing.T) {
	t.Parallel()
	base, out, _ := perHitOutput(t, "0014-trickster-spark-of-the-nova.xml")
	if _, ok := base["TotalCritMin"]; ok {
		t.Fatal("TotalCritMin is emitted without the override")
	}
	if _, ok := base["LightningMin"]; ok {
		t.Fatal("LightningMin is emitted without the override")
	}
	if out["DamageRolls"] != 0 || out["CritDamageRolls"] != 0 || out["CritChance"] == 0 {
		t.Fatalf("REFUSING: rolls %v/%v, crit %v; the test needs plain rolls and crits", out["DamageRolls"], out["CritDamageRolls"], out["CritChance"])
	}

	var hitAvg, critAvg, minSum, maxSum float64
	for _, dt := range data.DamageType("").Values() {
		name := string(dt)
		hitAvg += out[name+"HitAverage"]
		critAvg += out[name+"CritAverage"]
		minSum += out[name+"Min"]
		maxSum += out[name+"Max"]
		if !near((out[name+"Min"]+out[name+"Max"])/2, out[name+"HitAverage"]) {
			t.Fatalf("%sMin %v, %sMax %v; want their mean to be %sHitAverage %v", name, out[name+"Min"], name, out[name+"Max"], name, out[name+"HitAverage"])
		}
	}
	if !near((out["TotalMin"]+out["TotalMax"])/2, hitAvg) {
		t.Fatalf("REFUSING: control (TotalMin + TotalMax) / 2 = %v, sum of HitAverage %v", (out["TotalMin"]+out["TotalMax"])/2, hitAvg)
	}
	if !near(minSum, out["TotalMin"]) || !near(maxSum, out["TotalMax"]) {
		t.Fatalf("per-type min/max sum to %v/%v, want TotalMin/TotalMax %v/%v", minSum, maxSum, out["TotalMin"], out["TotalMax"])
	}
	if critAvg <= hitAvg {
		t.Fatalf("REFUSING: crit average %v does not exceed the hit average %v", critAvg, hitAvg)
	}
	if got := (out["TotalCritMin"] + out["TotalCritMax"]) / 2; !near(got, critAvg) {
		t.Fatalf("(TotalCritMin + TotalCritMax) / 2 = %v, want the sum of CritAverage %v", got, critAvg)
	}
}
