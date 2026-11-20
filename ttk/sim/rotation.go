package sim

import (
	"math"
	"strconv"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/result"
)

// SkillRole is how the priority rotation schedules a Full DPS skill besides the main one.
type SkillRole = result.SkillRole

const (
	RoleCooldown    = result.RoleCooldown
	RoleIndependent = result.RoleIndependent
	RoleSpam        = result.RoleSpam
	RoleBrand       = result.RoleBrand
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
	// Brands is how many of a brand are attached at once, each placed by its own cast; ActionSeconds is then the
	// cast time and UsesPerSecond the activations of them all. DurationSeconds is how long one stays attached after
	// its cast lands, 0 when it stays until it is replaced.
	Brands          float64
	DurationSeconds float64
}

// interval is the time between one brand's activations.
func (u *SkillUse) interval() float64 { return u.Brands / u.UsesPerSecond }

// until is when a brand whose cast lands at t stops being attached.
func (u *SkillUse) until(t float64) float64 {
	if u.DurationSeconds <= 0 {
		return math.Inf(1)
	}

	return t + u.DurationSeconds
}

// Kinds of a Full DPS entry, as the calc names who uses it.
const (
	KindMinion    = "minion"
	KindMirage    = "mirage"
	KindTotem     = "totem"
	KindTrap      = "trap"
	KindMine      = "mine"
	KindTriggered = "triggered"
	KindBrand     = "brand"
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
	readRollUps(o, env)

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
		case kind == KindBrand:
			// The calc's DPS is one activation of each attached brand per activation time; the cast is Speed's.
			u.Role = RoleBrand
			u.ActionSeconds = out[key+"Time"]
			u.Brands = math.Max(1, math.Round(or1(s.Count)*math.Max(1, out[key+"AttachedBrandCount"])))
			u.UsesPerSecond *= u.Brands

			if _, limited := out[key+"BrandTicks"]; limited {
				u.DurationSeconds = out[key+"Duration"]
			}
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

// ownRollUp is the main skill's own figure each summed total of Full DPS adds (Calcs.lua:210-229); a best-of total
// is the main skill's own when it is the source.
var ownRollUp = map[string]string{"Full Poison DPS": "TotalPoisonDPS", "Full Impale DPS": "ImpaleDPS", "Full DoT DPS": "TotalDot", "Full Decay DPS": "DecayDPS"}

// readRollUps reads Full DPS's totals of ailments and damage over time and the part the main skill deals itself.
func readRollUps(o *Outputs, env *calculator.Environment) {
	out := env.Player.Output
	inFull := false

	if ms := env.Player.MainSkill; ms != nil {
		if g, ok := ms.SocketGroup.(*pob.Skill); ok && g != nil && g.IncludeInFullDPS != nil {
			inFull = *g.IncludeInFullDPS
		}
	}

	o.MainOutsideFullDPS = !inFull

	for i, s := range env.Player.SkillDPS {
		if env.Player.OutputStrings["FullDPS"+strconv.Itoa(i)+"Kind"] != KindRollup {
			o.FullPreCullDPS += s.DPS * or1(s.Count)

			continue
		}

		if s.Name == "Full Culling DPS" {
			continue
		}

		o.FullPreCullDPS += s.DPS
		r := RollUp{Name: s.Name, Source: s.Source, DPS: s.DPS}

		switch {
		case !inFull:
		case ownRollUp[s.Name] != "":
			r.Delivered = math.Min(s.DPS, out[ownRollUp[s.Name]])
		case s.Source == o.Skill:
			r.Delivered = s.DPS
		}

		o.RollUps = append(o.RollUps, r)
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
	// brands are a brand's copies; casting is the one the cast under way places, castAt when that cast started,
	// and active the one whose activation landed last.
	brands          []brandRun
	casting, active int
	castAt          float64
}

// brandRun is one attached brand: attached until until (-Inf before its first cast), activating at next while
// next is not past until. A cast that lands before until keeps its activation clock.
type brandRun struct {
	until, next float64
	// since is when the current attachment began.
	since float64
}

func (b *brandRun) due(t float64) bool { return b.next <= t+eps && b.next <= b.until+eps }

func (e *engine) rotating() bool { return e.sc.Rotation && len(e.skills) > 0 }

func (e *engine) hasBrands() bool {
	for _, s := range e.skills {
		if s.Role == RoleBrand {
			return true
		}
	}

	return false
}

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
		case RoleBrand:
			// Cold: no brand is attached until its cast lands. Warm: every brand is attached at the start.
			r.brands = make([]brandRun, int(s.Brands))
			for j := range r.brands {
				r.brands[j] = brandRun{until: math.Inf(-1), next: math.Inf(1)}
				if e.sc.Warm {
					r.brands[j] = brandRun{until: s.until(0), next: s.interval()}
				}
			}
		}
	}
}

// nextOther is the next independent skill's use.
func (e *engine) nextOther() float64 {
	next := math.Inf(1)
	for _, r := range e.others {
		next = math.Min(next, r.next)

		for _, b := range r.brands {
			if b.next <= b.until+eps {
				next = math.Min(next, b.next)
			}
		}
	}

	return next
}

