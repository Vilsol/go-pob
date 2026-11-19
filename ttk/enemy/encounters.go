package enemy

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/Vilsol/go-pob/pob"
)

// EncounterFormat is the version written into every saved list.
const EncounterFormat = 1

// Encounter is one saved enemy setup. Results are never saved.
type Encounter struct {
	Name     string   `json:"name"`
	Enemy    Enemy    `json:"enemy"`
	Mods     []string `json:"mods,omitempty"` // Mods.Id of each monster mod
	Settings Settings `json:"settings"`
	// Map makes the encounter a map index over other encounters of the same list.
	Map []MapLine `json:"map,omitempty"`
}

// MapLine is one line of a map index.
type MapLine struct {
	Kind      string  `json:"kind"`                // "pack", "rare", "boss" or "travel"
	Encounter string  `json:"encounter,omitempty"` // the name of another encounter of the same list
	Count     int     `json:"count,omitempty"`
	Travel    float64 `json:"travel,omitempty"` // seconds of travel before the line
}

// Enemy is a stock enemy, optionally forked with custom values, or a fully custom one.
type Enemy struct {
	Stock   string  `json:"stock,omitempty"`   // StockEntry.ID; "" with Custom is fully custom
	Variety string  `json:"variety,omitempty"` // MonsterVarieties.Id for an ordinary monster; "" is generic
	Level   int     `json:"level,omitempty"`   // area level; 0 takes the stock entry's
	Rarity  string  `json:"rarity,omitempty"`
	MapBoss *bool   `json:"mapBoss,omitempty"` // overrides whether MonsterMapBossDifficulty applies
	Custom  *Custom `json:"custom,omitempty"`  // values edited away from the stock ones
}

// Custom holds the values a user set by hand; nil fields keep the derived value.
type Custom struct {
	Name             string       `json:"name,omitempty"`
	Life             *float64     `json:"life,omitempty"`
	EnergyShield     *float64     `json:"energyShield,omitempty"`
	AilmentThreshold *float64     `json:"ailmentThreshold,omitempty"`
	Armour           *float64     `json:"armour,omitempty"`
	Evasion          *float64     `json:"evasion,omitempty"`
	Resistances      *Resistances `json:"resistances,omitempty"`
}

// Settings are the per-encounter run settings.
type Settings struct {
	Start            string  `json:"start,omitempty"`        // "warm" or "cold"; "" takes the kind's default
	ActionDelay      float64 `json:"actionDelay,omitempty"`  // seconds added to every action
	ReactionTime     float64 `json:"reactionTime,omitempty"` // seconds before flasks and cooldowns are used
	Count            int     `json:"count,omitempty"`        // enemies in a pack
	TargetsPerAction float64 `json:"targetsPerAction,omitempty"`
}

type savedList struct {
	Format     int         `json:"v"`
	Encounters []Encounter `json:"encounters"`
}

// Encode writes a list as one line of JSON; encoding/json escapes every control character.
func Encode(list []Encounter) (string, error) {
	b, err := json.Marshal(savedList{Format: EncounterFormat, Encounters: list})
	if err != nil {
		return "", fmt.Errorf("encoding encounters: %w", err)
	}
	return string(b), nil
}

// Decode reads what Encode wrote. An empty value is an empty list.
func Decode(s string) ([]Encounter, error) {
	if s == "" {
		return nil, nil
	}
	var saved savedList
	if err := json.Unmarshal([]byte(s), &saved); err != nil {
		return nil, fmt.Errorf("decoding encounters: %w", err)
	}
	if saved.Format > EncounterFormat {
		return nil, fmt.Errorf("encounters saved in format %d, newer than %d", saved.Format, EncounterFormat)
	}
	return saved.Encounters, nil
}

// configSetInputs is the input list of config set id: the live one for the active set.
func configSetInputs(b *pob.PathOfBuilding, id int) (*[]pob.Input, error) {
	c := &b.Config
	if len(c.ConfigSets) == 0 {
		if id == 1 {
			return &c.Inputs, nil
		}
		return nil, fmt.Errorf("no config set %d", id)
	}
	i := slices.IndexFunc(c.ConfigSets, func(s pob.ConfigSet) bool { return s.ID == id })
	if i < 0 {
		return nil, fmt.Errorf("no config set %d", id)
	}
	if i == b.ActiveConfigSetIndex() {
		return &c.Inputs, nil
	}
	return &c.ConfigSets[i].Inputs, nil
}

// LoadEncounters reads the list saved in config set id.
//
// Path of Building keeps a config input of any name with a non-empty value through load and save,
// per config set.
//
//pob:block:src/Classes/ConfigTab.lua:844-863,src/Classes/ConfigTab.lua:965-982
func LoadEncounters(b *pob.PathOfBuilding, id int) ([]Encounter, error) {
	inputs, err := configSetInputs(b, id)
	if err != nil {
		return nil, err
	}
	for _, in := range *inputs {
		if in.Name == pob.EncountersInput && in.String != nil {
			return Decode(*in.String)
		}
	}
	return nil, nil
}

// SaveEncounters stores list in config set id. An empty list removes the input, which is what
// Path of Building does with an empty string input on save.
func SaveEncounters(b *pob.PathOfBuilding, id int, list []Encounter) error {
	inputs, err := configSetInputs(b, id)
	if err != nil {
		return err
	}
	*inputs = slices.DeleteFunc(*inputs, func(in pob.Input) bool { return in.Name == pob.EncountersInput })
	if len(list) == 0 {
		return nil
	}
	s, err := Encode(list)
	if err != nil {
		return err
	}
	*inputs = append(*inputs, pob.Input{Name: pob.EncountersInput, String: &s})
	return nil
}

// CopyEncounters appends the encounters of config set from named in names (all when names is nil)
// to config set to. A name already used in to gets the first free numbered suffix. It returns the
// names the copies were saved under.
func CopyEncounters(b *pob.PathOfBuilding, from, to int, names []string) ([]string, error) {
	src, err := LoadEncounters(b, from)
	if err != nil {
		return nil, err
	}
	dst, err := LoadEncounters(b, to)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for _, e := range dst {
		used[e.Name] = true
	}
	var added []string
	for _, e := range src {
		if names != nil && !slices.Contains(names, e.Name) {
			continue
		}
		name := e.Name
		for n := 2; used[name]; n++ {
			name = e.Name + " (" + strconv.Itoa(n) + ")"
		}
		used[name] = true
		c, err := cloneEncounter(e)
		if err != nil {
			return nil, err
		}
		c.Name = name
		dst = append(dst, c)
		added = append(added, name)
	}
	return added, SaveEncounters(b, to, dst)
}

func cloneEncounter(e Encounter) (Encounter, error) {
	raw, err := json.Marshal(e)
	if err != nil {
		return Encounter{}, fmt.Errorf("copying encounter %q: %w", e.Name, err)
	}
	var c Encounter
	if err := json.Unmarshal(raw, &c); err != nil {
		return Encounter{}, fmt.Errorf("copying encounter %q: %w", e.Name, err)
	}
	return c, nil
}
