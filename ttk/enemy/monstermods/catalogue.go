package monstermods

import (
	"strings"

	"github.com/Vilsol/go-pob/ttk/enemy/monstermods/sheet"
)

// Entry is one monster mod as the page's picker lists it.
type Entry struct {
	ID             string `json:"id"`
	Name           string `json:"name"` // Mods.Name, or the Id when the row has none
	Group          Group  `json:"group"`
	GenerationType int    `json:"generationType"`
	Level          int    `json:"level"`
	// ChangesKillTime: a defensive stat, or a sheet row whose behaviour can change the time to kill.
	ChangesKillTime bool `json:"changesKillTime"`
	// Timed: a sheet row the timeline schedules (a cooldown, a cycle, or a pool that returns).
	Timed bool `json:"timed"`
	// WikiOnly: at least one of its numbers rests on the wiki alone.
	WikiOnly bool `json:"wikiOnly"`
	// Unclassified: a sheet row with no description to classify it by.
	Unclassified bool `json:"unclassified"`
}

// Catalogue lists every monster-domain mod in table order.
func (t *Tables) Catalogue() []Entry {
	out := make([]Entry, 0, len(t.Mods))
	for _, m := range t.Mods {
		e := Entry{ID: m.ID, Name: m.Name, Group: GroupOf(m), GenerationType: m.GenerationType, Level: m.Level}
		if e.Name == "" {
			e.Name = m.ID
		}
		for _, s := range m.Stats {
			if _, ok := defensiveStat(s.ID); ok {
				e.ChangesKillTime = true
			}
		}
		if row, ok := sheet.For(m.ID); ok {
			e.ChangesKillTime = e.ChangesKillTime || ChangesKillTime(row.Relevance)
			e.Unclassified = row.Relevance == sheet.Unclassified
			switch row.Schedule.Kind {
			case sheet.Cooldown, sheet.Periodic, sheet.UntilDepleted:
				e.Timed = ChangesKillTime(row.Relevance)
			}
			e.WikiOnly = wikiOnly(row)
		}
		out = append(out, e)
	}
	return out
}

func wikiOnly(row sheet.Row) bool {
	numbers := make([]sheet.Number, 0, 3+len(row.Effects))
	numbers = append(numbers, row.Schedule.Period, row.Schedule.Active, row.Schedule.Return)
	for _, e := range row.Effects {
		numbers = append(numbers, e.Amount)
	}
	for _, n := range numbers {
		if n.Skill == "" && strings.HasPrefix(n.Source, sheet.Wiki) {
			return true
		}
	}
	return false
}
