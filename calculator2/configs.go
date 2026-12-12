package calculator2

import (
	"maps"
	"math"
	"slices"

	"github.com/Vilsol/go-pob/data/poe2"
	"github.com/Vilsol/go-pob/mod"
)

// configVarList is ConfigOptions.lua's varList, in its order: every option with an apply function. The
// quest options are applied by buildConfigModList.
var configVarList = []configVar{
	//pob2:block:src/Modules/ConfigOptions.lua:114-116
	{name: "detonateDeadCorpseLife", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "corpseLife", Value: val.Number}).Source("Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:117-119
	{name: "multiplierCurrentManaPercentage", varType: "count", defaultState: configNumber(100), apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:CurrentManaPercentage", mod.TypeBase, math.Max(math.Min(val.Number, 100), 0), "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:120-132
	{name: "conditionStationary", varType: "count", apply: func(c *configApply, val ConfigValue) {
		v := val.Number
		if val.IsBoolean {
			// Backwards compatibility with older versions that set this condition as a boolean
			v = 0
			if val.Boolean {
				v = 1
			}
		}
		sanitizedValue := math.Max(0, v)
		c.modList.AddMod(newMod("Multiplier:StationarySeconds", mod.TypeBase, sanitizedValue, "Config"))
		if sanitizedValue > 0 {
			c.modList.AddMod(newFlagMod("Condition:Stationary", "Config"))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:133-135
	{name: "conditionMoving", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Moving", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:136-138
	{name: "conditionFullLife", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:FullLife", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:139-141
	{name: "conditionLowLife", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:LowLife", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:142-144
	{name: "conditionFullMana", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:FullMana", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:145-147
	{name: "conditionLowMana", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:LowMana", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:148-150
	{name: "conditionFullEnergyShield", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:FullEnergyShield", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:151-153
	{name: "conditionLowEnergyShield", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:LowEnergyShield", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:154-156
	{name: "conditionHaveEnergyShield", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:HaveEnergyShield", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:157-160
	{name: "multiplierCurrentEnergyShield", varType: "count", defaultPlaceholder: configPlaceholder(100), apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UseCurrentEnergyShield", "Config"))
		c.modList.AddMod(newMod("Multiplier:CurrentEnergyShield", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:161-164
	{name: "conditionLowRunicWard", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:LowRunicWard", "Config"))
		c.modList.AddMod(newFlagMod("Condition:MissingRunicWard", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:165-167
	{name: "conditionMissingRunicWard", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:MissingRunicWard", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:168-172
	{name: "conditionNoRunicWard", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:NoRunicWard", "Config"))
		c.modList.AddMod(newFlagMod("Condition:LowRunicWard", "Config"))
		c.modList.AddMod(newFlagMod("Condition:MissingRunicWard", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:173-175
	{name: "minionsConditionFullLife", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newFlagMod("Condition:FullLife", "Config")}).Source("Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:176-178
	{name: "minionsConditionFullEnergyShield", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newFlagMod("Condition:FullEnergyShield", "Config")}).Source("Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:179-181
	{name: "minionsConditionCreatedRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:MinionsCreatedRecently", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:185-191
	{name: "lifeRegenMode", varType: "list", apply: func(c *configApply, val ConfigValue) {
		if val.String == "AVERAGE" {
			c.modList.AddMod(newFlagMod("Condition:LifeRegenBurstAvg", "Config"))
		} else if val.String == "FULL" {
			c.modList.AddMod(newFlagMod("Condition:LifeRegenBurstFull", "Config"))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:192-198
	{name: "resourceGainMode", varType: "list", defaultState: configString("AVERAGE"), apply: func(c *configApply, val ConfigValue) {
		if val.String == "AVERAGE" {
			c.modList.AddMod(newFlagMod("Condition:AverageResourceGain", "Config"))
		} else if val.String == "MAX" {
			c.modList.AddMod(newFlagMod("Condition:MaxResourceGain", "Config"))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:201-207
	{name: "armourCalculationMode", varType: "list", apply: func(c *configApply, val ConfigValue) {
		if val.String == "MAX" {
			c.modList.AddMod(newFlagMod("Condition:ArmourMax", "Config"))
		} else if val.String == "AVERAGE" {
			c.modList.AddMod(newFlagMod("Condition:ArmourAvg", "Config"))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:208-212
	{name: "warcryMode", varType: "list", apply: func(c *configApply, val ConfigValue) {
		if val.String == "MAX" {
			c.modList.AddMod(newFlagMod("Condition:WarcryMaxHit", "Config"))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:213-215
	{name: "EVBypass", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:EVBypass", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:222-224
	{name: "arcaneCloakUsedRecentlyCheck", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ArcaneCloakUsedRecently", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:226-228
	{name: "arcLightningInfused", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ArcLightningInfused", "Config", mod.Condition("CannotConsumeInfusion").Neg(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:230-232
	{name: "eldritchEmpowermentSacrifice", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:EldritchEmpowermentSacrifice", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:234-236
	{name: "unwillingOfferingPower", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:UnwillingOfferingPower", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:238-240
	{name: "aspectOfTheAvianAviansMight", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:AviansMightActive", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:241-243
	{name: "aspectOfTheAvianAviansFlight", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:AviansFlightActive", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:245-247
	{name: "aspectOfTheCatCatsStealth", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:CatsStealthActive", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:248-250
	{name: "aspectOfTheCatCatsAgility", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:CatsAgilityActive", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:252-254
	{name: "overrideCrabBarriers", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("CrabBarriers", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:256-258
	{name: "aspectOfTheSpiderWebStacks", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("ExtraSkillMod", mod.ExtraSkillMod{Mod: mod.NewFloat("Multiplier:SpiderWebApplyStack", mod.TypeBase, val.Number)}).Source("Config").Tag(mod.SkillName("Aspect of the Spider")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:260-262
	{name: "bannerPlanted", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:BannerPlanted", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:263-265
	{name: "bannerValour", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:ValourStacks", mod.TypeBase, val.Number, "Config", mod.IgnoreCond(), mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:267-269
	{name: "Unbound", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Unbound", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:271-273
	{name: "bladestormInBloodstorm", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:BladestormInBloodstorm", "Config", mod.SkillName("Bladestorm").Transfigured(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:274-276
	{name: "bladestormInSandstorm", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:BladestormInSandstorm", "Config", mod.SkillName("Bladestorm").Transfigured(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:278-280
	{name: "bloodSacramentReservationEHP", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:BloodSacramentReservationEHP", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:282-284
	{name: "ActiveBrands", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:ConfigActiveBrands", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:285-287
	{name: "BrandsAttachedToEnemy", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:ConfigBrandsAttachedToEnemy", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:288-290
	{name: "targetBrandedEnemy", varType: "check", defaultState: configBool(true), apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:TargetingBrandedEnemy", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:291-294
	{name: "BrandsInLastQuarter", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:BrandLastQuarter", "Config"))
		c.modList.AddMod(newFlagMod("Condition:BrandLastHalf", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:295-297
	{name: "BrandsInLastHalf", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:BrandLastHalf", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:299-301
	{name: "carrionGolemNearbyMinion", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:NearbyNonGolemMinion", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:302-304
	{name: "carrionGolemEqualsChaosGolem", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:CarrionEqualChaosGolem", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:305-307
	{name: "chaosGolemEqualsStoneGolem", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ChaosEqualStoneGolem", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:308-310
	{name: "stoneGolemEqualsCarrionGolem", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:StoneEqualCarrionGolem", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:312-314
	{name: "clashCondition", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:EnemyHigherLifePercent", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:316-318
	{name: "ColdSnapBypassCD", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newMod("CooldownRecovery", mod.TypeOverride, 0, "Config", mod.SkillName("Cold Snap").Transfigured(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:320-322
	{name: "ConcPathBypassCD", varType: "check", defaultState: configBool(true), apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newMod("CooldownRecovery", mod.TypeOverride, 0, "Config", mod.SkillName("Consecrated Path of Endurance")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:324-326
	{name: "conditionAilmentConsumed", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:AilmentConsumed", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:328-330
	{name: "conditionIgniteConsumed", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:IgniteConsumed", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:331-333
	{name: "conditionFreezeConsumed", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:FreezeConsumed", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:334-336
	{name: "conditionShockConsumed", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ShockConsumed", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:338-342
	{name: "conditionCorruptingCryStages", varType: "count", defaultPlaceholder: configPlaceholder(10), apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:CorruptingCryStageAfterFirst", mod.TypeBase, val.Number-1, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:344-346
	{name: "overrideCruelty", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Cruelty", mod.TypeOverride, math.Min(val.Number, 40), "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:348-350
	{name: "channellingCycloneCheck", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ChannellingCyclone", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:352-354
	{name: "darkPactSkeletonLife", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "skeletonLife", Value: val.Number}).Source("Config").Tag(mod.SkillName("Dark Pact")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:356-358
	{name: "inDemonForm", varType: "check", defaultState: configBool(true), apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:DemonForm", "Config", mod.StatThreshold("Life", 2)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:359-361
	{name: "demonFormStacks", varType: "count", defaultPlaceholder: configPlaceholder(10), apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:DemonFlameStacks", mod.TypeBase, val.Number, "Config", mod.Condition("DemonForm")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:363-365
	{name: "embraceMadnessActive", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:AffectedByGloriousMadness", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:367-369
	{name: "eyeOfWinterCold", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:EyeOfWinterCold", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:370-372
	{name: "eyeOfWinterFire", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:EyeOfWinterFire", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:373-375
	{name: "eyeOfWinterLightning", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:EyeOfWinterLightning", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:376-384
	{name: "touchedDebuffsCount", varType: "countAllowZero", defaultState: configNumber(10), apply: func(c *configApply, val ConfigValue) {
		v := math.Min(val.Number, 10)
		stacks := func(name string) mod.Source { return mod.Source(luaNum(v) + " " + name + " Stacks") }
		debuff := func() []mod.Tag {
			return []mod.Tag{mod.GlobalEffect("Debuff"), mod.Condition("AffectedByGloriousMadness")}
		}
		c.modList.AddMod(newMod("DamageTaken", mod.TypeIncrease, v*6, stacks("Eroding Touch"), debuff()...))
		c.modList.AddMod(newMod("ActionSpeed", mod.TypeIncrease, -v*6, stacks("Paralysing Touch"), debuff()...))
		c.modList.AddMod(newMod("FlaskChargesGained", mod.TypeIncrease, -v*9, stacks("Diluting Touch"), debuff()...))
		c.modList.AddMod(newMod("FlaskEffect", mod.TypeIncrease, -v*9, stacks("Diluting Touch"), debuff()...))
		c.modList.AddMod(newMod("LifeRecoveryRate", mod.TypeIncrease, -v*9, stacks("Wasting Touch"), debuff()...))
		c.modList.AddMod(newMod("EnergyShieldRecoveryRate", mod.TypeIncrease, -v*9, stacks("Wasting Touch"), debuff()...))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:386-388
	{name: "flameWallAddedDamage", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:FlameWallAddedDamage", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:389-391
	{name: "flameWallInfused", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:FlameWallInfused", "Config", mod.Condition("FlameWallAddedDamage")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:393-395
	{name: "FlickerStrikeBypassCD", varType: "check", defaultState: configBool(true), apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newMod("CooldownRecovery", mod.TypeOverride, 0, "Config", mod.SkillName("Flicker Strike").Transfigured(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:396-414
	{name: "elementalConfluxElement", varType: "list", defaultState: configNumber(1), apply: func(c *configApply, val ConfigValue) {
		coldMultiplier := 0.0
		fireMultiplier := 0.0
		lightningMultiplier := 0.0
		if val.Number == 1 {
			coldMultiplier = 3
			fireMultiplier = 3
			lightningMultiplier = 3
		} else if val.Number == 2 {
			lightningMultiplier = 1
		} else if val.Number == 3 {
			coldMultiplier = 1
		} else if val.Number == 4 {
			fireMultiplier = 1
		}
		c.modList.AddMod(newMod("Multiplier:ElementalConfluxLightningEffect", mod.TypeBase, lightningMultiplier, "Config", mod.GlobalEffect()))
		c.modList.AddMod(newMod("Multiplier:ElementalConfluxColdEffect", mod.TypeBase, coldMultiplier, "Config", mod.GlobalEffect()))
		c.modList.AddMod(newMod("Multiplier:ElementalConfluxFireEffect", mod.TypeBase, fireMultiplier, "Config", mod.GlobalEffect()))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:417-419
	{name: "freshMeatBuffs", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:FreshMeatActive", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:421-423
	{name: "frostShieldStages", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:FrostShieldStage", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:425-427
	{name: "greaterHarbingerOfTimeSlipstream", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:GreaterHarbingerOfTime", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:429-431
	{name: "harbingerOfTimeSlipstream", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:HarbingerOfTime", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:433-435
	{name: "multiplierHexDoom", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:HexDoomStack", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:437-439
	{name: "heraldOfAgonyVirulenceStack", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:VirulenceStack", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:441-443
	{name: "hoaOverkill", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "hoaOverkill", Value: val.Number}).Source("Config").Tag(mod.SkillName("Herald of Ash")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:445-447
	{name: "iceNovaCastOnFrostbolt", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:CastOnFrostbolt", "Config", mod.SkillName("Ice Nova of Frostbolts")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:449-451
	{name: "incisionConsumedRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:IncisionConsumedRecently", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:453-459
	{name: "SecondsSinceInevitableCrit", varType: "count", defaultState: configNumber(10), apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:SecondsSinceInevitableCrit", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
		if val.Number < 4 {
			c.modList.AddMod(newFlagMod("Condition:CritRecently", "Config", mod.Condition("Combat")))
			c.modList.AddMod(newFlagMod("Condition:SkillCritRecently", "Config", mod.Condition("Combat")))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:461-463
	{name: "infusedChannellingInfusion", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:InfusionActive", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:465-467
	{name: "intensifyIntensity", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:Intensity", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:469-471
	{name: "purpleFlameStacks", varType: "count", defaultState: configNumber(10), apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:PurpleFlamesCount", mod.TypeBase, math.Min(val.Number, 10), "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:473-475
	{name: "onLeyline", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:OnLeyline", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:477-479
	{name: "multiplierLinkedTargets", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:LinkedTargets", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:480-482
	{name: "linkedToMinion", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:LinkedToMinion", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:483-485
	{name: "linkedSourceRate", varType: "float", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("IntuitiveLinkSourceRate", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:487-489
	{name: "manabondMissingUnreservedManaPercentage", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "ManabondMissingUnreservedManaPercentage", Value: math.Max(math.Min(val.Number, 100), 0)}).Source("Config").Tag(mod.SkillName("Manabond")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:491-493
	{name: "meatShieldEnemyNearYou", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:MeatShieldEnemyNearYou", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:495-497
	{name: "momentumDamage", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Moved2m", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:499-503
	{name: "stoicismSeconds", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsingStoicism", "Config"))
		c.modList.AddMod(newMod("Multiplier:StoicismSeconds", mod.TypeBase, math.Min(math.Max(val.Number, 0), 20), "Config"))
		c.modList.AddMod(newMod("Multiplier:StoicismCap", mod.TypeBase, 20, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:505-507
	{name: "parryActive", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ParryActive", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:509-515
	{name: "plagueBearerState", varType: "list", apply: func(c *configApply, val ConfigValue) {
		if val.String == "INC" {
			c.modList.AddMod(newFlagMod("Condition:PlagueBearerIncubating", "Config"))
		} else if val.String == "INF" {
			c.modList.AddMod(newFlagMod("Condition:PlagueBearerInfecting", "Config"))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:517-519
	{name: "perforateSpikeOverlap", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:PerforateSpikeOverlap", mod.TypeBase, val.Number, "Config", mod.SkillName("Perforate").Transfigured(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:521-523
	{name: "physicalAegisDepleted", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:PhysicalAegisDepleted", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:525-527
	{name: "deathmarkDeathmarkActive", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:EnemyHasDeathmark", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:529-533
	{name: "prideEffect", varType: "list", apply: func(c *configApply, val ConfigValue) {
		if val.String == "MAX" {
			c.modList.AddMod(newFlagMod("Condition:PrideMaxEffect", "Config"))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:535-537
	{name: "sacrificedRageCount", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:RageSacrificedStacks", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:539-541
	{name: "raiseSpectreEnableBuffs", varType: "check", defaultState: configBool(true), apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "enable", Value: 1}).Source("Config").Tag(mod.SkillType("Buff"), mod.SkillName("Spectre").SummonSkill(true).PartialMatch(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:542-544
	{name: "raiseSpectreEnableCurses", varType: "check", defaultState: configBool(true), apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "enable", Value: 1}).Source("Config").Tag(mod.SkillType("AppliesCurse"), mod.SkillName("Spectre").SummonSkill(true).PartialMatch(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:545-547
	{name: "conditionSummonedSpectreInPast8Sec", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:SummonedSpectreInPast8Sec", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:548-551
	{name: "raiseSpectreBladeVortexBladeCount", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "dpsMultiplier", Value: val.Number}).Source("Config").Tag(mod.SkillId("DemonModularBladeVortexSpectre")))
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "dpsMultiplier", Value: val.Number}).Source("Config").Tag(mod.SkillId("GhostPirateBladeVortexSpectre")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:552-554
	{name: "raiseSpectreKaomFireBeamTotemStage", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:KaomFireBeamTotemStage", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:555-557
	{name: "raiseSpectreEnableSummonedUrsaRallyingCry", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "enable", Value: 1}).Source("Config").Tag(mod.SkillId("DropBearSummonedRallyingCry")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:558-560
	{name: "raiseSpectreEnableSlashingHorrorEnrage", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "enable", Value: 0}).Source("Config").Tag(mod.SkillId("AzmeriDualStrikeDemonFireEnrage")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:561-563
	{name: "raiseSpectreEnableSanguimancerDemonLowLife", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "enable", Value: 0}).Source("Config").Tag(mod.SkillId("ABTTAzmeriShepherdSpellDamage")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:565-567
	{name: "raiseSpidersSpiderCount", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:RaisedSpider", mod.TypeBase, math.Min(val.Number, 20), "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:569-571
	{name: "conditionSummonedZombieInPast8Sec", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:SummonedZombieInPast8Sec", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:572-574
	{name: "animateWeaponLingeringBlade", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:AnimatingLingeringBlades", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:576-578
	{name: "risingTempestLightning", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:DifferentElementalSkillUsedRecently", mod.TypeBase, 1, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:579-581
	{name: "risingTempestCold", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:DifferentElementalSkillUsedRecently", mod.TypeBase, 1, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:582-584
	{name: "risingTempestFire", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:DifferentElementalSkillUsedRecently", mod.TypeBase, 1, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:586-588
	{name: "scavengedPlatingStacks", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:ScavengedPlatingStacks", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:590-592
	{name: "ShrapnelBallistaProjectileOverlap", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "ShrapnelBallistaProjectileOverlap", Value: val.Number}).Source("Config").Tag(mod.SkillName("Shrapnel Ballista").Transfigured(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:594-596
	{name: "sigilOfPowerStages", varType: "countAllowZero", defaultPlaceholder: configPlaceholder(1), apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:SigilOfPowerStage", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:598-601
	{name: "siphoningTrapAffectedEnemies", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:EnemyAffectedBySiphoningTrap", mod.TypeBase, val.Number, "Config"))
		c.modList.AddMod(newFlagMod("Condition:SiphoningTrapSiphoning", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:603-605
	{name: "conditionOldSpear", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:SpearOlderThanHalfSecond", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:607-609
	{name: "configSpectralWolfCount", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:SpectralWolfCount", mod.TypeBase, math.Min(val.Number, 10), "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:611-613
	{name: "configMistRavenCount", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:MistRavenCount", mod.TypeBase, math.Min(val.Number, 30), "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:615-619
	{name: "bloodSandStance", varType: "list", apply: func(c *configApply, val ConfigValue) {
		if val.String == "SAND" {
			c.modList.AddMod(newFlagMod("Condition:SandStance", "Config"))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:620-622
	{name: "changedStance", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ChangedStanceRecently", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:624-626
	{name: "shardsConsumed", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:SteelShardConsumed", mod.TypeBase, math.Min(val.Number, 12), "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:627-629
	{name: "steelWards", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:SteelWardCount", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:631-633
	{name: "stormRainBeamOverlap", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "beamOverlapMultiplier", Value: val.Number}).Source("Config").Tag(mod.SkillName("Storm Rain")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:635-637
	{name: "stormRainActiveArrows", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "activeArrowMultiplier", Value: val.Number}).Source("Config").Tag(mod.SkillName("Storm Rain of the Conduit")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:639-641
	{name: "summonCompanionEnableBuffs", varType: "check", defaultState: configBool(true), apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "enable", Value: 1}).Source("Config").Tag(mod.SkillType("Buff"), mod.SkillName("Companion").SummonSkill(true).PartialMatch(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:642-644
	{name: "summonCompanionEnableCurses", varType: "check", defaultState: configBool(true), apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "enable", Value: 1}).Source("Config").Tag(mod.SkillType("AppliesCurse"), mod.SkillName("Companion").SummonSkill(true).PartialMatch(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:646-648
	{name: "summonElementalRelicEnableAngerAura", varType: "check", defaultState: configBool(true), apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "enable", Value: 1}).Source("Config").Tag(mod.SkillId("Anger"), mod.SkillName("Summon Elemental Relic").SummonSkill(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:649-651
	{name: "summonElementalRelicEnableHatredAura", varType: "check", defaultState: configBool(true), apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "enable", Value: 1}).Source("Config").Tag(mod.SkillId("Hatred"), mod.SkillName("Summon Elemental Relic").SummonSkill(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:652-654
	{name: "summonElementalRelicEnableWrathAura", varType: "check", defaultState: configBool(true), apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "enable", Value: 1}).Source("Config").Tag(mod.SkillId("Wrath"), mod.SkillName("Summon Elemental Relic").SummonSkill(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:656-658
	{name: "summonHolyRelicEnableHolyRelicBoon", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:HolyRelicBoonActive", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:660-662
	{name: "summonLightningGolemEnableWrath", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "enable", Value: 1}).Source("Config").Tag(mod.SkillId("LightningGolemWrath")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:664-666
	{name: "summonReaperConsumeRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "enable", Value: 1}).Source("Config").Tag(mod.SkillId("ReaperConsumeMinionForBuff")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:668-670
	{name: "nearbyBleedingEnemies", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:NearbyBleedingEnemies", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:672-674
	{name: "tornadoShotSecondaryHitChance", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "tornadoShotSecondaryHitChance", Value: val.Number}).Source("Config").Tag(mod.SkillName("Tornado Shot")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:676-678
	{name: "toxicRainPodOverlap", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "podOverlapMultiplier", Value: val.Number}).Source("Config").Tag(mod.SkillName("Toxic Rain").Transfigured(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:680-682
	{name: "traumaStacks", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:TraumaStacks", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:684-686
	{name: "configResonanceCount", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:ResonanceCount", mod.TypeBase, math.Max(math.Min(val.Number, 300), 0), "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:688-690
	{name: "twisterCold", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:TwisterCold", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:691-693
	{name: "twisterFire", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:TwisterFire", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:694-696
	{name: "twisterLightning", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:TwisterLightning", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:698-700
	{name: "conditionInsane", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Insane", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:701-708
	{name: "conditionUnravelling", varType: "list", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:"+val.String+"Unravel", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:710-712
	{name: "VigilantStrikeBypassCD", varType: "check", defaultState: configBool(true), apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newMod("CooldownRecovery", mod.TypeOverride, 0, "Config", mod.SkillName("Vigilant Strike")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:714-716
	{name: "voltaxicBurstSpellsQueued", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:WhirlwindStages", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:718-720
	{name: "vortexCastOnFrostbolt", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:CastOnFrostbolt", "Config", mod.SkillName("Vortex of Projection")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:722-724
	{name: "monsterPower", varType: "count", defaultPlaceholder: configPlaceholder(20), apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("MonsterPower", mod.TypeOverride, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:725-727
	{name: "multiplierCharmChargesUsedPerSecond", varType: "float", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:CharmChargesUsedPerSecond", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:729-731
	{name: "multiplierWarcryPower", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("WarcryPower", mod.TypeOverride, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:733-736
	{name: "whirlwindStages", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:WhirlwindStageAfterFirst", mod.TypeBase, math.Min(val.Number-1, 3), "Config", mod.Condition("Combat")))
		c.modList.AddMod(newMod("Multiplier:WhirlwindStages", mod.TypeBase, math.Min(val.Number, 4), "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:738-741
	{name: "whirlwindBuffCold", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:WhirlwindBuffCold", "Config", mod.Condition("Combat")))
		c.enemyModList.AddMod(newFlagMod("Condition:Chilled", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:742-745
	{name: "whirlwindBuffFire", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:WhirlwindBuffFire", "Config", mod.Condition("Combat")))
		c.enemyModList.AddMod(newFlagMod("Condition:Ignited", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:746-749
	{name: "whirlwindBuffLightning", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:WhirlwindBuffLightning", "Config", mod.Condition("Combat")))
		c.enemyModList.AddMod(newFlagMod("Condition:Shocked", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:751-753
	{name: "windDancerStacks", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:WindDancerStacks", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:754-756
	{name: "conditionEmpowered", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Empowered", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:757-759
	{name: "multiplierWoCExpiredDuration", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:WoCDurationExpired", mod.TypeBase, math.Min(val.Number, 100), "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:760-762
	{name: "absolutionSkillDamageCountedOnce", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:AbsolutionSkillDamageCountedOnce", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:764-766
	{name: "MoltenShellDamageMitigated", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "MoltenShellDamageMitigated", Value: val.Number}).Source("Config").Tag(mod.SkillName("Molten Shell")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:768-770
	{name: "VaalMoltenShellDamageMitigated", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("SkillData", mod.SkillData{Key: "VaalMoltenShellDamageMitigated", Value: val.Number}).Source("Config").Tag(mod.SkillName("Molten Shell")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:772-796
	{name: "enemySizePreset", varType: "list", defaultState: configString("Medium"), apply: func(c *configApply, val ConfigValue) {
		radius := map[string]float64{"Small": 2, "Medium": 3, "Large": 5, "Huge": 11}
		if r, ok := radius[val.String]; ok {
			// SetPlaceholder(r, false) changes only the control's text, not the config set's placeholder table.
			c.modList.AddMod(newMod("EnemyRadius", mod.TypeBase, r, "Config"))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:797-799
	{name: "enemyRadius", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("EnemyRadius", mod.TypeOverride, math.Max(val.Number, 1), "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:800-802
	{name: "TotalSpectreLife", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("TotalSpectreLife", mod.TypeOverride, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:803-805
	{name: "TotalTotemLife", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("TotalTotemLife", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:806-808
	{name: "TotalRadianceSentinelLife", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("TotalRadianceSentinelLife", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:809-811
	{name: "TotalVaalRejuvenationTotemLife", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("TotalVaalRejuvenationTotemLife", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:812-814
	{name: "TotalCompanionLife", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("TotalCompanionLife", mod.TypeOverride, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:817-819
	{name: "usePowerCharges", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsePowerCharges", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:820-822
	{name: "overridePowerCharges", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("PowerCharges", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:823-825
	{name: "useFrenzyCharges", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UseFrenzyCharges", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:826-828
	{name: "overrideFrenzyCharges", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("FrenzyCharges", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:829-831
	{name: "useEnduranceCharges", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UseEnduranceCharges", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:832-834
	{name: "overrideEnduranceCharges", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("EnduranceCharges", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:835-837
	{name: "useSiphoningCharges", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("UseSiphoningCharges", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:838-840
	{name: "overrideSiphoningCharges", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("SiphoningCharges", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:841-843
	{name: "useChallengerCharges", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("UseChallengerCharges", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:844-846
	{name: "overrideChallengerCharges", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("ChallengerCharges", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:847-849
	{name: "useBlitzCharges", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("UseBlitzCharges", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:850-852
	{name: "overrideBlitzCharges", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("BlitzCharges", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:853-855
	{name: "overrideInspirationCharges", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("InspirationCharges", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:856-858
	{name: "useGhostShrouds", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("UseGhostShrouds", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:859-861
	{name: "overrideGhostShrouds", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("GhostShrouds", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:862-864
	{name: "configBossFaceBroken", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:BossFaceBroken", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:865-867
	{name: "waitForMaxSeals", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("UseMaxUnleash", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:868-881
	{name: "repeatMode", varType: "list", defaultState: configString("AVERAGE"), apply: func(c *configApply, val ConfigValue) {
		if val.String == "AVERAGE" {
			c.modList.AddMod(newFlagMod("Condition:averageRepeat", "Config"))
			c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newFlagMod("Condition:averageRepeat", "Config")}))
		} else if val.String == "FINAL" || val.String == "FINAL_DPS" {
			c.modList.AddMod(newFlagMod("Condition:alwaysFinalRepeat", "Config"))
			c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newFlagMod("Condition:alwaysFinalRepeat", "Config")}))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:884-886
	{name: "conditionSprinting", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Sprinting", "Config", mod.Condition("Combat"), mod.Condition("CanSprint")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:887-889
	{name: "overrideBloodCharges", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("BloodCharges", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:890-892
	{name: "overrideSpiritCharges", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("SpiritCharges", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:893-895
	{name: "minionsUsePowerCharges", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newFlagMod("UsePowerCharges", "Config", mod.Condition("Combat"))}).Source("Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:896-898
	{name: "minionsUseFrenzyCharges", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newFlagMod("UseFrenzyCharges", "Config", mod.Condition("Combat"))}).Source("Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:899-901
	{name: "minionsUseEnduranceCharges", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newFlagMod("UseEnduranceCharges", "Config", mod.Condition("Combat"))}).Source("Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:902-904
	{name: "minionsOverridePowerCharges", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newMod("PowerCharges", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat"))}).Source("Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:905-907
	{name: "minionsOverrideFrenzyCharges", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newMod("FrenzyCharges", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat"))}).Source("Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:908-910
	{name: "minionsOverrideEnduranceCharges", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newMod("EnduranceCharges", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat"))}).Source("Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:911-913
	{name: "multiplierRampage", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:Rampage", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:914-916
	{name: "multiplierSoulEater", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:SoulEaterStack", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:917-919
	{name: "conditionFocused", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Focused", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:920-923
	{name: "buffLifetap", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Lifetap", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newMod("FlaskLifeRecovery", mod.TypeIncrease, 20, "Lifetap"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:924-926
	{name: "buffOnslaught", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Onslaught", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:927-929
	{name: "buffArcaneSurge", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ArcaneSurge", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:930-932
	{name: "buffQuicksandHourglass", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:QuicksandHourglass", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:933-935
	{name: "minionBuffOnslaught", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newFlagMod("Condition:Onslaught", "Config", mod.Condition("Combat"))}))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:936-938
	{name: "buffUnholyMight", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UnholyMight", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:939-941
	{name: "minionbuffUnholyMight", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newFlagMod("Condition:UnholyMight", "Config", mod.Condition("Combat"))}))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:942-944
	{name: "buffChaoticMight", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ChaoticMight", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:945-947
	{name: "minionbuffChaoticMight", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newFlagMod("Condition:ChaoticMight", "Config", mod.Condition("Combat"))}))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:948-950
	{name: "buffPhasing", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Phasing", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:951-953
	{name: "overrideFortification", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("FortificationStacks", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:954-956
	{name: "multiplierTailwind", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:Tailwind", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:957-959
	{name: "buffAdrenaline", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Adrenaline", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:960-962
	{name: "conditionChangedStanceLastSecond", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:StanceChangeLastSecond", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:963-965
	{name: "buffAlchemistsGenius", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:AlchemistsGenius", "Config", mod.Condition("Combat"), mod.Condition("CanHaveAlchemistGenius")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:966-968
	{name: "buffVaalArcLuckyHits", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("LuckyHits", "Config", mod.Condition("Combat", "CanBeLucky"), mod.SkillName("Arc").Transfigured(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:969-972
	{name: "buffElusive", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Elusive", "Config", mod.Condition("Combat"), mod.Condition("CanBeElusive")))
		c.modList.AddMod(newFlagMod("Elusive", "Config", mod.Condition("Combat"), mod.Condition("CanBeElusive")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:973-975
	{name: "overrideBuffElusive", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("ElusiveEffect", mod.TypeOverride, val.Number, "Config", mod.GlobalEffect("Buff")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:976-978
	{name: "buffDivinity", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Divinity", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:979-981
	{name: "multiplierDefiance", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:Defiance", mod.TypeBase, math.Min(val.Number, 10), "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:982-984
	{name: "multiplierRage", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:RageStack", mod.TypeBase, val.Number, "Config", mod.IgnoreCond(), mod.Condition("Combat"), mod.Condition("CanGainRage")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:985-986
	{name: "multiplierMinionRage", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newMod("Multiplier:RageStack", mod.TypeBase, val.Number, "Config", mod.IgnoreCond(), mod.Condition("Combat"), mod.Condition("CanGainRage"))}).Source("Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:987-989
	{name: "multiplierCombo", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:ComboStacks", mod.TypeBase, val.Number, "Config", mod.IgnoreCond(), mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:990-992
	{name: "conditionLeeching", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Leeching", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:993-996
	{name: "conditionLeechingLife", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:LeechingLife", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:Leeching", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:997-1000
	{name: "conditionLeechingEnergyShield", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:LeechingEnergyShield", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:Leeching", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1001-1004
	{name: "conditionLeechingMana", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:LeechingMana", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:Leeching", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1005-1008
	{name: "minionsConditionLeechingEnergyShield", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newFlagMod("Condition:LeechingEnergyShield", "Config")}).Source("Config"))
		c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newFlagMod("Condition:Leeching", "Config")}).Source("Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1009-1011
	{name: "conditionUsingFlask", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsingFlask", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1012-1015
	{name: "conditionUsingLifeFlask", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsingLifeFlask", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsingFlask", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1016-1019
	{name: "conditionUsingManaFlask", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsingManaFlask", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsingFlask", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1020-1022
	{name: "conditionNoLifeFlaskUsesLeft", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:NoLifeFlaskUsesLeft", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1023-1025
	{name: "conditionUsingCharm", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsingCharm", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1026-1028
	{name: "conditionHaveTotem", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:HaveTotem", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1029-1031
	{name: "conditionSummonedTotemRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:SummonedTotemRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1032-1035
	{name: "TotemsSummoned", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("TotemsSummoned", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
		c.modList.AddMod(mod.NewFlag("Condition:HaveTotem", val.Number >= 1).Source("Config").Tag(mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1036-1038
	{name: "conditionSummonedGolemInPast8Sec", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:SummonedGolemInPast8Sec", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1039-1041
	{name: "conditionSummonedGolemInPast10Sec", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:SummonedGolemInPast10Sec", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1042-1044
	{name: "companionInPresence", varType: "check", defaultState: configBool(true), apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:CompanionInPresence", "Config", mod.Condition("HaveCompanion")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1045-1050
	{name: "multiplierNearbyAlly", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:NearbyAlly", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1048-1050
	{name: "multiplierBuriedBladesInPresence", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:BuriedBladesInPresence", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1051-1053
	{name: "multiplierNearbyCorpse", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:NearbyCorpse", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1054-1056
	{name: "multiplierSummonedMinion", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:SummonedMinion", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1057-1059
	{name: "multiplierMinionsInPresence", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:MinionPresenceCount", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1060-1063
	{name: "conditionOnConsecratedGround", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:OnConsecratedGround", "Config", mod.Condition("Combat")))
		c.modList.AddMod(mod.NewList("MinionModifier", mod.MinionModifier{Mod: newFlagMod("Condition:OnConsecratedGround", "Config", mod.Condition("Combat"))}))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1064-1066
	{name: "conditionOnCausticGround", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:OnCausticGround", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1067-1069
	{name: "conditionOnFungalGround", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:OnFungalGround", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1070-1073
	{name: "conditionOnBurningGround", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:OnBurningGround", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:Burning", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1074-1077
	{name: "conditionOnIgnitedGround", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:OnIgnitedGround", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:Ignited", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1078-1081
	{name: "conditionOnChilledGround", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:OnChilledGround", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:Chilled", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1082-1085
	{name: "conditionOnShockedGround", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:OnShockedGround", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:Shocked", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1086-1088
	{name: "conditionBlinded", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Blinded", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1089-1091
	{name: "conditionBurning", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Burning", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1092-1094
	{name: "conditionIgnited", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Ignited", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1095-1097
	{name: "conditionScorched", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Scorched", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1098-1100
	{name: "conditionChilled", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Chilled", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1101-1103
	{name: "conditionChilledEffect", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("ChillVal", mod.TypeOverride, val.Number, "Chill", mod.Condition("Chilled")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1104-1106
	{name: "conditionSelfChill", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ChilledSelf", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1107-1109
	{name: "conditionFrozen", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Frozen", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1110-1112
	{name: "conditionBrittle", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Brittle", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1113-1116
	{name: "conditionShocked", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Shocked", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newMod("DamageTaken", mod.TypeIncrease, 15, "Shock", mod.Condition("Shocked")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1117-1119
	{name: "conditionSapped", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Sapped", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1120-1122
	{name: "conditionBleeding", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Bleeding", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1123-1125
	{name: "conditionPoisoned", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Poisoned", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1126-1128
	{name: "conditionCanBeCurseImmune", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newMod("AvoidCurse", mod.TypeBase, 100, "Config", mod.Condition("Combat"), mod.GlobalEffect("Global").Unscalable(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1129-1131
	{name: "multiplierPoisonOnSelf", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:PoisonStacks", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1132-1134
	{name: "multiplierWitheredStackCountSelf", varType: "countAllowZero", defaultPlaceholder: configPlaceholder(10), apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:WitheredStack", mod.TypeBase, math.Max(math.Min(val.Number, 10), 0), "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1135-1138
	{name: "multiplierNearbyEnemies", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:NearbyEnemies", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
		c.modList.AddMod(mod.NewFlag("Condition:OnlyOneNearbyEnemy", val.Number == 1).Source("Config").Tag(mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1139-1144
	{name: "multiplierNearbyRareOrUniqueEnemies", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:NearbyRareOrUniqueEnemies", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
		c.modList.AddMod(newMod("Multiplier:NearbyEnemies", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
		c.modList.AddMod(mod.NewFlag("Condition:AtMostOneNearbyRareOrUniqueEnemy", val.Number <= 1).Source("Config").Tag(mod.Condition("Combat")))
		c.enemyModList.AddMod(mod.NewFlag("Condition:NearbyRareOrUniqueEnemy", val.Number >= 1).Source("Config").Tag(mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1145-1150
	{name: "conditionSurrounded", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Surrounded", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1148-1150
	{name: "conditionOpeningBlow", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:OpeningBlow", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1151-1153
	{name: "conditionHitRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:HitRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1154-1157
	{name: "conditionHitSpellRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:HitSpellRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:HitRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1158-1161
	{name: "conditionHitMeleeRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:HitMeleeRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:HitRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1162-1165
	{name: "conditionHitProjectileRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:HitProjectileRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:HitRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1166-1170
	{name: "conditionCritRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:CritRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:SkillCritRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:CritInPast8Sec", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1171-1173
	{name: "conditionCritInPast8Sec", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:CritInPast8Sec", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1174-1177
	{name: "conditionSkillCritRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:SkillCritRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:CritInPast8Sec", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1178-1182
	{name: "conditionCritWithHeraldSkillRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:CritWithHeraldSkillRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:SkillCritRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:CritInPast8Sec", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1183-1185
	{name: "conditionNonCritRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:NonCritRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1186-1188
	{name: "LostNonVaalBuffRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:LostNonVaalBuffRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1189-1191
	{name: "conditionChannelling", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Channelling", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1192-1195
	{name: "multiplierChannelling", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:ChannellingTime", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:Channelling", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1196-1198
	{name: "conditionHitRecentlyWithWeapon", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:HitRecentlyWithWeapon", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1199-1201
	{name: "conditionKilledRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:KilledRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1202-1205
	{name: "multiplierKilledRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:EnemyKilledRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:KilledRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1206-1208
	{name: "conditionKilledLast3Seconds", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:KilledLast3Seconds", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1209-1211
	{name: "conditionKilledPoisonedLast2Seconds", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:KilledPoisonedLast2Seconds", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1212-1214
	{name: "conditionKilledShockedLast3Seconds", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:KilledShockedLast3Seconds", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1215-1217
	{name: "conditionKilledTauntedEnemyRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:KilledTauntedEnemyRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1218-1220
	{name: "conditionTotemsNotSummonedInPastTwoSeconds", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:NoSummonedTotemsInPastTwoSeconds", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1221-1223
	{name: "conditionTotemsKilledRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:TotemsKilledRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1224-1226
	{name: "conditionTotemsHitRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:TotemsHitRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1227-1230
	{name: "conditionTotemsHitSpellRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:TotemsHitSpellRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:TotemsHitRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1231-1233
	{name: "conditionUsedBrandRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsedBrandRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1234-1237
	{name: "multiplierTotemsKilledRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:EnemyKilledByTotemsRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:TotemsKilledRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1238-1240
	{name: "conditionMinionsKilledRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:MinionsKilledRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1241-1243
	{name: "conditionMinionsDiedRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:MinionsDiedRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1244-1247
	{name: "multiplierMinionsKilledRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:EnemyKilledByMinionsRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:MinionsKilledRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1248-1250
	{name: "conditionKilledAffectedByDoT", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:KilledAffectedByDotRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1251-1253
	{name: "multiplierShockedEnemyKilledRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:ShockedEnemyKilledRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1254-1256
	{name: "multiplierShockedNonShockedEnemyRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:ShockedNonShockedEnemyRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1257-1259
	{name: "conditionFrozenEnemyRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:FrozenEnemyRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1260-1262
	{name: "conditionChilledEnemyRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ChilledEnemyRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1263-1265
	{name: "conditionShatteredEnemyRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ShatteredEnemyRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1266-1268
	{name: "conditionIgnitedEnemyRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:IgnitedEnemyRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1269-1271
	{name: "multiplierIgniteAppliedRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:IgniteAppliedRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1272-1274
	{name: "conditionShockedEnemyRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ShockedEnemyRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1275-1277
	{name: "conditionStunnedEnemyRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:StunnedEnemyRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1278-1280
	{name: "conditionPinnedEnemyRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:PinnedEnemyRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1281-1283
	{name: "multiplierPoisonAppliedRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:PoisonAppliedRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1284-1286
	{name: "multiplierLifeSpentRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:LifeSpentRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1287-1289
	{name: "multiplierLifeSpentPast8s", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:LifeSpentPast8s", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1290-1292
	{name: "multiplierManaSpentRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:ManaSpentRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1293-1296
	{name: "conditionStunnedRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:StunnedRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:BeenHitRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1297-1299
	{name: "multiplierStunnedRecently", varType: "count", defaultPlaceholder: configPlaceholder(1), apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:StunnedRecently", mod.TypeBase, math.Min(val.Number, 100), "Config", mod.Condition("Combat"), mod.Condition("StunnedRecently")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1300-1302
	{name: "conditionShapeshifted", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Shapeshifted", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1303-1305
	{name: "conditionShapeshiftToAnimal", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ShapeshiftToAnimal", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1306-1308
	{name: "conditionShapeshiftToHuman", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ShapeshiftToHuman", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1309-1311
	{name: "conditionInfusionConsumedRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:InfusionConsumedRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1312-1323
	{name: "conditionInDodgeRoll", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:InDodgeRoll", "Config", mod.Condition("Combat"), mod.Condition("CannotDodgeRoll").Neg(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1315-1317
	{name: "conditionInStealth", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:InStealth", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1318-1320
	{name: "conditionStealthBrokenRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:StealthBrokenRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1321-1323
	{name: "conditionReadied", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Readied", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1325-1327
	{name: "conditionBeenHitRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:BeenHitRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1328-1331
	{name: "multiplierBeenHitRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:BeenHitRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
		c.modList.AddMod(mod.NewFlag("Condition:BeenHitRecently", 1 <= val.Number).Source("Config").Tag(mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1332-1334
	{name: "conditionBeenHitByAttackRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:BeenHitByAttackRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1335-1337
	{name: "conditionBeenCritRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:BeenCritRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1338-1340
	{name: "conditionConsumed12SteelShardsRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Consumed12SteelShardsRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1341-1343
	{name: "conditionGainedPowerChargeRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:GainedPowerChargeRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1344-1346
	{name: "conditionGainedFrenzyChargeRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:GainedFrenzyChargeRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1347-1350
	{name: "conditionBeenSavageHitRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:BeenSavageHitRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:BeenHitRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1351-1354
	{name: "conditionHitByFireDamageRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:HitByFireDamageRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:BeenHitRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1355-1358
	{name: "conditionHitByColdDamageRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:HitByColdDamageRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:BeenHitRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1359-1362
	{name: "conditionHitByLightningDamageRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:HitByLightningDamageRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:BeenHitRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1363-1366
	{name: "conditionHitBySpellDamageRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:HitBySpellDamageRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:BeenHitRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1367-1370
	{name: "conditionTakenFireDamageFromEnemyHitRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:TakenFireDamageFromEnemyHitRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:BeenHitRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1371-1373
	{name: "conditionBlockedRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:BlockedRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1374-1376
	{name: "conditionActiveBlockedRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ActiveBlockedRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1377-1380
	{name: "conditionBlockedAttackRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:BlockedAttackRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:BlockedRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1381-1384
	{name: "conditionBlockedSpellRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:BlockedSpellRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:BlockedRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1385-1388
	{name: "conditionParriedRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ParriedRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:BlockedRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1389-1391
	{name: "conditionDodgeRolledRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:DodgeRolledRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1392-1394
	{name: "conditionEnergyShieldRechargeRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:EnergyShieldRechargeRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1395-1397
	{name: "conditionEnergyShieldRechargePastTwoSec", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:EnergyShieldRechargePastTwoSec", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1398-1400
	{name: "conditionStoppedTakingDamageOverTimeRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:StoppedTakingDamageOverTimeRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1401-1403
	{name: "conditionConvergence", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Convergence", "Config", mod.Condition("Combat"), mod.Condition("CanGainConvergence")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1404-1410
	{name: "buffPendulum", varType: "list", apply: func(c *configApply, val ConfigValue) {
		if val.String == "AREA" {
			c.modList.AddMod(newFlagMod("Condition:PendulumOfDestructionAreaOfEffect", "Config", mod.Condition("Combat")))
		} else if val.String == "DAMAGE" {
			c.modList.AddMod(newFlagMod("Condition:PendulumOfDestructionElementalDamage", "Config", mod.Condition("Combat")))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1411-1421
	{name: "buffConflux", varType: "list", apply: func(c *configApply, val ConfigValue) {
		if val.String == "CHILLING" || val.String == "ALL" {
			c.modList.AddMod(newFlagMod("Condition:ChillingConflux", "Config", mod.Condition("Combat")))
		}
		if val.String == "SHOCKING" || val.String == "ALL" {
			c.modList.AddMod(newFlagMod("Condition:ShockingConflux", "Config", mod.Condition("Combat")))
		}
		if val.String == "IGNITING" || val.String == "ALL" {
			c.modList.AddMod(newFlagMod("Condition:IgnitingConflux", "Config", mod.Condition("Combat")))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1422-1427
	{name: "highestDamageType", varType: "list", apply: func(c *configApply, val ConfigValue) {
		if val.String != "NONE" {
			c.modList.AddMod(newFlagMod("Condition:"+val.String+"IsHighestDamageType", "Config"))
			c.modList.AddMod(newFlagMod("IsHighestDamageTypeOVERRIDE", "Config"))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1428-1436
	{name: "buffHeartstopper", varType: "list", apply: func(c *configApply, val ConfigValue) {
		if val.String == "HIT" {
			c.modList.AddMod(newFlagMod("Condition:HeartstopperHIT", "Config", mod.Condition("Combat")))
		} else if val.String == "DOT" {
			c.modList.AddMod(newFlagMod("Condition:HeartstopperDOT", "Config", mod.Condition("Combat")))
		} else if val.String == "AVERAGE" {
			c.modList.AddMod(newFlagMod("Condition:HeartstopperAVERAGE", "Config", mod.Condition("Combat")))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1437-1439
	{name: "buffBastionOfHope", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:BastionOfHopeActive", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1440-1442
	{name: "buffNgamahuFlamesAdvance", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:NgamahuFlamesAdvance", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1443-1445
	{name: "buffHerEmbrace", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("HerEmbrace", "Config", mod.Condition("Combat"), mod.Condition("CanGainHerEmbrace")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1446-1448
	{name: "conditionChampionIntimidate", varType: "check", defaultState: configBool(true), apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:ChampionIntimidate", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1449-1451
	{name: "conditionUsedSkillRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsedSkillRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1452-1455
	{name: "multiplierSkillUsedRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:SkillUsedRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedSkillRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1456-1459
	{name: "conditionAttackedRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:AttackedRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedSkillRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1460-1463
	{name: "conditionCastSpellRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:CastSpellRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedSkillRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1464-1466
	{name: "multiplierNonInstantSpellCastRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:NonInstantSpellCastRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1467-1469
	{name: "multiplierAppliedAilmentsRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:AppliedAilmentsRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1470-1472
	{name: "conditionLinkedRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:LinkedRecently", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1473-1475
	{name: "conditionStunnedWhileCastingRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:StunnedWhileCastingRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1476-1478
	{name: "conditionCastLast1Seconds", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:CastLast1Seconds", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1479-1481
	{name: "multiplierCastLast8Seconds", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:CastLast8Seconds", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1482-1484
	{name: "conditionSuppressedRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:SuppressedRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1485-1488
	{name: "multiplierHitsSuppressedRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:HitsSuppressedRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:SuppressedRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1489-1492
	{name: "conditionUsedFireSkillRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsedFireSkillRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedSkillRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1493-1496
	{name: "conditionUsedColdSkillRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsedColdSkillRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedSkillRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1497-1500
	{name: "conditionUsedMinionSkillRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsedMinionSkillRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedSkillRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1501-1505
	{name: "conditionUsedTravelSkillRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsedTravelSkillRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedMovementSkillRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedSkillRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1506-1511
	{name: "conditionUsedDashRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:CastDashRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedTravelSkillRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedMovementSkillRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedSkillRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1512-1515
	{name: "conditionUsedMovementSkillRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsedMovementSkillRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedSkillRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1516-1519
	{name: "conditionUsedVaalSkillRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsedVaalSkillRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedSkillRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1520-1523
	{name: "conditionUsedSkillFromReadyStanceRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsedSkillFromReadyStanceRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedSkillRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1524-1526
	{name: "conditionSoulGainPrevention", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:SoulGainPrevention", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1527-1531
	{name: "conditionUsedWarcryRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsedWarcryRecently", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedWarcryInPast8Seconds", "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:UsedSkillRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1532-1534
	{name: "multiplierWarcryUsedRecently", varType: "count", defaultPlaceholder: configPlaceholder(1), apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:WarcryUsedRecently", mod.TypeBase, math.Min(val.Number, 100), "Config", mod.Condition("Combat"), mod.Condition("UsedWarcryRecently")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1535-1537
	{name: "conditionUsedWarcryInPast8Seconds", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:UsedWarcryInPast8Seconds", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1538-1540
	{name: "multiplierAffectedByWarcryBuffDuration", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:AffectedByWarcryBuffDuration", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1541-1543
	{name: "DetonatedMinesRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:DetonatedMinesRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1544-1546
	{name: "multiplierMineDetonatedRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:MineDetonatedRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1547-1549
	{name: "minesPerThrow", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("MineThrowCount", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1550-1552
	{name: "TriggeredTrapsRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:TriggeredTrapsRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1553-1555
	{name: "multiplierTrapTriggeredRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:TrapTriggeredRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1556-1558
	{name: "conditionThrownTrapOrMineRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:TrapOrMineThrownRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1559-1561
	{name: "trapsPerThrow", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("TrapThrowCount", mod.TypeOverride, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1562-1564
	{name: "conditionTriggeredSkillRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:TriggeredSkillRecently", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1565-1567
	{name: "conditionCursedEnemyRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:CursedEnemyRecently", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1568-1570
	{name: "conditionCastMarkRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:CastMarkRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1571-1573
	{name: "conditionSpawnedCorpseRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:SpawnedCorpseRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1574-1576
	{name: "conditionConsumedCorpseRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ConsumedCorpseRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1577-1579
	{name: "conditionConsumedCorpseInPast2Sec", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ConsumedCorpseInPast2Sec", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1580-1583
	{name: "multiplierCorpseConsumedRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:CorpseConsumedRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:ConsumedCorpseRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1584-1586
	{name: "conditionRavenousCorpseConsumed", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:RavenousCorpseConsumed", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1587-1589
	{name: "conditionTauntedEnemyRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:TauntedEnemyRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1590-1592
	{name: "conditionReloadedRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ReloadedRecently", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1593-1595
	{name: "conditionLostEnduranceChargeInPast8Sec", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:LostEnduranceChargeInPast8Sec", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1596-1599
	{name: "multiplierEnduranceChargesLostRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:EnduranceChargesLostRecently", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
		c.modList.AddMod(newFlagMod("Condition:LostEnduranceChargeInPast8Sec", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1600-1602
	{name: "conditionBlockedHitFromUniqueEnemyInPast10Sec", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:BlockedHitFromUniqueEnemyInPast10Sec", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1603-1605
	{name: "conditionKilledUniqueEnemy", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:KilledUniqueEnemy", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1606-1608
	{name: "multiplierBlockedPast10Sec", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:BlockedPast10Sec", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1609-1611
	{name: "conditionImpaledRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:ImpaledRecently", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1612-1614
	{name: "multiplierImpalesOnEnemy", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:ImpaleStacks", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1615-1617
	{name: "multiplierFragileRegrowth", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:FragileRegrowthCount", mod.TypeBase, math.Min(val.Number, 10), "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1618-1621
	{name: "conditionHaveArborix", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:HaveIronReflexes", "Config", mod.Condition("Combat")))
		c.modList.AddMod(mod.NewList("Keystone", "Iron Reflexes").Source("Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1622-1630
	{name: "conditionHaveAugyre", varType: "list", apply: func(c *configApply, val ConfigValue) {
		if val.String == "EleOverload" {
			c.modList.AddMod(newFlagMod("Condition:HaveElementalOverload", "Config", mod.Condition("Combat")))
			c.modList.AddMod(mod.NewList("Keystone", "Elemental Overload").Source("Config"))
		} else if val.String == "ResTechnique" {
			c.modList.AddMod(newFlagMod("Condition:HaveResoluteTechnique", "Config", mod.Condition("Combat")))
			c.modList.AddMod(mod.NewList("Keystone", "Resolute Technique").Source("Config"))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1631-1634
	{name: "conditionHaveVulconus", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:HaveAvatarOfFire", "Config", mod.Condition("Combat")))
		c.modList.AddMod(mod.NewList("Keystone", "Avatar of Fire").Source("Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1635-1637
	{name: "conditionHaveManaStorm", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:SacrificeManaForLightning", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1638-1640
	{name: "GamblesprintMovementSpeed", varType: "list", defaultState: configNumber(20), apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("MovementSpeed", mod.TypeIncrease, val.Number, "Config", mod.Condition("Combat"), mod.Condition("HaveGamblesprint")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1641-1644
	{name: "EverlastingSacrifice", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newMod("ElementalResistMax", mod.TypeBase, 5, "Config", mod.Condition("Combat"), mod.Condition("EverlastingSacrifice")))
		c.modList.AddMod(newMod("ChaosResistMax", mod.TypeBase, 5, "Config", mod.Condition("Combat"), mod.Condition("EverlastingSacrifice")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1645-1647
	{name: "buffFanaticism", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:Fanaticism", "Config", mod.Condition("Combat"), mod.Condition("CanGainFanaticism")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1648-1650
	{name: "conditionHitsAlwaysStun", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:AlwaysStunning", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1651-1653
	{name: "conditionHitsAlwaysHeavyStun", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:AlwaysHeavyStunning", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1654-1656
	{name: "multiplierPvpTvalueOverride", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("MultiplierPvpTvalueOverride", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1657-1659
	{name: "multiplierPvpDamage", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("PvpDamageMultiplier", mod.TypeMore, val.Number-100, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1660-1662
	{name: "reservedDarkness", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("ReservedDarkness", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1663-1665
	{name: "multiplierHazardsTriggeredRecently", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:HazardsTriggeredRecently", mod.TypeBase, math.Max(val.Number, 0), "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1666-1668
	{name: "multiplierHazardsTriggeredPast8s", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:HazardsTriggeredPast8s", mod.TypeBase, math.Max(val.Number, 0), "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1671-1673
	{name: "enemyDistance", varType: "count", defaultPlaceholder: configPlaceholder(20), apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:enemyDistance", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1674-1676
	{name: "skillForkCount", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("ForkedCount", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1677-1679
	{name: "skillChainCount", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("ChainCount", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1680-1682
	{name: "skillPierceCount", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("PiercedCount", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1683-1685
	{name: "multiplierBoltsReloadedPer6Seconds", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:BoltsReloadedPastSixSeconds", mod.TypeOverride, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1686-1688
	{name: "multiplierBoltsReloadedPer8Seconds", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:BoltsReloadedPastEightSeconds", mod.TypeOverride, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1689-1691
	{name: "multiplierDifferentAmmoFired", varType: "count", defaultPlaceholder: configPlaceholder(1), apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:DifferentAmmoFired", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1692-1694
	{name: "multiplierDifferentGrenadeFired", varType: "count", defaultPlaceholder: configPlaceholder(1), apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:DifferentGrenadeFired", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1695-1697
	{name: "conditionAtCloseRange", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:AtCloseRange", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1698-1700
	{name: "enemyMultiplierEnemyPresenceSeconds", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:EnemyPresenceSeconds", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1701-1703
	{name: "conditionEnemyExitedPresenceRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:ExitedPresenceRecently", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1704-1706
	{name: "conditionEnemyExitedPresenceRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:EnteredPresenceRecently", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1707-1709
	{name: "conditionEnemyMoving", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Moving", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1710-1712
	{name: "conditionBleedAggravated", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:BleedAggravated", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1713-1715
	{name: "conditionEnemyFullLife", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:FullLife", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1716-1718
	{name: "conditionEnemyLowLife", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:LowLife", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1719-1723
	{name: "conditionEnemyArmourBroken", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:ArmourFullyBroken", "ArmourBreak", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:ArmourBrokenBelowZeroMax", "ArmourBreak", mod.Condition("Effective"), mod.ActorCondition("enemy", "CanArmourBreakBelowZero")))
		c.enemyModList.AddMod(newMod("Armour", mod.TypeOverride, 0, "ArmourBreak", mod.Condition("ArmourFullyBroken"), mod.GlobalEffect("Debuff").Name("ArmourBreak"), mod.ActorCondition("enemy", "CanArmourBreakBelowZero").Neg(true)))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1724-1730
	{name: "multiplierArmourBreak", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(mod.NewFlag("Condition:ArmourBroken", val.Number > 0).Source("ArmourBreak").Tag(mod.Condition("Effective")))
		c.enemyModList.ReplaceMod(mod.NewFlag("Condition:ArmourFullyBroken", val.Number < 1).Source("ArmourBreak").Tag(mod.Condition("Effective"), mod.ActorCondition("enemy", "CanArmourBreakBelowZero").Neg(true)))
		c.enemyModList.ReplaceMod(mod.NewFlag("Condition:ArmourBrokenBelowZeroMax", val.Number < 1).Source("ArmourBreak").Tag(mod.Condition("Effective"), mod.ActorCondition("enemy", "CanArmourBreakBelowZero")))
		c.enemyModList.AddMod(newMod("Multiplier:ArmourBreakStack", mod.TypeBase, val.Number, "ArmourBreak", mod.Condition("ArmourBroken")))
		c.enemyModList.AddMod(newMod("Armour", mod.TypeBase, -1, "ArmourBreak", mod.Multiplier("ArmourBreakStack"), mod.GlobalEffect("Debuff").Name("ArmourBreak")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1731-1733
	{name: "conditionEnemyCursed", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Cursed", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1734-1736
	{name: "conditionEnemyDazed", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Dazed", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1737-1739
	{name: "conditionEnemyStunned", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Stunned", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1740-1744
	{name: "conditionEnemyHeavyStunned", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:HeavyStunned", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:Stunned", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:Immobilised", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1745-1747
	{name: "conditionEnemyBleeding", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Bleeding", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1748-1750
	{name: "multiplierBleedsOnEnemy", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:BleedStacks", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1751-1753
	{name: "multiplierRuptureStacks", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:RuptureStack", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1754-1756
	{name: "multiplierIncisionStackCount", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:IncisionStack", mod.TypeBase, math.Min(val.Number, 10), "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1757-1759
	{name: "multiplierFaerieFireStackCount", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:FaerieFireStack", mod.TypeBase, math.Min(val.Number, 10), "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1760-1762
	{name: "conditionEnemyPoisoned", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Poisoned", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1763-1765
	{name: "multiplierPoisonOnEnemy", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:PoisonStacks", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1766-1768
	{name: "multiplierCurseExpiredOnEnemy", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:CurseExpired", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1769-1771
	{name: "multiplierCurseDurationExpiredOnEnemy", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:CurseDurationExpired", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1772-1774
	{name: "multiplierWitheredStackCount", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:WitheredStack", mod.TypeBase, math.Max(math.Min(val.Number, 10), 0), "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1775-1779
	{name: "multiplierCorrosionStackCount", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:CorrosionStack", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newMod("Armour", mod.TypeBase, -5000, "Corrosion", mod.Multiplier("CorrosionStack"), mod.ActorCondition("enemy", "CanCorrode")))
		c.enemyModList.AddMod(newMod("Evasion", mod.TypeBase, -1000, "Corrosion", mod.Multiplier("CorrosionStack"), mod.ActorCondition("enemy", "CanCorrode")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1780-1783
	{name: "multiplierEnsnaredStackCount", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:EnsnareStackCount", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:Moving", "Config", mod.MultiplierThreshold("EnsnareStackCount").Threshold(1).Actor("enemy")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1784-1786
	{name: "conditionEnemyMaimed", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Maimed", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1787-1789
	{name: "conditionEnemyHindered", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Hindered", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1790-1792
	{name: "conditionEnemyBlinded", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Blinded", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1793-1795
	{name: "overrideBuffBlinded", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("BlindEffect", mod.TypeOverride, val.Number, "Config", mod.GlobalEffect("Buff")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1796-1801
	{name: "conditionEnemyPinned", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Pinned", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:Immobilised", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("CannotEvade", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:StunnedRecently", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1802-1804
	{name: "conditionEnemyTaunted", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Taunted", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1805-1807
	{name: "conditionEnemyDebilitated", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Debilitated", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1808-1810
	{name: "conditionEnemyImmobilised", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Immobilised", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1811-1813
	{name: "conditionEnemyPacified", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Pacified", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1814-1816
	{name: "conditionEnemyAffectedByHazardRecently", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:AffectedByHazardRecently", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1817-1819
	{name: "conditionEnemyBurning", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Burning", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1820-1822
	{name: "conditionEnemyIgnited", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Ignited", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1823-1825
	{name: "multiplierIgniteOnEnemy", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:IgniteStacks", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1826-1829
	{name: "conditionEnemyScorched", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Scorched", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:ScorchedConfig", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1830-1832
	{name: "conditionScorchedEffect", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("ScorchVal", mod.TypeBase, val.Number, "Config", mod.Condition("ScorchedConfig")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1833-1835
	{name: "ScorchStacks", varType: "countAllowZero", defaultPlaceholder: configPlaceholder(1), apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:ScorchStacks", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1836-1839
	{name: "conditionEnemyOnScorchedGround", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Scorched", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:OnScorchedGround", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1840-1843
	{name: "conditionEnemyChilled", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Chilled", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:ChilledConfig", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1844-1847
	{name: "multiplierChilledByYouSeconds", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:ChilledByYouSeconds", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
		c.enemyModList.AddMod(newFlagMod("Condition:ChilledByYou", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1848-1850
	{name: "conditionEnemyChilledEffect", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("ChillVal", mod.TypeBase, val.Number, "Chill", mod.Condition("ChilledConfig")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1851-1853
	{name: "ChillStacks", varType: "count", defaultPlaceholder: configPlaceholder(1), apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:ChillStacks", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1854-1857
	{name: "conditionEnemyChilledByYourHits", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Chilled", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:ChilledByYourHits", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1858-1860
	{name: "HoarfrostStacks", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("HoarfrostFreezeDuration", mod.TypeIncrease, val.Number*20, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1861-1864
	{name: "conditionEnemyFrozen", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Frozen", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:Immobilised", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1865-1868
	{name: "multiplierFrozenByYouSeconds", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:FrozenByYouSeconds", mod.TypeBase, val.Number, "Config", mod.Condition("Combat")))
		c.enemyModList.AddMod(newFlagMod("Condition:FrozenByYou", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1869-1872
	{name: "conditionEnemyOnChilledGround", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:OnChilledGround", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:Chilled", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1873-1876
	{name: "conditionEnemyBrittle", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Brittle", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:BrittleConfig", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1877-1879
	{name: "conditionBrittleEffect", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("BrittleVal", mod.TypeBase, val.Number, "Config", mod.Condition("BrittleConfig")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1880-1883
	{name: "conditionEnemyOnBrittleGround", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Brittle", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:OnBrittleGround", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1884-1887
	{name: "conditionEnemyShocked", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Shocked", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:ShockedConfig", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1888-1890
	{name: "conditionShockEffect", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("ShockVal", mod.TypeBase, val.Number, "Shock", mod.Condition("ShockedConfig")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1891-1893
	{name: "ShockStacks", varType: "count", defaultPlaceholder: configPlaceholder(1), apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Multiplier:ShockStacks", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1894-1897
	{name: "conditionEnemyElectrocuted", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Electrocuted", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:Immobilised", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1898-1901
	{name: "conditionEnemyOnShockedGround", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Shocked", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:OnShockedGround", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1902-1905
	{name: "conditionEnemySapped", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Sapped", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:SappedConfig", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1906-1908
	{name: "conditionSapEffect", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("SapVal", mod.TypeBase, val.Number, "Sap", mod.Condition("SappedConfig")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1909-1912
	{name: "conditionEnemyOnSappedGround", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Sapped", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:OnSappedGround", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1913-1915
	{name: "multiplierFreezeShockIgniteOnEnemy", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:FreezeShockIgniteOnEnemy", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1916-1918
	{name: "conditionEnemyFireExposure", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newMod("FireExposure", mod.TypeBase, 20, "Config", mod.Condition("Effective"), mod.ActorCondition("enemy", "CanApplyFireExposure")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1919-1921
	{name: "conditionEnemyColdExposure", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newMod("ColdExposure", mod.TypeBase, 20, "Config", mod.Condition("Effective"), mod.ActorCondition("enemy", "CanApplyColdExposure")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1922-1924
	{name: "conditionEnemyLightningExposure", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newMod("LightningExposure", mod.TypeBase, 20, "Config", mod.Condition("Effective"), mod.ActorCondition("enemy", "CanApplyLightningExposure")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1925-1927
	{name: "conditionEnemyIsolated", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Isolated", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1928-1930
	{name: "conditionEnemyIntimidated", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Intimidated", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1931-1933
	{name: "conditionEnemyCrushed", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Crushed", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1934-1936
	{name: "conditionNearLinkedTarget", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:NearLinkedTarget", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1937-1939
	{name: "conditionEnemyUnnerved", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:Unnerved", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1940-1942
	{name: "conditionEnemyCriticalWeakness", varType: "check", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(mod.NewFlag("Condition:ApplyCriticalWeakness", val.Boolean).Source("Config").Tag(mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1943-1945
	{name: "enemyCriticalWeaknessStacks", varType: "countAllowZero", defaultPlaceholder: configPlaceholder(10), apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("SelfCritChance", mod.TypeBase, math.Max(math.Min(val.Number, 10), 0), "Critical Weakness", mod.Condition("ApplyCriticalWeakness")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1946-1948
	{name: "conditionEnemyCoveredInAsh", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newMod("CoveredInAshEffect", mod.TypeBase, 20, "Covered in Ash"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1949-1951
	{name: "conditionEnemyCoveredInFrost", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newMod("CoveredInFrostEffect", mod.TypeBase, 20, "Covered in Frost"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1952-1955
	{name: "conditionEnemyHasOpenWeakness", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:EnemyHasOpenWeakness", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1956-1959
	{name: "conditionOpenWeaknessEnemyPresence", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:OpenWeaknessEnemyPresence", "Config", mod.Condition("Combat")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1960-1962
	{name: "conditionEnemyOnConsecratedGround", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:OnConsecratedGround", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1963-1965
	{name: "conditionEnemyHaveEnergyShield", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:HaveEnergyShield", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1966-1970
	{name: "conditionEnemyOnProfaneGround", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:OnProfaneGround", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newMod("CurseEffectOnSelf", mod.TypeIncrease, 10, "Config", mod.Condition("OnProfaneGround")))
		c.enemyModList.AddMod(newMod("SelfCritChance", mod.TypeIncrease, 100, "Config", mod.Condition("OnProfaneGround")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1971-1973
	{name: "multiplierEnemyAffectedByGraspingVines", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.modList.AddMod(newMod("Multiplier:GraspingVinesAffectingEnemy", mod.TypeBase, val.Number, "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1974-1976
	{name: "conditionEnemyOnFungalGround", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:OnFungalGround", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1977-1979
	{name: "conditionEnemyInChillingArea", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:InChillingArea", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1980-1982
	{name: "conditionEnemyInFrostGlobe", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:EnemyInFrostGlobe", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1983-1985
	{name: "enemyConditionHitByFireDamage", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:HitByFireDamage", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1986-1988
	{name: "enemyConditionHitByColdDamage", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:HitByColdDamage", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1989-1991
	{name: "enemyConditionHitByLightningDamage", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:HitByLightningDamage", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1992-1994
	{name: "enemyInRFOrScorchingRay", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.modList.AddMod(newFlagMod("Condition:InRFOrScorchingRay", "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1996-1998
	{name: "conditionBetweenYouAndLinkedTarget", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:BetweenYouAndLinkedTarget", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:1999-2001
	{name: "conditionEnemyFireResZero", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newMod("FireResist", mod.TypeOverride, 0, "Config", mod.Condition("Effective"), mod.ActorCondition("enemy", "HaveTrickstersSmile")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:2002-2004
	{name: "conditionEnemyColdResZero", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newMod("ColdResist", mod.TypeOverride, 0, "Config", mod.Condition("Effective"), mod.ActorCondition("enemy", "HaveTrickstersSmile")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:2005-2007
	{name: "conditionEnemyLightningResZero", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newMod("LightningResist", mod.TypeOverride, 0, "Config", mod.Condition("Effective"), mod.ActorCondition("enemy", "HaveTrickstersSmile")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:2011-2013
	{name: "conditionEnemyRareOrUnique", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("Condition:RareOrUnique", "Config", mod.Condition("Effective")))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:2014-2171
	{name: "enemyIsBoss", varType: "list", defaultState: configString("Pinnacle"), apply: applyEnemyIsBoss},
	//pob2:block:src/Modules/ConfigOptions.lua:2172-2193
	{name: "deliriousPercentage", varType: "list", apply: func(c *configApply, val ConfigValue) {
		if val.String == "20Percent" {
			c.enemyModList.AddMod(newMod("DamageTaken", mod.TypeMore, -16, "20% Delirious"))
			c.enemyModList.AddMod(newMod("Damage", mod.TypeIncrease, 6, "20% Delirious"))
		}
		if val.String == "40Percent" {
			c.enemyModList.AddMod(newMod("DamageTaken", mod.TypeMore, -32, "40% Delirious"))
			c.enemyModList.AddMod(newMod("Damage", mod.TypeIncrease, 12, "40% Delirious"))
		}
		if val.String == "60Percent" {
			c.enemyModList.AddMod(newMod("DamageTaken", mod.TypeMore, -48, "60% Delirious"))
			c.enemyModList.AddMod(newMod("Damage", mod.TypeIncrease, 18, "60% Delirious"))
		}
		if val.String == "80Percent" {
			c.enemyModList.AddMod(newMod("DamageTaken", mod.TypeMore, -64, "80% Delirious"))
			c.enemyModList.AddMod(newMod("Damage", mod.TypeIncrease, 24, "80% Delirious"))
		}
		if val.String == "100Percent" {
			c.enemyModList.AddMod(newMod("DamageTaken", mod.TypeMore, -80, "100% Delirious"))
			c.enemyModList.AddMod(newMod("Damage", mod.TypeIncrease, 30, "100% Delirious"))
		}
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:2194-2196
	{name: "enemyPhysicalReduction", varType: "integer", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("PhysicalDamageReduction", mod.TypeBase, val.Number, "EnemyConfig"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:2197-2199
	{name: "enemyLightningResist", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("LightningResist", mod.TypeBase, val.Number, "EnemyConfig"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:2200-2202
	{name: "enemyColdResist", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("ColdResist", mod.TypeBase, val.Number, "EnemyConfig"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:2203-2205
	{name: "enemyFireResist", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("FireResist", mod.TypeBase, val.Number, "EnemyConfig"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:2206-2208
	{name: "enemyChaosResist", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("ChaosResist", mod.TypeBase, val.Number, "EnemyConfig"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:2209-2211
	{name: "enemyMaxResist", varType: "check", apply: func(c *configApply, _ ConfigValue) {
		c.enemyModList.AddMod(newFlagMod("DoNotChangeMaxResFromConfig", "EnemyConfig"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:2212-2214
	{name: "enemyBlockChance", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("BlockChance", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:2215-2217
	{name: "enemyEvasion", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Evasion", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:2218-2220
	{name: "enemyArmour", varType: "countAllowZero", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("Armour", mod.TypeBase, val.Number, "Config"))
	}},
	//pob2:block:src/Modules/ConfigOptions.lua:2221-2300
	{name: "presetBossSkills", varType: "list", defaultState: configString("None"), apply: applyPresetBossSkills},
	//pob2:block:src/Modules/ConfigOptions.lua:2312-2314
	{name: "enemyMultiplierPvpDamage", varType: "count", apply: func(c *configApply, val ConfigValue) {
		c.enemyModList.AddMod(newMod("MultiplierPvpDamage", mod.TypeBase, val.Number, "Config"))
	}},
}

// applyEnemyIsBoss sets the placeholders the enemy options after it read.
//
//pob2:block:src/Modules/ConfigOptions.lua:2014-2171
func applyEnemyIsBoss(c *configApply, val ConfigValue) {
	unique := func(source mod.Source, name string, modType mod.Type, value float64) {
		c.enemyModList.AddMod(newMod(name, modType, value, source, mod.Condition("Effective")))
	}
	setResists := func(ele float64, set bool) {
		for _, name := range []string{"enemyLightningResist", "enemyColdResist", "enemyFireResist", "enemyChaosResist"} {
			if !set {
				delete(c.placeholder, name)
			} else if name == "enemyChaosResist" {
				c.placeholder[name] = 0
			} else {
				c.placeholder[name] = ele
			}
		}
	}
	setDefences := func(level int) {
		c.placeholder["enemyArmour"] = poe2.MonsterArmourTable[level-1]
		c.placeholder["enemyEvasion"] = poe2.MonsterEvasionTable[level-1]
	}
	commonUnique := func() {
		c.enemyModList.AddMod(newFlagMod("Condition:Unique", "Config", mod.Condition("Effective")))
		c.enemyModList.AddMod(newFlagMod("Condition:RareOrUnique", "Config", mod.Condition("Effective")))
	}
	uniqueMods := func() {
		unique("Unique", "CurseEffectOnSelf", mod.TypeMore, -50)
		unique("Unique", "ExposureEffectOnSelf", mod.TypeMore, -50)
		unique("Unique", "KnockbackDistanceOnSelf", mod.TypeMore, -75)
		unique("Unique", "SlowEffectOnSelf", mod.TypeMore, -50)
		unique("Unique", "MinimumMovementSpeed", mod.TypeBase, 20)
	}
	bossPower := func() {
		c.modList.AddMod(newMod("WarcryPower", mod.TypeBase, 20, "Boss"))
		c.modList.AddMod(newMod("Multiplier:EnemyPower", mod.TypeBase, 20, "Boss"))
	}

	c.placeholder["enemySpeed"] = 700
	c.placeholder["enemyCritChance"] = 5
	c.placeholder["enemyCritDamage"] = poe2.MonsterConstants["base_critical_hit_damage_bonus"]
	switch val.String {
	case "None":
		setResists(0, false)
		setDefences(configEnemyLevel(c.env))
	case "Boss":
		commonUnique()
		uniqueMods()
		unique("Unique", "PoiseThreshold", mod.TypeMore, 500)
		unique("Map Boss", "PoiseThreshold", mod.TypeMore, 213)
		bossPower()
		setResists(30, true)
		setDefences(configEnemyLevel(c.env))
	case "Pinnacle", "Uber":
		commonUnique()
		c.enemyModList.AddMod(newFlagMod("Condition:PinnacleBoss", "Config", mod.Condition("Effective")))
		uniqueMods()
		if val.String == "Uber" {
			c.enemyModList.AddMod(newMod("DamageTaken", mod.TypeMore, -70, "Boss"))
		}
		unique("Unique", "PoiseThreshold", mod.TypeMore, 500)
		unique("Xesht", "PoiseThreshold", mod.TypeMore, 838)
		bossPower()
		setResists(50, true)
		defaultLevel := max(configEnemyLevel(c.env), 82)
		mean := "Pinnacle"
		if val.String == "Uber" {
			mean = "Uber"
		}
		c.placeholder["enemyArmour"] = round(poe2.MonsterArmourTable[defaultLevel-1] * (poe2.BossStats[mean+"ArmourMean"] / 100))
		c.placeholder["enemyEvasion"] = round(poe2.MonsterEvasionTable[defaultLevel-1] * (poe2.BossStats[mean+"EvasionMean"] / 100))
	}
}

// applyPresetBossSkills is presetBossSkills' mods and its enemyDamageType input write; the placeholders it
// sets are only read by the defence estimations (presetBossSkillPlaceholders). The None branch only
// resets a control a non-None preset disabled, which a single load never does.
//
//pob2:block:src/Modules/ConfigOptions.lua:2221-2300
func applyPresetBossSkills(c *configApply, val ConfigValue) {
	if val.String == "None" {
		return
	}
	bossData, name, isUber, ok := presetBossSkill(c.env)
	if !ok {
		return
	}
	if bossData.DamageType != "" {
		c.env.ConfigInput["enemyDamageType"] = ConfigValue{String: bossData.DamageType, IsString: true}
	}

	c.modList.AddMod(newFlagMod("BossSkillActive", "Config"))

	if name == "Atziri Flameblast" && isUber {
		c.enemyModList.AddMod(newMod("Damage", mod.TypeIncrease, 60, "Alluring Abyss Map Mod"))
	}
	if bossData.AdditionalStats != nil {
		additionalStats := bossData.AdditionalStats.Base
		if isUber && bossData.AdditionalStats.Uber != nil {
			additionalStats = bossData.AdditionalStats.Uber
		}
		for _, k := range slices.Sorted(maps.Keys(additionalStats)) {
			if v := additionalStats[k]; v.IsFlag {
				c.enemyModList.AddMod(newFlagMod(k, "BossSkillAdditionalData"))
			} else {
				c.enemyModList.AddMod(newMod(k, mod.TypeBase, v.Value, "BossSkillAdditionalData"))
			}
		}
	}
}
