package calculator

import (
	"runtime"
	"slices"
	"strconv"

	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/pob"
)

//pob:src/Modules/CalcSetup.lua:497
type CalcOverride struct {
	Conditions     []string
	AddNodes       []int64
	RemoveNodes    []int64
	RepSlotName    string
	RepItem        *Item
	ToggleFlask    *Item
	ToggleTincture *Item
	SocketNodeID   int
	SocketItem     *Item
	AddMods        []mod.Mod

	// Go differs from the Lua here: the fields below have no CalcSetup counterpart. For this calc only they
	// replace saved build state, add enemy mods, replace the table's enemy life or ask for per-hit outputs.
	ConfigInputs  []pob.Input // by name; an Input with no value removes the saved one
	SlotActive    map[string]bool
	GemStages     []GemStage
	EnemyMods     []mod.Mod
	EnemyLife     float64
	PerHitOutputs bool
}

// GemStage indexes the active skill set, both indexes 0-based.
type GemStage struct {
	SocketGroup int
	Gem         int
	Stages      int
}

func (o *CalcOverride) removesNode(id int64) bool {
	if o == nil {
		return false
	}
	for _, r := range o.RemoveNodes {
		if r == id {
			return true
		}
	}
	return false
}

func (o *CalcOverride) removesNodeKey(id string) bool {
	if o == nil || len(o.RemoveNodes) == 0 {
		return false
	}
	n, err := strconv.ParseInt(id, 10, 64)
	return err == nil && o.removesNode(n)
}

type MiscCalculator struct {
	build       *pob.PathOfBuilding
	cache       *EnvironmentCache
	base        *Environment
	usedFullDPS bool
}

//pob:src/Modules/Calcs.lua:89-99
func GetMiscCalculator(build *pob.PathOfBuilding) *MiscCalculator {
	m := &MiscCalculator{build: build, cache: envCache}
	m.base = m.run(nil)
	m.usedFullDPS = len(m.base.Player.SkillDPS) > 0
	return m
}

func (m *MiscCalculator) Base() *Environment {
	return m.base
}

func MiscCalculatorOver(build *pob.PathOfBuilding, c *Calculator) *MiscCalculator {
	if build == nil || c == nil || c.main == nil {
		return nil
	}
	return GetMiscCalculator(build)
}

//pob:src/Modules/Calcs.lua:100-113
func (m *MiscCalculator) Calc(override *CalcOverride) *Environment {
	if override != nil && override.SocketNodeID != 0 {
		if orphans := socketOrphans(m.build, override.SocketNodeID, override.SocketItem); len(orphans) > 0 {
			o := *override
			o.RemoveNodes = append(slices.Clone(o.RemoveNodes), orphans...)
			override = &o
		}
	}
	if override.savesState() {
		return m.over(override.applySavedState).run(override)
	}
	return m.run(override)
}

func (o *CalcOverride) savesState() bool {
	return o != nil && (len(o.ConfigInputs) > 0 || len(o.SlotActive) > 0 || len(o.GemStages) > 0)
}

func (o *CalcOverride) applySavedState(b *pob.PathOfBuilding) {
	if len(o.ConfigInputs) > 0 {
		inputs := slices.Clone(b.Config.Inputs)
		for _, in := range o.ConfigInputs {
			inputs = slices.DeleteFunc(inputs, func(have pob.Input) bool { return have.Name == in.Name })
			if in.Boolean != nil || in.Number != nil || in.String != nil {
				inputs = append(inputs, in)
			}
		}
		b.Config.Inputs = inputs
	}
	if len(o.SlotActive) > 0 && len(b.Items.ItemSets) > 0 {
		b.Items.ItemSets = slices.Clone(b.Items.ItemSets)
		set := &b.Items.ItemSets[activeItemSetIndex(b.Items)]
		set.Slots = slices.Clone(set.Slots)
		for i := range set.Slots {
			if active, ok := o.SlotActive[set.Slots[i].Name]; ok {
				set.Slots[i].Active = active
			}
		}
	}
	if len(o.GemStages) > 0 && len(b.Skills.SkillSets) > 0 {
		b.Skills.SkillSets = slices.Clone(b.Skills.SkillSets)
		setIdx := b.ActiveSkillSetIndex()
		set := &b.Skills.SkillSets[setIdx]
		set.Skills = slices.Clone(set.Skills)
		for _, s := range o.GemStages {
			if s.SocketGroup < 0 || s.SocketGroup >= len(set.Skills) || s.Gem < 0 || s.Gem >= len(set.Skills[s.SocketGroup].Gems) {
				continue
			}
			set.Skills[s.SocketGroup].Gems = slices.Clone(set.Skills[s.SocketGroup].Gems)
			b.SetGemSkillStageCount(setIdx, s.SocketGroup, s.Gem, s.Stages)
		}
	}
}

func (m *MiscCalculator) run(override *CalcOverride) *Environment {
	runtime.Gosched()
	env, cachedPlayerDB, cachedEnemyDB, cachedMinionDB := InitEnvOverride(m.build, m.cache, OutputModeCalculator, override)
	PerformCalc(env)
	fullDPS, fullDotDPS, skills := calcFullDPS(&Calculator{PoB: m.build}, env, OutputModeCalculator, m.cache, env.override, &calcSpecEnv{cachedPlayerDB: cachedPlayerDB, cachedEnemyDB: cachedEnemyDB, cachedMinionDB: cachedMinionDB})
	env.Player.SkillDPS = skills
	env.Player.Output["FullDPS"] = fullDPS
	env.Player.Output["FullDotDPS"] = fullDotDPS
	return env
}

func (o *CalcOverride) enemyLife(tableLife float64) float64 {
	if o != nil && o.EnemyLife > 0 {
		return o.EnemyLife
	}
	return tableLife
}

func (o *CalcOverride) perHit() bool {
	return o != nil && o.PerHitOutputs
}

func setAilmentPerHit(output map[string]float64, ailment string, mult, hitMin, hitMax, critMin, critMax float64) {
	output[ailment+"DPSFromHitMin"] = hitMin * mult
	output[ailment+"DPSFromHitMax"] = hitMax * mult
	output[ailment+"DPSFromCritMin"] = critMin * mult
	output[ailment+"DPSFromCritMax"] = critMax * mult
}
