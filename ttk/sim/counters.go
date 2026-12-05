package sim

import (
	"math"

	"github.com/Vilsol/go-pob/ttk/gains"
	"github.com/Vilsol/go-pob/ttk/result"
)

// stackInst is one count that ends on its own.
type stackInst struct{ end, w float64 }

// counterRun is a ruled count's clock: its live counts, when it was last refreshed and gained, and when each
// source's cooldown ends.
type counterRun struct {
	inst []stackInst
	// refreshAt is when every count was last refreshed; lastGain when the count last grew.
	refreshAt, lastGain float64
	// owed is what has been gained toward the next whole count, which refreshes the counts; in the averaged fight,
	// the chances of whole gains. acc is the steady gain toward the next whole count.
	owed, acc float64
	ready     []float64
	// reason is why the count last fell, or why it has not been built.
	reason result.Reason
}

func (r *StackRamp) ruled() bool { return r.Rule != nil }

// startCounters readies each ruled count: its least at a cold start, Config's at a warm one, gained at the start.
func (e *engine) startCounters() {
	e.cnt = make([]counterRun, len(e.sc.Stacks))

	for k := range e.sc.Stacks {
		r := &e.sc.Stacks[k]
		if !r.ruled() {
			continue
		}

		c := &e.cnt[k]
		c.ready = make([]float64, len(r.Rule.Gains))
		c.reason = result.ReasonNotBuilt

		if e.sc.HoldMask.Stack(k) != 0 {
			continue
		}

		e.stacks[k] = math.Max(e.stacks[k], float64(r.Floor))

		if r.Rule.Loss == gains.LossEachExpires && e.stacks[k] > float64(r.Floor) {
			c.inst = []stackInst{{end: r.Rule.DurationSeconds, w: e.stacks[k] - float64(r.Floor)}}
		}
	}
}

// counterEvent applies event ev, n times (an expected number in the averaged fight), to every ruled count.
func (e *engine) counterEvent(ev gains.Event, n float64) {
	if n <= 0 {
		return
	}

	for k := range e.sc.Stacks {
		r := &e.sc.Stacks[k]
		if !r.ruled() || e.sc.HoldMask.Stack(k) != 0 {
			continue
		}

		c := &e.cnt[k]
		before := e.stacks[k]

		for g, gn := range r.Rule.Gains {
			if gn.Event != ev || e.t < c.ready[g]-eps {
				continue
			}

			var got, credit float64

			switch {
			case e.mode == Expected:
				times := n
				if gn.CooldownSeconds > 0 {
					times = math.Min(1, n)
				}

				got = gn.Amount * gn.ChanceFraction * times
				credit = gn.ChanceFraction * times * math.Min(1, gn.Amount)
			default:
				for range int(math.Round(n)) {
					if e.chance(gn.ChanceFraction) {
						got += gn.Amount

						if gn.CooldownSeconds > 0 {
							break
						}
					}
				}

				credit = got
			}

			if gn.CooldownSeconds > 0 && (e.mode == Expected || got > 0) {
				c.ready[g] = e.t + gn.CooldownSeconds
			}

			e.addCount(k, got, credit)
		}

		e.noteCount(k, before)
	}
}

// addCount adds got to count k; credit is how much of a whole gain it was, which refreshes the counts once the
// credits reach one.
func (e *engine) addCount(k int, got, credit float64) {
	if got <= 0 {
		return
	}

	r := &e.sc.Stacks[k]
	c := &e.cnt[k]

	if r.Rule.Loss == gains.LossEachExpires {
		c.inst = append(c.inst, stackInst{end: e.t + r.Rule.DurationSeconds, w: got})
		e.stacks[k] = e.liveCount(k)
	} else {
		e.stacks[k] = math.Min(float64(r.Cap), e.stacks[k]+got)
	}

	c.owed += credit
	if c.owed >= 1-1e-9 {
		c.refreshAt, c.lastGain = e.t, e.t
		c.owed -= math.Floor(c.owed + 1e-9)
	}
}

func (e *engine) liveCount(k int) float64 {
	r := &e.sc.Stacks[k]
	n := 0.0

	for _, in := range e.cnt[k].inst {
		n += in.w
	}

	return math.Min(float64(r.Cap), float64(r.Floor)+n)
}

// noteCount records count k's step when it moved, and when it first reached its cap.
func (e *engine) noteCount(k int, before float64) {
	v := e.stacks[k]
	if math.Abs(v-before) <= 1e-12 {
		return
	}

	if v < before {
		e.cnt[k].reason = result.ReasonExpired
	}

	if !e.light {
		steps := e.tr.Stacks[k]
		if n := len(steps); n > 0 && steps[n-1].TimeSeconds == e.t {
			steps[n-1].Value = v
		} else {
			e.tr.Stacks[k] = append(steps, result.Step{TimeSeconds: e.t, Value: v})
			e.tr.StackReasons[k] = append(e.tr.StackReasons[k], e.cnt[k].reason)
		}
	}

	if r := &e.sc.Stacks[k]; v >= float64(r.Cap)-1e-9 && e.tr.StackCaps[k] == 0 {
		e.tr.StackCaps[k] = e.t
	}
}

