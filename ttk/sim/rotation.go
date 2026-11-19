package sim

import (
	"math"
	"strconv"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/ttk/result"
)

// SkillRole is how the priority rotation schedules a Full DPS skill besides the main one.
type SkillRole = result.SkillRole

const (
	RoleCooldown    = result.RoleCooldown
	RoleIndependent = result.RoleIndependent
	RoleSpam        = result.RoleSpam
)

// SkillUse is one Full DPS skill other than the main one, as the calc reports it for a state.
type SkillUse struct {
	Name string
	// Kind is who uses the skill as the calc reports it (KindMinion, KindTotem and the rest).
	Kind string
	Role SkillRole
	// DPS is the skill's hit DPS times its count, as Full DPS adds it.
	DPS float64
	// UsesPerSecond is the rate the calc's DPS assumes; DamagePerUse is DPS over it.
	UsesPerSecond float64
	DamagePerUse  float64
	// ActionSeconds is a used skill's action time; CooldownSeconds and StoredUses its cooldown.
	ActionSeconds   float64
	CooldownSeconds float64
	StoredUses      float64
	// PlacementSeconds delays an independent skill's first use: a totem placed, a trap thrown, a mine laid.
	PlacementSeconds float64
}

// Kinds of a Full DPS entry, as the calc names who uses it.
const (
	KindMinion    = "minion"
	KindMirage    = "mirage"
	KindTotem     = "totem"
	KindTrap      = "trap"
	KindMine      = "mine"
	KindTriggered = "triggered"
	KindPlayer    = "player"
	KindRollup    = "rollup"
)

// readSkills reads the Full DPS skills from the calc's per-entry timings and kinds. The first entry the player uses
// that is named like the main skill is the main skill; roll-up rows (best bleed, full poison and the like) are left
// to it.
func readSkills(o *Outputs, env *calculator.Environment) {
	out := env.Player.Output
	if out["FullDPS"] <= 0 || len(env.Player.SkillDPS) < 2 {
		return
	}

	mainSeen := false

	for i, s := range env.Player.SkillDPS {
		key := "FullDPS" + strconv.Itoa(i)
		kind := env.Player.OutputStrings[key+"Kind"]

		if kind == KindRollup || !hasTimings(out, key) || s.DPS <= 0 {
			continue
		}

		if !mainSeen && kind != KindMinion && kind != KindMirage && s.Name == o.Skill {
			mainSeen = true

			continue
		}

		u := SkillUse{Name: s.Name, Kind: kind, DPS: s.DPS * or1(s.Count), StoredUses: math.Max(1, out[key+"StoredUses"])}
		if s.SkillPart != "" {
			u.Name += " (" + s.SkillPart + ")"
		}

		u.UsesPerSecond = out[key+"HitSpeed"]
		if u.UsesPerSecond == 0 {
			u.UsesPerSecond = out[key+"Speed"]
		}

		u.ActionSeconds = out[key+"HitTime"]
		if u.ActionSeconds == 0 {
			u.ActionSeconds = out[key+"Time"]
		}

		u.CooldownSeconds = out[key+"Cooldown"]

		switch {
		case kind == KindTriggered:
			u.Role = RoleIndependent
			if r := out[key+"SkillTriggerRate"]; r > 0 {
				u.UsesPerSecond = r
			}
		case kind == KindTotem:
			u.Role = RoleIndependent
			u.PlacementSeconds = out[key+"TotemPlacementTime"]
		case kind == KindMinion || kind == KindMirage || kind == KindTrap || kind == KindMine:
			u.Role = RoleIndependent
		case u.CooldownSeconds > 0:
			u.Role = RoleCooldown
		default:
			u.Role = RoleSpam
		}

		if u.UsesPerSecond <= 0 {
			continue
		}

		u.DamagePerUse = u.DPS / u.UsesPerSecond
		o.Skills = append(o.Skills, u)
	}
}

func hasTimings(out map[string]float64, key string) bool {
	for _, k := range []string{"Speed", "HitSpeed", "Time", "HitTime", "SkillTriggerRate"} {
		if _, ok := out[key+k]; ok {
			return true
		}
	}

	return false
}

// otherRun is one Full DPS skill besides the main one during a fight.
type otherRun struct {
	// next is an independent skill's next use.
	next float64
	// uses a cooldown skill has stored; recharge when the next one comes back; readyAt when it may be pressed.
	uses, recharge, readyAt float64
	count                   int
}

func (e *engine) rotating() bool { return e.sc.Rotation && len(e.skills) > 0 }

// startOthers readies every Full DPS skill: independent ones after their placement and one use's time, cooldown
// ones with every stored use.
func (e *engine) startOthers(o *Outputs) {
	if !e.sc.Rotation {
		return
	}

	e.skills = o.Skills
	e.others = make([]otherRun, len(e.skills))

	for k, s := range e.skills {
		r := &e.others[k]
		r.next, r.recharge = math.Inf(1), math.Inf(1)

		switch s.Role {
		case RoleIndependent:
			r.next = s.PlacementSeconds + 1/s.UsesPerSecond
		case RoleCooldown:
			r.uses = s.StoredUses
		}
	}
}

