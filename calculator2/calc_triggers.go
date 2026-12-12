package calculator2

import (
	"math"
	"slices"
	"strings"

	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/moddb"
)

// infoMessage, infoMessage2 and infoTrigger are not kept.

// Mods a skill that triggers others grants to the skills it triggers, such as from its quality or supports
//
//pob2:src/Modules/CalcTriggers.lua:21-30
func addTriggerSkillMods(skill, triggerSkill *ActiveSkill) {
	source := mod.Source("Skill:" + triggerSkill.ActiveEffect.GrantedEffect.ID)
	for _, value := range triggerSkill.SkillModList.List(triggerSkill.SkillCfg, "TriggeredSkillMod") {
		var m mod.Mod
		switch v := value.(type) {
		case mod.ExtraSkillMod:
			m = v.Mod
		case *mod.ExtraSkillMod:
			m = v.Mod
		}
		if m == nil {
			continue
		}
		m = m.Clone()
		if m.GetSource() == "" {
			m.Source(source)
		}
		skill.SkillModList.AddMod(m)
	}
}

// No PoE2 granted effect carries grantedEffect.triggered.
//
//pob2:src/Modules/CalcTriggers.lua:32-34
func isTriggered(skill *ActiveSkill) bool {
	return truthy(skill.SkillData["triggeredByUnique"]) || truthy(skill.SkillData["triggered"]) || skill.SkillTypes["InbuiltTrigger"] ||
		skill.SkillTypes["Triggered"] || (skill.ActiveEffect.SrcInstance != nil && skill.ActiveEffect.SrcInstance.Triggered)
}

//pob2:block:src/Modules/CalcTriggers.lua:36
var triggerDmgTypeList = []string{"Physical", "Lightning", "Cold", "Fire", "Chaos"}

// getSkillFlags is the mode's stat set's skill flags, which statSetSkillFlags reads.
//
//pob2:src/Modules/CalcTriggers.lua:41-44
func getSkillFlags(skill *ActiveSkill) map[string]bool {
	return statSetSkillFlags(skill)
}

// PoE2 Meta gems
//
// A meta gem accumulates Energy from its own condition and triggers every skill
// socketed alongside it once Energy reaches maximum while discarding excess energy.
// Maximum Energy is the sum of the Energy cost of each socketed skill, which is
// derived from that skill's total cast time.

// Energy cost of a single skill socketed in a meta gem.
// Modifiers to Total cast time count double towards the cost.
//
//pob2:src/Modules/CalcTriggers.lua:53-62
func calcSocketedSkillEnergy(skill *ActiveSkill) float64 {
	energyPerCastTimeMs, _ := sdNum(skill.SkillData, "energyPerCastTimeMs")
	energyPerSecond := 1000 / energyPerCastTimeMs
	baseCastTime := 0.0
	if skill.ActiveEffect.GrantedEffect.HasCastTime {
		baseCastTime = skill.ActiveEffect.GrantedEffect.CastTime
	}
	addedCastTime := skill.SkillModList.Sum(mod.TypeBase, skill.SkillCfg, "TotalCastTime")
	return float64(baseCastTime*energyPerSecond) + float64(float64(addedCastTime*energyPerSecond)*2)
}

// The meta gem driving the skill currently being calculated
//
//pob2:src/Modules/CalcTriggers.lua:64-75
func findMetaGemSkill(env *Environment, actor *Actor) *ActiveSkill {
	srcInstance := actor.MainSkill.TriggeredBy.SrcInstance
	for _, skill := range env.Player.ActiveSkillList {
		if skill.SkillTypes["Meta"] && skill.SocketGroup == actor.MainSkill.SocketGroup && skill.ActiveEffect.SrcInstance == srcInstance {
			return skill
		}
	}
	return nil
}

// Total Energy needed for one trigger, and the skills that will be triggered.
// Invocations store up to their own maximum Energy and spend the socketed skills' total on each trigger
//
//pob2:src/Modules/CalcTriggers.lua:77-101
func calcMaxEnergy(env *Environment, metaSkill *ActiveSkill, breakdown *[]string) (float64, []*ActiveSkill) {
	isInvocation := metaSkill.SkillTypes["Invocation"]
	maxEnergy := 0.0
	if !isInvocation {
		maxEnergy, _ = sdNum(metaSkill.SkillData, "maxEnergy")
	}
	var triggeredSkills []*ActiveSkill
	for _, skill := range env.Player.ActiveSkillList {
		if _, ok := sdNum(skill.SkillData, "energyPerCastTimeMs"); skill.SocketGroup == metaSkill.SocketGroup && ok && !getSkillFlags(skill)["disable"] {
			triggeredSkills = append(triggeredSkills, skill)
			if truthy(metaSkill.SkillData["maxEnergyFromSocketedSkills"]) || isInvocation {
				energy := calcSocketedSkillEnergy(skill)
				maxEnergy += energy
				if breakdown != nil {
					*breakdown = append(*breakdown, sFormat("+ %.0f ^8(%s)", energy, skill.ActiveEffect.GrantedEffect.Name))
				}
			}
		}
	}
	return maxEnergy, triggeredSkills
}

//pob2:src/Modules/CalcTriggers.lua:103-106
func canHit(skill *ActiveSkill) bool {
	return skill.SkillTypes["Attack"] || skill.SkillTypes["Damage"]
}

//pob2:src/Modules/CalcTriggers.lua:108-117
func sumDamageTypes(output map[string]float64, kind string) float64 {
	total := 0.0
	for _, damageType := range triggerDmgTypeList {
		total += output[damageType+kind]
	}
	return total
}

// Hit damage before mitigation, as used for ailments.
//
//pob2:src/Modules/CalcTriggers.lua:119-134
func unmitigatedDamage(actor *Actor, kind string, skillData map[string]any) float64 {
	if actor.OutputMainHand != nil || actor.OutputOffHand != nil {
		mainHand := 0.0
		if actor.OutputMainHand != nil {
			mainHand = sumDamageTypes(actor.OutputMainHand, kind)
		}
		offHand := 0.0
		if actor.OutputOffHand != nil {
			offHand = sumDamageTypes(actor.OutputOffHand, kind)
		}
		if mainHand > 0 && offHand > 0 && !truthy(skillData["combinesHitsWhenDualWielding"]) {
			return (mainHand + offHand) / 2
		}
		return mainHand + offHand
	}
	return sumDamageTypes(actor.Output, kind)
}

//pob2:src/Modules/CalcTriggers.lua:136-140
func getMonsterPower(env *Environment) float64 {
	return overrideOr(env.ModDB, "MonsterPower", env.ModDB.Sum(mod.TypeBase, nil, "MonsterPower"))
}

// metaGemEnergy is what a MetaGemEnergyFunc returns: hasEnergy and hasSourceMult false are a nil energyPerEvent and
// sourceEnergyMult.
type metaGemEnergy struct {
	source         *ActiveSkill
	breakdown      []string
	energyPerEvent float64
	eventRate      float64
	sourceMult     float64
	hasEnergy      bool
	hasSourceMult  bool
}

type metaGemEnergyFunc func(env *Environment, scope *triggerScope, actor *Actor, metaData map[string]any, energyMult, maxEnergy float64, config *metaGemConfig, capacity *float64) metaGemEnergy

// sourceEnergyFunc is a MetaGemConfig sourceEnergy: hasEnergy false is a nil energy.
type sourceEnergyFunc func(env *Environment, cachedData *cachedSkillData, metaData map[string]any, config *metaGemConfig, maxAward *float64) (energy, rate float64, breakdown []string, hasEnergy bool)

