package sim

import (
	"math"
	"sort"

	"github.com/Vilsol/go-pob/ttk/result"
)

// Points are the corners of the pool line: two at one time where a hit steps it.
func (tr *Trace) Points() []result.PoolPoint {
	var out []result.PoolPoint

	add := func(t, pool float64) {
		if n := len(out); n > 0 && out[n-1].TimeSeconds == t && out[n-1].PoolDamage == pool {
			return
		}

		out = append(out, result.PoolPoint{TimeSeconds: t, PoolDamage: pool})
	}

	add(0, tr.PoolDamage)

	hi := 0
	pool := tr.PoolDamage

	flushHits := func(upTo float64, inclusive bool) {
		for hi < len(tr.hits) && (tr.hits[hi].t < upTo || (inclusive && tr.hits[hi].t <= upTo)) {
			h := tr.hits[hi]
			add(h.t, pool)
			pool = h.pool
			add(h.t, pool)
			hi++
		}
	}

	for _, s := range tr.segments {
		flushHits(s.t0, true)
		add(s.t0, pool)
		pool = s.pool0 - s.dotDamage
		add(s.t1, pool)
	}

	flushHits(math.Inf(1), true)
	add(tr.EndSeconds, tr.EndPool)

	return out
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
}

// cells splits [a, b] into buckets and states. Hits count when a < t <= b, or t == a == 0.
func (tr *Trace) cells(a, b float64, edges []float64) [][]cell {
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

				if s.delay {
					c.delayTau += sh.w * (hi - lo)
					c.delayDmg += sh.dmg * frac
				} else {
					c.tau += sh.w * (hi - lo)
					c.dmg += sh.dmg * frac
					c.exp += sh.dmg * frac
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

			if i == last && tr.Killed {
				c.overkill += tr.Overkill * part
				c.culled += tr.Culled * part
			}
		}
	}

	return out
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
