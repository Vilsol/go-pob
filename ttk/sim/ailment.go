package sim

import (
	"math"
	"sort"
	"strings"

	"github.com/Vilsol/go-pob/data"
)

// AilmentKind indexes the damaging ailments the timeline runs as instances.
type AilmentKind int

const (
	Bleed AilmentKind = iota
	Poison
	Ignite
	ailmentKinds
)

var ailmentNames = [ailmentKinds]string{"Bleed", "Poison", "Ignite"}

func (k AilmentKind) String() string { return ailmentNames[k] }

// AilmentTrack is the track of an ailment's live instances.
func AilmentTrack(k AilmentKind) string { return "ailment:" + strings.ToLower(k.String()) }

// instanced are the ailments the timeline runs one instance at a time; the others stay at the calc's steady rate.
var instanced = [ailmentKinds]bool{Bleed: true, Poison: true, Ignite: true}

// AilmentHand is what one landed hit of a hand applies.
type AilmentHand struct {
	// PerHit and PerCrit are instances per landed non-crit hit and per crit.
	PerHit, PerCrit float64
	// One instance's damage per second from a hit at its lowest and highest roll, and from a crit.
	HitMin, HitMax, CritMin, CritMax float64
}

// Ailment is one damaging ailment as the calc reports it for a state.
type Ailment struct {
	Kind            AilmentKind
	DurationSeconds float64
	// MaxActive is how many of the strongest instances deal damage at once; 0 is every one.
	MaxActive int
	// SteadyDPS is the calc's figure for this ailment, what the instances' long-run rate is checked against.
	SteadyDPS float64
	// Stacks is the calc's mean count of live instances; RollAverageFraction where in its roll the calc places the
	// instances that deal damage, from that count: the average of the strongest MaxActive of Stacks rolls. Both 0
	// for an ailment every instance of which deals damage.
	Stacks              float64
	RollAverageFraction float64
	// Hands parallels Outputs.Hands.
	Hands []AilmentHand
}

// readAilments reads the instanced ailments of a calc. Instances per hit are the calc's own stack count
// over the duration, spread over the hits the timeline lands, split between non-crits and crits as the
// calc weights them; one instance's damage comes from the calc's one-hit figures.
func readAilments(o *Outputs, global map[string]float64, hands []map[string]float64) {
	if len(o.Hands) == 0 {
		return
	}

	landed := 0.0
	for _, h := range o.Hands {
		landed += h.HitsPerAction * h.HitChanceFraction
	}

	if !o.SimultaneousHands {
		landed /= float64(len(o.Hands))
	}

	landedPerSecond := landed / turnsSeconds(o, 0)
	if landedPerSecond <= 0 {
		return
	}

	for k := range ailmentKinds {
		if !instanced[k] {
			continue
		}

		name := k.String()
		a := Ailment{Kind: k, DurationSeconds: global[name+"Duration"]}
		stacks := global[name+"Stacks"]

		switch k {
		case Bleed:
			a.SteadyDPS, a.MaxActive = global["BleedDPS"], int(math.Max(1, global["BleedStacksMax"]))
		case Poison:
			a.SteadyDPS = global["TotalPoisonDPS"]
		case Ignite:
			a.SteadyDPS, a.MaxActive = global["TotalIgniteDPS"], int(math.Max(1, global["IgniteStacksMax"]))
			if a.SteadyDPS == 0 {
				a.SteadyDPS = global["IgniteDPS"]
			}
		}

		if a.MaxActive > 0 {
			a.Stacks, a.RollAverageFraction = global[name+"Stacks"], global[name+"RollAverage"]/100
		}

		if a.SteadyDPS <= 0 || a.DurationSeconds <= 0 || stacks <= 0 {
			continue
		}

		perLanded := stacks / a.DurationSeconds / landedPerSecond
		ok := true

		for i, h := range o.Hands {
			out := hands[i]
			ch, cc := out[name+"ChanceOnHit"]/100, out[name+"ChanceOnCrit"]/100
			chance := ch*(1-h.CritChanceFraction) + cc*h.CritChanceFraction
			ah := AilmentHand{
				HitMin: out[name+"DPSFromHitMin"], HitMax: out[name+"DPSFromHitMax"],
				CritMin: out[name+"DPSFromCritMin"], CritMax: out[name+"DPSFromCritMax"],
			}

			if chance > 0 {
				ah.PerHit, ah.PerCrit = perLanded*ch/chance, perLanded*cc/chance
			}

			if ah.HitMax+ah.CritMax <= 0 {
				ok = false
			}

			a.Hands = append(a.Hands, ah)
		}

		if ok {
			o.Ailments = append(o.Ailments, a)
		}
	}
}

