package pob

import "slices"

// encounterInputs is config set id's input list, the live one for the active set; id 0 is the active set.
func (b *PathOfBuilding) encounterInputs(id int) *[]Input {
	c := &b.Config
	if len(c.ConfigSets) == 0 {
		if id == 0 || id == 1 {
			return &c.Inputs
		}
		return nil
	}
	active := c.activeConfigSetIndex()
	if id == 0 {
		return &c.Inputs
	}
	i := slices.IndexFunc(c.ConfigSets, func(s ConfigSet) bool { return s.ID == id })
	switch {
	case i < 0:
		return nil
	case i == active:
		return &c.Inputs
	default:
		return &c.ConfigSets[i].Inputs
	}
}

// EncounterList is config set configSetID's saved time-to-kill encounters as stored, one line of
// JSON; "" when it has none. 0 reads the active set.
func (b *PathOfBuilding) EncounterList(configSetID int) string {
	inputs := b.encounterInputs(configSetID)
	if inputs == nil {
		return ""
	}
	for _, in := range *inputs {
		if in.Name == EncountersInput && in.String != nil {
			return *in.String
		}
	}
	return ""
}

// SetEncounterList stores line as config set configSetID's encounter list; "" removes it, as Path of
// Building drops an empty string input on save. It reports false when there is no such set.
func (b *PathOfBuilding) SetEncounterList(configSetID int, line string) bool {
	inputs := b.encounterInputs(configSetID)
	if inputs == nil {
		return false
	}
	*inputs = slices.DeleteFunc(*inputs, func(in Input) bool { return in.Name == EncountersInput })
	if line != "" {
		*inputs = append(*inputs, Input{Name: EncountersInput, String: &line})
	}
	return true
}
