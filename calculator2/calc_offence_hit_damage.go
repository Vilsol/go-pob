package calculator2

import (
	"math"
	"strings"

	"github.com/Vilsol/go-pob/data/poe2"
	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/moddb"
)

// calcAncestralBoost is the dynamic way of calculating the Ancestral Boost from a single source
// without duplicating the code. Its output is calcs.offence's own, not the pass's: the closure is
// defined before the pass loop declares its local.
//
//pob2:block:src/Modules/CalcOffence.lua:3497-3529
func (h *offenceHit) calcAncestralBoost(skillName string, moreDmg float64, uptimeOverride float64, hasUptimeOverride bool) {
	h.actor.setOutputFlag("CreateWarcryOffensiveCalcSection", true) // labels for the CalcSection
	globalOutput := h.actor.Output
	skillNameVar := strings.ReplaceAll(skillName, " ", "") // Fist Of War -> FistOfWar

	globalOutput[skillNameVar+"DamageMultiplier"] = moreDmg
	if hasUptimeOverride {
		globalOutput[skillNameVar+"UptimeRatio"] = uptimeOverride
	} else {
		globalOutput[skillNameVar+"UptimeRatio"] = math.Min((1/globalOutput["Speed"])/globalOutput[skillNameVar+"Cooldown"], 1) * 100
	}
	skillNameLabel := strings.ToLower(skillName)
	globalBreakdown := h.actor.Breakdown
	if globalBreakdown != nil {
		cooldown := globalOutput[skillNameVar+"Cooldown"]
		if hasUptimeOverride {
			cooldown = 1 / globalOutput["Speed"] / (uptimeOverride / 100)
		}
		globalBreakdown.set(skillNameVar+"UptimeRatio",
			sFormat("min( (1 / %.2f) ^8(second per attack)", globalOutput["Speed"]),
			sFormat("/ %.2f, 1) ^8("+skillNameLabel+" cooldown)", cooldown),
			sFormat("= %d%%", globalOutput[skillNameVar+"UptimeRatio"]))
	}
	globalOutput["Avg"+skillNameVar+"Damage"] = globalOutput[skillNameVar+"DamageMultiplier"]
	globalOutput["Avg"+skillNameVar+"DamageEffect"] = 1 + float64(globalOutput["Avg"+skillNameVar+"Damage"]*(globalOutput[skillNameVar+"UptimeRatio"]/100))
	if globalBreakdown != nil {
		globalBreakdown.set("Avg"+skillNameVar+"DamageEffect",
			sFormat("1 + (%.2f ^8("+skillNameLabel+" damage multiplier)", globalOutput[skillNameVar+"DamageMultiplier"]),
			sFormat("x %.2f) ^8("+skillNameLabel+" uptime ratio)", globalOutput[skillNameVar+"UptimeRatio"]/100),
			sFormat("= %.2f", globalOutput["Avg"+skillNameVar+"DamageEffect"]))
	}
	globalOutput["Max"+skillNameVar+"DamageEffect"] = 1 + globalOutput[skillNameVar+"DamageMultiplier"]
	if h.activeSkill.SkillModList.Flag(nil, "Condition:WarcryMaxHit") {
		globalOutput[skillNameVar+"DamageEffect"] = globalOutput["Max"+skillNameVar+"DamageEffect"]
	} else {
		globalOutput[skillNameVar+"DamageEffect"] = globalOutput["Avg"+skillNameVar+"DamageEffect"]
	}
	h.calcAreaOfEffect()
	globalOutput["TheoreticalOffensiveWarcryEffect"] *= globalOutput["Avg"+skillNameVar+"DamageEffect"]
	globalOutput["TheoreticalMaxOffensiveWarcryEffect"] *= globalOutput["Max"+skillNameVar+"DamageEffect"]
}

// combine Ancestral Empowerment with other sources of Slam Ancestral Boost, namely Fist of War, when both active
//
//pob2:block:src/Modules/CalcOffence.lua:3532-3575
func (h *offenceHit) calcCombinedAncestralBoost(skillName string, moreDmg float64, uptimeOverride float64, additionalSkillName string) {
	h.actor.setOutputFlag("CreateWarcryOffensiveCalcSection", true) // labels for the CalcSection
	globalOutput := h.actor.Output
	skillNameVar := strings.ReplaceAll(skillName, " ", "") // Fist Of War -> FistOfWar

	globalOutput[skillNameVar+"DamageMultiplier"] = moreDmg
	// for CalcSections, set the AncestralEmpowerment damage for mod breakdown
	globalOutput[skillNameVar+"CombinedDamageMultiplier"] = globalOutput[skillNameVar+"DamageMultiplier"]
	skillNameVar += "Combined"
	additionalSkillNameVar := strings.ReplaceAll(additionalSkillName, " ", "")

	globalOutput[skillNameVar+"UptimeRatio"] = uptimeOverride
	globalOutput[skillNameVar+"UptimeRatio"] = math.Min(globalOutput[skillNameVar+"UptimeRatio"]+globalOutput[additionalSkillNameVar+"UptimeRatio"], 100)
	globalBreakdown := h.actor.Breakdown
	if globalBreakdown != nil {
		globalBreakdown.set(skillNameVar+"UptimeRatio",
			sFormat("min( (1 / %.2f) ^8(second per attack)", globalOutput["Speed"]),
			sFormat("/ %.2f, 1) ^8("+strings.ToLower(skillName)+" cooldown)", 1/globalOutput["Speed"]/(uptimeOverride/100)),
			"+",
			sFormat("min( (1 / %.2f) ^8(second per attack)", globalOutput["Speed"]),
			sFormat("/ %.2f, 1) ^8("+strings.ToLower(additionalSkillName)+" cooldown)", globalOutput[additionalSkillNameVar+"Cooldown"]),
			"capped at 100%",
			sFormat("= %d%%", globalOutput[skillNameVar+"UptimeRatio"]))
	}
	globalOutput["Avg"+skillNameVar+"Damage"] = globalOutput[skillNameVar+"DamageMultiplier"]
	globalOutput["Avg"+skillNameVar+"DamageEffect"] = 1 + float64(globalOutput["Avg"+skillNameVar+"Damage"]*(globalOutput[skillNameVar+"UptimeRatio"]/100))
	if globalBreakdown != nil {
		globalBreakdown.set("Avg"+skillNameVar+"DamageEffect",
			sFormat("1 + (%.2f x %.2f) ^8(combined ancestral boost damage multiplier x uptime ratio)", globalOutput[skillNameVar+"DamageMultiplier"], globalOutput[skillNameVar+"UptimeRatio"]/100),
			sFormat("= %.2f", globalOutput["Avg"+skillNameVar+"DamageEffect"]))
	}
	globalOutput["Max"+skillNameVar+"DamageEffect"] = 1 + globalOutput[skillNameVar+"DamageMultiplier"]
	if h.activeSkill.SkillModList.Flag(nil, "Condition:WarcryMaxHit") {
		globalOutput[skillNameVar+"DamageEffect"] = globalOutput["Max"+skillNameVar+"DamageEffect"]
	} else {
		globalOutput[skillNameVar+"DamageEffect"] = globalOutput["Avg"+skillNameVar+"DamageEffect"]
	}
	h.calcAreaOfEffect()
	globalOutput["TheoreticalOffensiveWarcryEffect"] *= globalOutput["Avg"+skillNameVar+"DamageEffect"]
	globalOutput["TheoreticalMaxOffensiveWarcryEffect"] *= globalOutput["Max"+skillNameVar+"DamageEffect"]
}

// offenceHit is calcs.offence's state across the hit half.
type offenceHit struct {
	env         *Environment
	actor       *Actor
	activeSkill *ActiveSkill
	skillFlags  map[string]bool
	state       *offenceHitState
	monsterLife float64
	// calculated holds the booleans calcs.offence keeps on its output (the *Calculated marks).
	calculated map[string]bool
}

func (h *offenceHit) calcAreaOfEffect() {
	as := h.activeSkill
	calcAreaOfEffect(h.actor, as.SkillModList, as.SkillCfg, as.SkillData, h.skillFlags, h.actor.Output, h.actor.Breakdown)
}

// Check if player is supposed to ignore a damage type, or if it's ignored on enemy side
//
//pob2:block:src/Modules/CalcOffence.lua:3577-3579
func (h *offenceHit) useThisResist(cfg *moddb.ListCfg, damageType string) bool {
	names := []string{"Ignore" + damageType + "Resistance"}
	if isElemental[damageType] {
		names = append(names, "IgnoreElementalResistances")
	}
	return !h.activeSkill.SkillModList.Flag(cfg, names...) && !h.actor.Enemy.ModDB.Flag(nil, "SelfIgnore"+damageType+"Resistance")
}

// offenceWarcryExerts iterates over all the active skills to account for exerted attacks provided
// by warcries. The breakdowns are not ported.
//
//pob2:block:src/Modules/CalcOffence.lua:3591-3813
func (h *offenceHit) offenceWarcryExerts(cfg *moddb.ListCfg) {
	env, actor, activeSkill := h.env, h.actor, h.activeSkill
	globalOutput := actor.Output
	modDB := actor.ModDB
	enemyDB := actor.Enemy.ModDB
	skillModList, skillData := activeSkill.SkillModList, activeSkill.SkillData

	// Exerted Attack members
	exertedDoubleDamage := env.ModDB.Sum(mod.TypeBase, cfg, "ExertDoubleDamageChance")
	globalOutput["OffensiveWarcryEffect"] = 1
	globalOutput["MaxOffensiveWarcryEffect"] = 1
	globalOutput["TheoreticalOffensiveWarcryEffect"] = 1
	globalOutput["TheoreticalMaxOffensiveWarcryEffect"] = 1
	globalOutput["RallyingHitEffect"] = 1
	globalOutput["AilmentWarcryEffect"] = 1
	globalOutput["GlobalWarcryUptimeRatio"] = 0

	if !env.ModeBuffs {
		return
	}
	st := activeSkill.SkillTypes
	if st["NeverExertable"] || st["Triggered"] || st["OtherThingUsesSkill"] || st["Retaliation"] {
		return
	}
	calculated := func(name string) bool {
		return h.calculated[name]
	}
	// warcryTimes sets <prefix>Duration, Cooldown and CastTime and returns the exert uptime ratio.
	warcryTimes := func(value *ActiveSkill, prefix, countKey, countMod string) float64 {
		globalOutput[prefix+"Duration"] = calcSkillDuration(value.SkillModList, value.SkillCfg, value.SkillData, env, enemyDB)
		globalOutput[prefix+"Cooldown"], _, _, _, _ = calcSkillCooldown(value.SkillModList, value.SkillCfg, value.SkillData)
		globalOutput[prefix+"CastTime"] = calcWarcryCastTime(value.SkillModList, value.SkillCfg, value.SkillData, actor)
		if countKey == "" {
			return 0
		}
		globalOutput[countKey] = env.ModDB.Sum(mod.TypeBase, nil, countMod)
		baseUptimeRatio := math.Min((globalOutput[countKey]/globalOutput["Speed"])/(globalOutput[prefix+"Cooldown"]+globalOutput[prefix+"CastTime"]), 1) * 100
		storedUses, ok := sdNum(value.SkillData, "storedUses")
		if !ok {
			storedUses = 0 + value.SkillModList.Sum(mod.TypeBase, value.SkillCfg, "AdditionalCooldownUses")
		}
		return math.Min(100, baseUptimeRatio*storedUses)
	}
	globalBreakdown := h.actor.Breakdown
	// uptimeBreakdown is the exert uptime breakdown each cry writes; countLine and castLabel are the two places their
	// texts differ.
	uptimeBreakdown := func(key, prefix, countLine, countKey, castLabel string) {
		if globalBreakdown == nil {
			return
		}
		lines := []string{sFormat(countLine, globalOutput[countKey]), sFormat("/ %.2f) ^8(attacks per second)", globalOutput["Speed"])}
		if globalOutput[prefix+"CastTime"] > 0 {
			lines = append(lines, sFormat("/ (%.2f ^8(warcry cooldown)", globalOutput[prefix+"Cooldown"]), sFormat("+ %.2f) ^8(warcry "+castLabel+")", globalOutput[prefix+"CastTime"]))
		} else {
			lines = append(lines, sFormat("/ %.2f ^8(average warcry cooldown)", globalOutput[prefix+"Cooldown"]))
		}
		globalBreakdown.set(key, append(lines, sFormat("= %d%%", globalOutput[key]))...)
	}
	for _, value := range actor.ActiveSkillList {
		if value == nil || value.ActiveEffect == nil || value.ActiveEffect.GrantedEffect == nil || value.SkillModList == nil {
			continue
		}
		switch name := value.ActiveEffect.GrantedEffect.Name; {
		case name == "Ancestral Cry" && st["MeleeSingleTarget"] && !calculated("AncestralCryCalculated"):
			globalOutput["AncestralUpTimeRatio"] = warcryTimes(value, "AncestralCry", "AncestralExertsCount", "NumAncestralExerts")
			globalOutput["GlobalWarcryUptimeRatio"] += globalOutput["AncestralUpTimeRatio"]
			uptimeBreakdown("AncestralUpTimeRatio", "AncestralCry", "(%d ^8(number of exerts)", "AncestralExertsCount", "casttime")
			h.calculated["AncestralCryCalculated"] = true
			h.actor.setOutputFlag("AncestralCryCalculated", true)
		case name == "Infernal Cry" && st["Melee"] && !calculated("InfernalCryCalculated"):
			h.actor.setOutputFlag("CreateWarcryOffensiveCalcSection", true)
			globalOutput["InfernalCryUptimeRatio"] = warcryTimes(value, "InfernalCry", "InfernalEmpoweredCount", "NumInfernalEmpowers")
			globalOutput["GlobalWarcryUptimeRatio"] += globalOutput["InfernalCryUptimeRatio"]
			uptimeBreakdown("InfernalCryUptimeRatio", "InfernalCry", "(%.2f ^8(number of empowered)", "InfernalEmpoweredCount", "cast time")
			infernalGainAsFire := modDB.Sum(mod.TypeBase, nil, "InfernalExtraFireDamage")
			if infernalGainAsFire > 0 {
				infernalUptime := globalOutput["InfernalCryUptimeRatio"]
				if activeSkill.SkillModList.Flag(nil, "Condition:WarcryMaxHit") {
					infernalUptime = 100
				}
				skillModList.AddMod(newMod("DamageGainAsFire", mod.TypeBase, infernalGainAsFire*infernalUptime/100, "Uptime Scaled Infernal Cry").Flag(ModFlagMelee))
			}
			h.calculated["InfernalCryCalculated"] = true
			h.actor.setOutputFlag("InfernalCryCalculated", true)
		case name == "Intimidating Cry" && st["Melee"] && !calculated("IntimidatingCryCalculated"):
			h.actor.setOutputFlag("CreateWarcryOffensiveCalcSection", true)
			globalOutput["IntimidatingUpTimeRatio"] = warcryTimes(value, "IntimidatingCry", "IntimidatingExertsCount", "NumIntimidatingExerts")
			globalOutput["GlobalWarcryUptimeRatio"] += globalOutput["IntimidatingUpTimeRatio"]
			uptimeBreakdown("IntimidatingUpTimeRatio", "IntimidatingCry", "(%d ^8(number of exerts)", "IntimidatingExertsCount", "casttime")
			selfDouble := 0.0
			if env.ModeEffective {
				selfDouble = enemyDB.Sum(mod.TypeBase, cfg, "SelfDoubleDamageChance")
			}
			ddChance := math.Min(skillModList.Sum(mod.TypeBase, cfg, "DoubleDamageChance")+selfDouble+exertedDoubleDamage, 100)
			globalOutput["IntimidatingAvgDmg"] = 2 * (1 - ddChance/100)
			if globalBreakdown != nil {
				globalBreakdown.set("IntimidatingAvgDmg",
					"Average Intimidating Cry Damage:",
					sFormat("%.2f%% ^8(base double damage increase to hit 100%%)", (1-ddChance/100)*100),
					sFormat("x %d ^8(double damage multiplier)", 2.0),
					sFormat("= %.2f", globalOutput["IntimidatingAvgDmg"]))
			}
			globalOutput["IntimidatingHitEffect"] = 1 + globalOutput["IntimidatingAvgDmg"]*globalOutput["IntimidatingUpTimeRatio"]/100
			globalOutput["IntimidatingMaxHitEffect"] = 1 + globalOutput["IntimidatingAvgDmg"]
			if globalBreakdown != nil {
				globalBreakdown.set("IntimidatingHitEffect",
					sFormat("1 + (%.2f ^8(average exerted damage)", globalOutput["IntimidatingAvgDmg"]),
					sFormat("x %.2f) ^8(uptime %%)", globalOutput["IntimidatingUpTimeRatio"]/100),
					sFormat("= %.2f", globalOutput["IntimidatingHitEffect"]))
			}
			globalOutput["TheoreticalOffensiveWarcryEffect"] *= globalOutput["IntimidatingHitEffect"]
			globalOutput["TheoreticalMaxOffensiveWarcryEffect"] *= globalOutput["IntimidatingMaxHitEffect"]
			h.calculated["IntimidatingCryCalculated"] = true
			h.actor.setOutputFlag("IntimidatingCryCalculated", true)
		case name == "Rallying Cry" && st["Melee"] && !calculated("RallyingCryCalculated"):
			h.actor.setOutputFlag("CreateWarcryOffensiveCalcSection", true)
			globalOutput["RallyingUpTimeRatio"] = warcryTimes(value, "RallyingCry", "RallyingExertsCount", "NumRallyingExerts")
			globalOutput["GlobalWarcryUptimeRatio"] += globalOutput["RallyingUpTimeRatio"]
			uptimeBreakdown("RallyingUpTimeRatio", "RallyingCry", "(%d ^8(number of exerts)", "RallyingExertsCount", "casttime")
			globalOutput["RallyingAvgDmg"] = math.Min(env.ModDB.Sum(mod.TypeBase, cfg, "Multiplier:NearbyAlly"), 5) * (env.ModDB.Sum(mod.TypeBase, nil, "RallyingExertMoreDamagePerAlly") / 100)
			if globalBreakdown != nil {
				globalBreakdown.set("RallyingAvgDmg",
					"Average Rallying Cry Damage:",
					sFormat("%.2f ^8(average damage multiplier per ally)", env.ModDB.Sum(mod.TypeBase, nil, "RallyingExertMoreDamagePerAlly")/100),
					sFormat("x %d ^8(number of nearby allies (max=5))", math.Min(env.ModDB.Sum(mod.TypeBase, cfg, "Multiplier:NearbyAlly"), 5)),
					sFormat("= %.2f", globalOutput["RallyingAvgDmg"]))
			}
			globalOutput["RallyingHitEffect"] = 1 + globalOutput["RallyingAvgDmg"]*globalOutput["RallyingUpTimeRatio"]/100
			globalOutput["RallyingMaxHitEffect"] = 1 + globalOutput["RallyingAvgDmg"]
			if globalBreakdown != nil {
				globalBreakdown.set("RallyingHitEffect",
					sFormat("1 + (%.2f ^8(average exerted damage)", globalOutput["RallyingAvgDmg"]),
					sFormat("x %.2f) ^8(uptime %%)", globalOutput["RallyingUpTimeRatio"]/100),
					sFormat("= %.2f", globalOutput["RallyingHitEffect"]))
			}
			globalOutput["OffensiveWarcryEffect"] *= globalOutput["RallyingHitEffect"]
			globalOutput["MaxOffensiveWarcryEffect"] *= globalOutput["RallyingMaxHitEffect"]
			globalOutput["TheoreticalOffensiveWarcryEffect"] *= globalOutput["RallyingHitEffect"]
			globalOutput["TheoreticalMaxOffensiveWarcryEffect"] *= globalOutput["RallyingMaxHitEffect"]
			h.calculated["RallyingCryCalculated"] = true
			h.actor.setOutputFlag("RallyingCryCalculated", true)
		case name == "Seismic Cry" && st["Slam"] && !calculated("SeismicCryCalculated"):
			h.actor.setOutputFlag("CreateWarcryOffensiveCalcSection", true)
			globalOutput["SeismicUpTimeRatio"] = warcryTimes(value, "SeismicCry", "SeismicExertsCount", "NumSeismicExerts")
			globalOutput["GlobalWarcryUptimeRatio"] += globalOutput["SeismicUpTimeRatio"]
			// account for AoE increase
			if activeSkill.SkillModList.Flag(nil, "Condition:WarcryMaxHit") {
				skillModList.NewMod("AreaOfEffect", mod.TypeMore, env.ModDB.Sum(mod.TypeBase, nil, "SeismicMoreAoE"), "Max Seismic Exert AoE")
			} else {
				skillModList.NewMod("AreaOfEffect", mod.TypeMore, math.Floor(env.ModDB.Sum(mod.TypeBase, nil, "SeismicMoreAoE")/100*globalOutput["SeismicUpTimeRatio"]), "Avg Seismic Exert AoE")
			}
			h.calcAreaOfEffect()
			uptimeBreakdown("SeismicUpTimeRatio", "SeismicCry", "(%d ^8(number of exerts)", "SeismicExertsCount", "casttime")
			h.calculated["SeismicCryCalculated"] = true
			h.actor.setOutputFlag("SeismicCryCalculated", true)
		case name == "Battlemage's Cry" && !calculated("BattleMageCryCalculated"):
			if st["Melee"] {
				globalOutput["BattlemageUpTimeRatio"] = warcryTimes(value, "BattleMageCry", "BattleCryExertsCount", "NumBattlemageExerts")
				globalOutput["GlobalWarcryUptimeRatio"] += globalOutput["BattlemageUpTimeRatio"]
				uptimeBreakdown("BattlemageUpTimeRatio", "BattleMageCry", "(%d ^8(number of exerts)", "BattleCryExertsCount", "casttime")
			} else {
				warcryTimes(value, "BattleMageCry", "", "")
			}
			h.calculated["BattleMageCryCalculated"] = true
			h.actor.setOutputFlag("BattleMageCryCalculated", true)
		}
	}

	if activeSkill.SkillModList.Flag(nil, "Condition:WarcryMaxHit") {
		globalOutput["AilmentWarcryEffect"] = globalOutput["MaxOffensiveWarcryEffect"]
		skillData["showAverage"] = true
		h.skillFlags["showAverage"] = true
		h.skillFlags["notAverage"] = false
	} else {
		globalOutput["AilmentWarcryEffect"] = globalOutput["OffensiveWarcryEffect"]
	}
}