// ailment is the outputs' instanced ailment of kind k, or nil.
func (o *Outputs) ailment(k AilmentKind) *Ailment {
	for i := range o.Ailments {
		if o.Ailments[i].Kind == k {
			return &o.Ailments[i]
		}
	}

	return nil
}

// keepSteady drops the instanced ailments marked, leaving them in the steady rate.
func (o *Outputs) keepSteady(steady [ailmentKinds]bool) {
	keep := o.Ailments[:0]
	for _, a := range o.Ailments {
		if !steady[a.Kind] {
			keep = append(keep, a)
		}
	}

	o.Ailments = keep
}

// ailmentTolerance is how far an ailment's instances may run from the calc's steady figure at their steady
// count before a build keeps that ailment at the calc's rate.
const ailmentTolerance = 1e-3

// AilmentCheck is one ailment's convergence on a build: the instances' long-run rate against the calc's.
type AilmentCheck struct {
	Kind        AilmentKind
	InstanceDPS float64
	CalcDPS     float64
	Instanced   bool
	GapFraction float64
	// Stacks, MaxActive and RollAverageFraction are the calc's terms for the strongest instances: its mean count, how
	// many deal damage, and where in their roll it places them.
	Stacks              float64
	MaxActive           int
	RollAverageFraction float64
}

// Potential is the calc's mean count over how many deal damage: above 1 the calc places the strongest at its roll
// average of the mean count, where the instances take the strongest of a count that varies about it.
func (c AilmentCheck) Potential() float64 {
	if c.MaxActive == 0 {
		return 0
	}

	return c.Stacks / float64(c.MaxActive)
}

// checkAilments runs the Config state, and with toggles every toggle off, long enough for every ailment to
// reach its steady count, and keeps each whose instances do not reproduce the calc's figure in both at the
// calc's rate. GapFraction is the larger gap of the two.
func checkAilments(sc *Scenario, lookup *CalcLookup) ([]AilmentCheck, error) {
	cfg := sc.ConfigState()

	o, err := lookup.Outputs(cfg)
	if err != nil || len(o.Ailments) == 0 {
		return nil, err
	}

	states := []State{cfg}
	if len(sc.Toggles) > 0 {
		states = append(states, cfg&^(State(1)<<len(sc.Toggles)-1))
	}

	out := make([]AilmentCheck, 0, len(o.Ailments))
	for _, a := range o.Ailments {
		out = append(out, AilmentCheck{Kind: a.Kind, CalcDPS: a.SteadyDPS, Stacks: a.Stacks, MaxActive: a.MaxActive, RollAverageFraction: a.RollAverageFraction})
	}

	for i, s := range states {
		so, err := lookup.Outputs(s)
		if err != nil {
			return nil, err
		}

		r, err := longRun(*sc, lookup, s, 30)
		if err != nil {
			return nil, err
		}

		for k := range out {
			c := &out[k]
			steady := so.ailment(c.Kind)

			if steady == nil {
				continue
			}

			gap := r.ail[c.Kind]/steady.SteadyDPS - 1
			if i == 0 {
				c.InstanceDPS = r.ail[c.Kind]
			}

			if i == 0 || math.Abs(gap) > math.Abs(c.GapFraction) {
				c.GapFraction = gap
			}
		}
	}

	for k := range out {
		c := &out[k]
		c.Instanced = math.Abs(c.GapFraction) <= ailmentTolerance

		if !c.Instanced {
			lookup.KeepSteady(c.Kind)
		}
	}

	return out, nil
}

