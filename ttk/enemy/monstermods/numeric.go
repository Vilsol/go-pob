package monstermods

import (
	"fmt"

	"github.com/Vilsol/go-pob/mod"
)

// Reach says where a defensive stat lands.
type Reach string

const (
	ReachCalc     Reach = "calc" // an enemy mod the calc reads
	ReachPool     Reach = "pool" // the enemy's pool, which the timeline owns
	ReachNoReader Reach = "none" // nothing in the calc or the timeline reads it yet
)

// DefensiveStat is a monster stat that changes how much damage the enemy takes or how large its
// pool is.
type DefensiveStat struct {
	Stat  string
	Reach Reach
	// For ReachCalc: the enemy mod PoB's calc reads for the property, its value the stat's times Scale.
	ModName  string
	ModType  mod.Type
	ModFlags mod.MFlag
	Scale    float64
	// Reader is the calc line that reads ModName from the enemy, or why nothing does.
	Reader string
}

// Defensive lists every defensive stat the prefix and suffix rows carry at 3.30.
var Defensive = []DefensiveStat{
	{Stat: "base_fire_damage_resistance_%", Reach: ReachCalc, ModName: "FireResist", ModType: mod.TypeBase, Scale: 1, Reader: "CalcOffence.lua:503"},
	{Stat: "base_cold_damage_resistance_%", Reach: ReachCalc, ModName: "ColdResist", ModType: mod.TypeBase, Scale: 1, Reader: "CalcOffence.lua:503"},
	{Stat: "base_lightning_damage_resistance_%", Reach: ReachCalc, ModName: "LightningResist", ModType: mod.TypeBase, Scale: 1, Reader: "CalcOffence.lua:503"},
	{Stat: "base_chaos_damage_resistance_%", Reach: ReachCalc, ModName: "ChaosResist", ModType: mod.TypeBase, Scale: 1, Reader: "CalcOffence.lua:503"},
	{Stat: "base_resist_all_elements_%", Reach: ReachCalc, ModName: "ElementalResist", ModType: mod.TypeBase, Scale: 1, Reader: "CalcOffence.lua:503; SkillStatMap.lua:371"},
	{Stat: "base_additional_physical_damage_reduction_%", Reach: ReachCalc, ModName: "PhysicalDamageReduction", ModType: mod.TypeBase, Scale: 1, Reader: "CalcOffence.lua:3565"},
	{Stat: "base_damage_taken_+%", Reach: ReachCalc, ModName: "DamageTaken", ModType: mod.TypeIncrease, Scale: 1, Reader: "CalcOffence.lua:3534"},
	{Stat: "rare_monster_mod_spell_damage_taken_+%_final", Reach: ReachCalc, ModName: "DamageTaken", ModType: mod.TypeMore, ModFlags: mod.MFlagSpell, Scale: 1, Reader: "CalcOffence.lua:3535, by the skill's Spell flag"},
	{Stat: "monster_base_block_%", Reach: ReachCalc, ModName: "BlockChance", ModType: mod.TypeBase, Scale: 1, Reader: "CalcOffence.lua:2267; SkillStatMap.lua:433"},
	{Stat: "evasion_rating_+%", Reach: ReachCalc, ModName: "Evasion", ModType: mod.TypeIncrease, Scale: 1, Reader: "CalcOffence.lua:2256"},
	{Stat: "hexproof", Reach: ReachCalc, ModName: "Hexproof", ModType: mod.TypeFlag, Scale: 1, Reader: "CalcPerform.lua:2696; ModMap.lua:21"},
	{Stat: "shocked_effect_on_self_+%", Reach: ReachCalc, ModName: "SelfShockEffect", ModType: mod.TypeIncrease, Scale: 1, Reader: "CalcOffence.lua:5483; CalcPerform.lua:3623"},
	{Stat: "base_self_ignite_duration_-%", Reach: ReachCalc, ModName: "SelfIgniteDuration", ModType: mod.TypeIncrease, Scale: -1, Reader: "CalcOffence.lua:5070; SkillStatMap.lua:1513"},

	{Stat: "maximum_life_+%", Reach: ReachPool, Reader: "the calc reads no enemy life increase; the pool is the timeline's"},
	{Stat: "maximum_life_%_to_add_as_maximum_energy_shield", Reach: ReachPool, Reader: "the calc reads no enemy energy shield; the pool is the timeline's"},
	{Stat: "life_regeneration_rate_per_minute_%", Reach: ReachPool, Reader: "the calc reads no enemy regeneration; recovery is the timeline's"},

	{Stat: "global_defences_+%", Reach: ReachNoReader, Reader: "PoB parses it as Defences, and the enemy's armour and evasion read only Armour and Evasion (CalcOffence.lua:2256, 3552)"},
	{Stat: "avoid_damage_%", Reach: ReachNoReader, Reader: "the calc reads no enemy chance to avoid hits"},
	{Stat: "cycling_damage_resistance_%", Reach: ReachNoReader, Reader: "which resistance it raises changes over time, and no table says how"},
	{Stat: "self_take_no_extra_damage_from_critical_strikes", Reach: ReachNoReader, Reader: "PoB reads ReduceCritExtraDamage only on the player (CalcDefence.lua:1657)"},
	{Stat: "self_wither_duration_+%", Reach: ReachNoReader, Reader: "the calc reads no enemy wither duration"},
	{Stat: "energy_shield_delay_-%", Reach: ReachNoReader, Reader: "the enemy's energy shield recharge is not modelled"},
	{Stat: "damage_removed_from_pack_minions_before_life_or_es_%", Reach: ReachNoReader, Reader: "moves damage to pack minions; a pack rule, not a calc input"},
	{Stat: "grant_damage_reduction_%_to_aura_owner_on_death", Reach: ReachNoReader, Reader: "grows as pack members die; a pack rule, not a calc input"},
	{Stat: "maximum_life_+%_granted_to_pack_members_on_death", Reach: ReachNoReader, Reader: "grows as pack members die; a pack rule, not a calc input"},
	{Stat: "cannot_be_damaged_by_things_outside_radius", Reach: ReachNoReader, Reader: "depends on the player's distance, which is not modelled"},
	{Stat: "monster_allies_cannot_take_damage_pulse_owner", Reach: ReachNoReader, Reader: "an immunity window with no duration in the tables"},
	{Stat: "retaliation_godmode_ghost_duration_ms", Reach: ReachNoReader, Reader: "an immunity after death; it does not change the kill"},
}