// offenceAncestralBoosts handles Ruthless, Ancestral Boost and Empowered attack uptimes.
//
//pob2:block:src/Modules/CalcOffence.lua:3815-3954
func (h *offenceHit) offenceAncestralBoosts(pass *offencePass) {
	env, activeSkill := h.env, h.activeSkill
	globalOutput := h.actor.Output
	output := pass.output
	cfg := pass.cfg
	skillModList, skillCfg, skillData := activeSkill.SkillModList, activeSkill.SkillCfg, activeSkill.SkillData
	st := activeSkill.SkillTypes

	output["FistOfWarDamageEffect"] = 1
	output["AncestralCallDamageEffect"] = 1
	output["AncestralEmpowermentDamageEffect"] = 1
	output["AncestralEmpowermentCombinedDamageEffect"] = 1
	if env.ModeCombat {
		ruthlessEffect, ok := configListValue(env, "ruthlessSupportMode")
		if !ok {
			ruthlessEffect = "AVERAGE"
		}
		ruthlessBlowMaxCount := skillModList.Sum(mod.TypeBase, cfg, "RuthlessBlowMaxCount")
		ruthlessBlowChance := 0.0
		mirageUses, _ := sdNum(skillData, "mirageUses")
		if ruthlessBlowMaxCount > 0 && (!skillCfg.SkillCond["usedByMirage"] || mirageUses > ruthlessBlowMaxCount) {
			switch ruthlessEffect {
			case "AVERAGE":
				ruthlessBlowChance = round(100 / ruthlessBlowMaxCount)
			case "MAX":
				ruthlessBlowChance = 100
				skillModList.NewMod("DPS", mod.TypeMore, -100+100/ruthlessBlowMaxCount, "Only Ruthless Blows")
			}
		}
		ruthlessBlowStunMultiplier := skillModList.Sum(mod.TypeBase, cfg, "RuthlessBlowStunMultiplier") / 100
		ruthlessBlowStunEffect := (ruthlessBlowChance / 100) * ruthlessBlowStunMultiplier
		skillModList.NewMod("EnemyHeavyStunBuildup", mod.TypeMore, ruthlessBlowStunEffect*100, "Ruthless Blows")

		// Condition:AncestrallyBoosted * AncestralBoostEffect (e.g. Fist of War III)
		ancestrallyBoostedMoreDamageMulti := skillModList.Sum(mod.TypeBase, cfg, "AncestralBoostMoreDamage") / 100

		globalOutput["FistOfWarCooldown"] = skillModList.Sum(mod.TypeBase, cfg, "FistOfWarCooldown")
		if skillModList.Flag(cfg, "AncestralEmpowerment") && st["Slam"] && !st["Vaal"] && !st["OtherThingUsesSkill"] {
			if globalOutput["FistOfWarCooldown"] != 0 { // get the fist of war calcs in output to use in Empowerment
				h.calcAncestralBoost("Fist Of War", ancestrallyBoostedMoreDamageMulti, 0, false)
				globalOutput["TheoreticalOffensiveWarcryEffect"] = 1 // reset effects from FistOfWar calc, we combine later
				globalOutput["TheoreticalMaxOffensiveWarcryEffect"] = 1

				h.calcCombinedAncestralBoost("Ancestral Empowerment", ancestrallyBoostedMoreDamageMulti, 50, "Fist Of War")
				delete(globalOutput, "FistOfWarUptimeRatio") // hide from CalcSections, but we need it for the combined calc first
			} else {
				h.calcAncestralBoost("Ancestral Empowerment", ancestrallyBoostedMoreDamageMulti, 50, true)
			}
		}
		// If Fist of War & Active Skill is a Slam Skill & NOT a Vaal Skill & NOT used by mirage or other
		if !skillModList.Flag(cfg, "AncestralEmpowerment") && globalOutput["FistOfWarCooldown"] != 0 && st["Slam"] && !st["Vaal"] && !st["OtherThingUsesSkill"] {
			h.calcAncestralBoost("Fist Of War", ancestrallyBoostedMoreDamageMulti, 0, false)
		} else {
			output["FistOfWarDamageEffect"] = 1
		}

		globalOutput["AncestralCallCooldown"] = skillModList.Sum(mod.TypeBase, cfg, "AncestralCallCooldown")
		// If Ancestral Call & Active Skill is NOT a Vaal Skill & NOT used by mirage or other & NOT a Channel Skill
		if globalOutput["AncestralCallCooldown"] != 0 && !st["Vaal"] && !st["OtherThingUsesSkill"] && !st["Channel"] {
			h.calcAncestralBoost("Ancestral Call", ancestrallyBoostedMoreDamageMulti, 0, false)
		} else {
			output["AncestralCallDamageEffect"] = 1
		}
	}

	// Calculate Empowered Attack Uptime
	// Ancestrally Boosted attacks are also Empowered, so we need to check for the highest uptime among both lists
	// we can use these ratio flags to max the uptime for attacks/skills that guarantee Ancestrally Boosted or Empowered in specific cases like Crescendo III
	maxEmpoweredUptimeRatio := skillModList.Flag(cfg, "MaxBoostedUptimeRatio") || skillModList.Flag(cfg, "MaxEmpoweredUptimeRatio")
	ancestralBoostList := []string{"AncestralEmpowermentCombinedUptimeRatio", "AncestralEmpowermentUptimeRatio", "FistOfWarUptimeRatio", "AncestralCallUptimeRatio"}
	combinedList := append([]string{"InfernalCryUptimeRatio"}, ancestralBoostList...)

	for _, cryTimeRatio := range combinedList {
		if maxEmpoweredUptimeRatio {
			globalOutput["ExertedAttackUptimeRatio"] = 100
		} else {
			globalOutput["ExertedAttackUptimeRatio"] = math.Max(globalOutput["ExertedAttackUptimeRatio"], globalOutput[cryTimeRatio])
		}
	}
	globalBreakdown := h.actor.Breakdown
	//pob2:block:src/Modules/CalcOffence.lua:3886-3895
	if globalBreakdown != nil {
		lines := []string{sFormat("Maximum of:")}
		for _, cryTimeRatio := range combinedList {
			if v, ok := globalOutput[cryTimeRatio]; ok {
				name := uptimeRatioName(cryTimeRatio)
				if maxEmpoweredUptimeRatio {
					v, name = 100, "Override"
				} else if name == "" {
					name = "Override"
				}
				lines = append(lines, sFormat("%d%% ^8(%s Uptime)", v, name))
			}
		}
		globalBreakdown.set("ExertedAttackUptimeRatio", append(lines, sFormat("= %d%%", globalOutput["ExertedAttackUptimeRatio"]))...)
	}
	if globalOutput["ExertedAttackUptimeRatio"] > 0 && !h.calculated["ExertedAttackUptimeRatioCalculated"] {
		incExertedAttacks := skillModList.Sum(mod.TypeIncrease, cfg, "EmpoweredIncrease")
		if activeSkill.SkillModList.Flag(nil, "Condition:WarcryMaxHit") {
			skillModList.AddMod(newMod("Damage", mod.TypeIncrease, incExertedAttacks, "Empowered Attacks").Flag(ModFlagAttack))
		} else {
			skillModList.AddMod(newMod("Damage", mod.TypeIncrease, incExertedAttacks*globalOutput["ExertedAttackUptimeRatio"]/100, "Uptime Scaled Empowered Attacks").Flag(ModFlagAttack))
		}
		globalOutput["ExertedAttackAvgDmg"] = calcLibMod(skillModList, skillCfg, "EmpoweredIncrease")
		globalOutput["ExertedAttackHitEffect"] = globalOutput["ExertedAttackAvgDmg"] * globalOutput["ExertedAttackUptimeRatio"] / 100
		globalOutput["ExertedAttackMaxHitEffect"] = globalOutput["ExertedAttackAvgDmg"]
		if globalBreakdown != nil {
			globalBreakdown.set("ExertedAttackHitEffect",
				sFormat("(%.2f ^8(average exerted damage)", globalOutput["ExertedAttackAvgDmg"]),
				sFormat("x %.2f) ^8(uptime %%)", globalOutput["ExertedAttackUptimeRatio"]/100),
				sFormat("= %.2f", globalOutput["ExertedAttackHitEffect"]),
			)
		}
		h.calculated["ExertedAttackUptimeRatioCalculated"] = true
		h.actor.setOutputFlag("ExertedAttackUptimeRatioCalculated", true)
	}

	maxBoostedUptimeRatio := skillModList.Flag(cfg, "MaxBoostedUptimeRatio")
	// Calculate Ancestrally Boosted Attack Uptime
	for _, boostUptimeRatio := range ancestralBoostList {
		if maxBoostedUptimeRatio {
			globalOutput["BoostedAttackUptimeRatio"] = 100
		} else {
			globalOutput["BoostedAttackUptimeRatio"] = math.Max(globalOutput["BoostedAttackUptimeRatio"], globalOutput[boostUptimeRatio])
		}
	}
	//pob2:block:src/Modules/CalcOffence.lua:3921-3930
	if globalBreakdown != nil {
		lines := []string{sFormat("Maximum of:")}
		for _, boostUptimeRatio := range ancestralBoostList {
			if v, ok := globalOutput[boostUptimeRatio]; ok {
				name := uptimeRatioName(boostUptimeRatio)
				if maxBoostedUptimeRatio {
					v, name = 100, "Override"
				}
				lines = append(lines, sFormat("%d%% ^8(%s Uptime)", v, name))
			}
		}
		globalBreakdown.set("BoostedAttackUptimeRatio", append(lines, sFormat("= %d%%", globalOutput["BoostedAttackUptimeRatio"]))...)
	}
	if globalOutput["BoostedAttackUptimeRatio"] > 0 && !h.calculated["BoostedAttackUptimeRatioCalculated"] {
		incBoostedAttacks := skillModList.Sum(mod.TypeIncrease, cfg, "AncestralBoostDamage")
		incAoEBoostedAttacks := skillModList.Sum(mod.TypeIncrease, cfg, "AncestralBoostAreaOfEffect")
		if activeSkill.SkillModList.Flag(nil, "Condition:WarcryMaxHit") {
			skillModList.AddMod(newMod("Damage", mod.TypeIncrease, incBoostedAttacks, "Ancestrally Boosted Attacks").Flag(ModFlagAttack))
			skillModList.NewMod("AreaOfEffect", mod.TypeIncrease, incAoEBoostedAttacks, "Ancestrally Boosted Attacks")
		} else {
			skillModList.AddMod(newMod("Damage", mod.TypeIncrease, incBoostedAttacks*globalOutput["BoostedAttackUptimeRatio"]/100, "Uptime Scaled Ancestrally Boosted Attacks").Flag(ModFlagAttack))
			skillModList.NewMod("AreaOfEffect", mod.TypeIncrease, incAoEBoostedAttacks*globalOutput["BoostedAttackUptimeRatio"]/100, "Uptime Scaled Ancestrally Boosted AoE")
		}
		h.calcAreaOfEffect()

		globalOutput["BoostedAttackAvgDmg"] = calcLibMod(skillModList, skillCfg, "AncestralBoostDamage")
		globalOutput["BoostedAttackHitEffect"] = globalOutput["BoostedAttackAvgDmg"] * globalOutput["BoostedAttackUptimeRatio"] / 100
		globalOutput["BoostedAttackMaxHitEffect"] = globalOutput["BoostedAttackAvgDmg"]
		//pob2:block:src/Modules/CalcOffence.lua:3946-3952
		if globalBreakdown != nil {
			globalBreakdown.set("BoostedAttackHitEffect",
				sFormat("(%.2f ^8(average Boosted damage)", globalOutput["BoostedAttackAvgDmg"]),
				sFormat("x %.2f) ^8(uptime %%)", globalOutput["BoostedAttackUptimeRatio"]/100),
				sFormat("= %.2f", globalOutput["BoostedAttackHitEffect"]))
		}
		h.calculated["BoostedAttackUptimeRatioCalculated"] = true
		h.actor.setOutputFlag("BoostedAttackUptimeRatioCalculated", true)
	}
}

