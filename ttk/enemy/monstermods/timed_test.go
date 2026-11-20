package monstermods

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/enemy/monstermods/sheet"
)

func timedState(t *testing.T, id string, level int) TimedState {
	t.Helper()
	states, err := tables(t).TimedStates([]string{id}, level)
	if err != nil || len(states) != 1 {
		t.Fatalf("%s: %d states, %v", id, len(states), err)
	}
	return states[0]
}

func exact(t *testing.T, what string, q *Quantity, want float64, source string) {
	t.Helper()
	if q == nil {
		t.Errorf("%s: absent, want %v", what, want)
		return
	}
	if math.Abs(q.Range.Low-want) > 1e-9 || math.Abs(q.Range.High-want) > 1e-9 || !strings.HasPrefix(q.Source, source) {
		t.Errorf("%s: %v from %q, want %v from %q", what, q.Range, q.Source, want, source)
	}
}

func effect(t *testing.T, s TimedState, kind sheet.EffectKind, while sheet.While) TimedEffect {
	t.Helper()
	for _, e := range s.Effects {
		if e.Kind == kind && e.While == while {
			return e
		}
	}
	t.Fatalf("%s: no %s effect while %s", s.Mod, kind, while)
	return TimedEffect{}
}

const gameData = "game data: "

// TestElevenTimedStates: of the 36 no-stats rows, the eleven that can change kill time are states.
func TestElevenTimedStates(t *testing.T) {
	ids := make([]string, 0, len(sheet.Rows))
	for _, r := range sheet.Rows {
		ids = append(ids, r.Mod)
	}
	states, err := tables(t).TimedStates(ids, 83)
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 11 {
		t.Errorf("%d timed states, want 11", len(states))
	}
	none, err := tables(t).TimedStates([]string{"MonsterModIncreasedLife", "MonsterModIcePrison"}, 83)
	if err != nil || len(none) != 0 {
		t.Errorf("a numeric mod and a mod that does not change kill time give %d states (%v)", len(none), err)
	}
}

func TestTimedStatesFromTables(t *testing.T) {
	charged := timedState(t, "MonsterModGainCharges", 83)
	exact(t, "Charged period", charged.Period, 3, gameData+"EASArchnemesisChargeGeneration cooldown")
	exact(t, "Charged active", charged.Active, 9, sheet.Wiki)

	recovery := timedState(t, "MonsterModHealingAura", 83)
	exact(t, "Recovery period", recovery.Period, 8, gameData+"EASArchnemesisRejuvenatingChargeUp cooldown")
	exact(t, "Recovery regen", effect(t, recovery, sheet.LifeRegen, sheet.WhileActive).Amount, 5, sheet.Wiki)

	consecrate := timedState(t, "MonsterModConsecratedGround", 83)
	exact(t, "Consecrated period", consecrate.Period, 6, gameData+"ArchnemesisConsecrate cooldown")
	exact(t, "Consecrated active", consecrate.Active, 6, gameData+"ArchnemesisConsecrate base_skill_effect_duration")
	exact(t, "Consecrated regen", effect(t, consecrate, sheet.LifeRegen, sheet.WhileActive).Amount, 2, gameData)
	exact(t, "Consecrated curse effect", effect(t, consecrate, sheet.EnemyMod, sheet.WhileActive).Amount, -50, sheet.Wiki)

	cursing := timedState(t, "MonsterModHexingEffigy", 83)
	exact(t, "Cursing period", cursing.Period, 3, gameData)
	exact(t, "Cursing active", cursing.Active, 5, gameData)
	players := make([]float64, 0, len(cursing.Effects))
	for _, e := range cursing.Effects {
		players = append(players, e.Amount.Range.Low)
	}
	if !slices.Equal(players, []float64{-40, -20}) {
		t.Errorf("Cursing player effects %v, want Enfeeble -40 and Temporal Chains -20", players)
	}

	siphon := timedState(t, "MonsterModManaSiphonAura", 83)
	exact(t, "Siphoning mana", effect(t, siphon, sheet.PlayerEffect, sheet.WhileActive).Amount, 10, gameData+"ArchnemesisManaDonut mana_degeneration_per_minute_%")

	barrier := timedState(t, "MonsterModMagmaBarrier", 83)
	if p := effect(t, barrier, sheet.AddedPool, sheet.WhileActive).Amount; p == nil || p.Range != (enemy.Range{Low: 50_000, High: 800_000}) {
		t.Errorf("barrier at 83: %+v, want 50,000 to 800,000", p)
	}
	exact(t, "barrier share", effect(t, barrier, sheet.PoolShare, sheet.WhileActive).Amount, 90, gameData)
	exact(t, "barrier return", barrier.Return, 10, sheet.Wiki)
}

