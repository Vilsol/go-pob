package calculator2

import (
	"os"
	"slices"
	"testing"

	"github.com/Vilsol/go-pob/pob2"
)

func compareSide(t *testing.T, path string) ComparePowerSide {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	build, err := pob2.ParseBuild(raw)
	if err != nil {
		t.Fatal(err)
	}
	tree := loadTestTree(t)
	items := NewItemsTab(build, tree, nil)
	env, err := BuildOutput(build, Options{Tree: tree, Items: items})
	if err != nil {
		t.Fatal(err)
	}
	return ComparePowerSide{Build: build, Env: env, Items: items}
}

// CompareTab:DrawItems inserts the third weapon set's rows after the swap rows when either build has three weapon
// sets (CompareTab.lua:3697-3703).
func TestCompareItemSlotsWeaponSet3Rows(t *testing.T) {
	three := compareSide(t, "testdata/three_weapon_sets.xml")
	two := compareSide(t, "testdata/main_group_other_weapon_set.xml")
	want := []string{"Weapon 1", "Weapon 2", "Weapon 1 Swap", "Weapon 2 Swap", "Weapon 1 Set 3", "Weapon 2 Set 3", "Helmet"}
	for _, sides := range [][2]ComparePowerSide{{two, three}, {three, two}} {
		slots, _ := CompareItemSlots(sides[0], sides[1])
		got := make([]string, 0, len(want))
		for _, s := range slots[:min(len(slots), len(want))] {
			got = append(got, s.Slot)
		}
		if !slices.Equal(got, want) {
			t.Errorf("slots %q, PoB-PoE2 %q", got, want)
		}
	}
	slots, _ := CompareItemSlots(two, two)
	if slices.ContainsFunc(slots, func(s CompareItemSlot) bool { return s.Slot == "Weapon 1 Set 3" }) {
		t.Error("two weapon sets show the Set 3 rows")
	}
}
