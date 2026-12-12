package calculator2

import "testing"

func TestUnarmedWeaponDataCoversEveryClass(t *testing.T) {
	want := map[int]float64{0: 6, 1: 5, 2: 5, 3: 6, 4: 5, 6: 8, 7: 5, 8: 5, 9: 6, 10: 5, 11: 6}
	if len(unarmedWeaponData) != len(want) {
		t.Errorf("%d classes, want %d", len(unarmedWeaponData), len(want))
	}
	for id, physMax := range want {
		d, ok := unarmedWeaponData[id]
		if !ok {
			t.Errorf("class %d has no unarmed data", id)
			continue
		}
		if d["PhysicalMax"] != physMax || d["PhysicalMin"] != 2 || d["AttackRate"] != 1.65 {
			t.Errorf("class %d = %v", id, d)
		}
	}
}

// Common.lua's own examples, plus a slot outside the weapon sets.
func TestWeaponSetSlotName(t *testing.T) {
	if got := baseWeaponSlotName("Weapon 1 Swap Jewel Socket 1"); got != "Weapon 1 Jewel Socket 1" {
		t.Errorf("baseWeaponSlotName = %q", got)
	}
	if got := baseWeaponSlotName("Weapon 2 Set 3"); got != "Weapon 2" {
		t.Errorf("baseWeaponSlotName(set 3) = %q", got)
	}
	for _, c := range []struct {
		slot string
		set  int
		want string
	}{
		{"Weapon 1 Jewel Socket 1", 3, "Weapon 1 Set 3 Jewel Socket 1"},
		{"Weapon 2 Swap", 1, "Weapon 2"},
		{"Weapon 1", 2, "Weapon 1 Swap"},
		{"Weapon 1 Swap", 3, "Weapon 1 Set 3"},
		{"Helmet", 2, "Helmet"},
	} {
		if got := weaponSetSlotName(c.slot, c.set); got != c.want {
			t.Errorf("weaponSetSlotName(%q, %d) = %q, want %q", c.slot, c.set, got, c.want)
		}
	}
}
