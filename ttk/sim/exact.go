package sim

import (
	"fmt"
	"math"

	"github.com/Vilsol/go-pob/ttk/result"
)

// slot is one action of the exact table: when it lands, which hand, and the kill threshold.
type slot struct {
	t         float64
	o         *Outputs
	turn      int
	threshold float64
}

// slots lists the averaged fight's actions and extends them past its kill at the last state's pace.
func (s *Session) slots(tr *Trace, upTo int) []slot {
	var out []slot

	last := -1

	for _, h := range tr.hits {
		if h.action == last {
			continue
		}

		last = h.action
		o := tr.Outputs[dominant(h.mix)]
		out = append(out, slot{t: h.t, o: o, turn: h.action, threshold: s.threshold(o)})
	}

	if len(out) == 0 {
		return nil
	}

	o := out[len(out)-1].o

	for turn := out[len(out)-1].turn + 1; len(out) < upTo; turn++ {
		out = append(out, slot{t: out[len(out)-1].t + s.req.Scenario.ActionDelaySeconds + o.ActionSeconds(turn), o: o, turn: turn, threshold: s.threshold(o)})
	}

	return out
}

func (s *Session) threshold(o *Outputs) float64 {
	return s.req.Scenario.PoolDamage - o.CullFraction*s.req.Scenario.LifeDamage
}

// grid holds a damage distribution on cells of width delta; cell i stands for damage i*delta.
type grid struct {
	delta float64
	cells int
}

func (g grid) point(v float64) []float64 {
	out := make([]float64, g.cells+1)
	x := v / g.delta

	if x >= float64(g.cells) {
		out[g.cells] = 1

		return out
	}

	i := int(math.Floor(x))
	f := x - float64(i)
	out[i] += 1 - f
	out[i+1] += f

	return out
}

// roll is r's damage times f, each cell holding the mass within half a cell of it.
func (g grid) roll(r Roll, f float64) []float64 {
	lo, hi := r.Min()*f, r.Max()*f

	if hi-lo < g.delta*1e-9 {
		return g.point(r.Mean() * f)
	}

	out := make([]float64, g.cells+1)
	first := min(int(math.Max(0, math.Floor(lo/g.delta+0.5))), g.cells)
	prev := 0.0

	for i := first; i <= g.cells; i++ {
		b := (float64(i) + 0.5) * g.delta
		if i == g.cells {
			b = hi
		}

		c := r.CDF(math.Min(b, hi) / f)
		if b >= hi {
			c = 1
		}

		out[i] += c - prev
		prev = c

		if b >= hi {
			break
		}
	}

	return out
}

// conv adds two damages; mass past the last cell stays in it (the kill).
func (g grid) conv(a, b []float64) []float64 {
	full := convolve(a, b)
	out := make([]float64, g.cells+1)

	for i, v := range full {
		if v < 0 {
			v = 0
		}

		out[min(i, g.cells)] += v
	}

	return out
}

// convolve is the linear convolution of a and b through a radix-2 FFT.
func convolve(a, b []float64) []float64 {
	n := 1
	for n < len(a)+len(b) {
		n <<= 1
	}

	fa := make([]complex128, n)
	fb := make([]complex128, n)

	for i, v := range a {
		fa[i] = complex(v, 0)
	}

	for i, v := range b {
		fb[i] = complex(v, 0)
	}

	fft(fa, false)
	fft(fb, false)

	for i := range fa {
		fa[i] *= fb[i]
	}

	fft(fa, true)

	out := make([]float64, len(a)+len(b)-1)
	for i := range out {
		out[i] = real(fa[i]) / float64(n)
	}

	return out
}

func fft(x []complex128, inverse bool) {
	n := len(x)

	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}

		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}

	for size := 2; size <= n; size <<= 1 {
		ang := 2 * math.Pi / float64(size)
		if !inverse {
			ang = -ang
		}

		w := complex(math.Cos(ang), math.Sin(ang))

		for start := 0; start < n; start += size {
			wk := complex(1, 0)

			for k := range size / 2 {
				u := x[start+k]
				v := x[start+k+size/2] * wk
				x[start+k] = u + v
				x[start+k+size/2] = u - v
				wk *= w
			}
		}
	}
}