// dueOther is an independent skill or attached brand whose use is due now, or -1.
func (e *engine) dueOther() int {
	for k := range e.others {
		if e.others[k].next <= e.t+eps {
			return k
		}

		for j := range e.others[k].brands {
			if e.others[k].brands[j].due(e.t) {
				return k
			}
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

// pick is the skill the action starting now uses: the first cooldown skill ready or brand that needs its cast, else
// the main skill (-1). wait is when the next action would start if the main skill takes this one.
func (e *engine) pick(wait float64) int {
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

		if s.Role == RoleBrand {
			if j := e.brandToCast(k, wait); j >= 0 {
				r.casting, r.castAt = j, e.t

				return k
			}
		}
	}

	return -1
}

// brandToCast is the copy of brand k to cast now, or -1: one not attached, or one that would come off before a
// cast started after waiting wait could land. Of several, the one that comes off first.
func (e *engine) brandToCast(k int, wait float64) int {
	s := &e.skills[k]
	best := -1

	for j, b := range e.others[k].brands {
		if b.until < e.t+wait+s.ActionSeconds-eps && (best < 0 || b.until < e.others[k].brands[best].until) {
			best = j
		}
	}

	return best
}

// brandCast is a brand's cast: when it started and landed, the brand it placed, and why it was needed.
type brandCast struct {
	start, end  float64
	skill, unit int
	reason      result.Reason
}

// attach lands brand k's cast: a copy still attached keeps its activation clock, one that came off, or was never
// cast, starts it again.
func (e *engine) attach(k int) {
	s := &e.skills[k]
	r := &e.others[k]
	b := &r.brands[r.casting]
	reason := result.ReasonNone

	if b.until < e.t-eps {
		reason = result.ReasonExpired
		if math.IsInf(b.until, -1) {
			reason = result.ReasonNotBuilt
		}

		if !math.IsInf(b.until, -1) && !e.light {
			e.tr.attached = append(e.tr.attached, brandSpan{skill: k, start: b.since, end: b.until})
		}

		b.next, b.since = e.t+s.interval(), e.t
	}

	b.until = s.until(e.t)

	if !e.light {
		e.tr.casts = append(e.tr.casts, brandCast{start: r.castAt, end: e.t, skill: k, unit: r.casting, reason: reason})
	}
}

// brandSpan is a time one copy of brand skill was attached.
type brandSpan struct {
	skill      int
	start, end float64
}

// closeBrands closes the attachments still open at the clock.
func (e *engine) closeBrands() {
	if e.light {
		return
	}

	for k := range e.others {
		for _, b := range e.others[k].brands {
			if !math.IsInf(b.until, -1) && b.since < e.t {
				e.tr.attached = append(e.tr.attached, brandSpan{skill: k, start: b.since, end: math.Min(b.until, e.t)})
			}
		}
	}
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

// usedOther counts a use of skill k and schedules an independent skill's next, or a brand's next activation.
func (e *engine) usedOther(k int) {
	r := &e.others[k]
	r.count++

	switch e.skills[k].Role {
	case RoleIndependent:
		r.next = e.t + 1/e.skills[k].UsesPerSecond
	case RoleBrand:
		for j := range r.brands {
			if b := &r.brands[j]; b.due(e.t) {
				b.next += e.skills[k].interval()
				r.active = j

				break
			}
		}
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

	from := len(e.tr.hits)
	dead := e.land(m, []oneHit{{result.HitNormal, d, 0}}, d, 0, part, -1, k+1)

	for i := from; i < len(e.tr.hits); i++ {
		e.tr.hits[i].unit = e.others[k].active
	}

	return dead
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
			CalcDPS: s.DPS, ScheduledDPS: r.others[k], ActionShareFraction: r.casts[k], AttachedSeconds: s.DurationSeconds,
		})

		ref.CastFraction += r.casts[k]
	}

	ref.MainHitDPS, ref.FullPreCullDPS = cfg.HitDPS, cfg.FullPreCullDPS
	ref.Gaps = rotationGaps(cfg, r, main)

	return out, nil
}

// rateGap is one reason the rotation delivers a different rate than Full DPS sums: a rate before cull, positive
// when the rotation delivers less.
type rateGap struct {
	label string
	dps   float64
}

// rotationGaps are what the rotation delivers less of than Full DPS sums, entry by entry, besides brands' casts.
func rotationGaps(cfg *Outputs, r rates, main float64) []rateGap {
	var out []rateGap

	for k, s := range cfg.Skills {
		lost := s.DPS - r.others[k]
		if math.Abs(lost) <= s.DPS*1e-9 {
			continue
		}

		label := s.Name + " runs below the calc's rate"

		switch s.Role {
		case RoleSpam:
			label = s.Name + " never gets action time: the main skill takes it"
		case RoleCooldown:
			label = s.Name + " waits for action time between its uses"
		}

		out = append(out, rateGap{label, lost})
	}

	for _, ru := range cfg.RollUps {
		if lost := ru.DPS - ru.Delivered; lost > ru.DPS*1e-9 {
			from := ""
			if ru.Source != "" {
				from = " from " + ru.Source
			}

			out = append(out, rateGap{ru.Name + from + " is not on the timeline", lost})
		}
	}

	if cfg.MainOutsideFullDPS {
		out = append(out, rateGap{cfg.Skill + " is not in Full DPS: the timeline adds its rate", -main})
	}

	return out
}