// instances reports whether the rest source named is an ailment run as instances.
func (o *Outputs) instances(name string) bool {
	for _, a := range o.Ailments {
		if a.Kind.String() == name {
			return true
		}
	}

	return false
}

// SteadyDPS is the part of the calc's damage over time the timeline accrues as a rate: everything but the
// ailments it runs as instances.
func (o *Outputs) SteadyDPS() float64 {
	v := o.RestDPS
	for _, a := range o.Ailments {
		v -= a.SteadyDPS
	}

	return math.Max(0, v)
}

// instance is one ailment instance, or in the averaged fight the expected count of instances alike. Its
// damage per second is uniform on [lo, hi]; a sampled instance has lo == hi.
type instance struct {
	end    float64
	w      float64
	lo, hi float64
}

type ailmentRun struct {
	live []instance
	// maxActive and cap come from the state at the latest application.
	maxActive int
	rate      float64
	pending   float64
}

// add adds an expected group of instances. One hit's instances are one chance however many states the
// averaged fight weighs it in: a group alike in end and damage joins the last one rather than standing as an
// independent chance.
func (a *ailmentRun) add(in instance) {
	if in.w <= 0 {
		return
	}

	for i := len(a.live) - 1; i >= 0 && a.live[i].end >= in.end-eps; i-- {
		if l := &a.live[i]; math.Abs(l.end-in.end) <= eps && l.lo == in.lo && l.hi == in.hi {
			l.w += in.w

			return
		}
	}

	a.live = append(a.live, in)
}

// expire drops the instances over by t.
func (a *ailmentRun) expire(t float64) {
	keep := a.live[:0]
	for _, in := range a.live {
		if in.end > t+eps {
			keep = append(keep, in)
		}
	}

	a.live = keep
}

func (a *ailmentRun) nextExpiry() float64 {
	next := math.Inf(1)
	for _, in := range a.live {
		next = math.Min(next, in.end)
	}

	return next
}

// gauss are 8-point Gauss-Legendre nodes and weights on [-1, 1].
var gauss = [8][2]float64{
	{-0.9602898564975363, 0.1012285362903763}, {-0.7966664774136267, 0.2223810344533745},
	{-0.5255324099163290, 0.3137066458778873}, {-0.1834346424956498, 0.3626837833783620},
	{0.1834346424956498, 0.3626837833783620}, {0.5255324099163290, 0.3137066458778873},
	{0.7966664774136267, 0.2223810344533745}, {0.9602898564975363, 0.1012285362903763},
}

// eval sets the rate the live instances deal now and the damage they will deal with no new instance.
func (a *ailmentRun) eval(t float64, pending bool) {
	a.rate, a.pending = 0, 0

	if len(a.live) == 0 {
		return
	}

	if a.maxActive == 0 {
		for _, in := range a.live {
			m := in.w * (in.lo + in.hi) / 2
			a.rate += m
			a.pending += m * (in.end - t)
		}

		capped := math.Min(a.rate, data.DotDpsCap)
		if a.rate > 0 {
			a.pending *= capped / a.rate
		}

		a.rate = capped

		return
	}

	sampled := true
	for _, in := range a.live {
		sampled = sampled && in.lo == in.hi && in.w == math.Trunc(in.w)
	}

	// The rate alone needs only the strongest now, not the strongest as each instance ends.
	if sampled && !pending {
		vals := make([]float64, 0, len(a.live))
		for _, in := range a.live {
			for range int(in.w) {
				vals = append(vals, in.lo)
			}
		}

		sort.Sort(sort.Reverse(sort.Float64Slice(vals)))

		for i := 0; i < a.maxActive && i < len(vals); i++ {
			a.rate += vals[i]
		}

		a.rate = math.Min(a.rate, data.DotDpsCap)

		return
	}

	order := append([]instance(nil), a.live...)
	sort.SliceStable(order, func(i, j int) bool { return order[i].end > order[j].end })

	var value func(k int) float64

	if sampled {
		value = sampledTop(order, a.maxActive)
	} else {
		value = expectedTop(order, a.maxActive)
	}

	if !pending {
		a.rate = math.Min(value(len(order)-1), data.DotDpsCap)

		return
	}

	for k := range order {
		v := math.Min(value(k), data.DotDpsCap)
		next := t
		if k+1 < len(order) {
			next = math.Max(order[k+1].end, t)
		}

		a.pending += v * (order[k].end - next)
		a.rate = v
	}
}

