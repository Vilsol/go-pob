package calculator2

import (
	"reflect"
	"testing"
)

// Expected values are PoB-PoE2's Build.lua acts table and EstimatePlayerProgress (Build.lua 1025-1093) run under luajit
// on the same counts.
func TestEstimatePlayerProgress(t *testing.T) {
	cases := []struct {
		used, asc, secAsc int
		weaponSetUsed     [3]int
		weaponSetCount    int
		extra, extraWS    float64
		want              PlayerProgress
	}{
		{0, 0, 0, [3]int{0, 0, 0}, 2, 0, 0, PlayerProgress{Level: 1, Act: "Act 1", Extra: 0, NormalPassives: 0, UsedMax: 123, WeaponSet1Used: 0, WeaponSet2Used: 0, WeaponSet3Used: 0, WeaponSetCount: 2, WeaponSetMax: 24, AscUsed: 0, AscMax: 8}},
		{10, 0, 0, [3]int{0, 0, 0}, 2, 0, 0, PlayerProgress{Level: 11, Act: "Act 1", Extra: 0, NormalPassives: 10, UsedMax: 123, WeaponSet1Used: 0, WeaponSet2Used: 0, WeaponSet3Used: 0, WeaponSetCount: 2, WeaponSetMax: 24, AscUsed: 0, AscMax: 8}},
		{30, 2, 0, [3]int{0, 0, 0}, 2, 0, 0, PlayerProgress{Level: 27, Act: "Act 2", Extra: 0, NormalPassives: 30, UsedMax: 123, WeaponSet1Used: 0, WeaponSet2Used: 0, WeaponSet3Used: 0, WeaponSetCount: 2, WeaponSetMax: 24, AscUsed: 2, AscMax: 8}},
		{60, 4, 0, [3]int{4, 2, 0}, 2, 0, 0, PlayerProgress{Level: 47, Act: "Act 4", Extra: 0, NormalPassives: 58, UsedMax: 123, WeaponSet1Used: 4, WeaponSet2Used: 2, WeaponSet3Used: 0, WeaponSetCount: 2, WeaponSetMax: 24, AscUsed: 4, AscMax: 8, Warnings: []string{"You have 2 Weapon set 2 passives available"}}},
		{90, 6, 0, [3]int{8, 8, 0}, 2, 0, 0, PlayerProgress{Level: 62, Act: "Endgame", Extra: 0, NormalPassives: 82, UsedMax: 123, WeaponSet1Used: 8, WeaponSet2Used: 8, WeaponSet3Used: 0, WeaponSetCount: 2, WeaponSetMax: 24, AscUsed: 6, AscMax: 8}},
		{120, 8, 0, [3]int{24, 24, 0}, 2, 2, 0, PlayerProgress{Level: 71, Act: "Endgame", Extra: 2, NormalPassives: 96, UsedMax: 125, WeaponSet1Used: 24, WeaponSet2Used: 24, WeaponSet3Used: 0, WeaponSetCount: 2, WeaponSetMax: 24, AscUsed: 8, AscMax: 8}},
		{140, 10, 0, [3]int{26, 20, 0}, 2, 0, 0, PlayerProgress{Level: 97, Act: "Endgame", Extra: 0, NormalPassives: 120, UsedMax: 123, WeaponSet1Used: 26, WeaponSet2Used: 20, WeaponSet3Used: 0, WeaponSetCount: 2, WeaponSetMax: 24, AscUsed: 10, AscMax: 8, Warnings: []string{"You have too many ascendancy points allocated", "You have allocated 2 too many weapon set 1 passives"}}},
		{150, 8, 0, [3]int{26, 28, 0}, 2, 4, 2, PlayerProgress{Level: 97, Act: "Endgame", Extra: 4, NormalPassives: 124, UsedMax: 127, WeaponSet1Used: 26, WeaponSet2Used: 28, WeaponSet3Used: 0, WeaponSetCount: 2, WeaponSetMax: 26, AscUsed: 8, AscMax: 8, Warnings: []string{"You have allocated 2 too many weapon set 2 passives"}}},
		{140, 8, 0, [3]int{0, 0, 0}, 2, 0, 0, PlayerProgress{Level: 100, Act: "Endgame", Extra: 0, NormalPassives: 140, UsedMax: 123, WeaponSet1Used: 0, WeaponSet2Used: 0, WeaponSet3Used: 0, WeaponSetCount: 2, WeaponSetMax: 24, AscUsed: 8, AscMax: 8, Warnings: []string{"You have too many passive points allocated"}}},
		{60, 4, 0, [3]int{4, 2, 0}, 3, 0, 0, PlayerProgress{Level: 47, Act: "Act 4", Extra: 0, NormalPassives: 58, UsedMax: 123, WeaponSet1Used: 4, WeaponSet2Used: 2, WeaponSet3Used: 0, WeaponSetCount: 3, WeaponSetMax: 24, AscUsed: 4, AscMax: 8, Warnings: []string{"You have 2 Weapon set 2 passives available", "You have 4 Weapon set 3 passives available"}}},
		{70, 4, 0, [3]int{6, 6, 3}, 2, 0, 0, PlayerProgress{Level: 50, Act: "Act 4", Extra: 0, NormalPassives: 61, UsedMax: 123, WeaponSet1Used: 6, WeaponSet2Used: 6, WeaponSet3Used: 3, WeaponSetCount: 3, WeaponSetMax: 24, AscUsed: 4, AscMax: 8, Warnings: []string{"You have 3 Weapon set 3 passives available"}}},
		{90, 6, 0, [3]int{8, 4, 10}, 3, 0, 0, PlayerProgress{Level: 63, Act: "Act 5", Extra: 0, NormalPassives: 78, UsedMax: 123, WeaponSet1Used: 8, WeaponSet2Used: 4, WeaponSet3Used: 10, WeaponSetCount: 3, WeaponSetMax: 24, AscUsed: 6, AscMax: 8, Warnings: []string{"You have 2 Weapon set 1 passives available", "You have 6 Weapon set 2 passives available"}}},
		{150, 8, 0, [3]int{26, 20, 27}, 3, 0, 0, PlayerProgress{Level: 81, Act: "Endgame", Extra: 0, NormalPassives: 104, UsedMax: 123, WeaponSet1Used: 26, WeaponSet2Used: 20, WeaponSet3Used: 27, WeaponSetCount: 3, WeaponSetMax: 24, AscUsed: 8, AscMax: 8, Warnings: []string{"You have allocated 2 too many weapon set 1 passives", "You have allocated 3 too many weapon set 3 passives"}}},
	}
	for _, c := range cases {
		got := estimatePlayerProgress(c.used, c.asc, c.secAsc, c.weaponSetUsed, c.weaponSetCount, map[string]float64{"ExtraPoints": c.extra, "PassivePointsToWeaponSetPoints": c.extraWS})
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("used %d asc %d ws %v of %d extra %v/%v:\n got %+v\nwant %+v", c.used, c.asc, c.weaponSetUsed, c.weaponSetCount, c.extra, c.extraWS, got, c.want)
		}
	}
}