// nextOther is the next independent skill's use.
func (e *engine) nextOther() float64 {
	next := math.Inf(1)
	for _, r := range e.others {
		next = math.Min(next, r.next)
	}

	return next
}

// dueOther is an independent skill whose use is due now, or -1.
func (e *engine) dueOther() int {
	for k := range e.others {
		if e.others[k].next <= e.t+eps {
			return k
		}
	}

	return -1
}

// recharge brings back the cooldown uses due by now; a skill that had none waits out the reaction time.
func (e *engine) recharge() {
	for k, s := range e.skills {
		r := &e.others[k]
		if s.Role != RoleCooldown {
			continue
		}

		for r.recharge <= e.t+eps {
			if r.uses < 1 && !e.sc.noCooldownReaction {
				r.readyAt = r.recharge + e.sc.ReactionSeconds

				if e.sc.ReactionSeconds > 0 && !e.light {
					e.tr.waits = append(e.tr.waits, result.Span{StartSeconds: r.recharge, EndSeconds: r.readyAt, Reason: result.ReasonReaction})
				}
			}

			r.uses++

			if r.uses >= s.StoredUses-1e-9 {
				r.recharge = math.Inf(1)
			} else {
				r.recharge += s.CooldownSeconds
			}
		}
	}
}

// pick is the skill the action starting now uses: the first cooldown skill ready, else the main skill (-1).
func (e *engine) pick() int {
	if !e.rotating() {
		return -1
	}

	e.recharge()

	for k, s := range e.skills {
		r := &e.others[k]
		if s.Role == RoleCooldown && r.uses >= 1-1e-9 && e.t >= r.readyAt-eps {
			r.uses--
			if math.IsInf(r.recharge, 1) {
				r.recharge = e.t + s.CooldownSeconds
			}

			return k
		}
	}

	return -1
}

// otherDamage is one use of skill k in the moment's states.
func otherDamage(m *moment, k int) float64 {
	return m.sum(func(o *Outputs) float64 {
		if k < len(o.Skills) {
			return o.Skills[k].DamagePerUse
		}

		return 0
	})
}

// useOther lands one use of Full DPS skill k at its expected damage; it reports a death.
func (e *engine) useOther(m *moment, k int) bool {
	e.usedOther(k)

	return e.otherOn(m, k)
}

// usedOther counts a use of skill k and schedules an independent skill's next.
func (e *engine) usedOther(k int) {
	e.others[k].count++
	if e.skills[k].Role == RoleIndependent {
		e.others[k].next = e.t + 1/e.skills[k].UsesPerSecond
	}
}

// otherOn lands one use of skill k on the enemy; it reports a death.
func (e *engine) otherOn(m *moment, k int) bool {
	d := otherDamage(m, k)
	part := func(o *Outputs) float64 {
		if k < len(o.Skills) {
			return o.Skills[k].DamagePerUse
		}

		return 0
	}

	return e.land(m, []oneHit{{result.HitNormal, d, 0}}, d, 0, part, -1, k+1)
}

// rotationSeconds is how long the Config state's rotation runs to measure its rate.
const rotationSeconds = 600

// scheduleRotation turns on the priority rotation when the Config state has Full DPS skills besides the main
// one, and makes R its long-run rate in that state with no delay or reaction time. It returns the result's rotation entries, the main skill
// first; none without such skills.
func scheduleRotation(sc *Scenario, lookup Lookup, cfg *Outputs, ref *Reference, group int) ([]result.RotationEntry, error) {
	if len(cfg.Skills) == 0 {
		return nil, nil
	}

	sc.Rotation = true

	// R is the rotation as Config would have it: the delays and the reaction time are the account's own rows.
	ref0 := *sc
	ref0.ActionDelaySeconds, ref0.ReactionSeconds = 0, 0

	r, err := rotationRun(ref0, lookup, sc.ConfigState(), rotationSeconds)
	if err != nil {
		return nil, err
	}

	main := r.total
	for _, v := range r.others {
		main -= v
	}

	ref.RotationDPS, ref.CulledRotationDPS = r.total, r.total*cfg.CullMultiplier

	action := 0.0
	if len(cfg.Hands) > 0 {
		action = turnsSeconds(cfg, 0)
	}

	out := []result.RotationEntry{{Skill: cfg.Skill, SkillGroup: group, Role: result.RoleMain, ActionSeconds: action, StoredUses: 1, CalcDPS: cfg.DPS(), ScheduledDPS: main}}

	for k, s := range cfg.Skills {
		out = append(out, result.RotationEntry{
			Skill: s.Name, Role: s.Role, ActionSeconds: s.ActionSeconds, CooldownSeconds: s.CooldownSeconds, StoredUses: int(s.StoredUses),
			CalcDPS: s.DPS, ScheduledDPS: r.others[k],
		})
	}

	return out, nil
}