func perSecond(r *StackRamp) float64 {
	v := 0.0
	for _, g := range r.Rule.Gains {
		if g.Event == gains.PerSecond {
			v += g.Amount * g.ChanceFraction
		}
	}

	return v
}

// tickCounters moves every ruled count from t0 to the clock: steady gains and decay, then what expires now.
func (e *engine) tickCounters(t0 float64) {
	for k := range e.sc.Stacks {
		r := &e.sc.Stacks[k]
		if !r.ruled() || e.sc.HoldMask.Stack(k) != 0 {
			continue
		}

		c := &e.cnt[k]
		before := e.stacks[k]

		if rate := perSecond(r); rate > 0 && e.t > t0 {
			if c.acc += rate * (e.t - t0); c.acc >= 1-1e-9 {
				whole := math.Floor(c.acc + 1e-9)
				c.acc = math.Max(0, c.acc-whole)
				e.addCount(k, whole, whole)
			}
		}

		if r.Rule.Loss == gains.LossDecay && r.Rule.DecayPerSecond > 0 {
			if from := math.Max(t0, c.lastGain+r.Rule.DecayDelaySeconds); e.t > from {
				e.stacks[k] = math.Max(float64(r.Floor), e.stacks[k]-r.Rule.DecayPerSecond*(e.t-from))
			}
		}

		switch r.Rule.Loss {
		case gains.LossAllExpire:
			if e.stacks[k] > float64(r.Floor) && e.t >= c.refreshAt+r.Rule.DurationSeconds-eps {
				e.stacks[k] = float64(r.Floor)
				c.owed = 0
			}
		case gains.LossEachExpires:
			live := c.inst[:0]
			for _, in := range c.inst {
				if in.end > e.t+eps {
					live = append(live, in)
				}
			}

			c.inst = live
			e.stacks[k] = e.liveCount(k)
		}

		e.noteCount(k, before)
	}
}

// nextCounter is when a ruled count next crosses a whole count or expires.
func (e *engine) nextCounter() float64 {
	next := math.Inf(1)

	for k := range e.sc.Stacks {
		r := &e.sc.Stacks[k]
		if !r.ruled() || e.sc.HoldMask.Stack(k) != 0 {
			continue
		}

		c := &e.cnt[k]
		v := e.stacks[k]

		if rate := perSecond(r); rate > 0 && (v < float64(r.Cap)-1e-9 || r.Rule.Loss != gains.LossNone) {
			next = math.Min(next, e.t+(1-c.acc)/rate)
		}

		switch r.Rule.Loss {
		case gains.LossAllExpire:
			if v > float64(r.Floor)+1e-9 {
				next = math.Min(next, c.refreshAt+r.Rule.DurationSeconds)
			}
		case gains.LossEachExpires:
			for _, in := range c.inst {
				next = math.Min(next, in.end)
			}
		case gains.LossDecay:
			if v <= float64(r.Floor)+1e-9 || r.Rule.DecayPerSecond <= 0 {
				continue
			}

			if from := c.lastGain + r.Rule.DecayDelaySeconds; e.t < from-eps {
				next = math.Min(next, from)

				continue
			}

			down := math.Max(float64(r.Floor), math.Ceil(v-1e-9)-1)
			next = math.Min(next, e.t+(v-down)/r.Rule.DecayPerSecond)
		}
	}

	return math.Max(next, e.t)
}

// critsLanded is how many crits the action at turn landed: expected in the averaged fight, counted in a sampled one.
func critsLanded(mode Mode, m *moment, hits []oneHit, turn int) float64 {
	if mode == Expected {
		return m.sum(func(o *Outputs) float64 {
			n := 0.0
			for _, hi := range o.actionHands(turn) {
				h := &o.Hands[hi]
				n += h.HitsPerAction * h.HitChanceFraction * h.CritChanceFraction
			}

			return n
		})
	}

	n := 0.0
	for _, h := range hits {
		if h.kind == result.HitCrit {
			n++
		}
	}

	return n
}

// hitsLanded is how many hits the action at turn landed: expected in the averaged fight, counted in a sampled one.
func hitsLanded(mode Mode, m *moment, hits []oneHit, turn int) float64 {
	if mode == Expected {
		return m.sum(func(o *Outputs) float64 {
			n := 0.0
			for _, hi := range o.actionHands(turn) {
				n += o.Hands[hi].HitsPerAction * o.Hands[hi].HitChanceFraction
			}

			return n
		})
	}

	n := 0.0
	for _, h := range hits {
		if h.kind != result.HitMiss {
			n++
		}
	}

	return n
}