// uptimeRatioName is ratio:match("(.+)Up.*"), "" where it does not match.
func uptimeRatioName(ratio string) string {
	if i := strings.LastIndex(ratio, "Up"); i > 0 {
		return ratio[:i]
	}
	return ""
}

// offenceCrit calculates crit chance, crit multiplier, and their combined effect. The breakdowns
// are not ported.
//
//pob2:block:src/Modules/CalcOffence.lua:3962-4195
func (h *offenceHit) offenceCrit(pass *offencePass) {
	env, actor, activeSkill := h.env, h.actor, h.activeSkill
	enemyDB := actor.Enemy.ModDB
	output, cfg, source := pass.output, pass.cfg, pass.source
	skillModList, skillCfg := activeSkill.SkillModList, activeSkill.SkillCfg

	inevitableCrits := false
	repeats, ok := output["Repeats"]
	if !ok {
		repeats = 1
	}
	switch {
	case skillModList.Flag(cfg, "NeverCrit"):
		output["PreEffectiveCritChance"] = 0
		output["CritChance"] = 0
		output["CritMultiplier"] = 0
		output["BonusCritDotMultiplier"] = 0
		output["CritEffect"] = 1
	case skillModList.Flag(cfg, "SpellSkillsCannotDealCriticalStrikesExceptOnFinalRepeat"):
		if repeats == 1 {
			output["PreEffectiveCritChance"] = 0
			output["CritChance"] = 0
			output["CritMultiplier"] = 0
			output["BonusCritDotMultiplier"] = 0
			output["CritEffect"] = 1
		} else if skillModList.Flag(cfg, "SpellSkillsAlwaysDealCriticalStrikesOnFinalRepeat") {
			repeatMode, _ := configListValue(env, "repeatMode")
			switch repeatMode {
			case "None":
				output["PreEffectiveCritChance"] = 0
				output["CritChance"] = 0
			case "AVERAGE":
				output["PreEffectiveCritChance"] = 100 / output["Repeats"]
				output["CritChance"] = 100 / output["Repeats"]
				if pass.breakdown != nil {
					pass.breakdown.set("CritChance",
						sFormat("100%%"),
						sFormat("/ %d ^8(number of repeats)", output["Repeats"]),
						sFormat("= %.2f%% average critical strike chance", output["CritChance"]),
					)
				}
			default:
				output["PreEffectiveCritChance"] = 100
				output["CritChance"] = 100
			}
		}
	default:
		var critOverride float64
		hasCritOverride := false
		if o := skillModList.Override(cfg, "CritChance"); o != nil {
			critOverride, hasCritOverride = o.Float(), true
		}
		// destructive link
		// actor.parent.output.MainHand is not carried; the parent's weapon data stands in for it.
		if skillModList.Flag(cfg, "MainHandCritIsEqualToParent") && actor.Parent != nil {
			critOverride, hasCritOverride = weaponData(env, actor.Parent, 1)["CritChance"], true
		} else if skillModList.Flag(cfg, "MainHandCritIsEqualToPartyMember") {
			//pob2:block:src/Modules/CalcOffence.lua:4002-4003
			critOverride, hasCritOverride = 0, true
			if actor.partyMembers != nil {
				if v, ok := actor.partyMembers.outputTables["MainHand"]["CritChance"]; ok {
					critOverride = v
				}
			}
		}
		baseCrit := source.num("CritChance")
		if hasCritOverride {
			baseCrit = critOverride
		}

		baseCritFromMainHand := skillModList.Flag(cfg, "BaseCritFromMainHand")
		baseCritFromParentMainHand := skillModList.Flag(cfg, "AttackCritIsEqualToParentMainHand")
		if o := skillModList.Override(cfg, "CritChanceBase"); o != nil {
			baseCrit = o.Float()
		} else if baseCritFromMainHand {
			baseCrit = weaponData(env, actor, 1)["CritChance"]
		} else if baseCritFromParentMainHand && actor.Parent != nil {
			if v, ok := weaponData(env, actor.Parent, 1)["CritChance"]; ok {
				baseCrit = v
			}
		}

		if hasCritOverride && critOverride == 100 {
			output["PreEffectiveCritChance"] = 100
			output["PreBifurcateCritChance"] = 100
			output["CritChance"] = 100
		} else {
			base := 0.0
			inc := 0.0
			more := 1.0
			enemyCritChance := 0.0
			if !hasCritOverride {
				base = skillModList.Sum(mod.TypeBase, cfg, "CritChance")
				selfInc := 0.0
				if env.ModeEffective {
					enemyCritChance = enemyDB.Sum(mod.TypeBase, nil, "SelfCritChance")
					selfInc = enemyDB.Sum(mod.TypeIncrease, nil, "SelfCritChance")
				}
				inc = skillModList.Sum(mod.TypeIncrease, cfg, "CritChance") + selfInc
				more = skillModList.More(cfg, "CritChance")
			}
			// The game uses an integer permyriad chance for each critical strike roll.
			output["CritChance"] = round((float64((baseCrit+base)*(1+inc/100)*more)+enemyCritChance)*100) / 100
			critCap := skillModList.Sum(mod.TypeBase, cfg, "CritChanceCap")
			if o := skillModList.Override(nil, "CritChanceCap"); o != nil {
				critCap = o.Float()
			}
			preCapCritChance := output["CritChance"]
			output["CritChance"] = math.Min(output["CritChance"], critCap)
			if (baseCrit + base) > 0 {
				output["CritChance"] = math.Max(output["CritChance"], 0)
			}
			output["PreEffectiveCritChance"] = output["CritChance"]
			preHitCheckCritChance := output["CritChance"]
			if env.ModeEffective {
				// Hits that make an accuracy check make a second accuracy check if they roll a crit. If that fails, the crit is nullified and it just stays a normal hit
				// https://www.pathofexile.com/forum/view-thread/11707/filter-account-type/staff/page/10#p748465
				output["CritChance"] = output["CritChance"] * output["AccuracyHitChance"] / 100
			}
			preLuckyCritChance := output["CritChance"]
			if env.ModeEffective && skillModList.Flag(cfg, "CritChanceLucky") {
				output["CritChance"] = (1 - math.Pow(1-output["CritChance"]/100, 2)) * 100
			}
			output["PreBifurcateCritChance"] = output["CritChance"]
			preBifurcateCritChance := output["CritChance"]
			if env.ModeEffective && skillModList.Flag(cfg, "BifurcateCrit") {
				output["CritChance"] = (1 - math.Pow(1-output["CritChance"]/100, 2)) * 100
			}
			preInevitableCritChance := output["CritChance"]
			if env.ModeEffective && skillModList.Flag(cfg, "InevitableCriticalHits") && output["CritChance"] > 0 {
				inevitableCrits = true
				// Lucky crits use their effective crit chance without an extra roll-down penalty.
				// Bifurcated crits roll twice per roll-down; only both rolls failing advances the penalty.
				critChance := output["CritChance"] / 100
				nonCritChance := 1 - critChance

				// Each re-roll stacks the less Critical Damage Bonus additively, until no bonus is left
				critBonusMultiplier := 0.0
				for rerolls := 0; rerolls <= 99; rerolls++ {
					bonus := 1 + float64(float64(poe2.InevitableCritDamageBonusPerReroll)/100*float64(rerolls))
					if bonus <= 0 {
						break
					}
					critBonusMultiplier += float64(bonus * math.Pow(nonCritChance, float64(rerolls)) * critChance)
				}
				if skillModList.Flag(cfg, "BifurcateCrit") {
					// The terminating stage can crit twice, so scale its one-or-more-crit bonus
					// by the expected number of crits on that stage.
					critBonusMultiplier = critBonusMultiplier * 2 * output["PreBifurcateCritChance"] / output["CritChance"]
					output["CritBifurcates"] = math.Pow(output["PreBifurcateCritChance"], 2) / output["CritChance"]
				}

				// This gets rounded when used in damage logic, so round it ahead of time to make the breakdown accurate (and less ugly)
				lessCritBonus := round((1-critBonusMultiplier)*-100.0, 0)
				skillModList.NewMod("CritMultiplier", mod.TypeMore, lessCritBonus, "Tree:55135")

				// For the sake of any logic that depends on it, every hit is considered a crit
				output["CritChance"] = 100
			}
			//pob2:block:src/Modules/CalcOffence.lua:4087-4131
			if breakdown := pass.breakdown; breakdown != nil && output["CritChance"] != baseCrit {
				baseCritFromMainHandStr := ""
				if baseCritFromMainHand {
					baseCritFromMainHandStr = " from main weapon"
				} else if baseCritFromParentMainHand {
					baseCritFromMainHandStr = " from parent main weapon"
				}
				var lines []string
				if base != 0 {
					lines = append(lines, sFormat("(%g + %g) ^8(base%s)", baseCrit, base, baseCritFromMainHandStr))
				} else {
					lines = append(lines, sFormat("%g ^8(base%s)", baseCrit+base, baseCritFromMainHandStr))
				}
				if inc != 0 {
					lines = append(lines, sFormat("x %.2f", 1+inc/100)+" ^8(increased/reduced)")
				}
				if more != 1 {
					lines = append(lines, sFormat("x %.2f", more)+" ^8(more/less)")
				}
				if enemyCritChance != 0 {
					lines = append(lines, sFormat("+ %g ^8(Critical Weakness)", enemyCritChance))
				}
				lines = append(lines, sFormat("= %.2f%% ^8(crit chance)", output["PreEffectiveCritChance"]))
				if preCapCritChance > 100 {
					overCap := preCapCritChance - 100
					lines = append(lines, sFormat("Crit is overcapped by %.2f%% (%d%% increased Critical Hit Chance)", overCap, overCap/more/(baseCrit+base)*100))
				}
				breakdown.set("PreEffectiveCritChance", append([]string(nil), lines...)...)
				if env.ModeEffective && output["AccuracyHitChance"] < 100 {
					lines = append(lines, "", "Crit confirmation roll:", sFormat("%.2f%%", preHitCheckCritChance),
						sFormat("x %.2f ^8(chance to hit)", output["AccuracyHitChance"]/100), sFormat("= %.2f%%", preLuckyCritChance))
				}
				if env.ModeEffective && skillModList.Flag(cfg, "CritChanceLucky") {
					lines = append(lines, "Crit Chance is Lucky:", sFormat("1 - (1 - %.4f) x (1 - %.4f)", preLuckyCritChance/100, preLuckyCritChance/100),
						sFormat("= %.2f%%", preBifurcateCritChance))
				}
				if env.ModeEffective && skillModList.Flag(cfg, "BifurcateCrit") {
					lines = append(lines, "Critical Strike Bifurcates:", sFormat("1 - (1 - %.4f) x (1 - %.4f)", preBifurcateCritChance/100, preBifurcateCritChance/100),
						sFormat("= %.2f%%", preInevitableCritChance))
				}
				if inevitableCrits {
					lines = append(lines, "Inevitable Critical Hits:", "= 100% ^8(override)")
				}
				breakdown.set("CritChance", lines...)
			}
		}
	}
	if _, ok := output["CritEffect"]; !ok {
		if skillModList.Flag(cfg, "NoCritMultiplier") {
			output["CritMultiplier"] = 1
		} else {
			extraDamage := skillModList.Sum(mod.TypeBase, cfg, "CritMultiplier") / 100
			extraDamageInc := 1 + skillModList.Sum(mod.TypeIncrease, cfg, "CritMultiplier")/100
			extraDamageMore := skillModList.More(cfg, "CritMultiplier")
			extraDamage = extraDamage * extraDamageInc * extraDamageMore
			if multiOverride := skillModList.Override(skillCfg, "CritMultiplier"); multiOverride != nil {
				extraDamage = multiOverride.Float() / 100
			}

			output["PreEffectiveCritMultiplier"] = 1 + extraDamage
			// if crit bifurcates are enabled, roll for crit twice and add multiplier for each
			if env.ModeEffective && skillModList.Flag(cfg, "BifurcateCrit") && !inevitableCrits {
				// get crit chance and calculate odds of critting twice
				critChancePercentage := output["PreBifurcateCritChance"]
				bifurcateMultiChance := math.Pow(critChancePercentage, 2) / 100
				effectiveCritChance := output["CritChance"]
				conditionalBifurcateChance := 0.0
				if effectiveCritChance > 0 {
					conditionalBifurcateChance = bifurcateMultiChance / effectiveCritChance
				}
				output["CritBifurcates"] = 1 + conditionalBifurcateChance
				damageBonus := extraDamage
				bifurcatedBonus := float64(conditionalBifurcateChance * extraDamage)
				//pob2:block:src/Modules/CalcOffence.lua:4158-4166
				if breakdown := pass.breakdown; breakdown != nil {
					breakdown.set("CritBifurcates",
						sFormat("%.2f%% ^8(pre-bifurcate crit chance)", critChancePercentage),
						sFormat("x %.2f%%", critChancePercentage),
						sFormat("= %.2f%% ^8(chance both crit rolls succeed)", bifurcateMultiChance),
						sFormat("/ %.2f%% ^8(chance at least one crit roll succeeds)", effectiveCritChance),
						sFormat("= %.2f ^8(crit Bifurcates effect)", 1+conditionalBifurcateChance))
				}
				extraDamage = damageBonus + bifurcatedBonus
				skillModList.NewMod("CritMultiplier", mod.TypeMore, floorDec(conditionalBifurcateChance*100, 2), "Bifurcated Crit Damage Bonus")
			}

			if env.ModeEffective {
				enemyInc := 1 + enemyDB.Sum(mod.TypeIncrease, nil, "SelfCritMultiplier")/100
				extraDamage += enemyDB.Sum(mod.TypeBase, nil, "SelfCritMultiplier") / 100
				extraDamage = round(extraDamage*enemyInc, 2)
				//pob2:block:src/Modules/CalcOffence.lua:4175-4181
				if breakdown := pass.breakdown; breakdown != nil && enemyInc != 1 {
					breakdown.set("CritMultiplier",
						sFormat("%d%% ^8(additional extra damage)", (enemyDB.Sum(mod.TypeBase, nil, "SelfCritMultiplier")+skillModList.Sum(mod.TypeBase, cfg, "CritMultiplier"))/100),
						sFormat("x %.2f ^8(increased/reduced extra crit damage taken by enemy)", enemyInc),
						sFormat("= %d%% ^8(extra crit damage)", extraDamage*100))
				}
			}
			output["CritMultiplier"] = 1 + math.Max(0, extraDamage)
		}
		critChancePercentage := output["CritChance"] / 100
		output["CritEffect"] = 1 - critChancePercentage + float64(critChancePercentage*output["CritMultiplier"])
		output["BonusCritDotMultiplier"] = (skillModList.Sum(mod.TypeBase, cfg, "CritMultiplier") - 50) * skillModList.Sum(mod.TypeBase, cfg, "CritMultiplierAppliesToDegen") / 10000
		//pob2:block:src/Modules/CalcOffence.lua:4188-4194
		if breakdown := pass.breakdown; breakdown != nil && output["CritEffect"] != 1 {
			breakdown.set("CritEffect",
				sFormat("(1 - %.4f) ^8(portion of damage from non-crits)", critChancePercentage),
				sFormat("+ [ (%.4f x %g) ^8(portion of damage from crits)", critChancePercentage, output["CritMultiplier"]),
				sFormat("= %.3f", output["CritEffect"]))
		}
	}
}

