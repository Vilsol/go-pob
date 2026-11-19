package monstermods

import (
	"math"

	"github.com/Vilsol/go-pob/ttk/enemy"
)

// LevelValue reads a helper skill's stat at a monster level; stat "" reads its cooldown in
// milliseconds. A constant stat is exact. A per-level stat is a range until checked in game: from
// the step reading (the highest row whose level requirement the monster meets, PoB's reading of a
// stat with no interpolation) to the linear one between that row and the next (PoB's reading of
// interpolation 2, CalcTools.lua:215-237).
func (s Skill) LevelValue(stat string, level int) (enemy.Range, bool) {
	for _, c := range s.Constant {
		if c.ID == stat && stat != "" {
			return enemy.Exact(c.Value), true
		}
	}
	type row struct{ req, value float64 }
	var rows []row
	for _, l := range s.Levels {
		v, ok := float64(l.CooldownMs), true
		if stat != "" {
			v, ok = levelStat(l.Stats, stat)
		}
		if ok {
			rows = append(rows, row{float64(l.LevelRequirement), v})
		}
	}
	if len(rows) == 0 {
		return enemy.Range{}, false
	}
	lvl := float64(level)
	at := -1
	for i, r := range rows {
		if r.req <= lvl && (at < 0 || r.req > rows[at].req) {
			at = i
		}
	}
	if at < 0 {
		for i, r := range rows {
			if at < 0 || r.req < rows[at].req {
				at = i
			}
		}
	}
	next := -1
	for i, r := range rows {
		if r.req > rows[at].req && (next < 0 || r.req < rows[next].req) {
			next = i
		}
	}
	step := rows[at].value
	linear := step
	if next >= 0 && lvl > rows[at].req {
		linear = math.Round(step + (rows[next].value-step)*(lvl-rows[at].req)/(rows[next].req-rows[at].req))
	}
	return enemy.Between(step, linear), true
}

func levelStat(stats []SkillStat, id string) (float64, bool) {
	for _, s := range stats {
		if s.ID == id {
			return s.Value, true
		}
	}
	return 0, false
}
