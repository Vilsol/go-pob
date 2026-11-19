package calculator

import (
	"testing"

	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/utils"
)

// TestOverrideZeroCountBlocksPlaceholder: ConfigTab.lua:1145-1148 applies a count input only when it is
// not 0, else its placeholder; multiplierEnemyHallowingFlame's placeholder is 1 (ConfigOptions.lua:2007).
func TestOverrideZeroCountBlocksPlaceholder(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0280-elementalist-fireball.xml"))
	stacks := func(env *Environment) float64 {
		return env.EnemyModDB.Sum(mod.TypeBase, nil, "Multiplier:HallowingFlame")
	}
	if got := stacks(m.Base()); got != 1 {
		t.Fatalf("REFUSING: Multiplier:HallowingFlame %v unset, want the placeholder 1", got)
	}
	viaInput := m.Calc(&CalcOverride{ConfigInputs: []pob.Input{{Name: "multiplierEnemyHallowingFlame", Number: utils.Ptr(0.0)}}})
	if got := stacks(viaInput); got != 1 {
		t.Fatalf("REFUSING: a Config input of 0 gives %v, want the placeholder 1 (0 reads as unset)", got)
	}
	zero := m.Calc(&CalcOverride{ZeroCounts: []string{"multiplierEnemyHallowingFlame"}})
	if got := stacks(zero); got != 0 {
		t.Fatalf("Multiplier:HallowingFlame %v with the count asserted at 0, want 0", got)
	}
	if got := stacks(m.Base()); got != 1 {
		t.Fatalf("base moved to %v", got)
	}
}

// TestOverrideZeroCountBleeds: CalcOffence.lua:4499-4501 replaces the steady-state bleed count only when the
// Config count is above 0; :4635-4644 scale BaseBleedDPS by min(bleedStacks, maxStacks) and report BleedStacks.
func TestOverrideZeroCountBleeds(t *testing.T) {
	t.Parallel()
	m := GetMiscCalculator(parseCorpusBuild(t, "0167-slayer-cyclone.xml"))
	base := m.Base().Player.Output
	if base["BleedStacks"] <= 0 || base["BleedDPS"] <= 0 {
		t.Fatalf("REFUSING: BleedStacks %v, BleedDPS %v; the test needs bleeds", base["BleedStacks"], base["BleedDPS"])
	}
	removed := m.Calc(&CalcOverride{ConfigInputs: []pob.Input{{Name: "multiplierBleedsOnEnemy"}}}).Player.Output
	if removed["BleedStacks"] != base["BleedStacks"] {
		t.Fatalf("REFUSING: removing the input moves BleedStacks %v -> %v", base["BleedStacks"], removed["BleedStacks"])
	}
	zero := m.Calc(&CalcOverride{ZeroCounts: []string{"multiplierBleedsOnEnemy"}}).Player.Output
	if zero["BleedStacks"] != 0 || zero["BleedDPS"] != 0 {
		t.Fatalf("BleedStacks %v, BleedDPS %v with zero bleeds asserted, want 0 and 0", zero["BleedStacks"], zero["BleedDPS"])
	}
	if zero["TotalDPS"] != base["TotalDPS"] {
		t.Fatalf("hit TotalDPS moved %v -> %v", base["TotalDPS"], zero["TotalDPS"])
	}
}
