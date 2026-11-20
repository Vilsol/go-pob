package sim

import (
	"math"
	"strconv"
	"testing"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/ttk/simref"
)

// rotationOutputs is a main skill of 1000 a hit every 0.25 s with a cooldown skill (5000 a use, 0.5 s to use,
// 2 s cooldown, one stored use), an independent skill (800 a use, 1.5 uses a second) and a spam skill.
func rotationOutputs() *Outputs {
	o := synth(1000, 0.25, 1, 0)
	o.Skills = []SkillUse{
		{Name: "Slam", Role: RoleCooldown, DPS: 2500, UsesPerSecond: 0.5, DamagePerUse: 5000, ActionSeconds: 0.5, CooldownSeconds: 2, StoredUses: 1},
		{Name: "Totem", Role: RoleIndependent, DPS: 1200, UsesPerSecond: 1.5, DamagePerUse: 800, StoredUses: 1, PlacementSeconds: 0.4},
		{Name: "Dash", Role: RoleSpam, DPS: 3000, UsesPerSecond: 2, DamagePerUse: 1500, ActionSeconds: 0.5, StoredUses: 1},
	}

	return o
}

// The rotation's convergence case: the cooldown skill comes back every 2 s and is used at the action boundary
// that falls on it, so every 2 s holds one 0.5 s use and six main actions; the independent skill keeps its rate;
// the spam skill is never reached. With a reaction time of 0.1 s the use waits to the next boundary, 2.25 s on.
func TestRotationConverges(t *testing.T) {
	for _, c := range []struct {
		reaction, period float64
	}{{0, 2}, {0.1, 2.25}} {
		sc := Scenario{Rotation: true, ReactionSeconds: c.reaction}
		lk := &StaticLookup{Default: rotationOutputs()}

		r, err := rotationRun(sc, lk, 0, 600)
		if err != nil {
			t.Fatal(err)
		}

		mainShare := (c.period - 0.5) / c.period
		want := []float64{5000 / c.period, 1200, 0}

		for k, w := range want {
			if !near(r.others[k], w, 1e-12) && !(w == 0 && r.others[k] == 0) {
				t.Errorf("reaction %v: skill %d at %v, want %v", c.reaction, k, r.others[k], w)
			}
		}

		if !near(r.hits, 4000*mainShare, 1e-12) {
			t.Errorf("reaction %v: main skill at %v, want %v", c.reaction, r.hits, 4000*mainShare)
		}

		if sum := 4000.0 + 2500 + 1200 + 3000; r.total > sum {
			t.Errorf("reaction %v: the rotation's %v is above Full DPS's sum %v", c.reaction, r.total, sum)
		}
	}
}

// With no skill competing for action time the rotation's rate is Full DPS's sum.
func TestRotationWithoutCompetitionIsTheSum(t *testing.T) {
	o := rotationOutputs()
	o.Skills = o.Skills[1:2]

	r, err := rotationRun(Scenario{Rotation: true}, &StaticLookup{Default: o}, 0, 600)
	if err != nil {
		t.Fatal(err)
	}

	if want := o.DPS() + o.Skills[0].DPS; !near(r.total, want, 1e-12) {
		t.Fatalf("rotation %v, Full DPS's sum %v", r.total, want)
	}
}