// metaGemConfig is a MetaGemConfig.
type metaGemConfig struct {
	energy       metaGemEnergyFunc
	sourceCond   func(skill *ActiveSkill) bool
	sourceEnergy sourceEnergyFunc
	// What gains the Energy, used in breakdowns
	eventName  string
	energyStat string
	onCrit     bool
	// Energy beyond maximum counts towards the next trigger instead of being discarded
	keepExcessEnergy bool
	allowFakeHit     bool
}

// Energy gained from our own hits scales with the share of the enemy's Ailment Threshold
// the hit deals, so harder hits generate more
//
//pob2:src/Modules/CalcTriggers.lua:154-176
func calcHitEnergy(env *Environment, cachedData *cachedSkillData, metaData map[string]any, config *metaGemConfig, maxAward *float64) (float64, float64, []string, bool) {
	output := cachedData.Env.Player.Output
	speed, _ := cachedData.hitSpeedOrSpeed()
	rate := speed * outputOrNum(output, "DpsMultiplier", 1)
	if config.onCrit {
		// Critical Hit chance already accounts for missing
		rate = rate * output["CritChance"] / 100
	} else {
		rate = rate * outputOrNum(output, "HitChance", 100) / 100
	}
	kind := "StoredCombinedAvg"
	if config.onCrit {
		kind = "StoredCritAvg"
	}
	damage := unmitigatedDamage(cachedData.Env.Player, kind, cachedData.ActiveSkill.SkillData)
	power := getMonsterPower(env)
	award := math.Inf(1)
	if maxAward != nil {
		award = *maxAward
	}
	energyStat, _ := sdNum(metaData, config.energyStat)
	// Base Energy per hit is capped at Monster Power
	return luaMin(luaMin(energyStat*power*damage/output["EnemyAilmentThreshold"], power), award), rate, nil, true
}

// outputOrNum is `output[key] or fallback`.
func outputOrNum(output map[string]float64, key string, fallback float64) float64 {
	if v, ok := output[key]; ok {
		return v
	}
	return fallback
}

// Sustained Freezes per second from evenly spaced hits. A Frozen target gains no buildup. Each Freeze resets
// buildup and adds a penalty that lasts its full duration, dividing buildup by 1 + the sum of active penalties
//
//pob2:src/Modules/CalcTriggers.lua:178-216
func calcFreezeRate(hitRate, buildup, frozenTime float64) float64 {
	penalty := gameConstant("FreezeThresholdModifier") / 100
	penaltyDuration := gameConstant("FreezeModifierDuration")
	// We skip the first Freezes, where fewer penalties stack so that we can measure the sustained
	// freeze rate
	skippedFreezes, measuredFreezes := 32, 32
	var expiries []float64
	hit, measureStart := 0.0, 0.0
	for freeze := 1; freeze <= skippedFreezes+measuredFreezes; freeze++ {
		if freeze == skippedFreezes+1 {
			measureStart = hit
		}
		expiries = append(expiries, hit/hitRate+penaltyDuration)
		hit += luaMax(math.Ceil(float64(frozenTime*hitRate)-1e-9), 1)
		total := 0.0
		for {
			for len(expiries) > 0 && expiries[0]*hitRate <= hit+1e-9 {
				expiries = expiries[1:]
			}
			perHit := buildup / (1 + float64(penalty*float64(len(expiries))))
			needed := math.Ceil((100-total)/perHit - 1e-9)
			// Hits before the next penalty expires all use the same threshold
			available := math.Inf(1)
			if len(expiries) > 0 {
				available = math.Ceil(float64(expiries[0]*hitRate) - hit - 1e-9)
			}
			if needed <= available {
				hit = hit + needed - 1
				break
			}
			total += float64(available * perHit)
			hit += available
		}
	}
	return float64(measuredFreezes) * hitRate / (hit - measureStart)
}

