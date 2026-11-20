// Package monstermods turns the game's monster modifiers into what a time-to-kill run reads: the
// numeric ones as enemy mods the calc already consumes, a catalogue for the page's picker, and the
// timed and triggered ones as scheduled enemy states. Path of Building has no counterpart; nothing
// here is ported.
package monstermods

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/Vilsol/go-pob-data/loader"
	"github.com/Vilsol/go-pob-data/poe"
)

// Mod is one Mods row of the monster domain.
type Mod struct {
	ID             string
	Name           string
	GenerationType int
	Level          int
	Stats          []Stat
	// HelperMonster is MonsterMetadata: the monster the game spawns to carry the mod's behaviour.
	HelperMonster  string
	GrantsEffects  bool // GrantedEffectsPerLevelKeys is not empty
	BuffTemplate   bool // BuffTemplate or BuffTemplate2 is set
	MonsterOnDeath string
}

// Stat is one stat of a Mods row.
type Stat struct {
	ID  string
	Min int
	Max int
}

// NoStats reports a row whose behaviour no table column carries: no stats, granted effect, buff
// template or on-death monster.
func (m Mod) NoStats() bool {
	return len(m.Stats) == 0 && !m.GrantsEffects && !m.BuffTemplate && m.MonsterOnDeath == ""
}

// Helper is a helper monster's MonsterVarieties row with its granted skills.
type Helper struct {
	Monster string
	Skills  []Skill
}

// Skill is one granted effect with its per-level rows.
type Skill struct {
	ID       string
	Constant []SkillStat // the stat set's constant stats
	Flags    []string    // the stat set's implicit stats
	Levels   []SkillLevel
}

// SkillLevel is one level of a skill: its GrantedEffectsPerLevel and GrantedEffectStatSetsPerLevel rows.
type SkillLevel struct {
	Level            int
	LevelRequirement int // the stat set row's PlayerLevelReq
	CooldownMs       int
	Stats            []SkillStat // float stats, then additional stats, in the row's order
	Flags            []string    // additional boolean stats
}

// SkillStat is one stat value; Interpolation is the row's StatInterpolations entry (0 for a constant).
type SkillStat struct {
	ID            string
	Value         float64
	Interpolation int
}

// Tables holds the monster-domain Mods rows and the helper monsters they name.
type Tables struct {
	Mods    []Mod // table order
	byID    map[string]int
	Helpers map[string]Helper // by MonsterVarieties.Id; a helper monster with no row is absent
	// Buffs is the BuffDefinitions table; nil on a version that does not publish it.
	Buffs BuffDefinitions
}

// Mod is the row of id.
func (t *Tables) Mod(id string) (Mod, bool) {
	i, ok := t.byID[id]
	if !ok {
		return Mod{}, false
	}
	return t.Mods[i], true
}

// Skill finds a helper skill by id.
func (h Helper) Skill(id string) (Skill, bool) {
	for _, s := range h.Skills {
		if s.ID == id {
			return s, true
		}
	}
	return Skill{}, false
}

const modDomainMonster = 3