func TestTimedStatesFromTheSheet(t *testing.T) {
	enraging := timedState(t, "MonsterModFrenzied", 83)
	exact(t, "Enraging period", enraging.Period, 9, sheet.Wiki)
	exact(t, "Enraging active", enraging.Active, 5, sheet.Wiki)
	if slices.ContainsFunc(enraging.Missing, func(s string) bool { return strings.Contains(s, "buff archnemesis_rampage") }) {
		t.Errorf("Enraging's buff is in %s and carries its stat, yet: %v", WaitsBuffDefinitions, enraging.Missing)
	}

	fleeing := timedState(t, "MonsterModFleeing", 83)
	exact(t, "Fleeing avoid", effect(t, fleeing, sheet.HitAvoid, sheet.WhileActive).Amount, 75, sheet.Wiki)
	exact(t, "Fleeing DoT taken", effect(t, fleeing, sheet.EnemyMod, sheet.WhileInactive).Amount, -50, sheet.Wiki)

	exact(t, "Baroness's minion life", effect(t, timedState(t, "MonsterModStrongerMinions", 83), sheet.MinionLife, sheet.WhileActive).Amount, 150, sheet.Wiki)

	for _, id := range []string{"MonsterModRevivesMinions", "MonsterModSkeletonZombieSummons"} {
		s := timedState(t, id, 83)
		if s.Period != nil || !slices.Contains(s.Missing, "schedule: no source") {
			t.Errorf("%s: period %v, missing %v; want no schedule and say so", id, s.Period, s.Missing)
		}
	}
}

type fakeBuffs map[string][]string

func (f fakeBuffs) Stats(id string) ([]string, bool) { s, ok := f[id]; return s, ok }

func TestBuffCheck(t *testing.T) {
	tb := *tables(t)
	row, _ := sheet.For("MonsterModFrenzied")
	tb.Buffs = fakeBuffs{row.Buff: {"damage_+%", row.BuffStat}}
	if got := tb.buffCheck(row); len(got) != 0 {
		t.Errorf("a buff with its stat: %v", got)
	}
	tb.Buffs = fakeBuffs{row.Buff: {"damage_+%"}}
	if got := tb.buffCheck(row); len(got) != 1 || !strings.Contains(got[0], "no longer carries") {
		t.Errorf("a buff without its stat: %v", got)
	}
}

// TestTimedEnemyModReachesTheCalc: Enraging's 50% less damage taken halves the hit while active
// (CalcOffence.lua:3535).
func TestTimedEnemyModReachesTheCalc(t *testing.T) {
	e := effect(t, timedState(t, "MonsterModFrenzied", 83), sheet.EnemyMod, sheet.WhileActive)
	m, ok := e.Mod("MonsterModFrenzied", false)
	if !ok {
		t.Fatal("no enemy mod")
	}
	calc := calcFor(t, "spell.xml")
	base := calc.Base().Player.Output["FireHitAverage"]
	got := calc.Calc(&calculator.CalcOverride{EnemyMods: []mod.Mod{m}}).Player.Output["FireHitAverage"]
	if base <= 0 || math.Abs(got/base-0.5) > 1e-9 {
		t.Errorf("hit %v -> %v, want halved", base, got)
	}
}
