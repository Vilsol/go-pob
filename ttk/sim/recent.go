package sim

import (
	"math"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/utils"
)

const (
	recentShift = timedShift + MaxTimed
	// MaxRecent is how many "recently" conditions one state can carry.
	MaxRecent = 4
	// recentSeconds is the game's "recently": the past four seconds.
	recentSeconds = 4
)

// Recent is a "recently" condition the fight owns: on for four seconds after a landed hit, or a crit.
type Recent struct {
	ID, Label string
	// Option is the Config option it replaces; Config is what Config asserts.
	Option string
	Config bool
	// OnCrit: a crit turns it on, not any landed hit. OnKill: a kill does, which only a pack's fight has before
	// its end.
	OnCrit bool
	OnKill bool
}

// recentConditions are the conditions a fight can own, with what turns each on.
var recentConditions = []Recent{
	{ID: "recent:hit", Label: "Hit recently", Option: "conditionHitRecently"},
	{ID: "recent:crit", Label: "Crit recently", Option: "conditionCritRecently", OnCrit: true},
	{ID: "recent:kill", Label: "Killed recently", Option: "conditionKilledRecently", OnKill: true},
}

// Recent reports whether recently condition k is on.
func (s State) Recent(k int) bool { return s&(1<<(recentShift+k)) != 0 }

func (s State) WithRecent(k int, on bool) State {
	if on {
		return s | 1<<(recentShift+k)
	}

	return s &^ (1 << (recentShift + k))
}

// recentRuns reads the recently conditions a build's calc reads: each whose flip changes the Config state's DPS.
// Those it does not read stay with Config.
func recentRuns(b *pob.PathOfBuilding, misc *calculator.MiscCalculator, base float64) []Recent {
	in := configInputs(b)

	var out []Recent

	for _, r := range recentConditions {
		r.Config = in[r.Option] == "true"

		flipped := Extract(misc.Calc(&calculator.CalcOverride{ConfigInputs: []pob.Input{{Name: r.Option, Boolean: utils.Ptr(!r.Config)}}}))
		if flipped.CombinedDPS == base {
			continue
		}

		out = append(out, r)
	}

	return out
}

// recentEvent is a moment the condition may have been turned on, with its chance.
type recentEvent struct{ t, p float64 }

type recentRun struct {
	events []recentEvent
	since  float64
	last   float64
}

// pOn is the chance the condition is on now: some event in the past four seconds turned it on.
func (r *recentRun) pOn(t float64) float64 {
	none := 1.0

	for _, ev := range r.events {
		if ev.t > t-recentSeconds+eps {
			none *= 1 - ev.p
		}
	}

	return 1 - none
}

func (e *engine) startRecent() {
	e.recent = make([]recentRun, len(e.sc.Recent))
	e.tr.Recent = make([][]Interval, len(e.sc.Recent))

	for k, r := range e.sc.Recent {
		if e.sc.Warm && r.Config {
			e.recent[k].events = []recentEvent{{0, 1}}
		}

		e.recent[k].last = e.recentP(k)
	}
}

// recentP is condition k's chance of being on now, or its held value.
func (e *engine) recentP(k int) float64 {
	if e.sc.HoldMask.Recent(k) {
		return boolFrac(e.sc.HoldValue.Recent(k))
	}

	return e.recent[k].pOn(e.t)
}

// nextRecent is when the next condition event falls out of the past four seconds.
func (e *engine) nextRecent() float64 {
	next := math.Inf(1)

	for k := range e.recent {
		for _, ev := range e.recent[k].events {
			if end := ev.t + recentSeconds; end > e.t+eps {
				next = math.Min(next, end)
			}
		}
	}

	return next
}

// noteRecent drops events past four seconds and closes a condition's interval when its chance changes.
func (e *engine) noteRecent() {
	for k := range e.recent {
		r := &e.recent[k]
		keep := r.events[:0]

		for _, ev := range r.events {
			if ev.t > e.t-recentSeconds+eps {
				keep = append(keep, ev)
			}
		}

		r.events = keep

		if p := e.recentP(k); math.Abs(p-r.last) > 1e-12 {
			e.closeRecent(k)
			r.last = p
		}
	}
}

func (e *engine) closeRecent(k int) {
	r := &e.recent[k]
	if !e.light && e.t > r.since+eps {
		e.tr.Recent[k] = append(e.tr.Recent[k], Interval{StartSeconds: r.since, EndSeconds: e.t, OnFraction: r.last})
	}

	r.since = e.t
}

// recentHit records one action's chance of turning each condition on: a landed hit, or a crit.
func (e *engine) recentHit(landed, crit float64) {
	for k, r := range e.sc.Recent {
		p := landed

		switch {
		case r.OnKill:
			p = 0
		case r.OnCrit:
			p = crit
		}

		if p > 0 {
			e.recent[k].events = append(e.recent[k].events, recentEvent{e.t, math.Min(1, p)})
		}
	}

	e.noteRecent()
}

// recentKill turns on the conditions a kill turns on.
func (e *engine) recentKill() {
	for k, r := range e.sc.Recent {
		if r.OnKill {
			e.recent[k].events = append(e.recent[k].events, recentEvent{e.t, 1})
		}
	}

	e.noteRecent()
}

// actionChances are the chances one action at turn lands a hit and lands a crit, from its hands' hits.
func actionChances(o *Outputs, turn int) (float64, float64) {
	none, noCrit := 1.0, 1.0

	for _, i := range o.actionHands(turn) {
		h := &o.Hands[i]
		none *= math.Pow(1-h.HitChanceFraction, h.HitsPerAction)
		noCrit *= math.Pow(1-h.HitChanceFraction*h.CritChanceFraction, h.HitsPerAction)
	}

	return 1 - none, 1 - noCrit
}

// recentOwned lists the recently conditions a fight owns.
func recentOwned(rs []Recent) []result.OwnedState {
	out := make([]result.OwnedState, 0, len(rs))

	for _, r := range rs {
		on := "a landed hit"
		if r.OnCrit {
			on = "a crit"
		}

		out = append(out, result.OwnedState{ID: r.ID, Label: r.Label + ": on for four seconds after " + on, Simulated: true, ConfigOption: r.Option, ConfigValue: map[bool]string{true: "true", false: "false"}[r.Config], Track: r.ID})
	}

	return out
}