// offenceDamagePass calculates damage (exerts, crits, ruthless, DPS, etc) for one pass.
//
//pob2:block:src/Modules/CalcOffence.lua:3581-4960
func (h *offenceHit) offenceDamagePass(pass *offencePass, quantityMultiplier float64) {
	env, actor, activeSkill, state, skillFlags := h.env, h.actor, h.activeSkill, h.state, h.skillFlags
	globalOutput := actor.Output
	enemyDB := actor.Enemy.ModDB
	skillModList, skillCfg, skillData := activeSkill.SkillModList, activeSkill.SkillCfg, activeSkill.SkillData
	source, output, cfg, breakdown := pass.source, pass.output, pass.cfg, pass.breakdown

	h.offenceWarcryExerts(cfg)
	h.offenceAncestralBoosts(pass)

	// Calculate maximum sustainable fuses and explosion rate for Explosive Arrow
	// Explosive Arrow's explosiveArrowFunc (CalcOffence.lua 3958-3960) is not ported.

	h.offenceCrit(pass)

	//pob2:block:src/Modules/CalcOffence.lua:4197-4220
	output["ScaledDamageEffect"] = 1

	// Calculate chance and multiplier for dealing triple damage on Normal and Crit
	output["TripleDamageChanceOnCrit"] = math.Min(skillModList.Sum(mod.TypeBase, cfg, "TripleDamageChanceOnCrit"), 100)
	// `Sum(...) or 0 + ...` is `Sum(...) or (0 + ...)`, and Sum is never nil.
	output["TripleDamageChance"] = math.Min(skillModList.Sum(mod.TypeBase, cfg, "TripleDamageChance"), 100)
	output["TripleDamageEffect"] = 2 * output["TripleDamageChance"] / 100

	// Calculate chance and multiplier for dealing double damage on Normal and Crit
	output["DoubleDamageChanceOnCrit"] = math.Min(skillModList.Sum(mod.TypeBase, cfg, "DoubleDamageChanceOnCrit"), 100)
	selfDouble := 0.0
	if env.ModeEffective {
		selfDouble = enemyDB.Sum(mod.TypeBase, cfg, "SelfDoubleDamageChance")
	}
	output["DoubleDamageChance"] = math.Min(skillModList.Sum(mod.TypeBase, cfg, "DoubleDamageChance")+selfDouble+(output["DoubleDamageChanceOnCrit"]*output["CritChance"]/100), 100)
	if intimidating, ok := globalOutput["IntimidatingUpTimeRatio"]; ok && activeSkill.SkillModList.Flag(nil, "Condition:WarcryMaxHit") {
		output["DoubleDamageChance"] = 100
	} else if ok {
		output["DoubleDamageChance"] = math.Min(output["DoubleDamageChance"]+intimidating, 100)
	}
	// Triple Damage overrides Double Damage. If you have both, it's the same as just having Triple
	// We need to subtract the probability of both happening in favor of Triple Damage
	if output["TripleDamageChance"] > 0 {
		output["DoubleDamageChance"] = math.Max(output["DoubleDamageChance"]-output["TripleDamageChance"]*output["DoubleDamageChance"]/100, 0)
	}
	output["DoubleDamageEffect"] = output["DoubleDamageChance"] / 100
	output["ScaledDamageEffect"] *= 1 + output["DoubleDamageEffect"] + output["TripleDamageEffect"]

	dpsMultiplier, ok := sdNum(skillData, "dpsMultiplier")
	if !ok {
		dpsMultiplier = 1
	}
	output["DpsMultiplier"] = dpsMultiplier * calcLibMod(skillModList, skillCfg, "DPS")
	// Triggered skills that keep hitting for their duration overlap instead of replacing each other
	triggerRate, hasTriggerRate := sdNum(skillData, "triggerRate")
	if duration, hasDuration := globalOutput["Duration"]; truthy(skillData["triggerOverlapsDuration"]) && hasTriggerRate && hasDuration {
		globalOutput["TriggerOverlaps"] = triggerRate * duration
		output["DpsMultiplier"] *= globalOutput["TriggerOverlaps"]
		//pob2:block:src/Modules/CalcOffence.lua:4225-4231
		if globalBreakdown := h.actor.Breakdown; globalBreakdown != nil {
			globalBreakdown.set("TriggerOverlaps",
				sFormat("%.2f ^8(trigger rate)", triggerRate),
				sFormat("x %.2fs ^8(duration)", duration),
				sFormat("= %.2f ^8(average active at once)", globalOutput["TriggerOverlaps"]))
		}
	}

	hitSpeed, ok := globalOutput["HitSpeed"]
	if !ok {
		hitSpeed = globalOutput["Speed"]
	}
	hitRate := output["HitChance"] / 100 * hitSpeed * output["DpsMultiplier"]

	//pob2:block:src/Modules/CalcOffence.lua:4236-4270
	enemyRarity := "Normal"
	if enemyDB.Flag(nil, "Condition:Unique") {
		enemyRarity = "Unique"
	} else if enemyDB.Flag(nil, "Condition:RareOrUnique") {
		enemyRarity = "Rare"
	}
	// Calculate culling DPS
	criticalCull := 0.0
	if o := skillModList.Override(cfg, "CriticalCullPercent"); o != nil {
		criticalCull = o.Float()
	} else if skillModList.Flag(cfg, "CritCanCull") {
		criticalCull = gameConstant("CullingStrike" + enemyRarity + "Threshold")
	}
	if criticalCull > 0 {
		criticalCull = math.Min(criticalCull, criticalCull*(1-math.Pow(1-output["CritChance"]/100, hitRate)))
	}
	regularCull := 0.0
	if o := skillModList.Override(cfg, "CullPercent"); o != nil {
		regularCull = o.Float()
	} else if skillModList.Flag(cfg, "CanCull") {
		regularCull = gameConstant("CullingStrike" + enemyRarity + "Threshold")
	}
	incCullPercent := 1 + skillModList.Sum(mod.TypeIncrease, cfg, "CullPercent")/100
	maxCullPercent := 0.0
	if !skillFlags["fakeHit"] {
		maxCullPercent = math.Max(criticalCull, regularCull) * incCullPercent
	}
	globalOutput["CullPercent"] = maxCullPercent
	globalOutput["CullMultiplier"] = 100 / (100 - globalOutput["CullPercent"])
	if globalBreakdown := h.actor.Breakdown; globalBreakdown != nil && maxCullPercent > 0 {
		var lines []string
		if o := skillModList.Override(cfg, "CullPercent"); o != nil && o.Float() > 0 {
			lines = append(lines, sFormat("%d%% ^8(cull override)", regularCull))
		} else {
			lines = append(lines, sFormat("%d%% ^8(cull against %s enemy)", regularCull, strings.ToLower(enemyRarity)))
		}
		if criticalCull > 0 {
			if o := skillModList.Override(cfg, "CriticalCullPercent"); o != nil && o.Float() > 0 {
				lines = append(lines, sFormat("%d%% ^8(critical cull override)", criticalCull))
			} else {
				lines = append(lines, sFormat("%d ^8(critical cull against %s enemy)", criticalCull, enemyRarity))
			}
		}
		globalBreakdown.set("CullingStrike", append(lines,
			sFormat("x %.2f ^8(increased cull threshold)", incCullPercent),
			sFormat("= %.2f%%", maxCullPercent))...)
	}

	//Calculate reservation DPS
	globalOutput["ReservationDpsMultiplier"] = 100 / (100 - enemyDB.Sum(mod.TypeBase, nil, "LifeReservationPercent"))

	//pob2:block:src/Modules/CalcOffence.lua:4272-4295
	for _, damageType := range dmgTypeList {
		state.gainTable[damageType] = map[string]float64{}
		for _, toType := range dmgTypeList {
			globalNames := []string{"DamageAs" + toType, "DamageGainAs" + toType, damageType + "DamageAs" + toType, damageType + "DamageGainAs" + toType}
			skillNames := []string{"SkillDamageGainAs" + toType, "Skill" + damageType + "DamageGainAs" + toType}
			if isElemental[damageType] {
				globalNames = append(globalNames, "ElementalDamageAs"+toType, "ElementalDamageGainAs"+toType)
				skillNames = append(skillNames, "SkillElementalDamageGainAs"+toType)
			}
			if damageType != "Chaos" {
				globalNames = append(globalNames, "NonChaosDamageAs"+toType, "NonChaosDamageGainAs"+toType)
				skillNames = append(skillNames, "SkillNonChaosDamageGainAs"+toType)
			}
			globalGain := math.Max(skillModList.Sum(mod.TypeBase, skillCfg, globalNames...), 0)
			skillGain := math.Max(skillModList.Sum(mod.TypeBase, skillCfg, skillNames...), 0)
			if skillModList.Flag(skillCfg, "DamageGainIsOnlyCold") && toType != "Cold" {
				state.gainTable[damageType]["Cold"] += (globalGain + skillGain) / 100
			} else {
				state.gainTable[damageType][toType] += (globalGain + skillGain) / 100
			}
		}
	}

	// Calculate base hit damage
	//pob2:block:src/Modules/CalcOffence.lua:4297-4328
	baseMultiplier, ok := activeSkill.ActiveEffect.GrantedEffectLevel.Extra["baseMultiplier"]
	if !ok {
		if baseMultiplier, ok = sdNum(skillData, "baseMultiplier"); !ok {
			baseMultiplier = 1
		}
	}
	for _, damageType := range dmgTypeList {
		damageTypeMin := damageType + "Min"
		damageTypeMax := damageType + "Max"
		addedMin := skillModList.Sum(mod.TypeBase, cfg, damageTypeMin) + enemyDB.Sum(mod.TypeBase, cfg, "Self"+damageTypeMin)
		addedMax := skillModList.Sum(mod.TypeBase, cfg, damageTypeMax) + enemyDB.Sum(mod.TypeBase, cfg, "Self"+damageTypeMax)
		addedMult := calcLibMod(skillModList, cfg, "Added"+damageType+"Damage", "AddedDamage")
		baseMin := (source.num(damageTypeMin) + source.num(damageType+"BonusMin") + float64(addedMin*addedMult)) * baseMultiplier
		baseMax := (source.num(damageTypeMax) + source.num(damageType+"BonusMax") + float64(addedMax*addedMult)) * baseMultiplier
		output[damageTypeMin+"Base"] = baseMin
		output[damageTypeMax+"Base"] = baseMax
		if breakdown != nil {
			breakdown.set(damageType)
			if baseMin != 0 || baseMax != 0 {
				breakdown.insert(damageType, "Base damage:")
				plus := ""
				if source.num(damageTypeMin) != 0 || source.num(damageTypeMax) != 0 {
					from := "skill"
					if source.typ != "" {
						from = "weapon"
					}
					breakdown.insert(damageType, sFormat("%d to %d ^8(damage from %s)", source.num(damageTypeMin), source.num(damageTypeMax), from))
				}
				if addedMin != 0 || addedMax != 0 {
					breakdown.insert(damageType, sFormat("%s%d to %d ^8(added damage)", plus, addedMin, addedMax))
					if addedMult != 1 {
						breakdown.insert(damageType, sFormat("x %.2f ^8(added damage multiplier)", addedMult))
					}
				}
				if baseMultiplier != 1 {
					breakdown.insert(damageType, sFormat("x %.2f ^8(base damage multiplier)", baseMultiplier))
				}
			}
		}
	}

	//pob2:block:src/Modules/CalcOffence.lua:4330-4360
	for _, damageType := range dmgTypeList {
		convMult := state.conversionTable[damageType].mult
		convertedMin, convertedMax := calcConvertedDamage(state, output, damageType)
		gainedMin, gainedMax := calcGainedDamage(state, output, damageType)
		baseMin := output[damageType+"MinBase"]
		baseMax := output[damageType+"MaxBase"]
		summedMin := float64(baseMin*convMult) + convertedMin + gainedMin
		summedMax := float64(baseMax*convMult) + convertedMax + gainedMax
		output[damageType+"SummedMinBase"] = summedMin
		output[damageType+"SummedMaxBase"] = summedMax
		if breakdown != nil {
			if baseMin != 0 || baseMax != 0 {
				if convMult != 1 {
					breakdown.insert(damageType, sFormat("x %g ^8(%g%% converted to other damage types)", convMult, (1-convMult)*100))
				}
			} else { // this means base damage header wasn't applied in the previous section
				breakdown.insert(damageType, "Base damage:")
			}
			if convertedMin != 0 || convertedMax != 0 {
				breakdown.insert(damageType, sFormat("+ %d to %d ^8(damage converted from other damage types)", round(convertedMin), round(convertedMax)))
			}
			if gainedMin != 0 || gainedMax != 0 {
				breakdown.insert(damageType, sFormat("+ %d to %d ^8(damage gained from other damage types)", round(gainedMin), round(gainedMax)))
			}
			breakdown.insert(damageType, sFormat("= %.1f to %.1f", summedMin, summedMax))
		}
		output[damageType+"StoredCombinedAvg"] = 0
	}

	// Calculate hit damage for each damage type
	//pob2:block:src/Modules/CalcOffence.lua:4362-4592
	totalHitMin, totalHitMax, totalHitAvg := 0.0, 0.0, 0.0
	totalCritMin, totalCritMax, totalCritAvg := 0.0, 0.0, 0.0

	for critPass := 1; critPass <= 2; critPass++ {
		// Pass 1 is critical strike damage, pass 2 is non-critical strike
		cfg.SkillCond["CriticalStrike"] = critPass == 1

		for _, damageType := range dmgTypeList {
			damageTypeHitMin, damageTypeHitMax, damageTypeHitAvg := 0.0, 0.0, 0.0
			if skillFlags["hit"] && state.canDeal[damageType] {
				var typeBreakdown *BreakdownEntry
				if critPass == 2 && breakdown != nil {
					typeBreakdown = breakdown.Entries[damageType]
				}
				damageTypeHitMin, damageTypeHitMax = calcDamage(activeSkill, output, cfg, typeBreakdown, damageType, 0)
				if critPass == 2 && breakdown != nil {
					breakdown.insert(damageType, "Hit damage:", sFormat("%d to %d ^8(total damage)", damageTypeHitMin, damageTypeHitMax))
					if output["DoubleDamageEffect"] != 0 {
						if output["TripleDamageEffect"] != 0 {
							breakdown.insert(damageType, sFormat("x %.2f ^8(1 + %.2f + %.2f multiplier from %.1f%% chance to deal double damage and %d%% chance to deal triple damage)", 1+output["DoubleDamageEffect"]+output["TripleDamageEffect"], output["DoubleDamageEffect"], output["TripleDamageEffect"], output["DoubleDamageChance"], output["TripleDamageChance"]))
						} else {
							breakdown.insert(damageType, sFormat("x %.2f ^8(multiplier from %d%% chance to deal double damage)", 1+output["DoubleDamageEffect"], output["DoubleDamageChance"]))
						}
					} else if output["TripleDamageEffect"] != 0 {
						breakdown.insert(damageType, sFormat("x %.2f ^8(multiplier from %d%% chance to deal triple damage)", 1+output["TripleDamageEffect"], output["TripleDamageChance"]))
					}
					if output["FistOfWarDamageEffect"] != 1 {
						breakdown.insert(damageType, sFormat("x %.2f ^8(fist of war effect modifier)", output["FistOfWarDamageEffect"]))
					}
					if output["AncestralCallDamageEffect"] != 1 {
						breakdown.insert(damageType, sFormat("x %.2f ^8(ancestral call effect modifier)", output["AncestralCallDamageEffect"]))
					}
					if output["AncestralEmpowermentDamageEffect"] != 1 {
						breakdown.insert(damageType, sFormat("x %.2f ^8(ancestral empowerment effect modifier)", output["AncestralEmpowermentDamageEffect"]))
					}
					if output["AncestralEmpowermentCombinedDamageEffect"] != 1 {
						breakdown.insert(damageType, sFormat("x %.2f ^8(ancestral empowerment combined effect modifier)", output["AncestralEmpowermentCombinedDamageEffect"]))
					}
					if globalOutput["OffensiveWarcryEffect"] != 1 && !activeSkill.SkillModList.Flag(nil, "Condition:WarcryMaxHit") {
						breakdown.insert(damageType, sFormat("x %.2f ^8(aggregated warcry exerted effect modifier)", globalOutput["OffensiveWarcryEffect"]))
					}
					if globalOutput["MaxOffensiveWarcryEffect"] != 1 && activeSkill.SkillModList.Flag(nil, "Condition:WarcryMaxHit") {
						breakdown.insert(damageType, sFormat("x %.2f ^8(aggregated max warcry exerted effect modifier)", globalOutput["MaxOffensiveWarcryEffect"]))
					}
				}
				if activeSkill.SkillModList.Flag(nil, "Condition:WarcryMaxHit") {
					output["allMult"] = output["ScaledDamageEffect"] * output["FistOfWarDamageEffect"] * output["AncestralCallDamageEffect"] * output["AncestralEmpowermentDamageEffect"] * output["AncestralEmpowermentCombinedDamageEffect"] * globalOutput["MaxOffensiveWarcryEffect"]
				} else {
					output["allMult"] = output["ScaledDamageEffect"] * output["FistOfWarDamageEffect"] * output["AncestralCallDamageEffect"] * output["AncestralEmpowermentDamageEffect"] * output["AncestralEmpowermentCombinedDamageEffect"] * globalOutput["OffensiveWarcryEffect"]
				}
				allMult := output["allMult"]
				if critPass == 1 {
					// Apply crit multiplier
					allMult *= output["CritMultiplier"]
				}
				damageTypeHitMin *= allMult
				damageTypeHitMax *= allMult
				var damageTypeLuckyChance float64
				if skillModList.Flag(skillCfg, "LuckyHits") ||
					(critPass == 2 && damageType == "Lightning" && skillModList.Flag(skillCfg, "LightningNoCritLucky")) ||
					(critPass == 1 && skillModList.Flag(skillCfg, "CritLucky")) ||
					((damageType == "Lightning" || damageType == "Cold" || damageType == "Fire") && skillModList.Flag(skillCfg, "ElementalLuckHits")) {
					damageTypeLuckyChance = 1
				} else {
					damageTypeLuckyChance = math.Min(skillModList.Sum(mod.TypeBase, skillCfg, damageType+"LuckyHitsChance", "LuckyHitsChance"), 100) / 100
				}
				damageTypeHitAvgNotLucky := damageTypeHitMin/2 + damageTypeHitMax/2
				damageTypeHitAvgLucky := damageTypeHitMin/3 + 2*float64(damageTypeHitMax)/3
				damageTypeHitAvg = float64(damageTypeHitAvgNotLucky*(1-damageTypeLuckyChance)) + float64(damageTypeHitAvgLucky*damageTypeLuckyChance)

				// Store pre-resist/armour/penetration hit damage for ailment calculations
				if critPass == 1 {
					output[damageType+"StoredCombinedAvg"] += float64(damageTypeHitAvg * (output["CritChance"] / 100))
					output[damageType+"StoredCritAvg"] = damageTypeHitAvg
					output[damageType+"StoredCritMin"] = damageTypeHitMin
					output[damageType+"StoredCritMax"] = damageTypeHitMax
				} else {
					output[damageType+"StoredCombinedAvg"] += float64(damageTypeHitAvg * (1 - output["CritChance"]/100))
					output[damageType+"StoredHitAvg"] = damageTypeHitAvg
					output[damageType+"StoredHitMin"] = damageTypeHitMin
					output[damageType+"StoredHitMax"] = damageTypeHitMax
				}

				if (damageTypeHitMin != 0 || damageTypeHitMax != 0) && env.ModeEffective {
					e := h.hitEffMult(cfg, damageType, damageTypeHitAvg)
					effMult := e.effMult
					damageTypeHitMin *= effMult
					damageTypeHitMax *= effMult
					damageTypeHitAvg *= effMult
					output[damageType+"EffMult"] = effMult
					//pob2:block:src/Modules/CalcOffence.lua:4554-4561
					breakdownResist := e.normalHitResist
					if e.invertChance > 0 {
						breakdownResist = e.resist
					}
					if critPass == 2 && breakdown != nil && (effMult != 1 || e.sourceRes != damageType || e.invertChance > 0) && e.cannotElePenIgnore {
						breakdown.insert(damageType, sFormat("x %.3f ^8(effective DPS modifier)", effMult))
						breakdown.set(damageType+"EffMult", breakdown.effMult(damageType, breakdownResist, 0, e.takenInc, effMult, e.takenMore, e.sourceRes, e.usesResistance, e.invertChance, e.minPen, e.effectiveResist, e.normalHitResist, e.invertedRes)...)
					} else if critPass == 2 && breakdown != nil && (effMult != 1 || (e.resist-e.pen) < e.minPen || e.sourceRes != damageType || e.invertChance > 0) {
						breakdown.insert(damageType, sFormat("x %.3f ^8(effective DPS modifier)", effMult))
						breakdown.set(damageType+"EffMult", breakdown.effMult(damageType, breakdownResist, e.pen, e.takenInc, effMult, e.takenMore, e.sourceRes, e.usesResistance, e.invertChance, e.minPen, e.effectiveResist, e.normalHitResist, e.invertedRes)...)
					}
				}
				if critPass == 2 && breakdown != nil {
					breakdown.insert(damageType, sFormat("= %d to %d", damageTypeHitMin, damageTypeHitMax))
				}
			} else if breakdown != nil {
				breakdown.set(damageType, "You can't deal "+damageType+" damage")
			}
			if critPass == 1 {
				output[damageType+"CritMin"] = damageTypeHitMin
				output[damageType+"CritMax"] = damageTypeHitMax
				output[damageType+"CritAverage"] = damageTypeHitAvg
				totalCritAvg += damageTypeHitAvg
				totalCritMin += damageTypeHitMin
				totalCritMax += damageTypeHitMax
			} else {
				output[damageType+"Min"] = damageTypeHitMin
				output[damageType+"Max"] = damageTypeHitMax
				output[damageType+"HitAverage"] = damageTypeHitAvg
				totalHitAvg += damageTypeHitAvg
				totalHitMin += damageTypeHitMin
				totalHitMax += damageTypeHitMax
			}
		}
	}

	output["TotalMin"] = totalHitMin
	output["TotalMax"] = totalHitMax

	//pob2:block:src/Modules/CalcOffence.lua:4594-4618
	eeIgnore := env.ConfigInput["EEIgnoreHitDamage"]
	if skillModList.Flag(skillCfg, "ElementalEquilibrium") && !(eeIgnore.IsBoolean && eeIgnore.Boolean) && (output["FireHitAverage"]+output["ColdHitAverage"]+output["LightningHitAverage"] > 0) {
		// Update enemy hit-by-damage-type conditions
		moddb.SetCondition(enemyDB.ModStore, "HitByFireDamage", output["FireHitAverage"] > 0)
		moddb.SetCondition(enemyDB.ModStore, "HitByColdDamage", output["ColdHitAverage"] > 0)
		moddb.SetCondition(enemyDB.ModStore, "HitByLightningDamage", output["LightningHitAverage"] > 0)
	}

	highestType := "Physical"

	// For each damage type, calculate percentage of total damage. Also tracks the highest damage type and outputs a Condition:TypeIsHighestDamageType flag for whichever the highest type is
	for _, damageType := range dmgTypeList {
		if output[damageType+"HitAverage"] > 0 {
			skillModList.AddMod(newFlagMod("Condition:"+damageType+"HasDamage", "Config"))
			if output[damageType+"HitAverage"] > output[highestType+"HitAverage"] {
				highestType = damageType
			}
			if breakdown != nil {
				portion := output[damageType+"HitAverage"] / totalHitAvg * 100
				breakdown.insert(damageType, sFormat("Portion of total damage: %d%%", portion))
			}
		}
	}
	if !skillModList.Flag(nil, "IsHighestDamageTypeOVERRIDE") {
		skillModList.AddMod(newFlagMod("Condition:"+highestType+"IsHighestDamageType", "Config"))
	}

	h.offenceHandLeech(pass, hitRate, totalHitAvg, totalCritAvg, totalCritMax)

	// Calculate gain on hit
	if skillFlags["mine"] || skillFlags["trap"] || skillFlags["totem"] || skillFlags["fakeHit"] {
		output["LifeOnHit"] = 0
		output["EnergyShieldOnHit"] = 0
		output["ManaOnHit"] = 0
	} else {
		output["LifeOnHit"] = 0
		if !skillModList.Flag(cfg, "CannotGainLife") && !skillModList.Flag(cfg, "CannotRecoverLifeOutsideLeech") {
			output["LifeOnHit"] = skillModList.Sum(mod.TypeBase, cfg, "LifeOnHit") + enemyDB.Sum(mod.TypeBase, cfg, "SelfLifeOnHit")
		}
		output["EnergyShieldOnHit"] = 0
		if !skillModList.Flag(cfg, "CannotGainEnergyShield") {
			output["EnergyShieldOnHit"] = skillModList.Sum(mod.TypeBase, cfg, "EnergyShieldOnHit") + enemyDB.Sum(mod.TypeBase, cfg, "SelfEnergyShieldOnHit")
		}
		output["ManaOnHit"] = 0
		if !skillModList.Flag(cfg, "CannotGainMana") {
			output["ManaOnHit"] = skillModList.Sum(mod.TypeBase, cfg, "ManaOnHit") + enemyDB.Sum(mod.TypeBase, cfg, "SelfManaOnHit")
		}
	}
	output["LifeOnHitRate"] = output["LifeOnHit"] * hitRate
	output["EnergyShieldOnHitRate"] = output["EnergyShieldOnHit"] * hitRate
	output["ManaOnHitRate"] = output["ManaOnHit"] * hitRate

	// Calculate gain on kill
	if skillFlags["totem"] {
		output["LifeOnKill"] = 0
		output["EnergyShieldOnKill"] = 0
		output["ManaOnKill"] = 0
	} else {
		output["LifeOnKill"] = 0
		if !skillModList.Flag(cfg, "CannotGainLife") && !skillModList.Flag(cfg, "CannotRecoverLifeOutsideLeech") {
			output["LifeOnKill"] = math.Floor(skillModList.Sum(mod.TypeBase, cfg, "LifeOnKill"))
		}
		output["EnergyShieldOnKill"] = 0
		if !skillModList.Flag(cfg, "CannotGainEnergyShield") {
			output["EnergyShieldOnKill"] = math.Floor(skillModList.Sum(mod.TypeBase, cfg, "EnergyShieldOnKill"))
		}
		output["ManaOnKill"] = 0
		if !skillModList.Flag(cfg, "CannotGainMana") {
			output["ManaOnKill"] = math.Floor(skillModList.Sum(mod.TypeBase, cfg, "ManaOnKill"))
		}
	}

	// Enemy Regeneration Rate
	output["EnemyLifeRegen"] = enemyDB.Sum(mod.TypeIncrease, cfg, "LifeRegen")
	output["EnemyManaRegen"] = enemyDB.Sum(mod.TypeIncrease, cfg, "ManaRegen")
	output["EnemyEnergyShieldRegen"] = enemyDB.Sum(mod.TypeIncrease, cfg, "EnergyShieldRegen")

	// Calculate average damage and final DPS
	//pob2:block:src/Modules/CalcOffence.lua:4801-4817
	output["AverageHit"] = float64(totalHitAvg*(1-output["CritChance"]/100)) + totalCritAvg*output["CritChance"]/100
	// Fake hit damage is only used for Ailments
	if skillFlags["fakeHit"] {
		output["AverageHit"] = 0
	}
	if skillFlags["monsterExplode"] {
		output["AverageHitToMonsterLifePercentage"] = output["AverageHit"] / h.monsterLife * 100
		if truthy(skillData["hitChanceIsExplodeChance"]) {
			output["HitChance"] = output["ExplodeChance"]
		}
	}
	output["AverageDamage"] = output["AverageHit"] * output["HitChance"] / 100
	if v, ok := output["AverageBurstHits"]; ok {
		globalOutput["AverageBurstHits"] = v
	} else {
		globalOutput["AverageBurstHits"] = 1
	}
	repeatPenalty := 1.0
	if skillModList.Flag(nil, "HasSeals") && skillModList.Flag(nil, "DamageSeal") && !skillModList.Flag(nil, "NoRepeatBonuses") {
		repeatPenalty = calcLibMod(skillModList, skillCfg, "SealRepeatPenalty")
	}
	globalOutput["AverageBurstDamage"] = output["AverageDamage"] + float64(output["AverageDamage"]*(globalOutput["AverageBurstHits"]-1)*repeatPenalty)
	h.actor.setOutputFlag("ShowBurst", globalOutput["AverageBurstHits"] > 1)
	output["TotalDPS"] = output["AverageDamage"] * hitSpeed * output["DpsMultiplier"] * quantityMultiplier
	//pob2:block:src/Modules/CalcOffence.lua:4818-4839
	if breakdown := pass.breakdown; breakdown != nil {
		if output["CritEffect"] != 1 && !skillFlags["fakeHit"] {
			var lines []string
			if skillModList.Flag(skillCfg, "LuckyHits") {
				lines = append(lines, sFormat("(1/3) x %d + (2/3) x %d = %.1f ^8(average from non-crits)", totalHitMin, totalHitMax, totalHitAvg))
			}
			if skillModList.Flag(skillCfg, "CritLucky") || skillModList.Flag(skillCfg, "LuckyHits") {
				lines = append(lines, sFormat("(1/3) x %d + (2/3) x %d = %.1f ^8(average from crits)", totalCritMin, totalCritMax, totalCritAvg), "")
			}
			breakdown.set("AverageHit", append(lines,
				sFormat("%.1f x (1 - %.4f) ^8(damage from non-crits)", totalHitAvg, output["CritChance"]/100),
				sFormat("+ %.1f x %.4f ^8(damage from crits)", totalCritAvg, output["CritChance"]/100),
				sFormat("= %.1f", output["AverageHit"]),
			)...)
		}
		if output["HitChance"] < 100 {
			breakdown.set("AverageDamage", sFormat("%s:", pass.label), sFormat("%.1f ^8(average hit)", output["AverageHit"]), sFormat("x %.2f ^8(chance to hit)", output["HitChance"]/100), sFormat("= %.1f", output["AverageDamage"]))
		}
	}
	//pob2:block:src/Modules/CalcOffence.lua:4840-4859
	if globalBreakdown := h.actor.Breakdown; globalBreakdown != nil && globalOutput["AverageBurstDamage"] > 0 {
		lines := []string{sFormat("%.1f ^8(average hit)", output["AverageHit"])}
		if output["HitChance"] < 100 {
			lines = append(lines, sFormat("x %.2f ^8(chance to hit)", output["HitChance"]/100))
		}
		if repeatPenalty < 1 {
			lines = append(lines,
				sFormat("x %.2f ^8(number of repeats)", globalOutput["AverageBurstHits"]-1),
				sFormat("x %.2f ^8(repeat penalty)", repeatPenalty),
				sFormat("= %.1f ^8(repeat damage total)", globalOutput["AverageBurstDamage"]-output["AverageDamage"]),
				"",
				sFormat("+ %.1f ^8(first hit)", output["AverageHit"]),
			)
			if output["HitChance"] < 100 {
				lines = append(lines, sFormat("x %.2f ^8(chance to hit)", output["HitChance"]/100))
			}
		} else {
			lines = append(lines, sFormat("x %.2f ^8(number of hits)", globalOutput["AverageBurstHits"]))
		}
		globalBreakdown.set("AverageBurstDamage", append(lines, sFormat("= %.1f ^8(total burst damage)", globalOutput["AverageBurstDamage"]))...)
	}

	h.offencePvp(pass, totalHitMin, totalHitMax, hitSpeed)
}