func defensiveStat(id string) (DefensiveStat, bool) {
	for _, d := range Defensive {
		if d.Stat == id {
			return d, true
		}
	}
	return DefensiveStat{}, false
}

// Pool is what monster mods change about the enemy's pool.
type Pool struct {
	LifeIncreasePercent       float64 `json:"lifeIncreasePercent"`
	LifeAsEnergyShieldPercent float64 `json:"lifeAsEnergyShieldPercent"`
	LifeRegenPercentPerSecond float64 `json:"lifeRegenPercentPerSecond"`
}

// StatValue is one stat of one mod.
type StatValue struct {
	Mod   string `json:"mod"`
	Stat  string `json:"stat"`
	Value int    `json:"value"`
}

// Numeric is what a set of monster mods does to the enemy through their stats.
type Numeric struct {
	EnemyMods []mod.Mod
	Pool      Pool
	// Unread are the defensive stats nothing reads yet; the page lists them beside the result.
	Unread []StatValue
}

// Numeric collects the defensive stats of the given mods. Stats that only change what the monster
// does to the player are left out. Every mod must be a monster-domain row.
func (t *Tables) Numeric(modIDs []string) (Numeric, error) {
	var out Numeric
	for _, id := range modIDs {
		m, ok := t.Mod(id)
		if !ok {
			return Numeric{}, fmt.Errorf("no monster mod %q", id)
		}
		for _, s := range m.Stats {
			d, ok := defensiveStat(s.ID)
			if !ok {
				continue
			}
			v := float64(s.Min)
			switch d.Reach {
			case ReachCalc:
				out.EnemyMods = append(out.EnemyMods, d.mod(v, m))
			case ReachPool:
				switch d.Stat {
				case "maximum_life_+%":
					out.Pool.LifeIncreasePercent += v
				case "maximum_life_%_to_add_as_maximum_energy_shield":
					out.Pool.LifeAsEnergyShieldPercent += v
				case "life_regeneration_rate_per_minute_%":
					out.Pool.LifeRegenPercentPerSecond += v / 60
				}
			case ReachNoReader:
				out.Unread = append(out.Unread, StatValue{Mod: m.ID, Stat: s.ID, Value: s.Min})
			}
		}
	}
	return out, nil
}

func (d DefensiveStat) mod(v float64, m Mod) mod.Mod {
	src := mod.Source("Monster mod:" + m.ID)
	if d.ModType == mod.TypeFlag {
		return mod.NewFlag(d.ModName, v != 0).Source(src)
	}
	out := mod.NewFloat(d.ModName, d.ModType, v*d.Scale).Source(src)
	if d.ModFlags != 0 {
		out = out.Flag(d.ModFlags)
	}
	return out
}
