package monstermods

import (
	"testing"

	"github.com/Vilsol/go-pob/ttk/enemy"
)

func barrierSkill(t *testing.T) Skill {
	t.Helper()
	tb := tables(t)
	m, _ := tb.Mod("MonsterModMagmaBarrier")
	s, ok := tb.Helpers[m.HelperMonster].Skill("ArchnemesisBubbleShield")
	if !ok {
		t.Fatal("no ArchnemesisBubbleShield")
	}
	return s
}

// TestBarrierSizeRange: the barrier's rows are 50,000 at level 68 and 850,000 at 84, so at 83 the
// step reading is 50,000 and the linear one 50,000 + 800,000 * 15/16 = 800,000.
func TestBarrierSizeRange(t *testing.T) {
	s := barrierSkill(t)
	for _, c := range []struct {
		level int
		want  enemy.Range
	}{
		{83, enemy.Range{Low: 50_000, High: 800_000}},
		{84, enemy.Exact(850_000)},
		{85, enemy.Exact(850_000)},
		{68, enemy.Exact(50_000)},
		{76, enemy.Range{Low: 50_000, High: 450_000}},
		{45, enemy.Exact(7_500)},
	} {
		got, ok := s.LevelValue("quick_guard_damage_absorb_limit", c.level)
		if !ok || got != c.want {
			t.Errorf("level %d: %v (%v), want %v", c.level, got, ok, c.want)
		}
	}
	if got, ok := s.LevelValue("quick_guard_damage_absorbed_%", 83); !ok || got != enemy.Exact(90) {
		t.Errorf("absorbed share %v (%v), want exactly 90", got, ok)
	}
}

// TestBarrierSizeIsFlaggedLinear: the size's StatInterpolations entry is 2, the code PoB reads
// linearly between rows (CalcTools.lua:215-237), so the high end is the table's own reading.
func TestBarrierSizeIsFlaggedLinear(t *testing.T) {
	for _, l := range barrierSkill(t).Levels {
		for _, st := range l.Stats {
			if st.ID == "quick_guard_damage_absorb_limit" && st.Interpolation != 2 {
				t.Errorf("level %d: interpolation %d, want 2", l.Level, st.Interpolation)
			}
		}
	}
}

func TestLevelValueOrdersRows(t *testing.T) {
	s := Skill{Levels: []SkillLevel{
		{Level: 2, LevelRequirement: 60, CooldownMs: 2000},
		{Level: 1, LevelRequirement: 10, CooldownMs: 4000},
		{Level: 3, LevelRequirement: 70, CooldownMs: 1000},
	}}
	for _, c := range []struct {
		level int
		want  enemy.Range
	}{
		{5, enemy.Exact(4000)},
		{35, enemy.Range{Low: 3000, High: 4000}},
		{65, enemy.Range{Low: 1500, High: 2000}},
		{90, enemy.Exact(1000)},
	} {
		if got, _ := s.LevelValue("", c.level); got != c.want {
			t.Errorf("level %d: cooldown %v, want %v", c.level, got, c.want)
		}
	}
}
