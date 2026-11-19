package sim

import (
	"fmt"
	"math"
	"sort"

	"github.com/Vilsol/go-pob/ttk/result"
)

// hitsAveraged is the exact table for a short kill, else the averaged fight's hits counted to the part needed.
func (s *Session) hitsAveraged(tr *Trace) result.HitsToKill {
	if t, ok := s.exactTable(tr, 1, false); ok {
		return t
	}

	h := result.HitsToKill{ExpectedHits: float64(tr.Actions)}

	if tr.Killed && len(tr.hits) > 0 {
		last := tr.hits[len(tr.hits)-1]
		if last.t >= tr.EndSeconds-eps && last.damage > 0 && last.skill == 0 {
			needed := last.damage - tr.Overkill
			h.ExpectedHits = float64(tr.Actions-1) + needed/last.damage
		}
	}

	return h
}

func (s *Session) rerun(sc *Scenario, lookup Lookup) (*Trace, error) {
	return Run(sc, lookup, Expected, 0)
}

func deadOf(tr *Trace) float64 {
	if tr.Killed {
		return tr.EndSeconds
	}

	return 0
}

func lethalOf(tr *Trace) float64 { return tr.LethalSeconds }

func (s *Session) levers(tr *Trace) *result.Levers {
	sc := &s.req.Scenario
	lv := &result.Levers{EnemyDifferences: s.req.EnemyDiffs}

	var cum []float64

	removed := 0.0

	for _, h := range tr.hits {
		removed = sc.PoolDamage - h.pool
		cum = append(cum, removed)
	}

	const lastHits = 5
	if len(cum) > lastHits {
		lv.FirstHit = len(cum) - lastHits + 1
		cum = cum[len(cum)-lastHits:]
	} else if len(cum) > 0 {
		lv.FirstHit = 1
	}

	lv.CumulativeDamage = cum

	if len(tr.Outputs) > 0 && tr.Outputs[0].CullFraction > 0 && sc.PoolDamage > 0 {
		lv.CullFraction = tr.Outputs[0].CullFraction * sc.LifeDamage / sc.PoolDamage

		if tr.Culled > 0 {
			lv.CullSeconds = tr.CullSeconds
		}
	}

	for k, r := range sc.Stacks {
		lv.StackCaps = append(lv.StackCaps, result.StackCap{Track: r.ID, CapSeconds: tr.StackCaps[k], MaxValue: float64(r.Cap)})
	}

	for i, t := range sc.Toggles {
		if t.Kind != KindFlask || t.AlwaysOn() {
			continue
		}

		ft := result.FlaskTimes{
			Track: t.ID, DurationSeconds: t.DurationSeconds,
			ExpirySeconds: tr.Expiries[i], RefillSeconds: tr.Refills[i],
			GainPerSecond: t.GainPerSecond,
		}

		presses := append([]float64{0}, tr.Refills[i]...)
		for k, p := range presses {
			next := tr.EndSeconds
			if k+1 < len(presses) {
				next = presses[k+1]
			}

			ft.CoverSeconds = math.Max(ft.CoverSeconds, next-p)
		}

		ft.CoverGainPerSecond = coverGain(&t, sc.Warm, tr.EndSeconds)
		lv.Flasks = append(lv.Flasks, ft)
	}

	if more, err := s.rerun(sc, &scaled{inner: s.req.Lookup, factor: 1.01}); err == nil && more.Killed && tr.Killed {
		lv.OnePercentSeconds = more.EndSeconds - tr.EndSeconds
	}

	flipped := *sc
	flipped.Warm = !sc.Warm
	lv.FlippedStart = result.StartWarm

	if sc.Warm {
		lv.FlippedStart = result.StartCold
	}

	if f, err := s.rerun(&flipped, s.req.Lookup); err == nil {
		lv.FlippedDeadSeconds = deadOf(f)
		if f.Killed && tr.Killed {
			lv.FlippedSavedSeconds = tr.EndSeconds - f.EndSeconds
		}
	}

	if tr.Killed && (len(tr.Outputs) == 0 || tr.Outputs[0].CullFraction == 0) {
		if c, err := s.rerun(sc, &scaled{inner: s.req.Lookup, factor: 1, cull: cullingHit}); err == nil && c.Killed {
			lv.CullingSavedSeconds = tr.EndSeconds - c.EndSeconds
		}
	}

	lv.Breakpoints = s.breakpoints(tr)
	lv.SlackFraction = s.slack(tr)

	return lv
}

// coverGain is the charge gain per second at which presses back to back never wait for charges before end.
func coverGain(t *Toggle, warm bool, end float64) float64 {
	used := t.ChargesUsed * (1 - t.NotConsumeFraction)
	start := t.ChargesUsed

	if warm {
		start = t.ChargesMax
	}

	presses := int(math.Ceil(end/t.DurationSeconds - 1e-9))
	need := 0.0

	for k := 1; k < presses; k++ {
		need = math.Max(need, (float64(k+1)*used-start)/(float64(k)*t.DurationSeconds))
	}

	return need
}