// luaMax is LuaJIT's math.max of two numbers: b where either is NaN.
func luaMax(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// Energy per Elemental Ailment inflicted with hits, averaged over the Ailments the skill inflicts
//
//pob2:src/Modules/CalcTriggers.lua:218-270
func calcAilmentEnergy(env *Environment, cachedData *cachedSkillData, metaData map[string]any, _ *metaGemConfig, maxAward *float64) (float64, float64, []string, bool) {
	// TODO: fake hit Ignites only apply once Flammability reaches 50%: https://www.poe2wiki.net/wiki/Fake_hit
	output := cachedData.Env.Player.Output
	speed, _ := cachedData.hitSpeedOrSpeed()
	hitRate := speed * outputOrNum(output, "DpsMultiplier", 1) * outputOrNum(output, "HitChance", 100) / 100
	if hitRate <= 0 {
		return 0, 0, nil, false
	}
	power := getMonsterPower(env)
	shockRate := hitRate * output["ShockChance"] / 100
	igniteRate := hitRate * output["IgniteChancePerHit"] / 100
	freezeRate, frozenTime := 0.0, 0.0
	if output["FreezeBuildupAvg"] > 0 {
		frozenTime = gameConstant("FreezeDuration") * outputOrNum(output, "FreezeDurationMod", 1)
		freezeRate = calcFreezeRate(hitRate, output["FreezeBuildupAvg"], frozenTime)
	}
	rate := shockRate + igniteRate + freezeRate
	if rate <= 0 {
		return 0, 0, nil, false
	}
	energyPerPowerOnShock, _ := sdNum(metaData, "energyPerPowerOnShock")
	energyPerPowerOnIgnite, _ := sdNum(metaData, "energyPerPowerOnIgnite")
	energyPerPowerOnFreeze, _ := sdNum(metaData, "energyPerPowerOnFreeze")
	shockEnergy := energyPerPowerOnShock * power
	igniteEnergy := luaMin(energyPerPowerOnIgnite*power*output["IgniteUnmitigatedDamage"]/output["EnemyAilmentThreshold"], power)
	freezeEnergy := energyPerPowerOnFreeze * power
	award := math.Inf(1)
	if maxAward != nil {
		award = *maxAward
	}
	capped := shockEnergy > award || igniteEnergy > award || freezeEnergy > award
	shockEnergy, igniteEnergy, freezeEnergy = luaMin(shockEnergy, award), luaMin(igniteEnergy, award), luaMin(freezeEnergy, award)
	var breakdown []string
	if env.Player.Breakdown != nil {
		breakdown = []string{}
		if shockRate > 0 {
			breakdown = append(breakdown, sFormat("^8%.2f Shocks per second, %.2f base Energy each (Monster Power)", shockRate, shockEnergy))
		}
		if igniteRate > 0 {
			breakdown = append(breakdown, sFormat("^8%.2f Ignites per second, %.2f base Energy each (Monster Power x unmitigated Ignite damage / enemy Ailment Threshold, up to Monster Power)", igniteRate, igniteEnergy))
		}
		if freezeRate > 0 {
			breakdown = append(breakdown, sFormat("^8%.2f Freezes per second, %.2f base Energy each (Monster Power x %d)", freezeRate, freezeEnergy, energyPerPowerOnFreeze),
				sFormat("^8(frozen for %.2fs, each Freeze adds %d%% to the Freeze threshold for %ds, stacking)", frozenTime, gameConstant("FreezeThresholdModifier"), gameConstant("FreezeModifierDuration")))
		}
		if capped {
			breakdown = append(breakdown, sFormat("^8(each capped at %.2f base Energy, as no more can be stored)", award))
		}
	}
	return (float64(shockRate*shockEnergy) + float64(igniteRate*igniteEnergy) + float64(freezeRate*freezeEnergy)) / rate, rate, breakdown, true
}

// Only skills used by the player themselves, with the weapon set the triggered skill is used in, can trigger things
//
//pob2:src/Modules/CalcTriggers.lua:272-285
func isUseSource(env *Environment, scope *triggerScope, skill *ActiveSkill, sourceCond func(*ActiveSkill) bool, allowTriggered bool) bool {
	flags := getSkillFlags(skill)
	usedByPlayer := !(skill.SkillTypes["OtherThingUsesSkill"] || skill.SkillTypes["UsedByProxy"] || flags["totem"] || flags["trap"] || flags["mine"])
	weaponSet := 0
	if skill.SocketGroup != nil {
		weaponSet = skill.SocketGroup.UsingSkillSet
	}
	inWeaponSet := weaponSet == 0 || weaponSet == env.WeaponSet
	// Skills whose calculation is waiting on this one can't trigger it, so triggers can't feed each other forever
	limited := scope.limitedSkills != nil && scope.limitedSkills[cacheSkillUUID(skill, env)]
	return (allowTriggered || !isTriggered(skill)) && usedByPlayer && inWeaponSet && !flags["disable"] && !limited && (sourceCond == nil || sourceCond(skill))
}

//pob2:src/Modules/CalcTriggers.lua:287-294
func isHitSource(env *Environment, scope *triggerScope, skill *ActiveSkill, sourceCond func(*ActiveSkill) bool, allowFakeHit, allowTriggered bool) bool {
	return canHit(skill) && (allowFakeHit || !getSkillFlags(skill)["fakeHit"]) && isUseSource(env, scope, skill, sourceCond, allowTriggered)
}

// Source skill calculations, shared by one calculator override's passes
//
//pob2:src/Modules/CalcTriggers.lua:296-314
func getSourceData(env *Environment, scope *triggerScope, skill *ActiveSkill) *cachedSkillData {
	uuid := cacheSkillUUID(skill, env)
	sourceCache := scope.triggerSourceCache
	var cachedData *cachedSkillData
	if sourceCache != nil {
		cachedData = sourceCache[uuid]
	}
	if cachedData == nil {
		if scope.cachedData[uuid] == nil || env.Mode == "CALCULATOR" {
			buildActiveSkill(env, scope, env.Mode, skill, uuid, map[string]bool{cacheSkillUUID(env.Player.MainSkill, env): true})
		}
		cachedData = scope.cachedData[uuid]
		if sourceCache != nil {
			sourceCache[uuid] = cachedData
		}
	}
	return cachedData
}

// Energy gains round down to 0.01
//
//pob2:src/Modules/CalcTriggers.lua:316-322
func roundEnergy(energy, mult float64) float64 {
	return math.Floor(float64(energy*mult*100)+1e-9) / 100
}

// Pick the skill whose hits trigger the meta gem most often.
// Energy beyond maximum is discarded, so sources are compared by trigger rate
//
//pob2:src/Modules/CalcTriggers.lua:323-348
func hitEnergy(env *Environment, scope *triggerScope, _ *Actor, metaData map[string]any, energyMult, maxEnergy float64, config *metaGemConfig, capacity *float64) metaGemEnergy {
	var source *ActiveSkill
	bestEnergy, bestRate, bestTriggerRate, bestSourceMult := 0.0, 0.0, 0.0, 1.0
	var bestBreakdown []string
	for _, skill := range env.Player.ActiveSkillList {
		if isHitSource(env, scope, skill, config.sourceCond, config.allowFakeHit, false) {
			cachedData := getSourceData(env, scope, skill)
			if cachedData != nil {
				sourceSkill := cachedData.ActiveSkill
				sourceMult := sourceSkill.SkillModList.More(sourceSkill.SkillCfg, "EnergyGeneratedFromSkill")
				var maxAward *float64
				if capacity != nil && sourceMult*energyMult > 0 {
					award := *capacity / (sourceMult * energyMult)
					maxAward = &award
				}
				sourceEnergy := config.sourceEnergy
				if sourceEnergy == nil {
					sourceEnergy = calcHitEnergy
				}
				energy, rate, energyBreakdown, hasEnergy := sourceEnergy(env, cachedData, metaData, config, maxAward)
				triggerRate := 0.0
				if hasEnergy {
					if energyPerHit := roundEnergy(energy, sourceMult*energyMult); energyPerHit > 0 {
						triggerRate = rate / math.Ceil(maxEnergy/energyPerHit-1e-9)
					}
				}
				// A source that never triggers, such as one that can't Critically Hit, still beats having none
				if hasEnergy && (triggerRate > bestTriggerRate || source == nil) {
					source, bestEnergy, bestRate, bestTriggerRate, bestBreakdown, bestSourceMult = skill, energy, rate, triggerRate, energyBreakdown, sourceMult
				}
			}
		}
	}
	if source != nil {
		return metaGemEnergy{energyPerEvent: bestEnergy, eventRate: bestRate, source: source, breakdown: bestBreakdown, sourceMult: bestSourceMult, hasEnergy: true, hasSourceMult: true}
	}
	return metaGemEnergy{}
}

// Enemy hit types with the outputs for avoiding them. "Average" uses an equal mix of the first four
//
//pob2:block:src/Modules/CalcTriggers.lua:350-357
var blockHitTypes = []struct{ name, evade, dodge, block string }{
	{name: "Melee", evade: "MeleeEvadeChance", dodge: "EffectiveAttackDodgeChance", block: "EffectiveBlockChance"},
	{name: "Projectile", evade: "ProjectileEvadeChance", dodge: "EffectiveAttackDodgeChance", block: "EffectiveProjectileBlockChance"},
	{name: "Spell", evade: "SpellEvadeChance", dodge: "EffectiveSpellDodgeChance", block: "EffectiveSpellBlockChance"},
	{name: "SpellProjectile", evade: "SpellProjectileEvadeChance", dodge: "EffectiveSpellDodgeChance", block: "EffectiveSpellProjectileBlockChance"},
	{name: "Untyped", block: "EffectiveBlockChance"},
}

// metaDataEnergy is a metaData field a MetaGemEnergyFunc returns as its energy; a nil one finds no source.
func metaDataEnergy(metaData map[string]any, key string, rate float64) metaGemEnergy {
	energy, ok := sdNum(metaData, key)
	return metaGemEnergy{energyPerEvent: energy, eventRate: rate, hasEnergy: ok}
}

//pob2:src/Modules/CalcTriggers.lua:359-380
func blockEnergy(env *Environment, _ *triggerScope, actor *Actor, metaData map[string]any, _, _ float64, _ *metaGemConfig, _ *float64) metaGemEnergy {
	output := actor.Output
	enemySkillTime := output["enemySkillTime"]
	damageCategory := "Average"
	if v, ok := env.ConfigInput["enemyDamageType"]; ok && v.IsString {
		damageCategory = v.String
	}
	if enemySkillTime <= 0 {
		return metaDataEnergy(metaData, "energyOnBlock", 0)
	}
	// Hits that are evaded or dodged can't be blocked
	blockChance, hitTypes := 0.0, 0.0
	for _, hitType := range blockHitTypes {
		if hitType.name == damageCategory || (damageCategory == "Average" && hitType.name != "Untyped") {
			hitChance := (1 - output[hitType.evade]/100) * (1 - output[hitType.dodge]/100)
			blockChance += hitChance * output[hitType.block] / 100
			hitTypes++
		}
	}
	if hitTypes == 0 {
		return metaDataEnergy(metaData, "energyOnBlock", 0)
	}
	return metaDataEnergy(metaData, "energyOnBlock", blockChance/hitTypes/enemySkillTime)
}

//pob2:src/Modules/CalcTriggers.lua:382-385
func isMeleeAttack(skill *ActiveSkill) bool {
	return skill.SkillTypes["Melee"] && skill.SkillTypes["Attack"]
}

//pob2:block:src/Modules/CalcTriggers.lua:399-423
func dodgeRollEnergy(env *Environment, _ *triggerScope, actor *Actor, metaData map[string]any, _, _ float64, _ *metaGemConfig, _ *float64) metaGemEnergy {
	// Roll distance scales with the square root of movement speed, and roll time with the inverse square root of
	// movement and roll speed. Energy is gained at each whole metre, and metres left in a roll after a trigger count towards the next one
	cfg := &moddb.ListCfg{SkillCond: map[string]bool{"DodgeRolledRecently": true}}
	movementSpeed := outputOrNum(actor.Output, "MovementSpeedMod", 1)
	rollSpeed := calcLibMod(env.ModDB, cfg, "DodgeRollSpeed") * movementSpeed
	if env.ModDB.Flag(nil, "Condition:CannotDodgeRoll") || rollSpeed <= 0 {
		return metaDataEnergy(metaData, "energyPerMetreDodgeRolling", 0)
	}
	// Roll distance is truncated to 0.1 metres
	distance := math.Floor(float64(calcLibVal(env.ModDB, "DodgeRollDistance", cfg)*math.Sqrt(movementSpeed)*10)+1e-9) / 10
	metres := math.Floor(distance + 1e-9)
	actionSpeed := outputOrNum(actor.Output, "ActionSpeedMod", 1)
	rollTime := calcLibVal(env.ModDB, "DodgeRollTime", cfg) / math.Sqrt(rollSpeed) / actionSpeed
	// Assumes rolling continuously
	rollsPerSecond := 1 / rollTime
	var breakdown []string
	if actor.Breakdown != nil {
		breakdown = []string{
			sFormat("^8(%d whole metres of a %.2fm roll, %.2f rolls per second)", metres, distance, rollsPerSecond),
			sFormat("^8(%.3fs roll time, 1s / sqrt(%.2f roll speed x movement speed) / %.2f action speed)", rollTime, rollSpeed, actionSpeed),
		}
	}
	energy := metaDataEnergy(metaData, "energyPerMetreDodgeRolling", metres*rollsPerSecond)
	energy.breakdown = breakdown
	return energy
}

//pob2:block:src/Modules/CalcTriggers.lua:424-426
func charmChargeEnergy(env *Environment, _ *triggerScope, _ *Actor, metaData map[string]any, _, _ float64, _ *metaGemConfig, _ *float64) metaGemEnergy {
	return metaDataEnergy(metaData, "energyPerCharmCharge", env.ModDB.Sum(mod.TypeBase, nil, "Multiplier:CharmChargesUsedPerSecond"))
}

// Keyed by the hidden support each meta gem applies to its socketed skills.
// energy returns the Energy gained per event, how often that event happens, and the skill causing it if any.
// Defaults to Energy from the player's hits
//
//pob2:block:src/Modules/CalcTriggers.lua:387-427
var metaGemConfigs = map[string]*metaGemConfig{
	"SupportMetaCastOnCritPlayer":              {eventName: "Critical Hit", energyStat: "energyPerPowerOnCrit", onCrit: true},
	"SupportMetaCastFireSpellOnHitPlayer":      {eventName: "melee Hit", energyStat: "energyPerPowerOnMeleeHit", sourceCond: isMeleeAttack},
	"SupportMetaCastLightningSpellOnHitPlayer": {eventName: "melee Hit", energyStat: "energyPerPowerOnMeleeHit", sourceCond: isMeleeAttack},
	"SupportMetaCastOnElementalAilmentPlayer":  {eventName: "Elemental Ailment", sourceEnergy: calcAilmentEnergy, allowFakeHit: true},
	"SupportElementalInvocationPlayer":         {eventName: "Elemental Ailment", sourceEnergy: calcAilmentEnergy, allowFakeHit: true},
	"SupportMetaCastOnBlockPlayer":             {eventName: "Block", energy: blockEnergy},
	"SupportMetaCastCurseOnBlockPlayer":        {eventName: "Block", energy: blockEnergy},
	"SupportMetaCastOnDodgePlayer":             {eventName: "dodge roll metre", energy: dodgeRollEnergy},
	"SupportMetaCastOnCharmUsePlayer":          {eventName: "Charm Charge", energy: charmChargeEnergy},
}

//pob2:src/Modules/CalcTriggers.lua:429-436
func assumeSelfCast(skill *ActiveSkill, _ string) {
	delete(skill.SkillData, "triggered")
}

//
//pob2:src/Modules/CalcTriggers.lua:438-634
//nolint:gocyclo // mirrors the Lua
func metaGemTriggerHandler(env *Environment, scope *triggerScope, actor *Actor, metaSkill *ActiveSkill, config *metaGemConfig) {
	output := actor.Output
	breakdown := actor.Breakdown
	skill := actor.MainSkill
	triggerName := metaSkill.ActiveEffect.GrantedEffect.Name

	var maxEnergyBreakdown *[]string
	if breakdown != nil {
		maxEnergyBreakdown = &[]string{}
	}
	maxEnergy, triggeredSkills := calcMaxEnergy(env, metaSkill, maxEnergyBreakdown)
	if maxEnergy <= 0 {
		assumeSelfCast(skill, sFormat("%s has no socketed skills that use Energy", triggerName))
		return
	}
	// Invocations keep unspent Energy and are assumed to be used as soon as they can trigger everything once
	isInvocation := metaSkill.SkillTypes["Invocation"]
	keepExcessEnergy := config.keepExcessEnergy || isInvocation
	energyLabel := "maximum Energy"
	if isInvocation {
		energyLabel = "Energy per trigger"
	}
	var capacity *float64
	if isInvocation {
		baseMaxEnergy, _ := sdNum(metaSkill.SkillData, "maxEnergy")
		c := round(baseMaxEnergy * calcLibMod(metaSkill.SkillModList, metaSkill.SkillCfg, "MaximumEnergy"))
		capacity = &c
	}
	if isInvocation && maxEnergy > *capacity {
		assumeSelfCast(skill, sFormat("%s cannot store enough Energy to trigger its socketed skills", triggerName))
		return
	}
	energyMult := calcLibMod(metaSkill.SkillModList, metaSkill.SkillCfg, "EnergyGenerated")
	energyFunc := config.energy
	if energyFunc == nil {
		energyFunc = hitEnergy
	}
	got := energyFunc(env, scope, actor, metaSkill.SkillData, energyMult, maxEnergy, config, capacity)
	if !got.hasEnergy {
		assumeSelfCast(skill, sFormat("No %s Triggering Skill Found", triggerName))
		return
	}
	energyPerEvent, eventRate, source, energyBreakdown, sourceMult := got.energyPerEvent, got.eventRate, got.source, got.breakdown, got.sourceMult
	if !got.hasSourceMult {
		sourceMult = 1
	}

	baseEnergyPerEvent := energyPerEvent
	energyPerEvent = roundEnergy(energyPerEvent, sourceMult*energyMult)
	if energyPerEvent*eventRate <= 0 {
		if source == nil {
			assumeSelfCast(skill, sFormat("%s gains no Energy from %ss", triggerName, config.eventName))
			return
		}
		output["SkillTriggerRate"] = 0
		skill.SkillData["triggered"] = true
		skill.SkillData["triggerRate"] = 0.0
		skill.SkillData["triggerSourceUUID"] = cacheSkillUUID(source, env)
		addTriggerSkillMods(skill, metaSkill)
		if breakdown != nil {
			breakdown.set("SkillTriggerRate", sFormat("%s gains no Energy from %ss with %s", triggerName, config.eventName, source.ActiveEffect.GrantedEffect.Name))
		}
		return
	}
	// Each triggered skill separately rolls to refund half of the Energy it spent, and for Invocations
	// to only consume half of its Energy cost
	refundChance := luaMin(metaSkill.SkillModList.Sum(mod.TypeBase, metaSkill.SkillCfg, "EnergyRefundChance"), 100) / 100
	consumeHalfChance := luaMin(metaSkill.SkillModList.Sum(mod.TypeBase, metaSkill.SkillCfg, "EnergyConsumeHalfChance"), 100) / 100
	refunds := map[float64]float64{0: 1}
	if refundChance > 0 || consumeHalfChance > 0 {
		// calculate all possible combinations of Energy saved and odds for them
		for _, triggeredSkill := range triggeredSkills {
			cost := calcSocketedSkillEnergy(triggeredSkill)
			outcomes := [][2]float64{
				{0, (1 - consumeHalfChance) * (1 - refundChance)},
				{cost / 2, float64(consumeHalfChance*(1-refundChance)) + float64((1-consumeHalfChance)*refundChance)},
				{cost * 3 / 4, consumeHalfChance * refundChance},
			}
			nextRefunds := map[float64]float64{}
			// Go must differ: pairs order, which LuaJIT randomises, is the amount's
			for _, amount := range sortedRefundAmounts(refunds) {
				chance := refunds[amount]
				for _, outcome := range outcomes {
					if outcome[1] > 0 {
						nextRefunds[amount+outcome[0]] += chance * outcome[1]
					}
				}
			}
			refunds = nextRefunds
		}
	}
	// Excess Energy is usually discarded when the meta gem triggers, so each trigger takes a whole
	// number of events. This is correct for meta gems that don't have large variations in energy
	// event size, but it is disabled for e.g. Cast on Elemental Ailment
	events, averageCost := 0.0, 0.0
	for _, refund := range sortedRefundAmounts(refunds) {
		chance := refunds[refund]
		eventsToMax := (maxEnergy - refund) / energyPerEvent
		if keepExcessEnergy {
			events += float64(chance * eventsToMax)
		} else {
			events += float64(chance * math.Ceil(eventsToMax-1e-9))
		}
		averageCost += float64(chance * (maxEnergy - refund))
	}
	output["EnergyPerSecond"] = energyPerEvent * eventRate
	output["MaxEnergy"] = maxEnergy

	// A triggered skill's own cooldown still caps how often it can go off
	triggerRateCap := math.Inf(1)
	cooldown, rounded, _, _, _, _ := calcSkillCooldownUnrounded(skill.SkillModList, skill.SkillCfg, skill.SkillData)
	if cooldown > 0 {
		triggerRateCap = 1 / cooldown
		output["TriggerRateCap"] = triggerRateCap
		if breakdown != nil {
			roundedNote := ""
			if rounded {
				roundedNote = ", rounded up to nearest server tick"
			}
			breakdown.set("TriggerRateCap",
				sFormat("1 / %.3fs ^8(cooldown%s)", cooldown, roundedNote),
				sFormat("= %.2f ^8per second", triggerRateCap))
		}
	}
	// Each use of an Invocation can only trigger as many times as the Energy it can store pays for
	if isInvocation {
		invocationCooldown, invocationRounded, _, _, _, _ := calcSkillCooldownUnrounded(metaSkill.SkillModList, metaSkill.SkillCfg, metaSkill.SkillData)
		triggersPerUse := math.Floor(*capacity/averageCost + 1e-9)
		if invocationCooldown > 0 && triggersPerUse/invocationCooldown < triggerRateCap {
			triggerRateCap = triggersPerUse / invocationCooldown
			output["TriggerRateCap"] = triggerRateCap
			if breakdown != nil {
				roundedNote := ""
				if invocationRounded {
					roundedNote = ", rounded up to nearest server tick"
				}
				breakdown.set("TriggerRateCap",
					sFormat("%d ^8(triggers per use, %.0f stored Energy / %.2f average Energy per trigger)", triggersPerUse, *capacity, averageCost),
					sFormat("/ %.3fs ^8(%s cooldown%s)", invocationCooldown, triggerName, roundedNote),
					sFormat("= %.2f ^8per second", triggerRateCap))
			}
		}
	}

	output["SkillTriggerRate"] = luaMin(eventRate/events, triggerRateCap)
	skill.SkillData["triggered"] = true
	skill.SkillData["triggerRate"] = output["SkillTriggerRate"]
	if source != nil {
		skill.SkillData["triggerSourceUUID"] = cacheSkillUUID(source, env)
	}
	addTriggerSkillMods(skill, metaSkill)

	if breakdown != nil {
		maxEnergyLines := *maxEnergyBreakdown
		if truthy(metaSkill.SkillData["maxEnergyFromSocketedSkills"]) || isInvocation {
			maxEnergyLines = append([]string{"Energy cost of each socketed skill (100 per second of base cast time, 200 per second of added total cast time):"}, maxEnergyLines...)
		}
		maxEnergyLines = append(maxEnergyLines, sFormat("= %.0f ^8(%s)", maxEnergy, energyLabel))
		if isInvocation {
			maxEnergyLines = append(maxEnergyLines, sFormat("^8(%s can store up to %.0f Energy)", triggerName, *capacity))
		}
		breakdown.set("MaxEnergy", maxEnergyLines...)

		var energyLines []string
		if source != nil {
			energyLines = append(energyLines, sFormat("%.2f ^8(base Energy per %s from %s)", baseEnergyPerEvent, config.eventName, source.ActiveEffect.GrantedEffect.Name))
			if energyBreakdown != nil {
				energyLines = append(energyLines, sFormat("^8(average over %ss inflicted)", config.eventName))
				energyLines = append(energyLines, energyBreakdown...)
			} else {
				energyLines = append(energyLines, sFormat("^8(Monster Power x unmitigated %s damage / enemy Ailment Threshold, up to Monster Power)", config.eventName))
			}
			if sourceMult != 1 {
				energyLines = append(energyLines, sFormat("x %.2f ^8(Energy generated by %s)", sourceMult, source.ActiveEffect.GrantedEffect.Name))
			}
		} else {
			energyLines = append(energyLines, sFormat("%.2f ^8(base Energy per %s)", baseEnergyPerEvent, config.eventName))
			energyLines = append(energyLines, energyBreakdown...)
		}
		if energyMult != 1 {
			energyLines = append(energyLines, sFormat("x %.2f ^8(increased Energy gained)", energyMult))
		}
		if sourceMult != 1 || energyMult != 1 {
			energyLines = append(energyLines, sFormat("= %.2f ^8(Energy per %s, rounded down to 0.01)", energyPerEvent, config.eventName))
		}
		energyLines = append(energyLines,
			sFormat("x %.2f ^8(%ss per second)", eventRate, config.eventName),
			sFormat("= %.2f ^8(Energy per second)", output["EnergyPerSecond"]))
		energyEntry := breakdown.set("EnergyPerSecond", energyLines...)
		// Energy modifiers are on the meta gem, not the triggered skill the calcs show
		for _, row := range metaSkill.SkillModList.Tabulate("", metaSkill.SkillCfg, "EnergyGenerated") {
			energyEntry.ModList = append(energyEntry.ModList, BreakdownMod{Mod: row.Mod, Value: row.Value})
		}

		rateLines := []string{sFormat("%.2f ^8(%ss per second)", eventRate, config.eventName)}
		switch {
		case refundChance > 0 || consumeHalfChance > 0:
			var chances []string
			if consumeHalfChance > 0 {
				chances = append(chances, sFormat("%d%% chance per skill to consume half its cost", consumeHalfChance*100))
			}
			if refundChance > 0 {
				chances = append(chances, sFormat("%d%% chance per skill to refund half of the Energy spent", refundChance*100))
			}
			rateLines = append(rateLines, sFormat("/ %.2f ^8(average %ss to reach %.0f %s, %s)", events, config.eventName, maxEnergy, energyLabel, strings.Join(chances, ", ")))
		case keepExcessEnergy:
			rateLines = append(rateLines, sFormat("/ %.2f ^8(%ss to reach %.0f %s, keeping unspent Energy)", events, config.eventName, maxEnergy, energyLabel))
		default:
			rateLines = append(rateLines, sFormat("/ %d ^8(%ss to reach %.0f %s)", events, config.eventName, maxEnergy, energyLabel))
		}
		rateLines = append(rateLines, sFormat("= %.2f ^8per second", eventRate/events))
		if output["SkillTriggerRate"] < eventRate/events {
			rateLines = append(rateLines, sFormat("capped at %.2f ^8(trigger rate cap)", triggerRateCap))
		}
		breakdown.set("SkillTriggerRate", rateLines...)
	}
}

func sortedRefundAmounts(refunds map[float64]float64) []float64 {
	amounts := make([]float64, 0, len(refunds))
	for amount := range refunds {
		amounts = append(amounts, amount)
	}
	slices.Sort(amounts)
	return amounts
}

// Triggers based on how often another skill is used or hits, ported from PoB1's defaultTriggerHandler.
//
//pob2:src/Modules/CalcTriggers.lua:636-645
func defaultComparer(cachedData, sourceData *cachedSkillData) bool {
	cachedSpeed, hasCachedSpeed := cachedData.hitSpeedOrSpeed()
	if sourceData == nil {
		return hasCachedSpeed
	}
	sourceSpeed, _ := sourceData.hitSpeedOrSpeed()
	return hasCachedSpeed && cachedSpeed > sourceSpeed
}

//pob2:src/Modules/CalcTriggers.lua:647-650
func critRate(data *cachedSkillData) float64 {
	speed, _ := data.hitSpeedOrSpeed()
	return speed * data.CritChance
}

// A fast skill that rarely crits triggers less often than a slower one that crits more
//
//pob2:src/Modules/CalcTriggers.lua:652-657
func critComparer(cachedData, sourceData *cachedSkillData) bool {
	return sourceData == nil || critRate(cachedData) > critRate(sourceData)
}

// Only Critical Hits that deal Elemental Damage can trigger
//
//pob2:src/Modules/CalcTriggers.lua:659-665
func elementalCritComparer(cachedData, sourceData *cachedSkillData) bool {
	output := cachedData.Env.Player.Output
	return output["FireHitAverage"]+output["ColdHitAverage"]+output["LightningHitAverage"] > 0 && critComparer(cachedData, sourceData)
}

// Identify the trigger action skill for trigger conditions, take highest Attack Per Second
//
//pob2:src/Modules/CalcTriggers.lua:667-676
func findTriggerSkill(env *Environment, scope *triggerScope, skill, source *ActiveSkill, sourceData *cachedSkillData, comparer func(cachedData, sourceData *cachedSkillData) bool) (*ActiveSkill, *cachedSkillData) {
	cachedData := getSourceData(env, scope, skill)
	if cachedData != nil && comparer(cachedData, sourceData) {
		return skill, cachedData
	}
	return source, sourceData
}

// Replaces PoB1's calcMultiSpellRotationImpact for a single triggered skill.
// Source events during the cooldown are wasted, so the cooldown rounds up to a whole number of events.
// The chance to trigger then adds the expected wait of a geometric distribution, as in PoB1 (#7244)
//
//pob2:src/Modules/CalcTriggers.lua:678-690
func calcCooldownAlignmentImpact(sourceRate, cooldown, chance, noConsumeChance float64) float64 {
	interval := 1 / sourceRate
	eventsPerCooldown := luaMax(math.Ceil(cooldown/interval-1e-9), 1)
	return 1 / (float64((eventsPerCooldown-1)*interval*(1-noConsumeChance)) + float64(interval/chance*100))
}

// triggerConfig is a TriggerConfig.
type triggerConfig struct {
	// Picks the best source, defaults to the fastest
	comparer func(cachedData, sourceData *cachedSkillData) bool
	// Which of the player's hits can trigger
	sourceCond func(skill *ActiveSkill) bool
	// Share of the triggers that use the selected effect
	rateMult func(env *Environment, actor *Actor) (float64, string, bool)
	// Triggers when the source is used, so its hit and Critical Hit chance don't matter
	triggerOnUse bool
	// On kill triggers, shown in the breakdown
	assumingEveryHitKills bool
	// Triggered skill keeps hitting for its duration, overlapping with earlier triggers
	triggerOverlapsDuration bool
	// Only skills supported by the gem that grants the triggered skill can trigger it
	fromSupport bool
	// Skills that are themselves triggered can trigger it
	allowTriggered bool
	// Chance to trigger comes from TriggerChance modifiers, such as ones that need an Ignited enemy
	chanceFromMods bool
}

// Whether a skill is supported by a gem instance, such as the support gem that grants a triggered skill
//
//pob2:src/Modules/CalcTriggers.lua:703-717
func isSupportedBy(skill *ActiveSkill, srcInstance *GemInstance) bool {
	// Skills granted by the same gem, including the triggered skill itself
	if skill.ActiveEffect.SrcInstance == srcInstance {
		return false
	}
	for _, effect := range skill.EffectList {
		if effect.SrcInstance == srcInstance {
			return true
		}
	}
	return false
}

//
//pob2:src/Modules/CalcTriggers.lua:719-935
//nolint:gocyclo // mirrors the Lua
func defaultTriggerHandler(env *Environment, scope *triggerScope, actor *Actor, config *triggerConfig) {
	output := actor.Output
	breakdown := actor.Breakdown
	skill := actor.MainSkill
	skillModList, skillCfg, skillData := skill.SkillModList, skill.SkillCfg, skill.SkillData
	triggerName := skill.ActiveEffect.GrantedEffect.Name

	var source *ActiveSkill
	var sourceData *cachedSkillData
	comparer := config.comparer
	if comparer == nil {
		comparer = defaultComparer
	}
	for _, candidate := range env.Player.ActiveSkillList {
		var isSource bool
		// Skills that trigger on use don't need to Hit, such as Curses and Warcries
		if config.triggerOnUse {
			isSource = isUseSource(env, scope, candidate, config.sourceCond, config.allowTriggered)
		} else {
			isSource = isHitSource(env, scope, candidate, config.sourceCond, false, config.allowTriggered)
		}
		if candidate != skill && isSource && (!config.fromSupport || isSupportedBy(candidate, skill.ActiveEffect.SrcInstance)) {
			source, sourceData = findTriggerSkill(env, scope, candidate, source, sourceData, comparer)
		}
	}
	if source == nil || sourceData == nil {
		assumeSelfCast(skill, sFormat("No %s Triggering Skill Found", triggerName))
		return
	}
	addTriggerSkillMods(skill, source)
	skillData["triggered"] = true
	if config.triggerOverlapsDuration {
		skillData["triggerOverlapsDuration"] = true
	} else {
		delete(skillData, "triggerOverlapsDuration")
	}
	sourceName := source.ActiveEffect.GrantedEffect.Name
	trigRate, hasTrigRate := sourceData.hitSpeedOrSpeed()
	// Once per use, not on each of its hits
	if config.triggerOnUse {
		trigRate, hasTrigRate = sourceData.Speed, sourceData.hasSpeed
	}

	icdr := calcLibMod(skillModList, skillCfg, "CooldownRecovery")
	addedCooldown := skillModList.Sum(mod.TypeBase, skillCfg, "CooldownRecovery")
	baseCooldown, hasBaseCooldown := sdNum(skillData, "cooldown")
	temporalisCooldown := 0.0
	if hasBaseCooldown {
		temporalisCooldown = skillModList.Sum(mod.TypeBase, skillCfg, "CooldownRecoveryFromTemporalis")
	}
	cooldownOverride := skillModList.Override(skillCfg, "CooldownRecovery")
	cooldown, rounded, _, _, noCooldownChance, cooldownAdjusted := calcSkillCooldownUnrounded(skillModList, skillCfg, skillData)
	skillData["ignoresTickRate"] = truthy(skillData["ignoresTickRate"]) || !rounded
	if truthy(skillData["ignoresTickRate"]) {
		cooldown = cooldownAdjusted
	}
	// A chance to not consume the cooldown only matters when averaging cooldowns
	noConsumeChance := 0.0
	if v, ok := env.ConfigInput["cooldownMode"]; ok && v.IsString && v.String == "AVERAGE" {
		noConsumeChance = noCooldownChance
	}

	output["TriggerRateCap"] = math.Inf(1)
	if cooldown != 0 {
		output["TriggerRateCap"] = 1 / (cooldown * (1 - noConsumeChance))
	}

	if breakdown != nil {
		var lines []string
		switch {
		case cooldownOverride != nil:
			lines = append(lines, sFormat("%.2f ^8(hard override of cooldown of %s)", cooldownOverride.Float(), triggerName))
		case cooldownAdjusted == 0:
			lines = append(lines, triggerName+" has no base cooldown or cooldown override")
		default:
			if hasBaseCooldown {
				lines = append(lines, sFormat("%.2f ^8(base cooldown of triggered skill)", baseCooldown))
			} else {
				lines = append(lines, triggerName+" has no base cooldown or cooldown override")
			}
			if addedCooldown != 0 {
				lines = append(lines, sFormat("+ %.2f ^8(flat added cooldown)", addedCooldown))
			}
			if temporalisCooldown != 0 {
				lines = append(lines, sFormat("+ %.2f ^8(seconds to cooldown, minimum 0.1s)", temporalisCooldown))
			}
			lines = append(lines,
				sFormat("/ %.2f ^8(increased/reduced cooldown recovery)", icdr),
				sFormat("= %.4f ^8(final cooldown of triggered skill)", cooldownAdjusted))
		}
		lines = append(lines, "")

		if !truthy(skillData["ignoresTickRate"]) && cooldownAdjusted != 0 {
			lines = append(lines, sFormat("%.3f ^8(adjusted for server tick rate)", cooldown))
			if cooldownOverride == nil {
				unmodifiedCooldown := baseCooldown + addedCooldown + temporalisCooldown
				timeOverBreakpoint := cooldownAdjusted - (cooldown - miscConstant("ServerTickTime"))
				if timeOverBreakpoint < unmodifiedCooldown {
					divNeeded := unmodifiedCooldown / (unmodifiedCooldown - timeOverBreakpoint - (unmodifiedCooldown - cooldownAdjusted))
					extraICDRNeeded := math.Ceil(float64((divNeeded-1)*100)) - float64((icdr-1)*100)
					lines = append(lines, sFormat("^8(extra ICDR of %d%% would reach next breakpoint)", extraICDRNeeded))
				}
			}
			lines = append(lines, "")
		}

		if !hasBaseCooldown && cooldownOverride == nil {
			lines = append(lines, "Assuming cast on every kill/attack/hit")
		} else {
			lines = append(lines, "Trigger rate:")
			if noConsumeChance > 0 {
				lines = append(lines, sFormat("1 / (%.3f * %.2f) ^8(%d%% chance to not consume cooldown)", cooldown, 1-noConsumeChance, noConsumeChance*100))
			} else {
				lines = append(lines, sFormat("1 / %.3f", cooldown))
			}
			lines = append(lines, sFormat("= %.2f ^8per second", output["TriggerRateCap"]))
		}
		breakdown.set("TriggerRateCap", lines...)
	}

	if hasTrigRate {
		output["EffectiveSourceRate"] = trigRate
	}
	if breakdown != nil {
		var lines []string
		if config.assumingEveryHitKills {
			if config.triggerOnUse {
				lines = append(lines, "Assuming every use kills")
			} else {
				lines = append(lines, "Assuming every attack kills")
			}
		}
		rateKind := "attack rate"
		if source.SkillTypes["Spell"] {
			rateKind = "cast rate"
		}
		lines = append(lines,
			sFormat("%.2f ^8(%s %s)", trigRate, sourceName, rateKind),
			sFormat("= %.2f ^8(Effective source rate)", trigRate))
		breakdown.set("EffectiveSourceRate", lines...)
	}

	if hasTrigRate && trigRate != 0 {
		triggerChance := 100.0
		var triggerChanceBreakdown []string
		chanceToTrigger, hasChanceToTrigger := 0.0, false
		if srcInstance := skill.ActiveEffect.SrcInstance; srcInstance != nil && srcInstance.TriggerChance != 0 {
			chanceToTrigger, hasChanceToTrigger = srcInstance.TriggerChance, true
		}
		if config.chanceFromMods {
			chanceToTrigger, hasChanceToTrigger = skillModList.Sum(mod.TypeBase, skillCfg, "TriggerChance"), true
		}

		// Accuracy or Critical Hit chance. Unlike PoB1, Critical Hit chance already includes the hit check,
		// so it replaces hit chance instead of stacking with it
		if (source.SkillTypes["Melee"] || source.SkillTypes["Attack"] || truthy(skillData["triggerOnCrit"])) && !config.triggerOnUse {
			onCrit := truthy(skillData["triggerOnCrit"])
			if onCrit && !hasChanceToTrigger {
				if v, ok := sdNum(skillData, "chanceToTriggerOnCrit"); ok {
					chanceToTrigger, hasChanceToTrigger = v, true
				} else if v, ok := sdNum(sourceData.Env.Player.MainSkill.SkillData, "chanceToTriggerOnCrit"); ok {
					chanceToTrigger, hasChanceToTrigger = v, true
				}
			}
			stat, label := "HitChance", "hit chance"
			chance := sourceData.HitChance
			if onCrit {
				stat, label = "CritChance", "crit chance"
				chance = sourceData.CritChance
			}
			if chance != 100 {
				// Some skills hit with both weapons at the same time. Each weapon rolls accuracy and crit independently
				if env.Player.WeaponData1Type != "" && env.Player.WeaponData2Type != "" && truthy(source.SkillData["doubleHitsWhenDualWielding"]) {
					sourceActor := sourceData.Env.Player
					chance = 100 - (100-sourceActor.OutputMainHand[stat])*(100-sourceActor.OutputOffHand[stat])/100
					label = "effective " + label + " for skills that hit with both weapons"
				}
				triggerChance = triggerChance * chance / 100
				if breakdown != nil {
					triggerChanceBreakdown = append(triggerChanceBreakdown, sFormat("x %.2f%% ^8(%s %s)", chance, sourceName, label))
				}
			}
		}

		if hasChanceToTrigger && chanceToTrigger != 100 {
			triggerChance = triggerChance * chanceToTrigger / 100
			if breakdown != nil {
				triggerChanceBreakdown = append(triggerChanceBreakdown, sFormat("x %.2f%% ^8(chance to trigger)", chanceToTrigger))
			}
		}

		var rateLines []string
		switch {
		case triggerChance <= 0:
			output["SkillTriggerRate"] = 0
			if breakdown != nil {
				rateLines = append([]string{"100% ^8(Base chance)"}, triggerChanceBreakdown...)
				rateLines = append(rateLines, "= 0% ^8(Effective chance to trigger)")
			}
		// If the current triggered skill ignores tick rate use charge based calcs
		case truthy(skillData["ignoresTickRate"]):
			// Unlike PoB1, the chance to trigger applies here too
			output["SkillTriggerRate"] = luaMin(output["TriggerRateCap"], trigRate*triggerChance/100)
			if breakdown != nil {
				rateLines = []string{sFormat("min(%.2f, %.2f * %.2f%%)", output["TriggerRateCap"], trigRate, triggerChance)}
			}
		default:
			output["SkillTriggerRate"] = calcCooldownAlignmentImpact(trigRate, cooldown, triggerChance, noConsumeChance)
			if breakdown != nil {
				rateLines = []string{
					sFormat("%.2f ^8(Effective source rate)", trigRate),
					sFormat("/ %.2f ^8(Estimated impact of cooldown alignment and trigger chance)", luaMax(trigRate/output["SkillTriggerRate"], 1)),
					sFormat("= %.2f ^8per second", output["SkillTriggerRate"]),
				}
				if triggerChance != 100 {
					head := append([]string{"100% ^8(Base chance)"}, triggerChanceBreakdown...)
					head = append(head, sFormat("= %.2f%% ^8(Effective chance to trigger)", triggerChance), "")
					rateLines = append(head, rateLines...)
				}
			}
		}

		if config.rateMult != nil {
			if rateMult, rateMultName, ok := config.rateMult(env, actor); ok && rateMult != 1 {
				output["SkillTriggerRate"] *= rateMult
				if breakdown != nil {
					rateLines = append(rateLines,
						sFormat("x %.2f%% ^8(%s)", rateMult*100, rateMultName),
						sFormat("= %.2f ^8per second", output["SkillTriggerRate"]))
				}
			}
		}
		if breakdown != nil {
			breakdown.set("SkillTriggerRate", rateLines...)
		}
	} else {
		if breakdown != nil {
			breakdown.set("SkillTriggerRate", "The trigger needs to be triggered for any skill to be triggered.")
		}
		output["SkillTriggerRate"] = 0
	}
	skillData["triggerRate"] = output["SkillTriggerRate"]
	output["Speed"] = output["SkillTriggerRate"]
	skillData["triggerSourceUUID"] = cacheSkillUUID(source, env)
}

//pob2:src/Modules/CalcTriggers.lua:937-940
func isSpell(skill *ActiveSkill) bool {
	return skill.SkillTypes["Spell"]
}

//pob2:src/Modules/CalcTriggers.lua:942-945
func isProjectileAttack(skill *ActiveSkill) bool {
	return skill.SkillTypes["Projectile"] && skill.SkillTypes["Attack"]
}

//pob2:block:src/Modules/CalcTriggers.lua:947-951
var elementalExpressionAttributes = map[string]string{
	"Fiery Explosion": "Str",
	"Icy Wave":        "Int",
	"Arcing Bolt":     "Dex",
}

// Each Elemental Expression effect has a chance proportional to its attribute
//
//pob2:block:src/Modules/CalcTriggers.lua:961-971
func elementalExpressionRateMult(_ *Environment, actor *Actor) (float64, string, bool) {
	activeEffect := actor.MainSkill.ActiveEffect
	if activeEffect.StatSet == nil || activeEffect.StatSet.StatSet == nil {
		return 0, "", false
	}
	statSet := activeEffect.StatSet.StatSet
	attribute, ok := elementalExpressionAttributes[statSet.Label]
	if !ok {
		return 0, "", false
	}
	output := actor.Output
	total := output["Str"] + output["Dex"] + output["Int"]
	rateMult := 1.0 / 3
	if total > 0 {
		rateMult = output[attribute] / total
	}
	return rateMult, sFormat("%s chance, %s / total attributes", statSet.Label, attribute), true
}

//pob2:block:src/Modules/CalcTriggers.lua:953-1003
var configTable = map[string]*triggerConfig{
	// Unless the wording excludes them, triggered skills can trigger these. Energy can't be gained from triggered skills
	// Invoker
	"ElementalExpressionTriggeredPlayer": {comparer: critComparer, sourceCond: isMeleeAttack, allowTriggered: true, rateMult: elementalExpressionRateMult},
	// Stormweaver. There is no storm limit, so storms keep hitting for their whole duration and overlap
	"ElementalStormPlayer": {comparer: elementalCritComparer, sourceCond: isSpell, triggerOverlapsDuration: true, allowTriggered: true},
	// Martial Artist. Critical Hits with other Skills
	"HollowResonancePlayer": {comparer: critComparer, allowTriggered: true},
	// Assumes the Buff is active
	"RainOfBladesTriggeredPlayer": {sourceCond: isProjectileAttack, allowTriggered: true},
	// Unique items
	"UniqueBreachLightningBoltPlayer":              {comparer: critComparer, allowTriggered: true},
	"UniqueDuskVigilTriggeredBlazingClusterPlayer": {sourceCond: isSpell, triggerOnUse: true, allowTriggered: true},
	"UniqueEarthboundTriggeredSparkPlayer":         {assumingEveryHitKills: true, chanceFromMods: true, allowTriggered: true},
	// Support gems
	"TriggeredManaFlarePlayer": {fromSupport: true, comparer: critComparer},
	// Impending Doom. Curses you cast yourself trigger it when the Cursed enemy is killed
	"DoomBlastPlayer": {fromSupport: true, triggerOnUse: true, assumingEveryHitKills: true},
	// On each enemy Cursed or in the Warcry's area, assuming a single enemy
	"TriggeredDecayingHexPlayer":        {fromSupport: true, triggerOnUse: true, allowTriggered: true},
	"TriggeredCorruptingCryPlayer":      {fromSupport: true, triggerOnUse: true, allowTriggered: true},
	"TriggeredCorruptingCryTwoPlayer":   {fromSupport: true, triggerOnUse: true, allowTriggered: true},
	"TriggeredCorruptingCryThreePlayer": {fromSupport: true, triggerOnUse: true, allowTriggered: true},
	// On killing an Ignited, Frozen, Pinned or Electrocuted enemy
	"TriggeredFieryDeathPlayer":                    {fromSupport: true, assumingEveryHitKills: true, chanceFromMods: true, allowTriggered: true},
	"TriggeredLightningDetonateDeadPlayer":         {fromSupport: true, assumingEveryHitKills: true, chanceFromMods: true, allowTriggered: true},
	"TriggeredSupportFrozenSpiteIceFragmentPlayer": {fromSupport: true, assumingEveryHitKills: true, chanceFromMods: true, allowTriggered: true},
	"TriggeredBoneShrapnelPlayer":                  {fromSupport: true, assumingEveryHitKills: true, chanceFromMods: true, allowTriggered: true},
	// Melee Strike Skills you use yourself
	"TriggeredVolcanicEruptionPlayer": {fromSupport: true, chanceFromMods: true},
	"TriggeredFanTheFlamesPlayer":     {fromSupport: true, chanceFromMods: true, allowTriggered: true},
	"TriggeredFanTheFlamesPlayerTwo":  {fromSupport: true, chanceFromMods: true, allowTriggered: true},
	"TriggeredBrambleslamPlayer":      {fromSupport: true, triggerOnUse: true, allowTriggered: true},
	"TriggeredCraterPlayer":           {fromSupport: true, triggerOnUse: true, allowTriggered: true},
}

// triggers is calcs.triggers. Go must differ: a nil main skill, which a PoB-PoE2 actor never has, returns.
//
//pob2:src/Modules/CalcTriggers.lua:1012-1036
func triggers(env *Environment, scope *triggerScope, actor *Actor) {
	if actor == nil || actor.MainSkill == nil || getSkillFlags(actor.MainSkill)["disable"] {
		return
	}
	if triggerConfig := configTable[actor.MainSkill.ActiveEffect.GrantedEffect.ID]; triggerConfig != nil {
		defaultTriggerHandler(env, scope, actor, triggerConfig)
		return
	}
	// Only Energy based meta gems are handled here. Other triggers such as Blasphemy keep their own flags
	triggeredBy := actor.MainSkill.TriggeredBy
	if _, ok := sdNum(actor.MainSkill.SkillData, "energyPerCastTimeMs"); triggeredBy == nil || !ok {
		return
	}
	config := metaGemConfigs[triggeredBy.GrantedEffect.ID]
	metaSkill := findMetaGemSkill(env, actor)
	if config != nil && metaSkill != nil {
		metaGemTriggerHandler(env, scope, actor, metaSkill, config)
	} else {
		triggerName := triggeredBy.GrantedEffect.Name
		if metaSkill != nil {
			triggerName = metaSkill.ActiveEffect.GrantedEffect.Name
		}
		assumeSelfCast(actor.MainSkill, sFormat("%s is not supported yet", triggerName))
	}
}