// List of base resources
//
//pob2:block:src/Modules/CalcOffence.lua:48-50
var baseResourceList = []string{"Life", "Mana", "EnergyShield"}

// leechPassEntry is one damage type's leechable damage and share in a leech pass, for the breakdown.
type leechPassEntry struct {
	leechableMin, leechableMax, shareMin, shareMax float64
	leechPct                                       map[string]float64
}

// leechPassData is leechPassData: per pass tag ("Hit", "Crit"), each damage type's entry.
type leechPassData map[string]map[string]*leechPassEntry

// offenceHandLeech is Leech (per-hand): Calculate % leeched, capped leechable damage, duration, instances, and Stage 1
// base leech.
//
//pob2:block:src/Modules/CalcOffence.lua:4620-4768
func (h *offenceHit) offenceHandLeech(pass *offencePass, hitRate, totalHitAvg, totalCritAvg, totalCritMax float64) {
	state, skillFlags := h.state, h.skillFlags
	enemyDB := h.actor.Enemy.ModDB
	skillModList, skillData := h.activeSkill.SkillModList, h.activeSkill.SkillData
	output, cfg, breakdown := pass.output, pass.cfg, pass.breakdown

	ghostReaver := skillModList.Flag(nil, "GhostReaver")
	var passData leechPassData
	if breakdown != nil {
		passData = leechPassData{"Hit": {}, "Crit": {}}
	}

	// Separate crit/non-crit pass from hit damage: leech needs final totalCritAvg/totalHitAvg for the LeechDmgCap
	// share calculation, while still evaluating crit-conditional leech mods and separate crit/non-crit roll ranges.
	for leechPass := 1; leechPass <= 2; leechPass++ {
		// Pass 1 is critical strike, pass 2 is non-critical strike (leaves cfg.skillCond["CriticalStrike"] = false)
		isCrit := leechPass == 1
		cfg.SkillCond["CriticalStrike"] = isCrit
		noLifeLeech := skillModList.Flag(cfg, "CannotLeechLife") || enemyDB.Flag(nil, "CannotLeechLifeFromSelf") || skillModList.Flag(cfg, "CannotGainLife")
		noEnergyShieldLeech := skillModList.Flag(cfg, "CannotLeechEnergyShield") || enemyDB.Flag(nil, "CannotLeechEnergyShieldFromSelf") || skillModList.Flag(cfg, "CannotGainEnergyShield")
		noManaLeech := skillModList.Flag(cfg, "CannotLeechMana") || enemyDB.Flag(nil, "CannotLeechManaFromSelf") || skillModList.Flag(cfg, "CannotGainMana")

		// NOTE: Need additional tag here because non-crit values for dmg are just `dmgType .. "Min"` but average values are `dmgType .. "HitAverage"`
		minMaxTag, passTag, allDmgActualAvg := "", "Hit", totalHitAvg
		if isCrit {
			minMaxTag, passTag, allDmgActualAvg = "Crit", "Crit", totalCritAvg
		}

		for _, res := range baseResourceList {
			output[res+"LeechAmount"+passTag+"Avg"] = 0
			output[res+"LeechAmount"+passTag+"Min"] = 0
			output[res+"LeechAmount"+passTag+"Max"] = 0
		}

		// NOTE: Leech amount is dependent upon the portion of the leeched dmgType compared to overall damage.
		// That obviously heavily depends on not just the roll of the damage type itself, but also the others.
		// For simplicity's sake, I am assuming all other damage types roll their average, rather than e.g.
		// calculating the chance that one type rolls "max" and all others "min" and everything in between, as the chances for that are not evenly distributed
		for _, dmgType := range dmgTypeList {
			if skillFlags["hit"] && state.canDeal[dmgType] {
				output["LifeLeechFrom"+dmgType] = 0
				output["ManaLeechFrom"+dmgType] = 0
				output["EnergyShieldLeechFrom"+dmgType] = 0

				if skillFlags["totem"] {
					if !noLifeLeech {
						output["LifeLeechFrom"+dmgType] = skillModList.Sum(mod.TypeBase, cfg, "DamageLifeLeechToPlayer")
					}
				} else {
					if !noLifeLeech {
						output["LifeLeechFrom"+dmgType] = getDmgTypeLeechPercent("Life", dmgType, skillModList, cfg, enemyDB)
					}
					if !noManaLeech {
						output["ManaLeechFrom"+dmgType] = getDmgTypeLeechPercent("Mana", dmgType, skillModList, cfg, enemyDB)
					}
					if !noEnergyShieldLeech {
						output["EnergyShieldLeechFrom"+dmgType] = getDmgTypeLeechPercent("EnergyShield", dmgType, skillModList, cfg, enemyDB)
					}
				}

				if ghostReaver && !noLifeLeech {
					output["EnergyShieldLeechFrom"+dmgType] += output["LifeLeechFrom"+dmgType]
					output["LifeLeechFrom"+dmgType] = 0
				}

				dmgTypeAvg := output[dmgType+passTag+"Average"]
				dmgTypeMin := output[dmgType+minMaxTag+"Min"]
				dmgTypeMax := output[dmgType+minMaxTag+"Max"]

				// Skip if there's no damage
				if dmgTypeMax > 0 {
					// Subtract / Add this damage type's variable range only (assume other elements stay same)
					allDmgAssumedMin := allDmgActualAvg - (dmgTypeAvg - dmgTypeMin)
					allDmgAssumedMax := allDmgActualAvg + (dmgTypeMax - dmgTypeAvg)

					// Calculate ratio of total damage
					dmgTypeRatioAvg := dmgTypeAvg / allDmgActualAvg
					dmgTypeRatioMin := 0.0 // protect against div by 0
					if allDmgAssumedMin > 0 {
						dmgTypeRatioMin = dmgTypeMin / allDmgAssumedMin
					}
					dmgTypeRatioMax := dmgTypeMax / allDmgAssumedMax

					// Apply ratio to capped damage (leech damage cap exists as of patch 0.5)
					leechDmgCap := miscConstant("LeechDmgCap")
					leechableAvg := math.Min(leechDmgCap, allDmgActualAvg) * dmgTypeRatioAvg
					leechableMin := math.Min(leechDmgCap, allDmgAssumedMin) * dmgTypeRatioMin
					leechableMax := math.Min(leechDmgCap, allDmgAssumedMax) * dmgTypeRatioMax

					if passData != nil {
						passData[passTag][dmgType] = &leechPassEntry{
							leechableMin: leechableMin,
							leechableMax: leechableMax,
							shareMin:     dmgTypeRatioMin,
							shareMax:     dmgTypeRatioMax,
							leechPct: map[string]float64{
								"Life":         output["LifeLeechFrom"+dmgType],
								"Mana":         output["ManaLeechFrom"+dmgType],
								"EnergyShield": output["EnergyShieldLeechFrom"+dmgType],
							},
						}
					}

					// add resource-specific output values for each pass
					for _, res := range baseResourceList {
						leechPercent := output[res+"LeechFrom"+dmgType] / 100
						if leechPercent > 0 {
							output[res+"LeechAmount"+passTag+"Avg"] += float64(leechableAvg * leechPercent)
							output[res+"LeechAmount"+passTag+"Min"] += float64(leechableMin * leechPercent)
							output[res+"LeechAmount"+passTag+"Max"] += float64(leechableMax * leechPercent)
						}
					}
				}
			}
		}
	}

	critChance := output["CritChance"] / 100
	// For dual-wielding attacks where weapons hit separately (doubleHits or alternating), globalOutput.Speed is total hits/s across both weapons, so each hand contributes half
	handHitRate := hitRate
	if skillFlags["bothWeaponAttack"] && !truthy(skillData["combinesHitsWhenDualWielding"]) {
		handHitRate = hitRate / 2
	}

	// Leech instant proportion, duration, and num instances per resource
	for _, res := range baseResourceList {
		// REVIEW: Crit-dependent instant leech mods are not handled currently, but also don't really exist in-game anymore atm
		output[res+"LeechInstantProportion"] = math.Max(math.Min(skillModList.Sum(mod.TypeBase, cfg, "Instant"+res+"Leech"), 100), 0) / 100

		// faster/slower leech clamped to max 99% slower, to avoid div by 0
		leechRateMod := math.Max(calcLibMod(skillModList, cfg, res+"LeechRate"), 0.01)
		output[res+"LeechDuration"] = miscConstant("LeechBaseDuration") * (1 / leechRateMod)
		output[res+"LeechInstances"] = output[res+"LeechDuration"] * handHitRate // # of simultaneously active leech instances for this hand
		output[res+"LeechAmountAvg"] = float64(critChance*output[res+"LeechAmountCritAvg"]) + float64((1-critChance)*output[res+"LeechAmountHitAvg"])
	}

	// Special case handling for "x leech recovers y"
	if skillModList.Flag(cfg, "ManaLeechRecoversEnergyShield") {
		output["EnergyShieldLeechInstantProportion"] = math.Min(output["EnergyShieldLeechInstantProportion"]+output["ManaLeechInstantProportion"], 1)
	}

	// Base leech range & breakdown per resource (Stage 1 output & breakdown)
	for _, res := range baseResourceList {
		if output[res+"LeechInstantProportion"] >= 1 {
			output[res+"LeechDuration"] = 0
			output[res+"LeechInstances"] = 0
		}
		handEffective, activeInst, critActive, rollData := calcHandEffectiveLeech(output, res, breakdown != nil)
		output[res+"LeechActiveInstances"] = activeInst
		output[res+"LeechCritActiveChance"] = critActive
		if output[res+"LeechInstantProportion"] >= 1 {
			output[res+"LeechBaseEffective"] = output[res+"LeechAmountAvg"]
		} else {
			output[res+"LeechBaseEffective"] = handEffective
		}
		hitMinAmt := output[res+"LeechAmountHitMin"]
		hitMaxAmt := output[res+"LeechAmountHitMax"]
		critMinAmt := output[res+"LeechAmountCritMin"]
		critMaxAmt := output[res+"LeechAmountCritMax"]
		var baseMin, baseMax float64
		switch {
		case critChance >= 1 || (hitMaxAmt <= 0 && critMaxAmt > 0):
			baseMin, baseMax = critMinAmt, critMaxAmt
		case critChance <= 0:
			baseMin, baseMax = hitMinAmt, hitMaxAmt
		default:
			baseMin = math.Min(hitMinAmt, critMinAmt)
			baseMax = math.Max(hitMaxAmt, critMaxAmt)
		}
		output[res+"LeechBaseMin"] = baseMin
		output[res+"LeechBaseMax"] = baseMax

		if breakdown != nil && baseMax > 0 {
			base, crit := breakdown.leechBase(output, res, dmgTypeList, handHitRate, passData, totalCritMax, rollData)
			breakdown.setEntry(res+"LeechBase", base)
			breakdown.setEntry(res+"LeechBaseCrit", crit)
		}
	}
}

