package calculator2

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Vilsol/go-pob/pob2"
)

// TestDotEffMultBreakdown: Flame Wall's burning ground against a resisting enemy shows its effective DPS
// modifier as PoB-PoE2 does (CalcOffence.lua 6467-6470; the lines are oracle/poe2_breakdowns.lua's for the fixture).
func TestDotEffMultBreakdown(t *testing.T) {
	xml, err := os.ReadFile(filepath.Join("testdata", "dot_eff_mult.xml"))
	if err != nil {
		t.Fatal(err)
	}
	build, err := pob2.ParseBuild(xml)
	if err != nil {
		t.Fatal(err)
	}
	tree := loadTestTree(t)
	env, err := BuildOutput(build, Options{Tree: tree, Items: NewItemsTab(build, tree, nil)})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Enemy resistance: 40%", "Effective DPS modifier:", "x 0.60 ^8(resistance)", "x 1.10 ^8(increased/reduced damage taken)", "= 0.660"}
	e := env.Player.Breakdown.Entries["FireDotEffMult"]
	if e == nil {
		t.Fatal("no FireDotEffMult breakdown")
	}
	if !slices.Equal(e.Lines, want) {
		t.Errorf("FireDotEffMult\n got  %q\n want %q", e.Lines, want)
	}
}

// TestDotBreakdown: Flame Wall's fire damage over time shows breakdown.dot's chain as PoB-PoE2's Calcs tab does
// (CalcOffence.lua 6487-6490), the lines PoB-PoE2's calcsEnv holds for the fixture.
func TestDotBreakdown(t *testing.T) {
	xml, err := os.ReadFile(filepath.Join("testdata", "dot_eff_mult.xml"))
	if err != nil {
		t.Fatal(err)
	}
	build, err := pob2.ParseBuild(xml)
	if err != nil {
		t.Fatal(err)
	}
	tree := loadTestTree(t)
	env, err := BuildOutput(build, Options{Tree: tree, Items: NewItemsTab(build, tree, nil)})
	if err != nil {
		t.Fatal(err)
	}
	calcs := BuildCalcsOutput(env, BuildOutputUsed(env))
	want := []string{"13.7 ^8(base damage per second)", "x 0.660 ^8(effective DPS modifier)", "= 9.0 ^8per second"}
	e := calcs.Player.Breakdown.Entries["FireDot"]
	if e == nil {
		t.Fatal("no FireDot breakdown")
	}
	if !slices.Equal(e.Lines, want) {
		t.Errorf("FireDot\n got  %q\n want %q", e.Lines, want)
	}
}

// TestDropsBurningGroundSource: burning ground dropped while moving is not ignite's, so PoB-PoE2 writes
// BurningGroundFromIgnite = false beside BurningGroundDPS 66 (CalcOffence.lua 6395-6398).
func TestDropsBurningGroundSource(t *testing.T) {
	xml, err := os.ReadFile(filepath.Join("testdata", "dot_eff_mult.xml"))
	if err != nil {
		t.Fatal(err)
	}
	build, err := pob2.ParseBuild(xml)
	if err != nil {
		t.Fatal(err)
	}
	block := &build.Config.ConfigSets[0].CustomModifierBlocks[0]
	block.Text += "\nDrops Burning Ground while moving, dealing 100 Fire Damage per second for 3 seconds"
	tree := loadTestTree(t)
	env, err := BuildOutput(build, Options{Tree: tree, Items: NewItemsTab(build, tree, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if got := env.Player.Output["BurningGroundDPS"]; got != 66 {
		t.Errorf("BurningGroundDPS %v, PoB-PoE2 66", got)
	}
	if v, ok := env.Player.OutputFlags["BurningGroundFromIgnite"]; !ok || v {
		t.Errorf("BurningGroundFromIgnite %v (set %v), PoB-PoE2 false (set)", v, ok)
	}
	if _, ok := env.Player.OutputFlags["CausticGroundFromPoison"]; ok {
		t.Error("CausticGroundFromPoison set, PoB-PoE2 nil")
	}
}