// One skill: the rotation is the timeline without it, event for event.
func TestOneSkillRotationIsTheTimeline(t *testing.T) {
	sc := Scenario{PoolDamage: 50000, LifeDamage: 50000, CapSeconds: 600, ActionDelaySeconds: 0.05, Toggles: []Toggle{flask("a", 2, 30, 60, 5)}}
	lk := &StaticLookup{States: map[State]*Outputs{1: synth(1000, 0.25, 0.9, 0.3), 0: scaledOut(synth(1000, 0.25, 0.9, 0.3), 0.6)}}

	plain, err := Run(&sc, lk, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	sc.Rotation = true

	rot, err := Run(&sc, lk, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	if plain.EndSeconds != rot.EndSeconds || plain.Actions != rot.Actions || len(plain.hits) != len(rot.hits) {
		t.Fatalf("rotation of one skill: %v s, %d actions; the timeline %v s, %d actions", rot.EndSeconds, rot.Actions, plain.EndSeconds, plain.Actions)
	}
}

// Gate 4 for the rotation: the reference simulator schedules the same priority list.
func TestRotationAgreesWithTheReference(t *testing.T) {
	for _, sc := range []Scenario{
		{PoolDamage: 60000, LifeDamage: 60000, CapSeconds: 600, Rotation: true},
		{PoolDamage: 90000, LifeDamage: 80000, CapSeconds: 600, Rotation: true, ReactionSeconds: 0.13, ActionDelaySeconds: 0.04},
		{PoolDamage: 90000, LifeDamage: 90000, CapSeconds: 600, Rotation: true, Toggles: []Toggle{flask("a", 3, 20, 40, 4)}},
	} {
		states := map[State]*Outputs{0: scaledOut(rotationOutputs(), 1)}
		if len(sc.Toggles) > 0 {
			states[1] = rotationOutputs()
			states[0] = scaledOut(rotationOutputs(), 0.7)
		}

		for _, o := range states {
			o.Skills = scaledSkills(rotationOutputs().Skills, o.Hands[0].NonCritDamage/1000)
		}

		g := generated{name: "rotation", sc: sc, lookup: &StaticLookup{States: states}}
		g.ref = reference(&g.sc, states)

		tr, err := Run(&g.sc, g.lookup, Expected, 0)
		if err != nil {
			t.Fatal(err)
		}

		ref := simref.Expected(&g.ref, refStep)
		t.Logf("averaged %.4f s (%d actions), reference %.4f s (%d actions)", tr.EndSeconds, tr.Actions, ref.Seconds, ref.Actions)

		if ref.Killed != tr.Killed || math.Abs(ref.Seconds-tr.EndSeconds) > 2*refStep || ref.Actions != tr.Actions {
			t.Errorf("averaged fight %v (%d actions) against the reference's %v (%d actions)", tr.EndSeconds, tr.Actions, ref.Seconds, ref.Actions)
		}
	}
}

func scaledSkills(skills []SkillUse, f float64) []SkillUse {
	out := append([]SkillUse(nil), skills...)
	for k := range out {
		out[k].DPS *= f
		out[k].DamagePerUse *= f
	}

	return out
}

// Roles come from the kind the calc gives each Full DPS entry, not from its name: General's Cry's mirage of the main
// skill carries the main skill's name, a trap and a triggered skill carry no trigger name, and roll-up rows are
// left out.
func TestRotationReadsTheCalcKind(t *testing.T) {
	type entry struct {
		name, part, kind string
		timings          map[string]float64
	}

	entries := []entry{
		{"Cyclone", "", "mirage", map[string]float64{"Speed": 2}},
		{"Cyclone", "", "player", map[string]float64{"HitSpeed": 4}},
		{"Fire Trap", "", "trap", map[string]float64{"Speed": 1.5}},
		{"Searing Bond", "", "totem", map[string]float64{"Speed": 3, "TotemPlacementTime": 0.6}},
		{"Reap", "", "triggered", map[string]float64{"HitSpeed": 1, "SkillTriggerRate": 2.5}},
		{"Leap Slam", "", "player", map[string]float64{"Speed": 1.2}},
		{"Cold Snap", "", "player", map[string]float64{"Speed": 1, "Cooldown": 3}},
		{"Raise Zombie", "Raised Zombie: Default Attack", "minion", map[string]float64{"Speed": 1.4}},
		{"Ball Lightning", "Half Bolts Hitting", "player", map[string]float64{"Speed": 2}},
		{"Best Bleed DPS", "", "rollup", nil},
	}

	env := &calculator.Environment{Player: &calculator.Actor{Output: map[string]float64{"FullDPS": 1}, OutputStrings: map[string]string{}}}

	for i, e := range entries {
		env.Player.SkillDPS = append(env.Player.SkillDPS, calculator.SkillDPS{Name: e.name, SkillPart: e.part, DPS: 100, Count: 1})
		env.Player.OutputStrings["FullDPS"+strconv.Itoa(i)+"Kind"] = e.kind

		for k, v := range e.timings {
			env.Player.Output["FullDPS"+strconv.Itoa(i)+k] = v
		}
	}

	o := Outputs{Skill: "Cyclone"}
	readSkills(&o, env)

	want := []struct {
		name      string
		role      SkillRole
		uses      float64
		placement float64
	}{
		{"Cyclone", RoleIndependent, 2, 0},
		{"Fire Trap", RoleIndependent, 1.5, 0},
		{"Searing Bond", RoleIndependent, 3, 0.6},
		{"Reap", RoleIndependent, 2.5, 0},
		{"Leap Slam", RoleSpam, 1.2, 0},
		{"Cold Snap", RoleCooldown, 1, 0},
		{"Raise Zombie (Raised Zombie: Default Attack)", RoleIndependent, 1.4, 0},
		{"Ball Lightning (Half Bolts Hitting)", RoleSpam, 2, 0},
	}

	if len(o.Skills) != len(want) {
		t.Fatalf("%d skills besides the main one, want %d: %+v", len(o.Skills), len(want), o.Skills)
	}

	for i, w := range want {
		got := o.Skills[i]
		if got.Name != w.name || got.Role != w.role || got.UsesPerSecond != w.uses || got.PlacementSeconds != w.placement {
			t.Errorf("entry %d: %q %s %v/s placed in %v s, want %q %s %v/s placed in %v s", i, got.Name, got.Role, got.UsesPerSecond, got.PlacementSeconds, w.name, w.role, w.uses, w.placement)
		}
	}
}

// On a committed build with Full DPS: the triggered skill and the minion keep PoB's rates, the skills that compete
// for action time without a cooldown are never reached, the main skill keeps its own, and R is their sum.
func TestCommittedRotation(t *testing.T) {
	req, err := Prepare(loadBuild(t, committedBuild("7.xml")), testSetup())
	if err != nil {
		t.Fatal(err)
	}

	if len(req.Rotation) < 3 || req.Rotation[0].Role != result.RoleMain {
		t.Fatalf("rotation %+v", req.Rotation)
	}

	sum, all := 0.0, 0.0

	for _, e := range req.Rotation {
		t.Logf("%-55q %-12s calc %.6g scheduled %.6g", e.Skill, e.Role, e.CalcDPS, e.ScheduledDPS)
		sum += e.ScheduledDPS
		all += e.CalcDPS

		switch e.Role {
		case result.RoleMain, result.RoleIndependent:
			if !near(e.ScheduledDPS, e.CalcDPS, 1e-9) {
				t.Errorf("%s: scheduled %v, the calc's %v", e.Skill, e.ScheduledDPS, e.CalcDPS)
			}
		case result.RoleSpam:
			if e.ScheduledDPS != 0 {
				t.Errorf("%s competes without a cooldown, scheduled at %v", e.Skill, e.ScheduledDPS)
			}
		}
	}

	if !near(sum, req.Reference.RotationDPS, 1e-12) || req.Reference.RotationDPS > all {
		t.Fatalf("R %v, entries sum %v, every skill all the time %v", req.Reference.RotationDPS, sum, all)
	}

	s := mustSimulate(t, req)
	tracks := 0

	for _, tr := range s.Result().Averaged.Tracks {
		if tr.Group == result.TrackActions {
			tracks++
		}
	}

	if tracks != len(req.Rotation) {
		t.Fatalf("%d action tracks for %d rotation entries", tracks, len(req.Rotation))
	}
}

// Gate 5 for the rotation: on a long fight the constant-rate solver agrees with the timeline within 1%.
func TestRotationConstantRate(t *testing.T) {
	sc := Scenario{PoolDamage: 2e6, LifeDamage: 2e6, CapSeconds: 6000, Rotation: true}

	tr, err := Run(&sc, &StaticLookup{Default: rotationOutputs()}, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	cr, err := ConstantRate(&sc, &StaticLookup{Default: rotationOutputs()})
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("timeline %.3f s, constant rate %.3f s", tr.EndSeconds, cr)

	if math.Abs(cr/tr.EndSeconds-1) > 0.01 {
		t.Fatalf("constant rate %v s, timeline %v s", cr, tr.EndSeconds)
	}
}

// The reaction time before a cooldown skill is a delay you set: "Delays you set" holds what it costs the fight,
// the dead time against the same fight with every use pressed the moment it is back, and its waits as spans.
func TestCooldownReactionIsADelayYouSet(t *testing.T) {
	sc := Scenario{PoolDamage: 3e5, LifeDamage: 3e5, CapSeconds: 600, Rotation: true, ReactionSeconds: 0.1}
	lk := &StaticLookup{Default: rotationOutputs()}
	req := request(sc, lk)
	cfg := rotationOutputs()

	entries, err := scheduleRotation(&req.Scenario, lk, cfg, &req.Reference, 0)
	if err != nil {
		t.Fatal(err)
	}

	req.Rotation, req.Skills = entries, cfg.Skills
	f := mustSimulate(t, req).Result().Averaged

	quick := req.Scenario
	quick.ReactionSeconds = 0

	tr, err := Run(&quick, lk, Expected, 0)
	if err != nil {
		t.Fatal(err)
	}

	cost := f.DeadSeconds - tr.EndSeconds
	if cost <= 0.1 {
		t.Fatalf("the reaction time costs %v s; the case needs a cost", cost)
	}

	for _, row := range f.Dead.Rows {
		if row.Cause != CauseDelays {
			continue
		}

		if !near(row.Seconds, cost, 1e-9) || len(row.Spans) == 0 || row.Spans[0].Reason != result.ReasonReaction {
			t.Fatalf("delays you set %v s with spans %+v, want the reaction time's %v s", row.Seconds, row.Spans, cost)
		}

		return
	}

	t.Fatal("no delays row")
}

// "Skills share action time" names each entry the rotation delivers less of than Full DPS sums: the spam skill the
// main skill keeps from action time is a part of the row in proportion to its rate, pool x 3000 / (R x Full DPS),
// and what the cooldown skill takes from the main skill is the rest.
func TestRotationRowNamesWhatIsNotDelivered(t *testing.T) {
	lk := &StaticLookup{Default: rotationOutputs()}
	req := request(Scenario{PoolDamage: 3e5, LifeDamage: 3e5, CapSeconds: 600, Rotation: true}, lk)
	cfg := rotationOutputs()
	full := cfg.DPS() + 2500 + 1200 + 3000
	req.Reference.SidebarDPS, req.Reference.ConfigDPS, req.Reference.Shared = full, full, true

	entries, err := scheduleRotation(&req.Scenario, lk, cfg, &req.Reference, 0)
	if err != nil {
		t.Fatal(err)
	}

	req.Rotation, req.Skills = entries, cfg.Skills
	f := mustSimulate(t, req).Result().Averaged
	r := req.Reference.RotationDPS

	for _, row := range f.Dead.Rows {
		if row.Cause != CauseRotation {
			continue
		}

		parts := map[string]float64{}
		for _, p := range row.Parts {
			parts[p.Label] = p.Seconds
		}

		t.Logf("R %v, parts %v", r, parts)

		removed := f.Dead.StartPoolDamage - f.Dead.EndPoolDamage
		if want := removed * 3000 / (r * full); !near(parts["Dash never gets action time: the main skill takes it"], want, 1e-9) {
			t.Errorf("the spam skill's part %v s, want %v s", parts["Dash never gets action time: the main skill takes it"], want)
		}

		if want := removed * 1000 / (r * full); !near(parts["The rest: cull and Full DPS's other sums"], want, 1e-9) {
			t.Errorf("the rest %v s, want the main skill's quarter to the cooldown skill, %v s", parts["The rest: cull and Full DPS's other sums"], want)
		}

		return
	}

	t.Fatal("no rotation row")
}