// hitEffect is what hitEffMult leaves for the hit's breakdown: the multiplier and breakdown.effMult's inputs.
type hitEffect struct {
	effMult, resist, pen, minPen, takenInc, takenMore           float64
	invertChance, effectiveResist, normalHitResist, invertedRes float64
	sourceRes                                                   string
	usesResistance, cannotElePenIgnore                          bool
}

// hitEffMult applies enemy resistances and damage taken modifiers to one damage type of a hit. The
// party member resistance source is not ported.
//
//pob2:block:src/Modules/CalcOffence.lua:4442-4554
func (h *offenceHit) hitEffMult(cfg *moddb.ListCfg, damageType string, damageTypeHitAvg float64) hitEffect {
	env, actor, activeSkill, skillFlags := h.env, h.actor, h.activeSkill, h.skillFlags
	modDB := actor.ModDB
	enemyDB := actor.Enemy.ModDB
	skillModList := activeSkill.SkillModList

	resist := 0.0
	pen := 0.0
	minPen := 0.0
	sourceRes := damageType
	takenInc := enemyDB.Sum(mod.TypeIncrease, cfg, "DamageTaken", damageType+"DamageTaken")
	takenMore := enemyDB.More(cfg, "DamageTaken", damageType+"DamageTaken")

	if damageType == "Physical" {
		enemyArmourMin := 0.0
		configSource := mod.Source("Config")
		if canBreak, _ := modDB.GetCondition("CanArmourBreakBelowZero", cfg, false); canBreak { // check for possibility to break Armour below zero
			enemyArmourMin = -enemyDB.Sum(mod.TypeBase, &moddb.ListCfg{Source: &configSource}, "Armour")
			// Keep the temporary override on this evaluation's enemy DB.
			if brokenMax, _ := enemyDB.GetCondition("ArmourBrokenBelowZeroMax", nil, false); brokenMax && enemyDB.Override(nil, "Armour") == nil {
				enemyDB.AddMod(newMod("Armour", mod.TypeOverride, enemyArmourMin, "ArmourBreak", mod.Condition("ArmourBrokenBelowZeroMax"), mod.GlobalEffect("Debuff").Name("ArmourBreak")))
			}
		}
		var enemyArmour float64
		if o := enemyDB.Override(nil, "Armour"); o != nil {
			enemyArmour = o.Float()
		} else {
			enemyArmour = math.Max(calcLibVal(enemyDB, "Armour", nil), enemyArmourMin)
		}
		chanceIgnoreEnemyArmour := math.Min(skillModList.Sum(mod.TypeBase, cfg, "ChanceToIgnoreEnemyArmour")/100, 1)
		// check for mods that ignore Armour
		ignoreEnemyArmour := calcLibVal(enemyDB, "IgnoreArmour", nil)
		if skillModList.Flag(cfg, "IgnoreEnemyArmour") {
			ignoreEnemyArmour = enemyArmour
		}
		if enemyArmour > 0 {
			enemyArmour = math.Max(enemyArmour-ignoreEnemyArmour, 0)
		} // subtract ignored value up to zero, if Armour is still positive (to allow future support of negative Armour)
		armourReduction := armourReductionF(enemyArmour, damageTypeHitAvg*skillModList.More(cfg, "CalcArmourAsThoughDealing"))
		chanceToIgnoreEnemyPhysicalDamageReduction := math.Min(skillModList.Sum(mod.TypeBase, cfg, "ChanceToIgnoreEnemyPhysicalDamageReduction"), 100)
		if chanceToIgnoreEnemyPhysicalDamageReduction > 0 && chanceToIgnoreEnemyPhysicalDamageReduction < 100 {
			switch m, _ := configListValue(env, "ChanceToIgnoreEnemyPhysicalDamageReductionMode"); m {
			case "MAX":
				chanceToIgnoreEnemyPhysicalDamageReduction = 100
			case "MIN":
				chanceToIgnoreEnemyPhysicalDamageReduction = 0
			}
		}
		if skillModList.Flag(cfg, "IgnoreEnemyPhysicalDamageReduction") || chanceToIgnoreEnemyPhysicalDamageReduction >= 100 {
			resist = 0
		} else {
			resist = math.Min(math.Max(-miscConstant("NegArmourDmgBonusCap"), enemyDB.Sum(mod.TypeBase, nil, "PhysicalDamageReduction")+skillModList.Sum(mod.TypeBase, cfg, "EnemyPhysicalDamageReduction")+float64(armourReduction*(1-chanceIgnoreEnemyArmour))), miscConstant("EnemyPhysicalDamageReductionCap"))
			if resist > 0 {
				resist *= 1 - (skillModList.Sum(mod.TypeBase, nil, "PartialIgnoreEnemyPhysicalDamageReduction")/100 + chanceToIgnoreEnemyPhysicalDamageReduction/100)
			}
		}
	} else {
		resist = calcResistForType(env, enemyDB, damageType, cfg)
		if ((skillModList.Flag(cfg, "ChaosDamageUsesLowestResistance") || skillModList.Flag(cfg, "ChaosDamageUsesHighestResistance")) && damageType == "Chaos") ||
			(skillModList.Flag(cfg, "ElementalDamageUsesLowestResistance") && isElemental[damageType]) {
			// Default to using the current damage type
			elementUsed := damageType
			if isElemental[damageType] {
				takenInc += enemyDB.Sum(mod.TypeIncrease, cfg, "ElementalDamageTaken")
			}
			// Find the lowest resist of all the elements and use that if it's lower
			for _, eleDamageType := range dmgTypeList {
				if isElemental[eleDamageType] && h.useThisResist(cfg, eleDamageType) && damageType != eleDamageType {
					currentElementResist := calcResistForType(env, enemyDB, eleDamageType, cfg)
					// If it's explicitly lower, then use the resist and update which element we're using to account for penetration
					if skillModList.Flag(cfg, "ChaosDamageUsesHighestResistance") {
						if resist < currentElementResist {
							resist = currentElementResist
							elementUsed = eleDamageType
						}
					} else if resist > currentElementResist {
						resist = currentElementResist
						elementUsed = eleDamageType
					}
				}
			}
			// Update the penetration based on the element used
			if isElemental[elementUsed] {
				pen = skillModList.Sum(mod.TypeBase, cfg, elementUsed+"Penetration", "ElementalPenetration")
				minPen = skillModList.Sum(mod.TypeBase, cfg, elementUsed+"PenetrationMinimum", "ElementalPenetrationMinimum")
			} else if elementUsed == "Chaos" {
				pen = skillModList.Sum(mod.TypeBase, cfg, "ChaosPenetration")
			}
			sourceRes = elementUsed
		} else if isElemental[damageType] {
			pen = skillModList.Sum(mod.TypeBase, cfg, damageType+"Penetration", "ElementalPenetration")
			minPen = skillModList.Sum(mod.TypeBase, cfg, damageType+"PenetrationMinimum", "ElementalPenetrationMinimum")
			takenInc += enemyDB.Sum(mod.TypeIncrease, cfg, "ElementalDamageTaken")
		} else if damageType == "Chaos" {
			pen = skillModList.Sum(mod.TypeBase, cfg, "ChaosPenetration")
		}
	}

	invertChance := 0.0
	if isElemental[damageType] {
		invertChance = math.Max(math.Min(skillModList.Sum(mod.TypeChance, cfg, "HitsInvertEleResChance"), 1), 0)
	}
	//pob2:block:src/Modules/CalcOffence.lua:4524
	if env.ModDB.Flag(nil, "Enemy"+sourceRes+"ResistEqualToYours") {
		sourceRes = "Your " + sourceRes + " Resistance"
	} else if env.partyMembers().modDB.Flag(nil, "Enemy"+sourceRes+"ResistEqualToYours") {
		sourceRes = "Party Member " + sourceRes + " Resistance"
	}
	if skillFlags["projectile"] {
		takenInc += enemyDB.Sum(mod.TypeIncrease, nil, "ProjectileDamageTaken")
	}
	if skillFlags["projectile"] && skillFlags["attack"] {
		takenInc += enemyDB.Sum(mod.TypeIncrease, nil, "ProjectileAttackDamageTaken")
	}
	if skillFlags["trap"] || skillFlags["mine"] {
		takenInc += enemyDB.Sum(mod.TypeIncrease, nil, "TrapMineDamageTaken")
	}
	effMult := (1 + takenInc/100) * takenMore
	useRes := h.useThisResist(cfg, damageType)
	cannotElePenIgnore := isElemental[damageType] && skillModList.Flag(cfg, "CannotElePenIgnore")
	ignoreNonNegativeEleRes := isElemental[damageType] && modDB.Flag(cfg, "IgnoreNonNegativeEleRes")
	effectiveResist := resist
	normalHitResist := calcHitResist(resist, minPen, pen, cannotElePenIgnore, ignoreNonNegativeEleRes)
	invertedHitResist := calcHitResist(-resist, minPen, pen, cannotElePenIgnore, ignoreNonNegativeEleRes)
	usesResistance := cannotElePenIgnore || useRes
	if usesResistance {
		if isElemental[damageType] && invertChance > 0 {
			effectiveResist = float64(normalHitResist*(1-invertChance)) + float64(invertedHitResist*invertChance)
		} else {
			effectiveResist = normalHitResist
		}
		effMult *= 1 - effectiveResist/100
	}
	return hitEffect{
		effMult: effMult, resist: resist, pen: pen, minPen: minPen, takenInc: takenInc, takenMore: takenMore,
		invertChance: invertChance, effectiveResist: effectiveResist, normalHitResist: normalHitResist, invertedRes: invertedHitResist,
		sourceRes: sourceRes, usesResistance: usesResistance, cannotElePenIgnore: cannotElePenIgnore,
	}
}

