package calculator

import (
	"math"
	"strconv"

	"github.com/Vilsol/go-pob/mod"
)

// setFlaskFigures writes Flask<n><figure> per active flask slot n: the item tooltip's effective flask stats.
//
//pob:block:src/Classes/ItemsTab.lua:4778-4958
func setFlaskFigures(env *Environment) {
	modDB := env.ModDB
	output := env.Player.Output
	durInc := modDB.Sum(mod.TypeIncrease, nil, "FlaskDuration")
	rateInc := modDB.Sum(mod.TypeIncrease, nil, "FlaskRecoveryRate")
	usedInc := modDB.Sum(mod.TypeIncrease, nil, "FlaskChargesUsed")
	chanceToNotConsumeCharges := math.Min(modDB.Sum(mod.TypeBase, nil, "FlaskChanceNotConsumeCharges"), 100)
	chargesGeneratedPerFlask := modDB.Sum(mod.TypeBase, nil, "FlaskChargesGeneratedPerEmptyFlask") * float64(emptyFlaskSlots(env.Build))
	for _, item := range env.Flasks {
		n, ok := env.flaskSlotMap[item]
		if !ok || item.Base == nil || item.Base.Flask == nil {
			continue
		}
		fd := item.FlaskData
		fb := item.Base.Flask
		key := "Flask" + strconv.Itoa(n)

		flaskDuration := fd["duration"] * (1 + durInc/100)
		if fb.Life != 0 {
			flaskDuration = fd["duration"] * (1 + durInc/100) / (1 + rateInc/100) / (1 + modDB.Sum(mod.TypeIncrease, nil, "FlaskLifeRecoveryRate")/100) / modDB.More(nil, "FlaskLifeRecoveryRate")
		} else if fb.Mana != 0 {
			flaskDuration = fd["duration"] * (1 + durInc/100) / (1 + rateInc/100) / (1 + modDB.Sum(mod.TypeIncrease, nil, "FlaskManaRecoveryRate")/100)
		}

		gainMod := fd["gainMod"] * (1 + modDB.Sum(mod.TypeIncrease, nil, "FlaskChargesGained")/100)
		chargesGenerated := modDB.Sum(mod.TypeBase, nil, "FlaskChargesGenerated")
		if fb.Life != 0 {
			chargesGenerated += modDB.Sum(mod.TypeBase, nil, "LifeFlaskChargesGenerated")
		}
		if fb.Mana != 0 {
			chargesGenerated += modDB.Sum(mod.TypeBase, nil, "ManaFlaskChargesGenerated")
		}
		if fb.Mana == 0 && fb.Life == 0 {
			chargesGenerated += modDB.Sum(mod.TypeBase, nil, "UtilityFlaskChargesGenerated")
		}
		chargesGeneratedOnWardBreak := 0.0
		if item.BaseName == "Iron Flask" {
			chargesGeneratedOnWardBreak = modDB.Sum(mod.TypeBase, nil, "IronFlaskChargesGeneratedOnWardBreak")
		}

		output[key+"Duration"] = flaskDuration
		output[key+"ChargesMax"] = fd["chargesMax"]
		output[key+"ChargesUsed"] = fd["chargesUsed"] * (1 + usedInc/100)
		output[key+"GainMod"] = gainMod
		output[key+"ChargesGenerated"] = chargesGenerated * gainMod
		output[key+"ChargesGeneratedEmptySlots"] = chargesGeneratedPerFlask * gainMod
		output[key+"ChargesOnWardBreak"] = chargesGeneratedOnWardBreak * gainMod
		output[key+"NotConsumeChance"] = chanceToNotConsumeCharges
		output[key+"InstantPercent"] = getFlaskInstantRecovery(env, item)
	}
	//pob:block:src/Modules/CalcPerform.lua:1636
	output["FlaskChargeOnCritChance"] = math.Min(100, modDB.Sum(mod.TypeBase, nil, "FlaskChargeOnCritChance"))
}
