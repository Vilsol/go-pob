package sim

import (
	"math"
	"math/rand/v2"
)

// Roll is one damage type's damage on one hit: the calc's range and its average. The calc averages a
// lucky roll as the best of two (three with extreme luck) and an unlucky one as the worst; a roll whose
// average sits off the middle of its range is that mix of best-of and plain rolls, which keeps its mean.
type Roll struct {
	Lo, Hi float64
	// Weights of the plain roll, the best of 2 and 3, the worst of 2 and 3.
	plain, best2, best3, worst2, worst3 float64
	// scale, when not 0, is the fallback: a plain roll times scale (an average the luck mix cannot reach).
	scale float64
}

// NewRoll reads a roll from the calc's range and average.
func NewRoll(lo, hi, avg float64) Roll {
	r := Roll{Lo: lo, Hi: hi, plain: 1}
	w := hi - lo
	mid := (lo + hi) / 2

	if w <= 1e-12*math.Max(1, math.Abs(hi)) {
		r.Lo, r.Hi = avg, avg

		return r
	}

	d := avg - mid
	ad := math.Abs(d)

	switch {
	case ad <= 1e-12*math.Max(1, math.Abs(mid)):
	case ad <= w/6:
		q := ad / (w / 6)
		r.plain = 1 - q

		if d > 0 {
			r.best2 = q
		} else {
			r.worst2 = q
		}
	case ad <= w/4:
		q := (ad - w/6) / (w/4 - w/6)
		r.plain = 0

		if d > 0 {
			r.best2, r.best3 = 1-q, q
		} else {
			r.worst2, r.worst3 = 1-q, q
		}
	case mid > 0:
		r.scale = avg / mid
	default:
		r.Lo, r.Hi = avg, avg
	}

	return r
}

// Mean is the roll's expected damage.
func (r Roll) Mean() float64 {
	if r.scale != 0 {
		return (r.Lo + r.Hi) / 2 * r.scale
	}

	w := r.Hi - r.Lo

	return r.Lo + w*(r.plain/2+r.best2*2/3+r.best3*3/4+r.worst2/3+r.worst3/4)
}

// Sample draws the roll's damage and the plain draw under it, uniform in [0, 1] whatever the luck: where an
// ailment from this roll falls in its own range, as the calc's ailment range assumes.
func (r Roll) Sample(rng *rand.Rand) (float64, float64) {
	w := r.Hi - r.Lo
	if w <= 0 {
		return r.Lo, 0.5
	}

	u := rng.Float64()
	first := u

	if r.scale == 0 {
		pick := rng.Float64()

		var n int

		best := true

		switch {
		case pick < r.best2:
			n = 2
		case pick < r.best2+r.best3:
			n = 3
		case pick < r.best2+r.best3+r.worst2:
			n, best = 2, false
		case pick < r.best2+r.best3+r.worst2+r.worst3:
			n, best = 3, false
		}

		for range n - 1 {
			if v := rng.Float64(); (best && v > u) || (!best && v < u) {
				u = v
			}
		}

		return r.Lo + w*u, first
	}

	return (r.Lo + w*u) * r.scale, first
}

// CDF is the chance the roll deals at most x.
func (r Roll) CDF(x float64) float64 {
	lo, hi := r.Lo, r.Hi
	if r.scale != 0 {
		lo, hi = lo*r.scale, hi*r.scale
	}

	if x < lo {
		return 0
	}

	if x >= hi {
		return 1
	}

	u := (x - lo) / (hi - lo)
	if r.scale != 0 {
		return u
	}

	v := 1 - u

	return r.plain*u + r.best2*u*u + r.best3*u*u*u + r.worst2*(1-v*v) + r.worst3*(1-v*v*v)
}

// Min is the least the roll can deal.
func (r Roll) Min() float64 {
	if r.scale != 0 {
		return r.Lo * r.scale
	}

	return r.Lo
}

// Max is the most the roll can deal.
func (r Roll) Max() float64 {
	if r.scale != 0 {
		return r.Hi * r.scale
	}

	return r.Hi
}
