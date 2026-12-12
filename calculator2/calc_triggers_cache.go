package calculator2

import (
	"slices"
	"strconv"
	"strings"
)

// triggerScope is the state calcs.triggers reads beyond env: GlobalCache.cachedData[env.mode], env.limitedSkills
// and env.triggerSourceCache. Go must differ: PoB's GlobalCache lives for the process until wipeGlobalCache; here
// one lives for a top-level perform and the calculations it starts, as every caller wipes it before calculating.
type triggerScope struct {
	cachedData         map[string]*cachedSkillData
	limitedSkills      map[string]bool
	triggerSourceCache map[string]*cachedSkillData
}

func newTriggerScope() *triggerScope {
	return &triggerScope{cachedData: map[string]*cachedSkillData{}}
}

// cachedSkillData is the CachedSkillData cacheData stores; only the fields calcs.triggers reads are kept.
type cachedSkillData struct {
	ActiveSkill *ActiveSkill
	Env         *Environment

	Speed, HitSpeed, HitChance, CritChance             float64
	hasSpeed, hasHitSpeed, hasHitChance, hasCritChance bool
}

// hitSpeedOrSpeed is `cachedData.HitSpeed or cachedData.Speed`.
func (c *cachedSkillData) hitSpeedOrSpeed() (float64, bool) {
	if c.hasHitSpeed {
		return c.HitSpeed, true
	}
	return c.Speed, c.hasSpeed
}

//pob2:src/Modules/Common.lua:913-938
func cacheSkillUUID(skill *ActiveSkill, env *Environment) string {
	strName := strings.Join(strings.Fields(skill.ActiveEffect.GrantedEffect.Name), "") // strip spaces
	strSlotName := "NO_SLOT"
	if skill.SocketGroup != nil && skill.SocketGroup.Slot != "" {
		strSlotName = strings.Join(strings.Fields(strings.ToUpper(skill.SocketGroup.Slot)), "") // strip spaces
	}
	slotIndx := 1
	groupIdx := 1
	if skill.SocketGroup != nil && skill.SocketGroup.GemList != nil && skill.ActiveEffect.SrcInstance != nil {
		// we compare table addresses rather than names since two of the same gem
		// can be socketed in the same slot
		if idx := slices.Index(skill.SocketGroup.GemList, skill.ActiveEffect.SrcInstance); idx >= 0 {
			slotIndx = idx + 1
		}
	}

	if idx := slices.Index(env.SocketGroupList, skill.SocketGroup); skill.SocketGroup != nil && idx >= 0 {
		groupIdx = idx + 1
	}

	weaponSet := env.WeaponSet
	if skill.SocketGroup != nil && skill.SocketGroup.UsingSkillSet != 0 {
		weaponSet = skill.SocketGroup.UsingSkillSet
	}
	return strName + "_" + strSlotName + "_" + strconv.Itoa(slotIndx) + "_" + strconv.Itoa(groupIdx) + "_WS" + strconv.Itoa(weaponSet)
}

//pob2:src/Modules/Common.lua:959-976
func cacheData(scope *triggerScope, uuid string, env *Environment) {
	output := env.Player.Output
	c := &cachedSkillData{ActiveSkill: env.Player.MainSkill, Env: env}
	c.Speed, c.hasSpeed = output["Speed"]
	c.HitSpeed, c.hasHitSpeed = output["HitSpeed"]
	c.HitChance, c.hasHitChance = output["HitChance"]
	c.CritChance, c.hasCritChance = output["CritChance"]
	scope.cachedData[uuid] = c
}

// buildActiveSkill calculates skill as the main skill of a new env, which caches it.
//
//pob2:src/Modules/Calcs.lua:479-505
func buildActiveSkill(env *Environment, scope *triggerScope, mode string, skill *ActiveSkill, targetUUID string, limitedProcessingFlags map[string]bool) {
	socketGroup := skill.SocketGroup
	skillOverride := env.override
	if socketGroup != nil {
		skillOverride = getSocketGroupOverride(env, env.override, socketGroup)
	}
	fullEnv := initFullDPSEnv(env, mode, skillOverride)
	//pob2:block:src/Modules/Calcs.lua:483
	fullEnv.noBuildBreakdown = true

	// env.limitedSkills contains a map of uuids that should be limited in calculation
	// this is in order to prevent infinite recursion loops
	fullScope := &triggerScope{cachedData: scope.cachedData, limitedSkills: map[string]bool{}}
	for uuid := range scope.limitedSkills {
		fullScope.limitedSkills[uuid] = true
	}
	for uuid := range limitedProcessingFlags {
		fullScope.limitedSkills[uuid] = true
	}

	if targetUUID == "" {
		targetUUID = cacheSkillUUID(skill, env)
	}
	for _, activeSkill := range fullEnv.Player.ActiveSkillList {
		activeSkillUUID := cacheSkillUUID(activeSkill, fullEnv)
		if activeSkillUUID == targetUUID {
			fullEnv.Player.MainSkill = activeSkill
			performScope(fullEnv, fullScope)
			return
		}
	}
}