// offencePvp calculates the PvP values. The breakdowns are not ported.
//
//pob2:block:src/Modules/CalcOffence.lua:4862-4959
func (h *offenceHit) offencePvp(pass *offencePass, totalHitMin, totalHitMax, hitSpeed float64) {
	env, skillFlags := h.env, h.skillFlags
	globalOutput := h.actor.Output
	output, cfg := pass.output, pass.cfg
	skillModList, skillData := h.activeSkill.SkillModList, h.activeSkill.SkillData

	//setup flags
	skillFlags["isPvP"] = false
	skillFlags["notAttackPvP"] = false
	skillFlags["attackPvP"] = false
	skillFlags["weapon1AttackPvP"] = false
	skillFlags["weapon2AttackPvP"] = false
	skillFlags["notAveragePvP"] = false

	pvpScaling := env.ConfigInput["PvpScaling"]
	if !(pvpScaling.IsBoolean && pvpScaling.Boolean) {
		return
	}
	skillFlags["isPvP"] = true
	skillFlags["attackPvP"] = skillFlags["attack"]
	skillFlags["notAttackPvP"] = !skillFlags["attack"]
	skillFlags["weapon1AttackPvP"] = skillFlags["weapon1Attack"]
	skillFlags["weapon2AttackPvP"] = skillFlags["weapon2Attack"]
	skillFlags["notAveragePvP"] = skillFlags["notAverage"]
	pvpTvalue, ok := configInputNumber(env, "multiplierPvpTvalueOverride")
	if ok {
		pvpTvalue /= 1000
	} else {
		if cooldown, ok := sdNum(skillData, "cooldown"); ok {
			pvpTvalue = cooldown
		} else if skillFlags["mine"] {
			t, ok := output["MineLayingTime"]
			if !ok {
				t = 1
			}
			pvpTvalue = t / globalOutput["ActionSpeedMod"]
		} else if skillFlags["trap"] {
			t, ok := output["TrapThrowingTime"]
			if !ok {
				t = 1
			}
			pvpTvalue = t / globalOutput["ActionSpeedMod"]
		} else {
			pvpTvalue = 1 / (hitSpeed / globalOutput["ActionSpeedMod"]) * skillModList.More(cfg, "PvpTvalueMultiplier")
		}
		if pvpTvalue > 2147483647 {
			pvpTvalue = 1
		}
	}
	pvpMultiplier := skillModList.More(cfg, "PvpDamageMultiplier")

	pvpNonElemental1 := miscConstant("PvpNonElemental1")
	pvpNonElemental2 := miscConstant("PvpNonElemental2")
	pvpElemental1 := miscConstant("PvpElemental1")
	pvpElemental2 := miscConstant("PvpElemental2")

	percentageNonElemental := (output["PhysicalHitAverage"] + output["ChaosHitAverage"]) / (totalHitMin + totalHitMax) * 2
	percentageElemental := 1 - percentageNonElemental
	portionNonElemental := float64(math.Pow(output["AverageHit"]/pvpTvalue/pvpNonElemental2, pvpNonElemental1) * pvpTvalue * pvpNonElemental2 * percentageNonElemental)
	portionElemental := float64(math.Pow(output["AverageHit"]/pvpTvalue/pvpElemental2, pvpElemental1) * pvpTvalue * pvpElemental2 * percentageElemental)
	output["PvpAverageHit"] = (portionNonElemental + portionElemental) * pvpMultiplier
	output["PvpAverageDamage"] = output["PvpAverageHit"] * output["HitChance"] / 100
	output["PvpTotalDPS"] = output["PvpAverageDamage"] * hitSpeed * output["DpsMultiplier"]

	// fix for these being nan
	if math.IsNaN(output["PvpAverageHit"]) {
		output["PvpAverageHit"] = 0
	}
	if math.IsNaN(output["PvpAverageDamage"]) {
		output["PvpAverageDamage"] = 0
	}
	if math.IsNaN(output["PvpTotalDPS"]) {
		output["PvpTotalDPS"] = 0
	}
}

// offenceCombineDamage combines crit stats, average damage and DPS.
//
//pob2:block:src/Modules/CalcOffence.lua:4962-5076
func (h *offenceHit) offenceCombineDamage() {
	state, skillFlags := h.state, h.skillFlags
	output := h.actor.Output
	skillData := h.activeSkill.SkillData
	if !state.isAttack {
		return
	}
	combine := func(stat, mode string) {
		state.combineStat(output, h.actor.Breakdown, skillFlags, skillData, stat, mode)
	}
	combine("PreEffectiveCritChance", "AVERAGE")
	combine("CritChance", "CRIT")
	combine("PreEffectiveCritMultiplier", "AVERAGE")
	combine("CritMultiplier", "AVERAGE")
	combine("CritBifurcates", "AVERAGE")
	for _, stat := range []string{"AverageDamage", "PvpAverageDamage", "DpsMultiplier", "TotalDPS", "PvpTotalDPS",
		"LifeOnHit", "LifeOnHitRate", "LifeOnKill", "EnergyShieldOnHit", "EnergyShieldOnHitRate", "EnergyShieldOnKill",
		"ManaOnHit", "ManaOnHitRate", "ManaOnKill"} {
		combine(stat, "DPS")
	}
	for _, damageType := range dmgTypeList {
		combine(damageType+"StoredCombinedAvg", "DPS")
	}
	// Crossbows:
	if h.activeSkill.SkillTypes["CrossbowSkill"] && !h.activeSkill.SkillTypes["Grenade"] {
		// Combine stats related to reload and bolt functionality
		for _, stat := range []string{"FiringRate", "ReloadTime", "EffectiveReloadTime", "ReloadRate", "BoltCount", "EffectiveBoltCount", "TotalFiringTime", "ChanceToNotConsumeAmmo", "ChanceToReloadInstantly"} {
			combine(stat, "AVERAGE")
		}
		//pob2:block:src/Modules/CalcOffence.lua:5000-5016
		if breakdown := h.actor.Breakdown; breakdown != nil {
			if chance, ok := output["ChanceToNotConsumeAmmo"]; ok {
				effective, ok := output["EffectiveBoltCount"]
				if !ok {
					effective = math.Inf(1)
				}
				breakdown.set("EffectiveBoltCount",
					sFormat("%d ^8(bolt count)", output["BoltCount"]),
					sFormat("/ (1 - %.2f) ^8(chance to not consume)", math.Min(chance/100, 1)),
					"\n",
					sFormat("= %.2f ^8(effective bolt count)", effective))
			}
			if chance, ok := output["ChanceToReloadInstantly"]; ok {
				breakdown.set("EffectiveReloadTime",
					sFormat("%.2f ^8(reload time)", output["ReloadTime"]),
					sFormat("* (1 - %.2f) ^8(chance to reload instantly)", math.Min(chance/100, 1)),
					"\n",
					sFormat("= %.2f ^8(effective reload time)", output["EffectiveReloadTime"]))
			}
		}
		// Game data specifies "base skill show average damage instead of dps" for many crossbow skills, where that doesn't make sense for PoB (e.g. Explosive Shot)
		skillData["showAverage"] = false
		skillFlags["showAverage"] = false
		skillFlags["notAverage"] = true
	}
	//pob2:block:src/Modules/CalcOffence.lua:5022-5051
	if breakdown := h.actor.Breakdown; breakdown != nil {
		if skillFlags["bothWeaponAttack"] {
			for _, critStat := range []string{"PreEffectiveCritChance", "CritChance"} {
				combinedBreakdown := []string{"Both weapons:"}
				for _, pass := range state.passList {
					combinedBreakdown = append(combinedBreakdown, pass.label+":")
					if e := pass.breakdown.Entries[critStat]; e != nil {
						combinedBreakdown = append(combinedBreakdown, e.Lines...)
					} else {
						combinedBreakdown = append(combinedBreakdown, sFormat("%.2f%%", pass.output[critStat]))
					}
				}
				combinedBreakdown = append(combinedBreakdown, sFormat("= %.2f%% ^8(average)", output[critStat]))
				breakdown.set(critStat, combinedBreakdown...)
			}
		} else {
			handBreakdown := breakdown.OffHand
			if skillFlags["weapon1Attack"] {
				handBreakdown = breakdown.MainHand
			}
			if handBreakdown != nil {
				breakdown.setEntry("PreEffectiveCritChance", handBreakdown.Entries["PreEffectiveCritChance"])
				breakdown.setEntry("CritChance", handBreakdown.Entries["CritChance"])
			}
		}
		breakdownSource := "OffHand.CritChance"
		if skillFlags["weapon1Attack"] {
			breakdownSource = "MainHand.CritChance"
		}
		for _, critStat := range []string{"PreEffectiveCritChance", "CritChance"} {
			if e := breakdown.Entries[critStat]; e != nil {
				e.BreakdownSource = breakdownSource
			}
		}
	}
	//pob2:block:src/Modules/CalcOffence.lua:5052-5063
	if breakdown := h.actor.Breakdown; breakdown != nil && skillFlags["bothWeaponAttack"] {
		mh, oh := state.mainHand["AverageDamage"], state.offHand["AverageDamage"]
		line := sFormat("(%.1f + %.1f) / 2 ^8(skill alternates weapons)", mh, oh)
		if truthy(skillData["combinesHitsWhenDualWielding"]) {
			line = sFormat("%.1f + %.1f ^8(skill hits with both weapons at once)", mh, oh)
		} else if truthy(skillData["doubleHitsWhenDualWielding"]) {
			line = sFormat("(%.1f + %.1f) / 2 ^8(skill hits once with each weapon)", mh, oh)
		}
		breakdown.set("AverageDamage", "Both weapons:", line, sFormat("= %.1f", output["AverageDamage"]))
	}
}