// Load reads the monster-domain Mods rows of version and the helper monsters they name. It needs
// the full download: the pruned one zeroes the Mods columns read here.
func Load(ctx context.Context, version string, cache loader.AssetCache) (*Tables, error) {
	mods, err := loader.LoadRaw[*poe.Mod](ctx, version, "Mods", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("Mods: %w", err)
	}
	stats, err := loader.LoadRaw[*poe.Stat](ctx, version, "Stats", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("Stats: %w", err)
	}
	varieties, err := loader.LoadRaw[*poe.MonsterVariety](ctx, version, "MonsterVarieties", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("MonsterVarieties: %w", err)
	}
	effects, err := loader.LoadRaw[*poe.GrantedEffect](ctx, version, "GrantedEffects", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("GrantedEffects: %w", err)
	}
	effectLevels, err := loader.LoadRaw[*poe.GrantedEffectsPerLevel](ctx, version, "GrantedEffectsPerLevel", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("GrantedEffectsPerLevel: %w", err)
	}
	statSets, err := loader.LoadRaw[*poe.GrantedEffectStatSet](ctx, version, "GrantedEffectStatSets", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("GrantedEffectStatSets: %w", err)
	}
	statSetLevels, err := loader.LoadRaw[*poe.GrantedEffectStatSetsPerLevel](ctx, version, "GrantedEffectStatSetsPerLevel", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("GrantedEffectStatSetsPerLevel: %w", err)
	}

	statID := func(key int) string {
		if key >= 0 && key < len(stats) {
			return stats[key].ID
		}
		return fmt.Sprintf("stat #%d", key)
	}

	t := &Tables{byID: map[string]int{}, Helpers: map[string]Helper{}}
	for _, m := range mods {
		if m.Domain != modDomainMonster {
			continue
		}
		out := Mod{
			ID: m.ID, Name: m.Name, GenerationType: m.GenerationType, Level: m.Level,
			HelperMonster: m.MonsterMetadata, GrantsEffects: len(m.GrantedEffectsPerLevelKeys) > 0,
			BuffTemplate: m.BuffTemplate != nil || len(m.BuffTemplate2) > 0, MonsterOnDeath: m.MonsterOnDeath,
		}
		keys := []*int{m.StatsKey1, m.StatsKey2, m.StatsKey3, m.StatsKey4, m.StatsKey5, m.StatsKey6}
		mins := []int{m.Stat1Min, m.Stat2Min, m.Stat3Min, m.Stat4Min, m.Stat5Min, m.Stat6Min}
		maxs := []int{m.Stat1Max, m.Stat2Max, m.Stat3Max, m.Stat4Max, m.Stat5Max, m.Stat6Max}
		for i, k := range keys {
			if k != nil {
				out.Stats = append(out.Stats, Stat{ID: statID(*k), Min: mins[i], Max: maxs[i]})
			}
		}
		if _, dup := t.byID[out.ID]; !dup {
			t.byID[out.ID] = len(t.Mods)
			t.Mods = append(t.Mods, out)
		}
	}
	if len(t.Mods) == 0 || t.Mods[0].ID == "" {
		return nil, fmt.Errorf("Mods of %s has no monster-domain rows with an Id (a pruned download?)", version)
	}

	cooldowns := map[[2]int]int{}
	for _, r := range effectLevels {
		cooldowns[[2]int{r.GrantedEffect, r.Level}] = r.Cooldown
	}
	setLevels := map[int][]*poe.GrantedEffectStatSetsPerLevel{}
	for _, r := range statSetLevels {
		setLevels[r.StatSet] = append(setLevels[r.StatSet], r)
	}
	skill := func(key int) Skill {
		e := effects[key]
		s := Skill{ID: e.ID}
		if e.GrantedEffectStatSets >= 0 && e.GrantedEffectStatSets < len(statSets) {
			set := statSets[e.GrantedEffectStatSets]
			for i, k := range set.ConstantStats {
				if i < len(set.ConstantStatsValues) {
					s.Constant = append(s.Constant, SkillStat{ID: statID(k), Value: float64(set.ConstantStatsValues[i])})
				}
			}
			for _, k := range set.ImplicitStats {
				s.Flags = append(s.Flags, statID(k))
			}
		}
		for _, r := range setLevels[e.GrantedEffectStatSets] {
			l := SkillLevel{Level: r.GemLevel, LevelRequirement: r.PlayerLevelReq, CooldownMs: cooldowns[[2]int{key, r.GemLevel}]}
			interp := func(i int) int {
				if i < len(r.StatInterpolations) {
					return r.StatInterpolations[i]
				}
				return 0
			}
			for i, k := range r.FloatStats {
				if i < len(r.FloatStatsValues) {
					l.Stats = append(l.Stats, SkillStat{ID: statID(k), Value: r.FloatStatsValues[i], Interpolation: interp(i)})
				}
			}
			for i, k := range r.AdditionalStats {
				if i < len(r.AdditionalStatsValues) {
					l.Stats = append(l.Stats, SkillStat{ID: statID(k), Value: float64(r.AdditionalStatsValues[i]), Interpolation: interp(len(r.FloatStats) + i)})
				}
			}
			for _, k := range r.AdditionalBooleanStats {
				l.Flags = append(l.Flags, statID(k))
			}
			s.Levels = append(s.Levels, l)
		}
		if len(s.Levels) == 0 {
			// A skill with no stat set rows still has its cooldown rows.
			for _, r := range effectLevels {
				if r.GrantedEffect == key {
					s.Levels = append(s.Levels, SkillLevel{Level: r.Level, LevelRequirement: r.PlayerLevelReq, CooldownMs: r.Cooldown})
				}
			}
		}
		slices.SortFunc(s.Levels, func(a, b SkillLevel) int { return cmp.Compare(a.Level, b.Level) })
		return s
	}

	wanted := map[string]bool{}
	for _, m := range t.Mods {
		if m.HelperMonster != "" {
			wanted[m.HelperMonster] = true
		}
	}
	for _, v := range varieties {
		if !wanted[v.ID] {
			continue
		}
		if _, dup := t.Helpers[v.ID]; dup {
			continue
		}
		h := Helper{Monster: v.ID}
		for _, k := range v.GrantedEffectsKeys {
			if k >= 0 && k < len(effects) {
				h.Skills = append(h.Skills, skill(k))
			}
		}
		t.Helpers[v.ID] = h
	}
	buffs, ok, err := loadBuffs(ctx, version, cache, statID)
	if err != nil {
		return nil, err
	}
	if ok {
		t.Buffs = buffs
	}
	return t, nil
}
