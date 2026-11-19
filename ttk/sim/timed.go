package sim

import (
	"math"
	"strings"

	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/ttk/enemy/monstermods"
	"github.com/Vilsol/go-pob/ttk/enemy/monstermods/sheet"
	"github.com/Vilsol/go-pob/ttk/result"
)

// Timed is an enemy state a monster mod switches on and off: on a cycle, or a guard pool in front of life
// that returns some time after it is used up.
type Timed struct {
	ID, Label string
	// Guard: active while its pool lasts, back ReturnSeconds after; otherwise active from every multiple of
	// PeriodSeconds for ActiveSeconds.
	Guard                        bool
	PeriodSeconds, ActiveSeconds float64
	ReturnSeconds                float64
	// Mods hold on the enemy while active, InactiveMods while not.
	Mods, InactiveMods []mod.Mod
	// RegenPerSecond is pool recovered each second while active; GuardDamage the guard's pool.
	RegenPerSecond float64
	GuardDamage    float64
	Source         string
	// Key tells apart the same mod read at the low and the high end of its ranged numbers.
	Key string
}

// timedRun is a timed state during a fight.
type timedRun struct {
	active bool
	next   float64
	left   float64
	since  float64
}

// addRec is pool the enemy gained at once (a guard coming back).
type addRec struct {
	t, amount float64
	mix       []share
}

func (e *engine) startTimed() {
	e.timed = make([]timedRun, len(e.sc.Timed))
	e.tr.Timed = make([][]Interval, len(e.sc.Timed))

	for k, tm := range e.sc.Timed {
		r := &e.timed[k]
		r.active, r.next = true, math.Inf(1)

		switch {
		case e.sc.HoldMask.Timed(k):
			r.active = e.sc.HoldValue.Timed(k)
			if r.active && tm.Guard {
				r.left = tm.GuardDamage
				e.pool += tm.GuardDamage
				e.tr.PoolDamage += tm.GuardDamage
			}
		case tm.Guard:
			r.left = tm.GuardDamage
			e.pool += tm.GuardDamage
			e.tr.PoolDamage += tm.GuardDamage
		case tm.PeriodSeconds > 0 && tm.ActiveSeconds < tm.PeriodSeconds:
			r.next = tm.ActiveSeconds
		}
	}
}

func (e *engine) timedRegen() float64 {
	v := 0.0

	for k, tm := range e.sc.Timed {
		if e.timed[k].active {
			v += tm.RegenPerSecond
		}
	}

	return v
}

// guardLeft is what the active guards still hold, above the enemy's own pool.
func (e *engine) guardLeft() float64 {
	v := 0.0

	for k, tm := range e.sc.Timed {
		if tm.Guard && e.timed[k].active {
			v += math.Max(0, e.timed[k].left)
		}
	}

	return v
}

func (e *engine) nextTimed() float64 {
	next := math.Inf(1)
	for _, r := range e.timed {
		next = math.Min(next, r.next)
	}

	return next
}

// guardAt is when damage over time at rate uses up an active guard.
func (e *engine) guardAt(rate float64) float64 {
	next := math.Inf(1)

	for k, tm := range e.sc.Timed {
		if r := &e.timed[k]; tm.Guard && r.active && rate > 0 {
			next = math.Min(next, e.t+r.left/rate)
		}
	}

	return next
}

// spendGuard takes damage the enemy took from its active guards.
func (e *engine) spendGuard(d float64) {
	for k, tm := range e.sc.Timed {
		r := &e.timed[k]
		if !tm.Guard || !r.active || e.sc.HoldMask.Timed(k) {
			continue
		}

		r.left -= d
		if r.left <= 1e-9*math.Max(1, tm.GuardDamage) {
			e.switchTimed(k, false)
			r.next = e.t + tm.ReturnSeconds
		}
	}
}

func (e *engine) switchTimed(k int, on bool) {
	r := &e.timed[k]
	if r.active == on {
		return
	}

	if !e.light && e.t > r.since+eps {
		e.tr.Timed[k] = append(e.tr.Timed[k], Interval{StartSeconds: r.since, EndSeconds: e.t, OnFraction: boolFrac(r.active)})
	}

	r.active, r.since = on, e.t
}

