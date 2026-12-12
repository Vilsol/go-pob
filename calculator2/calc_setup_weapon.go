package calculator2

import (
	"strings"

	"github.com/Vilsol/go-pob/moddb"
)

// unarmedWeaponData is data.unarmedWeaponData without its type ("None") and CritChance, which
// characterConstants supplies.
//
//pob2:src/Modules/Data.lua:646-658
var unarmedWeaponData = map[int]map[string]float64{
	0:  {"AttackRate": 1.65, "PhysicalMin": 2, "PhysicalMax": 6},
	1:  {"AttackRate": 1.65, "PhysicalMin": 2, "PhysicalMax": 5},
	2:  {"AttackRate": 1.65, "PhysicalMin": 2, "PhysicalMax": 5},
	3:  {"AttackRate": 1.65, "PhysicalMin": 2, "PhysicalMax": 6},
	4:  {"AttackRate": 1.65, "PhysicalMin": 2, "PhysicalMax": 5},
	6:  {"AttackRate": 1.65, "PhysicalMin": 2, "PhysicalMax": 8},
	7:  {"AttackRate": 1.65, "PhysicalMin": 2, "PhysicalMax": 5},
	8:  {"AttackRate": 1.65, "PhysicalMin": 2, "PhysicalMax": 5},
	9:  {"AttackRate": 1.65, "PhysicalMin": 2, "PhysicalMax": 6},
	10: {"AttackRate": 1.65, "PhysicalMin": 2, "PhysicalMax": 5},
	11: {"AttackRate": 1.65, "PhysicalMin": 2, "PhysicalMax": 6},
}

// weaponData is actor.weaponData<i>'s numbers as CalcSetup sets them: the equipped weapon's
// weaponData[i], else a copy of the class's unarmed data for the main hand, else an empty table.
// Its type and asThoughUsing are Actor.WeaponData<i>Type and WeaponData<i>AsThoughUsing.
// countsAsDualWielding is not carried: the item data has no flag for it.
//
//pob2:block:src/Modules/CalcSetup.lua:2184-2217
func weaponData(env *Environment, actor *Actor, i int) map[string]float64 {
	if actor.weaponDataSet {
		if i == 1 {
			return actor.WeaponData1
		}
		return actor.WeaponData2
	}
	if i == 1 {
		if item := actor.ItemList["Weapon 1"]; item != nil && item.WeaponData[1] != nil {
			return item.WeaponData[1]
		}
		out := unarmedWeaponDataFor(env)
		for k, v := range actor.WeaponData1Facebreaker {
			out[k] = v
		}
		return out
	}
	item := actor.ItemList["Weapon 2"]
	if item == nil {
		if actor.WeaponData2Type == "None" {
			return unarmedWeaponDataFor(env)
		}
		return map[string]float64{}
	}
	if item.WeaponData[2] != nil {
		return item.WeaponData[2]
	}
	return map[string]float64{}
}

func unarmedWeaponDataFor(env *Environment) map[string]float64 {
	out := map[string]float64{"CritChance": characterConstant("unarmed_base_critical_strike_chance") / 100}
	for k, v := range unarmedWeaponData[env.ClassID] {
		out[k] = v
	}
	return out
}

// getWeaponSetCount is itemsTab:GetWeaponSetCount(modDB): 3 when the active item set is on its third
// weapon set or modDB grants one, else 2.
//
//pob2:src/Classes/ItemsTab.lua:1603-1607
func getWeaponSetCount(env *Environment, modDB interface {
	Flag(cfg *moddb.ListCfg, names ...string) bool
}) int {
	if activeWeaponSet(env) == 3 || modDB != nil && modDB.Flag(nil, "AdditionalWeaponSet") {
		return 3
	}
	return 2
}

//pob2:block:src/Modules/Common.lua:604-604
var weaponSetSlotSuffix = []string{"", " Swap", " Set 3"}

// "Weapon 1 Swap Jewel Socket 1" -> "Weapon 1 Jewel Socket 1"
//
//pob2:src/Modules/Common.lua:606-608
func baseWeaponSlotName(slotName string) string {
	return strings.ReplaceAll(strings.ReplaceAll(slotName, " Swap", ""), " Set 3", "")
}

// ("Weapon 1 Jewel Socket 1", 3) -> "Weapon 1 Set 3 Jewel Socket 1"
//
//pob2:src/Modules/Common.lua:610-612
func weaponSetSlotName(slotName string, weaponSet int) string {
	base := baseWeaponSlotName(slotName)
	if len(base) >= 8 && strings.HasPrefix(base, "Weapon ") && base[7] >= '0' && base[7] <= '9' {
		return base[:8] + weaponSetSlotSuffix[weaponSet-1] + base[8:]
	}
	return base
}