// calcsDisplayDamage is output.DisplayDamage, which formatNumSep leaves to the page.
//
//pob2:block:src/Modules/CalcOffence.lua:5077-5083
func (h *offenceHit) calcsDisplayDamage() {
	if h.env.Mode != "CALCS" {
		return
	}
	output := h.actor.Output
	if truthy(h.activeSkill.SkillData["showAverage"]) {
		h.actor.setOutputString("DisplayDamage", sFormat("%.1f", output["AverageDamage"])+" average damage")
	} else {
		h.actor.setOutputString("DisplayDamage", sFormat("%.1f", output["TotalDPS"])+" DPS")
	}
}

//pob2:block:src/Modules/CalcOffence.lua:5084-5107
func (h *offenceHit) totalDPSBreakdown() {
	output := h.actor.Output
	breakdown := h.actor.Breakdown
	rate := func(label string) string {
		if v, ok := output["HitSpeed"]; ok {
			return sFormat("x %.2f ^8(hit rate)", v)
		}
		return sFormat("x %.2f ^8("+label+")", output["Speed"])
	}
	var lines []string
	switch {
	case h.state.isAttack:
		lines = []string{sFormat("%.1f ^8(average damage)", output["AverageDamage"]), rate("attack rate")}
	case truthy(h.activeSkill.SkillData["triggered"]):
		lines = []string{sFormat("%.1f ^8(average damage)", output["AverageDamage"]), rate("trigger rate")}
	default:
		lines = []string{sFormat("%.1f ^8(average hit)", output["AverageDamage"]), rate("cast rate")}
	}
	if output["DpsMultiplier"] != 1 {
		lines = append(lines, sFormat("x %g ^8(DPS multiplier for this skill)", output["DpsMultiplier"]))
	}
	if h.state.quantityMultiplier > 1 {
		lines = append(lines, sFormat("x %g ^8(quantity multiplier for this skill)", h.state.quantityMultiplier))
	}
	breakdown.set("TotalDPS", append(lines, sFormat("= %.1f", output["TotalDPS"]))...)
}

// offenceLeechRates is Leech (combined): Combine per-hand leech stats, apply global modifiers, and fill breakdowns.
// Handles dual-wield combination, "LeechAmount" mods, enemy "LeechResistance", recovery rate, and On-Hit totals.
//
//pob2:block:src/Modules/CalcOffence.lua:5129-5309
func (h *offenceHit) offenceLeechRates() {
	state, env := h.state, h.env
	output := h.actor.Output
	globalOutput := output
	skillFlags := h.skillFlags
	skillModList, skillCfg, skillData := h.activeSkill.SkillModList, h.activeSkill.SkillCfg, h.activeSkill.SkillData
	breakdown := h.actor.Breakdown

	if skillFlags["minion"] {
		hitSpeed, ok := output["HitSpeed"]
		if !ok {
			hitSpeed = output["Speed"]
		}
		skillData["summonSpeed"] = output["SummonedMinionsPerCast"] * hitSpeed * output["DpsMultiplier"]
	}

	combineStat := func(stat, mode string) {
		state.combineStat(output, breakdown, skillFlags, skillData, stat, mode)
	}
	dpsMultiplier, ok := output["DpsMultiplier"]
	if !ok {
		dpsMultiplier = 1
	}
	hitRate := output["HitChance"] / 100 * outputDefault(globalOutput, "HitSpeed", globalOutput["Speed"]) * dpsMultiplier

	enemyLeechResistance := poe2.MonsterLeechResistanceTable[env.EnemyLevel-1] / 100
	enemyLeechResMod := math.Max((100-enemyLeechResistance)/100, 0)

	var leechBreakdownData map[string]*leechData
	if breakdown != nil {
		leechBreakdownData = map[string]*leechData{}
	}
	for _, res := range baseResourceList {
		amountMod := math.Max(calcLibMod(skillModList, skillCfg, res+"LeechAmount"), 0)
		recoveryRateMod, ok := output[res+"RecoveryRateMod"]
		if !ok {
			recoveryRateMod = 1
		}

		// Combine attack-specific
		effectiveRaw, activeInstances := 0.0, 0.0
		mhAmount, ohAmount := 0.0, 0.0
		mhInstances, ohInstances := 0.0, 0.0
		combinedHitCapped := false
		alternatingNonOverlap := false

		if state.isAttack {
			combineStat(res+"LeechInstantProportion", "AVERAGE")
			combineStat(res+"LeechAmountAvg", "DPS")
			combineStat(res+"LeechDuration", "OR")
			if skillFlags["bothWeaponAttack"] && output[res+"LeechInstantProportion"] < 1 && output[res+"LeechDuration"] <= 0 {
				output[res+"LeechDuration"] = math.Max(state.mainHand[res+"LeechDuration"], state.offHand[res+"LeechDuration"])
			}

			mhAmount, mhInstances, _, _ = calcHandEffectiveLeech(state.mainHand, res, false)
			ohAmount, ohInstances, _, _ = calcHandEffectiveLeech(state.offHand, res, false)

			if skillFlags["bothWeaponAttack"] {
				switch {
				case truthy(skillData["combinesHitsWhenDualWielding"]):
					// Both weapons combine into a single hit capped at LeechDmgCap
					mhHit := state.mainHand["AverageHit"]
					ohHit := state.offHand["AverageHit"]
					combinedHit := mhHit + ohHit
					leechDmgCap := miscConstant("LeechDmgCap")
					if combinedHit > leechDmgCap && mhHit > 0 && ohHit > 0 {
						mhCapScale := mhHit / math.Min(leechDmgCap, mhHit)
						ohCapScale := ohHit / math.Min(leechDmgCap, ohHit)
						combinedScale := leechDmgCap / combinedHit
						effectiveRaw = (float64(mhAmount*mhCapScale) + float64(ohAmount*ohCapScale)) * combinedScale
						mhAvg := state.mainHand[res+"LeechAmountAvg"]
						ohAvg := state.offHand[res+"LeechAmountAvg"]
						output[res+"LeechAmountAvg"] = (float64(mhAvg*mhCapScale) + float64(ohAvg*ohCapScale)) * combinedScale
						combinedHitCapped = true
					} else {
						effectiveRaw = mhAmount + ohAmount
					}
					activeInstances = math.Max(mhInstances, ohInstances)
				case truthy(skillData["doubleHitsWhenDualWielding"]):
					// Both weapons hit separately on the same attack: strongest instance applies, with pooled roll boost when both hands overlap
					pooledAmount := 0.0
					if mhAmount > 0 && ohAmount > 0 {
						pooledAmount = calcPooledDualWieldLeech(state.mainHand, state.offHand, res, mhInstances, ohInstances)
					}
					effectiveRaw = math.Max(math.Max(mhAmount, ohAmount), pooledAmount)
					activeInstances = math.Max(mhInstances, ohInstances)
				default:
					// Alternating weapons
					activeInstances = mhInstances + ohInstances
					if activeInstances > 0 && activeInstances < 1 {
						// Non-overlapping alternating hits: each hand runs separately during its share of uptime
						effectiveRaw = (float64(mhAmount*mhInstances) + float64(ohAmount*ohInstances)) / activeInstances
						alternatingNonOverlap = true
					} else {
						// Overlapping alternating hits: strongest active instance applies
						effectiveRaw = math.Max(mhAmount, ohAmount)
					}
				}
			} else {
				// Single weapon
				// REVIEW: I believe 1.0 introduces dual wield modes where the mainhand hits twice instead, which is not yet covered here
				if mhAmount >= ohAmount {
					effectiveRaw, activeInstances = mhAmount, mhInstances
				} else {
					effectiveRaw, activeInstances = ohAmount, ohInstances
				}
			}
		} else {
			// Non-attacks
			effectiveRaw, activeInstances, _, _ = calcHandEffectiveLeech(output, res, false)
		}

		duration := output[res+"LeechDuration"]
		instantProp := output[res+"LeechInstantProportion"]
		output[res+"LeechInstances"] = activeInstances

		// Hit-based leech (affected by 40k dmg cap & enemy leech resistance)
		hitAvgScaled := output[res+"LeechAmountAvg"] * amountMod * enemyLeechResMod
		hitInstantPerHit := float64(hitAvgScaled * instantProp)
		hitInstantRate := float64(hitInstantPerHit * hitRate)
		hitOverTimeScaled := effectiveRaw * amountMod * enemyLeechResMod
		hitOverTimeAmount := float64(hitOverTimeScaled * (1 - instantProp))
		hitOverTimeRate := 0.0
		if duration > 0 {
			hitOverTimeRate = float64((hitOverTimeAmount / duration) * recoveryRateMod * math.Min(activeInstances, 1))
		}

		output[res+"LeechAmountInstant"] = hitInstantPerHit
		output[res+"LeechRateInstant"] = hitInstantRate
		output[res+"LeechRateOverTime"] = hitOverTimeRate
		output[res+"LeechAmountTotal"] = hitOverTimeAmount + hitInstantPerHit
		output[res+"LeechRateTotal"] = hitInstantRate + hitOverTimeRate
		output[res+"LeechAmountPerHit"] = hitInstantPerHit + float64(hitAvgScaled*(1-instantProp)*recoveryRateMod)

		if leechBreakdownData != nil {
			leechBreakdownData[res] = &leechData{
				amountMod:             amountMod,
				hitRawAmount:          effectiveRaw,
				avgBasePerHit:         output[res+"LeechAmountAvg"],
				hitOverTimeScaled:     hitOverTimeScaled,
				hitOverTimeAmount:     hitOverTimeAmount,
				hitInstantPerHit:      hitInstantPerHit,
				overTimeInstances:     activeInstances,
				isDualWield:           state.isAttack && skillFlags["bothWeaponAttack"],
				combinesHits:          truthy(skillData["combinesHitsWhenDualWielding"]),
				doubleHits:            truthy(skillData["doubleHitsWhenDualWielding"]),
				combinedHitCapped:     combinedHitCapped,
				alternatingNonOverlap: alternatingNonOverlap,
				mhAmount:              mhAmount,
				ohAmount:              ohAmount,
				mhInstances:           mhInstances,
				ohInstances:           ohInstances,
			}
		}
	}

	// Disable non-instant life leech if necessary
	if skillModList.Flag(nil, "UnaffectedByNonInstantLifeLeech") {
		output["LifeLeechRateOverTime"] = 0
		output["LifeLeechInstances"] = 0
		output["LifeLeechAmountTotal"] = output["LifeLeechAmountInstant"]
		output["LifeLeechRateTotal"] = output["LifeLeechRateInstant"]
		output["LifeLeechAmountPerHit"] = output["LifeLeechAmountInstant"]
	}

	// On full life, Immortal Ambition treats life leech as energy shield leech
	if skillModList.Flag(nil, "ImmortalAmbition") {
		output["EnergyShieldLeechRateTotal"] += output["LifeLeechRateTotal"]
		output["EnergyShieldLeechAmountTotal"] += output["LifeLeechAmountTotal"]
		output["EnergyShieldLeechAmountPerHit"] += output["LifeLeechAmountPerHit"]
		output["LifeLeechRateTotal"] = 0
		output["LifeLeechAmountTotal"] = 0
		output["LifeLeechAmountPerHit"] = 0
	}

	skillFlags["leechLife"] = output["LifeLeechRateTotal"] > 0 || output["LifeLeechAmountPerHit"] > 0
	skillFlags["leechES"] = output["EnergyShieldLeechRateTotal"] > 0 || output["EnergyShieldLeechAmountPerHit"] > 0
	skillFlags["leechMana"] = output["ManaLeechRateTotal"] > 0 || output["ManaLeechAmountPerHit"] > 0

	if truthy(skillData["showAverage"]) {
		output["LifeLeechGainPerHit"] = output["LifeLeechAmountPerHit"] + output["LifeOnHit"]
		output["EnergyShieldLeechGainPerHit"] = output["EnergyShieldLeechAmountPerHit"] + output["EnergyShieldOnHit"]
		output["ManaLeechGainPerHit"] = output["ManaLeechAmountPerHit"] + output["ManaOnHit"]
	} else {
		output["LifeLeechGainRate"] = output["LifeLeechRateTotal"] + output["LifeOnHitRate"]
		output["EnergyShieldLeechGainRate"] = output["EnergyShieldLeechRateTotal"] + output["EnergyShieldOnHitRate"]
		output["ManaLeechGainRate"] = output["ManaLeechRateTotal"] + output["ManaOnHitRate"]
	}
	if breakdown != nil {
		leechFlagMap := map[string]bool{"Life": skillFlags["leechLife"], "EnergyShield": skillFlags["leechES"], "Mana": skillFlags["leechMana"]}
		for _, res := range baseResourceList {
			if leechFlagMap[res] {
				leechData := leechBreakdownData[res]
				rawSpeedMod := calcLibMod(skillModList, skillCfg, res+"LeechRate")
				breakdown.setEntry(res+"LeechDuration", breakdown.leechDuration(res, rawSpeedMod))
				breakdown.setEntry(res+"LeechAmount", breakdown.leechAmount(res, leechData, enemyLeechResistance, env.EnemyLevel))
				breakdown.setEntry(res+"Leech", breakdown.leechRate(res, hitRate, leechData))
			}
			if output[res+"OnHitRate"] > 0 {
				breakdown.set(res+"OnHitRate",
					sFormat("%.1f ^8(gain per hit)", output[res+"OnHit"]),
					sFormat("x %.2f ^8(hits per second)", hitRate),
					sFormat("= %.1f ^8per second", output[res+"OnHitRate"]))
			}
			if leechFlagMap[res] || output[res+"OnHitRate"] > 0 || output[res+"OnHit"] > 0 {
				breakdown.setEntry(res+"LeechGain", breakdown.leechGain(res, hitRate, breakdown.Entries[res+"Leech"]))
			}
		}
	}
}

// offenceHitHalf runs CalcOffence's damage passes, then the ailments, damage over time and the
// combined DPS. hasCosts is output[resource.."HasCost"] from the cost calculation.
func offenceHitHalf(env *Environment, actor *Actor, activeSkill *ActiveSkill, skillFlags map[string]bool, monsterLife float64, hasCosts map[string]bool) *offenceHitState {
	state := &offenceHitState{isAttack: skillFlags["attack"], monsterLife: monsterLife}
	h := &offenceHit{env: env, actor: actor, activeSkill: activeSkill, skillFlags: skillFlags, state: state, monsterLife: monsterLife, calculated: map[string]bool{}}
	offenceConversionTables(state, activeSkill.SkillModList, activeSkill.SkillCfg)
	offencePasses(env, actor, activeSkill, skillFlags, state)
	offenceHitSpeed(env, actor, activeSkill, skillFlags, state)
	offenceCombineSpeed(env, actor, activeSkill, skillFlags, state)
	state.quantityMultiplier = offenceMovementPenalty(actor, activeSkill)
	for _, pass := range state.passList {
		h.offenceDamagePass(pass, state.quantityMultiplier)
	}
	h.offenceCombineDamage()
	h.calcsDisplayDamage()
	if h.actor.Breakdown != nil {
		h.totalDPSBreakdown()
	}
	h.offenceLeechRates()
	h.offenceAilments()
	h.offenceDots()
	h.offenceLinkCosts(hasCosts)
	h.offenceCombinedDPS()
	return state
}