func boolFrac(on bool) float64 {
	if on {
		return 1
	}

	return 0
}

// settleTimed fires the timed states' changes due now.
func (e *engine) settleTimed(m *moment) {
	for k, tm := range e.sc.Timed {
		r := &e.timed[k]
		if r.next > e.t+eps {
			continue
		}

		switch {
		case tm.Guard:
			e.switchTimed(k, true)
			r.left, r.next = tm.GuardDamage, math.Inf(1)
			e.pool += tm.GuardDamage
			e.tr.Added += tm.GuardDamage

			if !e.light {
				mix := make([]share, len(m.mix))
				for i, s := range m.mix {
					mix[i] = share{state: s.state, w: s.w}
				}

				e.tr.adds = append(e.tr.adds, addRec{t: e.t, amount: tm.GuardDamage, mix: mix})
			}
		case r.active:
			e.switchTimed(k, false)
			r.next = (math.Floor(e.t/tm.PeriodSeconds+1e-9) + 1) * tm.PeriodSeconds
		default:
			e.switchTimed(k, true)
			r.next = e.t + tm.ActiveSeconds
		}
	}
}

func (e *engine) closeTimed() {
	for k := range e.timed {
		r := &e.timed[k]
		if !e.light && e.t > r.since+eps {
			e.tr.Timed[k] = append(e.tr.Timed[k], Interval{StartSeconds: r.since, EndSeconds: e.t, OnFraction: boolFrac(r.active)})
		}

		r.since = e.t
	}
}

// TimedFromMods reads monster mods' timed states for a fight against an enemy of maxLife. A state needs a
// schedule and at least one effect the fight can apply; the rest are skipped with why. high takes ranged
// numbers at their high end.
func TimedFromMods(states []monstermods.TimedState, maxLife float64, high bool) ([]Timed, []result.RangedInput, []string) {
	var (
		out     []Timed
		ranged  []result.RangedInput
		skipped []string
	)

	for _, st := range states {
		tm := Timed{ID: "mod:" + st.Mod, Label: st.Name, Source: strings.Join(st.Text, " "), Key: map[bool]string{false: "low", true: "high"}[high]}
		pick := func(q *monstermods.Quantity) float64 {
			if high {
				return q.Range.High
			}

			return q.Range.Low
		}

		var spread *monstermods.Quantity

		for _, ef := range st.Effects {
			if ef.Amount == nil {
				continue
			}

			if ef.Amount.Range.Low < ef.Amount.Range.High && spread == nil {
				spread = ef.Amount
			}

			switch ef.Kind {
			case sheet.EnemyMod:
				m, ok := ef.Mod(st.Mod, high)
				if !ok {
					continue
				}

				if ef.While == sheet.WhileInactive {
					tm.InactiveMods = append(tm.InactiveMods, m)
				} else {
					tm.Mods = append(tm.Mods, m)
				}
			case sheet.LifeRegen:
				tm.RegenPerSecond += pick(ef.Amount) / 100 * maxLife
			case sheet.AddedPool:
				tm.Guard, tm.GuardDamage = true, pick(ef.Amount)
			default:
			}
		}

		switch {
		case tm.Guard && st.Return != nil:
			tm.ReturnSeconds = pick(st.Return)
		case tm.Guard:
			tm.ReturnSeconds = math.Inf(1)
		case st.Period != nil && st.Active != nil:
			tm.PeriodSeconds, tm.ActiveSeconds = pick(st.Period), pick(st.Active)
		case st.Kind == sheet.Always:
		default:
			skipped = append(skipped, st.Name+": no schedule a fight can follow")

			continue
		}

		if len(tm.Mods)+len(tm.InactiveMods) == 0 && tm.RegenPerSecond == 0 && !tm.Guard {
			skipped = append(skipped, st.Name+": no effect on the enemy's pool or the damage it takes")

			continue
		}

		if spread != nil {
			ranged = append(ranged, result.RangedInput{ID: tm.ID, Label: st.Name, LowValue: spread.Range.Low, NominalValue: spread.Range.Low, HighValue: spread.Range.High, Why: "the number is read as a range from its source: " + spread.Source, Cause: tm.ID})
		}

		out = append(out, tm)
	}

	return out, ranged, skipped
}
