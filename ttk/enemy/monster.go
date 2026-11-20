package enemy

import "math"

// Spec is one monster to resolve against the tables.
type Spec struct {
	VarietyID string // "" is a generic monster: life multiplier 100%, every type percent 100%, no energy shield or resistances
	Level     int
	Rarity    Rarity
	InMap     bool // MonsterMapDifficulty applies
	MapBoss   bool // MonsterMapBossDifficulty applies
	// LifeTable marks a variety whose scripts set an additional_life_scaling_index, for when the
	// LifeScaling source is not wired and cannot say so itself.
	LifeTable bool
}

// Stats is a resolved monster before monster mods.
type Stats struct {
	Name             string      `json:"name"`
	Level            int         `json:"level"`
	Rarity           Rarity      `json:"rarity"`
	Life             Range       `json:"life"`
	EnergyShield     float64     `json:"energyShield"`
	AilmentThreshold Range       `json:"ailmentThreshold"`
	Armour           Range       `json:"armour"`
	Evasion          Range       `json:"evasion"`
	Accuracy         Range       `json:"accuracy"`
	Resistances      Resistances `json:"resistances"`
	// Waits names each unpublished table the result would need and did not have.
	Waits []string `json:"waits,omitempty"`
}

var genericType = MonsterType{ID: "", Armour: 100, Evasion: 100, Accuracy: 100}

// Resolve computes a monster's pool and defences. A variety missing from the tables resolves as generic.
func (t *Tables) Resolve(spec Spec, src Sources) Stats {
	v, ok := t.Varieties[spec.VarietyID]
	if !ok {
		v = Variety{Name: "Monster", LifeMultiplier: 100, Type: genericType}
	}
	level := t.Level(spec.Level)
	out := Stats{Name: v.Name, Level: spec.Level, Rarity: spec.Rarity, Resistances: v.Type.Resistances}
	wait := func(table string) {
		for _, w := range out.Waits {
			if w == table {
				return
			}
		}
		out.Waits = append(out.Waits, table)
	}

	scaling := LifeScalingPercents{}
	if spec.InMap {
		scaling.Map = t.Map[spec.Level].LifePercent
	}
	bossAilment := 0
	if spec.MapBoss {
		scaling.MapBoss = t.MapBoss[spec.Level].LifePercent
		bossAilment = t.MapBoss[spec.Level].AilmentThresholdPercent
	}
	readings := []LifeScalingPercents{scaling}
	if ok {
		pct, has, known := src.lifeScaling(v.ID, spec.Level)
		switch {
		case known && has:
			readings = lifeTableReadings(scaling, pct)
		case has || !known && spec.LifeTable:
			wait(WaitsLifeScaling)
		}
	}

	base := BaseLife(level.Life, v.LifeMultiplier)
	rarity := t.RarityLifePercent[spec.Rarity]
	lives := make([]float64, len(readings))
	for i, r := range readings {
		lives[i] = Life(base, rarity, r)
	}
	out.Life = Between(lives...)
	out.EnergyShield = EnergyShield(base, v.Type.EnergyShield, t.EnergyShieldRatio)

	atPercent, atOK := 100, true
	if ok {
		atPercent, atOK = src.ailmentThreshold(v.ID)
	}
	if atOK {
		thresholds := make([]float64, len(readings))
		for i, r := range readings {
			thresholds[i] = AilmentThreshold(level.AilmentThreshold, atPercent, rarity, r, bossAilment)
		}
		out.AilmentThreshold = Between(thresholds...)
	} else {
		wait(WaitsAilmentThreshold)
	}

	out.Armour = Armour(level, v.Type.Armour, t.ArmourGrowth)
	out.Evasion = Evasion(level, v.Type.Evasion)
	out.Accuracy = Accuracy(level, v.Type.Accuracy)
	return out
}

// lifeTableReadings are the three readings of a per-level life table, none checked in game: the
// table ignored (poedb's figure), the table added into the map and map boss rows (the shape
// BlightBossLifeScalingPerLevel shows against the map boss row), and the table added in place of
// the map boss row; each at both ends of the table's reading.
func lifeTableReadings(s LifeScalingPercents, tablePercent Range) []LifeScalingPercents {
	out := make([]LifeScalingPercents, 0, 5)
	out = append(out, s)
	for _, pct := range []float64{tablePercent.Low, tablePercent.High} {
		withTable := s
		withTable.Additional = pct
		noBoss := withTable
		noBoss.MapBoss = 0
		out = append(out, withTable, noBoss)
	}
	return out
}

// DamageTakenMorePercent is the summed final damage-taken percent the given mods grant the monster
// through stats this package reads.
func (t *Tables) DamageTakenMorePercent(modIDs []string) float64 {
	mult := 1.0
	for _, id := range modIDs {
		for _, s := range t.ModStats[id] {
			if s.ID == statUberDamageTaken {
				mult *= 1 + float64(s.Value)/100
			}
		}
	}
	return math.Round((mult-1)*10000) / 100
}

const statUberDamageTaken = "map_monster_damage_taken_+%_final_from_atlas_keystone"