func mix(parts ...struct {
	w float64
	d []float64
}) []float64 {
	out := make([]float64, len(parts[0].d))

	for _, p := range parts {
		for i, v := range p.d {
			out[i] += p.w * v
		}
	}

	return out
}

type weighted = struct {
	w float64
	d []float64
}

// hitDist is one landed hit's damage, crit or not, as the sampled mode rolls it.
func (g grid) hitDist(h *Hand, crit bool) []float64 {
	ratio := h.blendRatio()

	if len(h.Types) == 0 {
		switch {
		case crit && h.CritDamage > 0:
			return g.point(h.CritDamage * ratio)
		case !crit && h.NonCritDamage > 0:
			return g.point(h.NonCritDamage * ratio)
		default:
			return g.point(h.AverageHitDamage)
		}
	}

	var out []float64

	for _, r := range h.rolls(crit) {
		d := g.roll(r, ratio)

		if out == nil {
			out = d
		} else {
			out = g.conv(out, d)
		}
	}

	return out
}

func (g grid) actionDist(h *Hand) []float64 {
	one := mix(
		weighted{1 - h.HitChanceFraction, g.point(0)},
		weighted{h.HitChanceFraction * (1 - h.CritChanceFraction), g.hitDist(h, false)},
		weighted{h.HitChanceFraction * h.CritChanceFraction, g.hitDist(h, true)},
	)

	n := int(math.Floor(h.HitsPerAction))
	frac := h.HitsPerAction - float64(n)

	nfold := func(k int) []float64 {
		d := g.point(0)
		for range k {
			d = g.conv(d, one)
		}

		return d
	}

	low := nfold(n)
	if frac == 0 {
		return low
	}

	return mix(weighted{1 - frac, low}, weighted{frac, g.conv(low, one)})
}

// exactDotShare is the most damage over time, as a share of the pool, a short kill may carry and still be
// tabled exactly: its deterministic accrual lowers each hit's threshold, and a kill it lands between hits is
// counted at the next hit.
const exactDotShare = 0.01

// dotBy is the damage over time the averaged fight dealt by t, at its last rate past its end.
func dotBy(tr *Trace, t float64) float64 {
	d, rate, end := 0.0, 0.0, 0.0

	for _, sg := range tr.segments {
		if sg.t1 > sg.t0 {
			rate = sg.dotDamage / (sg.t1 - sg.t0)
		}

		end = sg.t1

		switch {
		case t >= sg.t1:
			d += sg.dotDamage
		case t > sg.t0:
			d += rate * (t - sg.t0)
		}
	}

	if t > end {
		d += rate * (t - end)
	}

	return d
}

// exactTable is the hits-to-kill distribution of a short kill, convolved on a grid of the pool.
// It refuses fights with more than a sliver of damage over time, a tail it cannot close, or a rotation's other
// skills, whose uses it does not convolve.
func (s *Session) exactTable(tr *Trace, damageScale float64, perfectHit bool) (result.HitsToKill, bool) {
	if !tr.Killed || tr.Actions > exactActions || tr.Actions == 0 || (s.req.Scenario.Rotation && len(s.req.Skills) > 0) {
		return result.HitsToKill{}, false
	}

	if dotBy(tr, tr.EndSeconds) > exactDotShare*tr.PoolDamage || tr.Blended || len(s.req.Scenario.Phases) > 1 || s.req.Scenario.RegenPerSecond > 0 {
		return result.HitsToKill{}, false
	}

	slots := s.slots(tr, 8*tr.Actions+32)
	g := grid{delta: s.req.Scenario.PoolDamage / exactCells, cells: exactCells}
	alive := g.point(0)
	out := result.HitsToKill{Exact: true}
	left := 1.0

	type turnKey struct {
		o     *Outputs
		hands string
	}

	dists := map[turnKey][]float64{}

	for k, sl := range slots {
		hands := sl.o.actionHands(sl.turn)
		key := turnKey{sl.o, fmt.Sprint(hands)}

		dist, ok := dists[key]
		if !ok {
			dist = g.point(0)

			for _, hi := range hands {
				h := scaleHand(sl.o.Hands[hi], damageScale)
				if perfectHit {
					h.HitChanceFraction = 1
				}

				dist = g.conv(dist, g.actionDist(&h))
			}

			dists[key] = dist
		}

		next := g.conv(alive, dist)
		thr := max(0, int(math.Ceil((sl.threshold-damageScale*dotBy(tr, sl.t))/g.delta-1e-9)))
		killed := 0.0

		for i := thr; i <= g.cells; i++ {
			killed += next[i]
			next[i] = 0
		}

		alive = next
		left -= killed

		if killed > 1e-12 {
			out.Outcomes = append(out.Outcomes, result.HitOutcome{Hits: k + 1, Seconds: sl.t, ProbabilityFraction: killed})
		}

		if left < 1e-12 {
			break
		}
	}

	if left > 1e-9 || len(out.Outcomes) == 0 {
		return result.HitsToKill{}, false
	}

	// The tail below 1e-12 joins the last outcome so the table sums to one.
	out.Outcomes[len(out.Outcomes)-1].ProbabilityFraction += left

	for i := range out.Outcomes {
		o := &out.Outcomes[i]
		out.ExpectedHits += float64(o.Hits) * o.ProbabilityFraction

		if o.Hits == 1 {
			out.OneShotFraction = o.ProbabilityFraction
		}

		switch {
		case o.Hits < tr.Actions:
			o.Condition = "high rolls or critical strikes"
		case o.Hits > tr.Actions && slots[0].o.Hands[0].HitChanceFraction < 1:
			o.Condition = "a miss or low rolls"
		case o.Hits > tr.Actions:
			o.Condition = "low rolls"
		}
	}

	return out, true
}