// sampledTop returns, for the instances in order, the sum of the n strongest of the first k+1.
func sampledTop(order []instance, n int) func(k int) float64 {
	vals := make([]float64, 0, len(order))
	sums := make([]float64, len(order))

	for k, in := range order {
		for range int(in.w) {
			vals = append(vals, in.lo)
		}

		sort.Sort(sort.Reverse(sort.Float64Slice(vals)))

		if len(vals) > n {
			vals = vals[:n]
		}

		for _, v := range vals {
			sums[k] += v
		}
	}

	return func(k int) float64 { return sums[k] }
}

// expectedTop returns, for the instances in order, the expected sum of the n strongest of the first k+1, each
// present with its weight as a chance and its damage uniform on its range: the integral over x of
// E[min(n, count above x)].
func expectedTop(order []instance, n int) func(k int) float64 {
	// Each instance's chance to be above x is linear between the ends of the ranges; integrate each stretch
	// between two ends with Gauss-Legendre, a flat stretch at one point.
	ends := make([]float64, 1, 1+2*len(order))
	for _, in := range order {
		ends = append(ends, in.lo, in.hi)
	}

	sort.Float64s(ends)

	var xs, widths []float64

	for i := 1; i < len(ends); i++ {
		a, b := ends[i-1], ends[i]
		if b-a <= 1e-12*math.Max(1, b) {
			continue
		}

		sloped := false
		for _, in := range order {
			sloped = sloped || (in.lo < b && in.hi > a && in.hi > in.lo)
		}

		if !sloped {
			xs, widths = append(xs, (a+b)/2), append(widths, b-a)

			continue
		}

		for _, g := range gauss {
			xs, widths = append(xs, (a+b)/2+g[0]*(b-a)/2), append(widths, g[1]*(b-a)/2)
		}
	}

	// p[g][j] is the chance exactly j instances are above xs[g], j = n meaning n or more.
	p := make([][]float64, len(xs))
	for g := range p {
		p[g] = make([]float64, n+1)
		p[g][0] = 1
	}

	vals := make([]float64, len(order))

	for k, in := range order {
		pieces := math.Max(1, math.Ceil(in.w-1e-12))
		q0 := in.w / pieces

		for g, x := range xs {
			q := q0 * survive(in, x)
			if q == 0 {
				continue
			}

			for range int(pieces) {
				row := p[g]
				row[n] += row[n-1] * q

				for j := n - 1; j >= 1; j-- {
					row[j] = row[j]*(1-q) + row[j-1]*q
				}

				row[0] *= 1 - q
			}
		}

		v := 0.0

		for g := range xs {
			e := 0.0
			for j := 1; j <= n; j++ {
				e += float64(j) * p[g][j]
			}

			v += e * widths[g]
		}

		vals[k] = v
	}

	return func(k int) float64 { return vals[k] }
}

// survive is the chance an instance's damage per second is above x.
func survive(in instance, x float64) float64 {
	switch {
	case x < in.lo:
		return 1
	case x >= in.hi:
		return 0
	default:
		return (in.hi - x) / (in.hi - in.lo)
	}
}
