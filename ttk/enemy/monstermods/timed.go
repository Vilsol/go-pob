package monstermods

import (
	"fmt"
	"slices"

	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/enemy/monstermods/sheet"
)

// Quantity is a resolved number and where it came from.
type Quantity struct {
	Range  enemy.Range `json:"range"`
	Source string      `json:"source"`
}

// TimedEffect is one effect of a timed state. Amount is nil when no source gives it.
type TimedEffect struct {
	Kind    sheet.EffectKind `json:"kind"`
	While   sheet.While      `json:"while"`
	ModName string           `json:"modName,omitempty"`
	ModType mod.Type         `json:"modType,omitempty"`
	Amount  *Quantity        `json:"amount,omitempty"`
	Note    string           `json:"note,omitempty"`
}

// Mod is the enemy mod an EnemyMod effect applies, at the low or high end of its amount.
func (e TimedEffect) Mod(modID string, high bool) (mod.Mod, bool) {
	if e.Kind != sheet.EnemyMod || e.Amount == nil {
		return nil, false
	}
	v := e.Amount.Range.Low
	if high {
		v = e.Amount.Range.High
	}
	return mod.NewFloat(e.ModName, e.ModType, v).Source(mod.Source("Monster mod:" + modID)), true
}

// TimedState is a monster mod as an enemy state the timeline schedules: a cycle, what holds while it
// is active (and while it is not), and its source text. A nil quantity is absent, and Missing says so.
type TimedState struct {
	Mod       string          `json:"mod"`
	Name      string          `json:"name"`
	Relevance sheet.Relevance `json:"relevance"`
	AppliesTo string          `json:"appliesTo"`
	Kind      sheet.Kind      `json:"kind"`
	Period    *Quantity       `json:"period,omitempty"` // seconds from one start to the next
	Active    *Quantity       `json:"active,omitempty"` // seconds each start lasts
	Return    *Quantity       `json:"return,omitempty"` // until depleted: seconds until it returns
	Effects   []TimedEffect   `json:"effects,omitempty"`
	Text      []string        `json:"text"`
	Missing   []string        `json:"missing,omitempty"`
}

// ChangesKillTime reports a sheet relevance that can change the time to kill.
func ChangesKillTime(r sheet.Relevance) bool {
	return r != sheet.None && r != sheet.Unclassified && r != ""
}

// TimedStates resolves the given mods' sheet rows at a monster level. Mods without a sheet row, or
// whose row cannot change the time to kill, have no state.
func (t *Tables) TimedStates(modIDs []string, level int) ([]TimedState, error) {
	var out []TimedState
	for _, id := range modIDs {
		m, ok := t.Mod(id)
		if !ok {
			return nil, fmt.Errorf("no monster mod %q", id)
		}
		row, ok := sheet.For(id)
		if !ok || !ChangesKillTime(row.Relevance) {
			continue
		}
		out = append(out, t.timedState(m, row, level))
	}
	return out, nil
}

func (t *Tables) timedState(m Mod, row sheet.Row, level int) TimedState {
	s := TimedState{
		Mod: m.ID, Name: m.Name, Relevance: row.Relevance, AppliesTo: row.AppliesTo, Kind: row.Schedule.Kind,
		Text: row.Text, Missing: append([]string(nil), row.Unknown...),
	}
	helper := t.Helpers[m.HelperMonster]
	resolve := func(what string, n sheet.Number) *Quantity {
		if n.Absent() {
			s.Missing = append(s.Missing, what+": no source")
			return nil
		}
		if n.Skill == "" {
			return &Quantity{Range: enemy.Exact(n.Value), Source: n.Source}
		}
		skill, ok := helper.Skill(n.Skill)
		if !ok {
			s.Missing = append(s.Missing, what+": helper skill "+n.Skill+" is not in the tables")
			return nil
		}
		r, ok := skill.LevelValue(n.Stat, level)
		stat := n.Stat
		if stat == "" {
			stat = "cooldown"
		}
		if !ok {
			s.Missing = append(s.Missing, what+": "+n.Skill+" has no "+stat)
			return nil
		}
		scale := n.Scale
		if scale == 0 {
			scale = 1
		}
		return &Quantity{Range: r.Map(func(v float64) float64 { return v * scale }), Source: "game data: " + n.Skill + " " + stat}
	}
	if row.Buff != "" {
		s.Missing = append(s.Missing, t.buffCheck(row)...)
	}
	switch row.Schedule.Kind {
	case sheet.Cooldown, sheet.Periodic:
		s.Period = resolve("period", row.Schedule.Period)
		s.Active = resolve("active time", row.Schedule.Active)
	case sheet.UntilDepleted:
		s.Return = resolve("return time", row.Schedule.Return)
	case sheet.Unknown:
		s.Missing = append(s.Missing, "schedule: no source")
	}
	for _, e := range row.Effects {
		s.Effects = append(s.Effects, TimedEffect{
			Kind: e.Kind, While: e.While, ModName: e.ModName, ModType: e.ModType,
			Amount: resolve(string(e.Kind), e.Amount), Note: e.Note,
		})
	}
	return s
}

// buffCheck reports whether a row's buff still carries the stat its numbers were written for.
func (t *Tables) buffCheck(row sheet.Row) []string {
	if t.Buffs == nil {
		return []string{"buff " + row.Buff + ": its stat names wait for " + WaitsBuffDefinitions}
	}
	stats, ok := t.Buffs.Stats(row.Buff)
	if !ok {
		return []string{"buff " + row.Buff + " is not in " + WaitsBuffDefinitions}
	}
	if !slices.Contains(stats, row.BuffStat) {
		return []string{"buff " + row.Buff + " no longer carries " + row.BuffStat}
	}
	return nil
}