func scaleHand(h Hand, f float64) Hand {
	if f == 1 {
		return h
	}

	h.AverageHitDamage *= f
	h.NonCritDamage *= f
	h.CritDamage *= f
	h.TotalDPS *= f
	h.TotalCritMin *= f
	h.TotalCritMax *= f
	types := make([]TypeRoll, len(h.Types))

	for i, t := range h.Types {
		types[i] = TypeRoll{MinDamage: t.MinDamage * f, MaxDamage: t.MaxDamage * f, HitAverageDamage: t.HitAverageDamage * f, CritAverageDamage: t.CritAverageDamage * f}
	}

	h.Types = types

	return h
}

// scaled is a lookup with every damage figure multiplied, for the levers' "more damage" re-runs.
type scaled struct {
	inner      Lookup
	factor     float64
	perfectHit bool
	// cull, when above the calc's, culls every landed hit at that share of maximum life.
	cull float64
	memo map[State]*Outputs
}

func (l *scaled) Calcs() int { return l.inner.Calcs() }

func (l *scaled) Outputs(st State) (*Outputs, error) {
	if o, ok := l.memo[st]; ok {
		return o, nil
	}

	o, err := l.inner.Outputs(st)
	if err != nil {
		return nil, err
	}

	c := *o
	c.Hands = make([]Hand, len(o.Hands))

	for i := range o.Hands {
		c.Hands[i] = scaleHand(o.Hands[i], l.factor)
		if l.perfectHit {
			c.Hands[i].HitChanceFraction = 1
		}
	}

	c.HitDPS *= l.factor
	c.RestDPS *= l.factor
	c.Ailments = make([]Ailment, len(o.Ailments))

	for i, a := range o.Ailments {
		a.SteadyDPS *= l.factor
		a.Hands = append([]AilmentHand(nil), a.Hands...)

		for j := range a.Hands {
			h := &a.Hands[j]
			h.HitMin, h.HitMax, h.CritMin, h.CritMax = h.HitMin*l.factor, h.HitMax*l.factor, h.CritMin*l.factor, h.CritMax*l.factor
		}

		c.Ailments[i] = a
	}

	c.Rest = make([]Source, len(o.Rest))

	for i, r := range o.Rest {
		c.Rest[i] = Source{Name: r.Name, DPS: r.DPS * l.factor}
	}

	c.Skills = append([]SkillUse(nil), o.Skills...)
	for i := range c.Skills {
		c.Skills[i].DPS *= l.factor
		c.Skills[i].DamagePerUse *= l.factor
	}

	if l.cull > c.CullFraction {
		c.CullFraction, c.CullRegularFraction = l.cull, math.Max(l.cull, c.CullRegularFraction)
	}

	if l.memo == nil {
		l.memo = map[State]*Outputs{}
	}

	l.memo[st] = &c

	return &c, nil
}
