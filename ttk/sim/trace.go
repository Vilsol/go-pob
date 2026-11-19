package sim

import (
	"math"
	"sort"

	"github.com/Vilsol/go-pob/ttk/result"
)

// Points are the corners of the pool line: two at one time where a hit steps it.
func (tr *Trace) Points() []result.PoolPoint {
	var out []result.PoolPoint

	add := func(t, pool, pending float64) {
		if n := len(out); n > 0 && out[n-1].TimeSeconds == t && out[n-1].PoolDamage == pool && out[n-1].PendingDamage == pending {
			return
		}

		out = append(out, result.PoolPoint{TimeSeconds: t, PoolDamage: pool, PendingDamage: pending})
	}

	add(0, tr.PoolDamage, 0)

	hi := 0
	pool, pend := tr.PoolDamage, 0.0

	ai := 0

	flushHits := func(upTo float64, inclusive bool) {
		for {
			hitDue := hi < len(tr.hits) && (tr.hits[hi].t < upTo || (inclusive && tr.hits[hi].t <= upTo))
			addDue := ai < len(tr.adds) && (tr.adds[ai].t < upTo || (inclusive && tr.adds[ai].t <= upTo))

			switch {
			case addDue && (!hitDue || tr.adds[ai].t <= tr.hits[hi].t):
				a := tr.adds[ai]
				add(a.t, pool, pend)
				pool += a.amount
				add(a.t, pool, pend)
				ai++
			case hitDue:
				h := tr.hits[hi]
				add(h.t, pool, pend)
				pool, pend = h.pool, h.pending
				add(h.t, pool, pend)
				hi++
			default:
				return
			}
		}
	}

	for _, s := range tr.segments {
		flushHits(s.t0, true)
		add(s.t0, pool, pend)
		pool, pend = s.pool0-s.dotDamage+s.added, s.pend1
		add(s.t1, pool, pend)
	}

	flushHits(math.Inf(1), true)
	add(tr.EndSeconds, tr.EndPool, pend)

	return out
}

// committedAt is the pool once committed damage has landed, at t, never below zero.
func committedAt(points []result.PoolPoint, t float64) float64 {
	i := sort.Search(len(points), func(i int) bool { return points[i].TimeSeconds > t })
	if i == 0 {
		return math.Max(0, points[0].PoolDamage-points[0].PendingDamage)
	}

	p := points[i-1]
	v := p.PoolDamage - p.PendingDamage

	if i < len(points) {
		q := points[i]
		v += (q.PoolDamage - q.PendingDamage - v) * (t - p.TimeSeconds) / (q.TimeSeconds - p.TimeSeconds)
	}

	return math.Max(0, v)
}

// poolAt is the pool after every event at or before t.
func poolAt(points []result.PoolPoint, t float64) float64 {
	i := sort.Search(len(points), func(i int) bool { return points[i].TimeSeconds > t })
	if i == 0 {
		return points[0].PoolDamage
	}

	p := points[i-1]
	if i == len(points) {
		return p.PoolDamage
	}

	q := points[i]

	return p.PoolDamage + (q.PoolDamage-p.PoolDamage)*(t-p.TimeSeconds)/(q.TimeSeconds-p.TimeSeconds)
}

// cell accumulates one state's time and damage inside one window and bucket.
type cell struct {
	tau, dmg, exp          float64
	delayTau, delayDmg     float64
	overkill, culled, luck float64
	// ail is the part of dmg instanced ailments dealt (or, committed, applied) outside a delay.
	ail float64
	// immuneTau is time the enemy could not be damaged; added the pool it recovered.
	immuneTau, added float64
}

// cells splits [a, b] into buckets and states. Hits count when a < t <= b, or t == a == 0. Committed
// counts an ailment's damage when a hit applies it, not as it lands.
func (tr *Trace) cells(a, b float64, edges []float64, committed bool) [][]cell {
	nb := len(edges) - 1
	out := make([][]cell, nb)

	for i := range out {
		out[i] = make([]cell, len(tr.States))
	}

	bucket := func(t float64) int {
		i := sort.SearchFloat64s(edges[1:], t)
		return min(max(i, 0), nb-1)
	}

	for _, s := range tr.segments {
		for k := range nb {
			lo := math.Max(math.Max(s.t0, a), edges[k])
			hi := math.Min(math.Min(s.t1, b), edges[k+1])

			if hi <= lo {
				continue
			}

			frac := (hi - lo) / (s.t1 - s.t0)

			for _, sh := range s.mix {
				c := &out[k][sh.state]
				d := sh.dmg
				if committed {
					d = sh.steady
				}

				c.added += s.added * frac * sh.w

				if s.immune {
					c.immuneTau += sh.w * (hi - lo)
					c.dmg += d * frac
					c.exp += d * frac

					continue
				}

				if s.delay {
					c.delayTau += sh.w * (hi - lo)
					c.delayDmg += d * frac
				} else {
					c.tau += sh.w * (hi - lo)
					c.dmg += d * frac
					c.exp += d * frac

					if !committed {
						c.ail += (sh.dmg - sh.steady) * frac
					}
				}
			}
		}
	}

	last := len(tr.hits) - 1

	for i, h := range tr.hits {
		if h.t <= a && !(a == 0 && h.t == 0) || h.t > b {
			continue
		}

		for _, sh := range h.mix {
			c := &out[bucket(h.t)][sh.state]
			part := sh.w
			exp := h.expected

			if len(h.mix) > 1 {
				// Only the averaged fight blends, and there every hit deals what it expects.
				exp = sh.dmg
			}

			if h.damage > 0 {
				part = sh.dmg / h.damage
			}

			c.dmg += sh.dmg
			c.exp += exp
			c.luck += exp - sh.dmg

			if committed {
				c.dmg += sh.commit
				c.exp += sh.commit
				c.ail += sh.commit

				continue
			}

			c.overkill += h.overkill * part

			if i == last && tr.Killed {
				c.culled += tr.Culled * part
			}
		}
	}

	for _, ad := range tr.adds {
		if ad.t <= a || ad.t > b {
			continue
		}

		for _, sh := range ad.mix {
			out[bucket(ad.t)][sh.state].added += ad.amount * sh.w
		}
	}

	// Committed ailment damage a phase ended counts against the state it was committed in, when it ends.
	if committed {
		for _, d := range tr.drops {
			if d.t <= a || d.t > b {
				continue
			}

			c := &out[bucket(d.t)][tr.stateAt(d.t)]
			c.dmg -= d.amount
			c.exp -= d.amount
			c.ail -= d.amount
		}
	}

	return out
}

// stateAt is the dominant state of the segment holding t.
func (tr *Trace) stateAt(t float64) int {
	for _, s := range tr.segments {
		if s.t1 >= t {
			return dominant(s.mix)
		}
	}

	if len(tr.segments) > 0 {
		return dominant(tr.segments[len(tr.segments)-1].mix)
	}

	return 0
}

// damageIn is the damage dealt in (a, b], hits and damage over time.
func (tr *Trace) damageIn(a, b float64) float64 {
	d := 0.0

	for _, s := range tr.segments {
		lo, hi := math.Max(s.t0, a), math.Min(s.t1, b)
		if hi > lo {
			d += s.dotDamage * (hi - lo) / (s.t1 - s.t0)
		}
	}

	for _, h := range tr.hits {
		if h.t > a && h.t <= b {
			d += h.damage
		}
	}

	return d
}