// cullingHit is the cull of the "a culling hit would save" lever, the culling strike of the game.
const cullingHit = 0.1

// bisections is how many halvings the levers' searches for a damage factor take.
const bisections = 30

// slack is the share of its damage the averaged fight can lose and still kill in as many actions.
func (s *Session) slack(tr *Trace) float64 {
	if !tr.Killed || tr.Actions == 0 {
		return 0
	}

	same := func(f float64) bool {
		t, err := s.rerun(&s.req.Scenario, &scaled{inner: s.req.Lookup, factor: f})

		return err == nil && t.Killed && t.Actions <= tr.Actions
	}

	lo, hi := 0.0, 1.0
	for range bisections {
		mid := (lo + hi) / 2
		if same(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}

	return 1 - hi
}

// breakpoints are the nearest changes that remove a hit from a kill: from the exact table on a short kill, from
// the averaged fight otherwise.
func (s *Session) breakpoints(tr *Trace) []result.Breakpoint {
	base, exact := s.exactTable(tr, 1, false)
	if !tr.Killed || tr.Actions <= 1 {
		return nil
	}

	var out []result.Breakpoint

	fewer := func(t *Trace) bool { return t.Killed && t.Actions < tr.Actions }
	lo, hi := 1.0, 1.0

	for hi < 64 {
		hi *= 2

		if t, err := s.rerun(&s.req.Scenario, &scaled{inner: s.req.Lookup, factor: hi}); err == nil && fewer(t) {
			break
		}
	}

	if hi < 64 {
		for range bisections {
			mid := (lo + hi) / 2
			if t, err := s.rerun(&s.req.Scenario, &scaled{inner: s.req.Lookup, factor: mid}); err == nil && fewer(t) {
				hi = mid
			} else {
				lo = mid
			}
		}

		if to, err := s.rerun(&s.req.Scenario, &scaled{inner: s.req.Lookup, factor: hi}); err == nil {
			bp := result.Breakpoint{
				Label:              fmt.Sprintf("%.0f%% more damage removes one hit", (hi-1)*100),
				MoreDamageFraction: hi - 1, FromSeconds: tr.EndSeconds, ToSeconds: deadOf(to),
			}

			if moved, ok := s.exactTable(to, 1, false); ok && exact {
				bp.KillsFraction = variation(base, moved)
			}

			out = append(out, bp)
		}
	}

	hc := 1.0
	for _, o := range tr.Outputs {
		for _, h := range o.Hands {
			hc = math.Min(hc, h.HitChanceFraction)
		}
	}

	if hc < 1 {
		perfect := &scaled{inner: s.req.Lookup, factor: 1, perfectHit: true}
		if to, err := s.rerun(&s.req.Scenario, perfect); err == nil {
			bp := result.Breakpoint{Label: "100% chance to hit", HitChanceFraction: 1 - hc, FromSeconds: tr.EndSeconds, ToSeconds: deadOf(to)}
			if moved, ok := s.exactTable(tr, 1, true); ok && exact {
				bp.KillsFraction = variation(base, moved)
			}

			out = append(out, bp)
		}
	}

	return out
}

// variation is the share of kills that land on a different hit count.
func variation(a, b result.HitsToKill) float64 {
	p := map[int]float64{}
	for _, o := range a.Outcomes {
		p[o.Hits] += o.ProbabilityFraction
	}

	for _, o := range b.Outcomes {
		p[o.Hits] -= o.ProbabilityFraction
	}

	d := 0.0
	for _, v := range p {
		d += math.Abs(v)
	}

	return d / 2
}

// holdable reports whether a cause can be held at its Config value, and how.
func (s *Session) holdScenario(cause string) (*Scenario, bool) {
	sc := s.req.Scenario

	if cause == CauseDelays {
		sc.ActionDelaySeconds = 0

		return &sc, true
	}

	cfg := sc.ConfigState()

	for _, d := range sc.dims() {
		if d.cause == cause {
			full := sc.HoldEverything()
			sc.HoldMask = d.set(sc.HoldMask, d.get(full))
			sc.HoldValue = d.set(sc.HoldValue, d.get(cfg))

			return &sc, true
		}
	}

	return nil, false
}

// Hold re-runs the averaged fight with one cause held at its Config value.
func (s *Session) Hold(cause string) (result.Hold, error) {
	sc, ok := s.holdScenario(cause)
	if !ok {
		return result.Hold{}, fmt.Errorf("cause %q cannot be held", cause)
	}

	tr, err := s.rerun(sc, s.req.Lookup)
	if err != nil {
		return result.Hold{}, err
	}

	h := result.Hold{Cause: cause, Killed: tr.Killed, DeadSeconds: deadOf(tr), LethalSeconds: lethalOf(tr)}
	if tr.Killed && s.averaged.Killed {
		h.SavedSeconds = s.averaged.EndSeconds - tr.EndSeconds
	}

	return h, nil
}

// HoldAll re-runs the averaged fight with every cause held at its Config value.
func (s *Session) HoldAll() (*Trace, error) {
	sc := s.req.Scenario
	sc.ActionDelaySeconds = 0
	sc.HoldMask = sc.HoldEverything()
	sc.HoldValue = sc.ConfigState()

	return s.rerun(&sc, s.req.Lookup)
}

func (s *Session) autoHolds() error {
	type cand struct {
		cause   string
		seconds float64
	}

	var cands []cand

	for _, r := range s.res.Averaged.Dead.Rows {
		if _, ok := s.holdScenario(r.Cause); ok && r.Seconds > 0 {
			cands = append(cands, cand{r.Cause, r.Seconds})
		}
	}

	sort.SliceStable(cands, func(i, j int) bool { return cands[i].seconds > cands[j].seconds })

	for i, c := range cands {
		if i >= autoHolds {
			break
		}

		h, err := s.Hold(c.cause)
		if err != nil {
			return err
		}

		s.res.Holds = append(s.res.Holds, h)
	}

	return nil
}

type rangedRun struct {
	tr *Trace
	b  *builder
}

func (s *Session) rangedRun(values map[string]float64, ref result.FightRef) (result.RunSummary, *rangedRun, error) {
	sc, lookup, err := s.req.ApplyRanged(values)
	if err != nil {
		return result.RunSummary{}, nil, err
	}

	tr, err := Run(sc, lookup, Expected, 0)
	if err != nil {
		return result.RunSummary{}, nil, err
	}

	rr := &rangedRun{tr: tr, b: newBuilder(sc, lookup, s.req.Reference, s.req.Columns, s.req.Skill, s.req.Skills)}
	ref.Run = s.req.Run
	ref.Kind = result.FightAveraged

	return result.RunSummary{Fight: ref, Killed: tr.Killed, DeadSeconds: deadOf(tr), LethalSeconds: lethalOf(tr)}, rr, nil
}

func (s *Session) causeSeconds(rr *rangedRun, cause string) float64 {
	gi := rr.b.global(rr.tr)
	acc := rr.b.account(rr.tr, gi, 0, rr.tr.EndSeconds, result.BasisDead, quarters(rr.tr.EndSeconds))

	for _, r := range acc.Rows {
		if r.Cause == cause {
			return r.Seconds
		}
	}

	return 0
}

func (s *Session) ranged() error {
	g := &result.Ranged{}
	s.rangedRuns = map[result.FightRef]*rangedRun{}

	bound := func(id string, b result.Bound, values map[string]float64) (result.RunSummary, *rangedRun, error) {
		sum, rr, err := s.rangedRun(values, result.FightRef{Ranged: id, Bound: b})
		if err == nil {
			s.rangedRuns[sum.Fight] = rr
		}

		return sum, rr, err
	}

	all := func(pick func(r RangedInput) float64) map[string]float64 {
		out := map[string]float64{}
		for _, r := range s.req.Ranged {
			out[r.ID] = pick(r)
		}

		return out
	}

	var err error

	if g.AllLow, _, err = bound(result.AllInputs, result.BoundLow, all(func(r RangedInput) float64 { return r.Low })); err != nil {
		return err
	}

	if g.AllHigh, _, err = bound(result.AllInputs, result.BoundHigh, all(func(r RangedInput) float64 { return r.High })); err != nil {
		return err
	}

	for _, in := range s.req.Ranged {
		ri := result.RangedInput{
			ID: in.ID, Label: in.Label, Unit: in.Unit, Why: in.Why, Settle: in.Settle, Cause: in.Cause,
			LowValue: in.Low, NominalValue: in.Nominal, HighValue: in.High,
		}

		low, lr, err := bound(in.ID, result.BoundLow, map[string]float64{in.ID: in.Low})
		if err != nil {
			return err
		}

		high, hr, err := bound(in.ID, result.BoundHigh, map[string]float64{in.ID: in.High})
		if err != nil {
			return err
		}

		ri.Low, ri.High = low, high
		ri.SwingSeconds = math.Abs(high.DeadSeconds - low.DeadSeconds)
		ri.CauseLowSeconds = s.causeSeconds(lr, in.Cause)
		ri.CauseHighSeconds = s.causeSeconds(hr, in.Cause)
		g.Inputs = append(g.Inputs, ri)
	}

	sort.SliceStable(g.Inputs, func(i, j int) bool { return g.Inputs[i].SwingSeconds > g.Inputs[j].SwingSeconds })
	s.res.Ranged = g

	return nil
}
