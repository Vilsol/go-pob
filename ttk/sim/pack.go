package sim

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/Vilsol/go-pob/ttk/result"
)

// A pack's merged states carry the enemy kind and the empty-slot mark in toggle bits a build never reaches.
const (
	packKindShift = 12
	packKindBits  = 3
	// MaxPackKinds is how many kinds of enemy one pack can hold.
	MaxPackKinds = 1 << packKindBits
	emptySlotBit = State(1) << 15
	// CauseTargets is the account row of a pack's target slots left empty.
	CauseTargets = "targets"
	// TrackAlive and TrackDoomed are a pack's counts of enemies alive and of enemies not yet lethal.
	TrackAlive  = "pack:alive"
	TrackDoomed = "pack:not-lethal"
)

var ErrPackSetup = errors.New("pack")

// PackKind is one kind of enemy in a pack: how many of it, and its own fight against one of it.
type PackKind struct {
	Label   string
	Count   int
	Request *Request
}

// PackRequest is a pack to run: its kinds in the order the actions reach them.
type PackRequest struct {
	Run         string
	Fingerprint result.Fingerprint
	Encounter   result.EncounterSummary
	Kinds       []PackKind
	// TargetsPerAction is how many living enemies one action hits: the first ones in the pack's order.
	TargetsPerAction int
	// Reference is per target: its rates remove the whole pack in the time pool over (rate times targets).
	Reference  Reference
	Mode       result.RunMode
	Seed       uint32
	Samples    int
	Columns    int
	CapSeconds float64
	Owned      []result.OwnedState
	Assumed    []result.AssumedState
}

// enemies lists every enemy of the pack by kind, in order.
func (r *PackRequest) enemies() []int {
	var out []int

	for k, kind := range r.Kinds {
		for range kind.Count {
			out = append(out, k)
		}
	}

	return out
}

// packState is a kind's state in the pack's merged table.
func packState(kind int, s State) State {
	return s | State(kind)<<packKindShift //nolint:gosec // kind is below MaxPackKinds
}

func packKind(s State) int { return int(s >> packKindShift & (MaxPackKinds - 1)) }

// packLookup serves the merged table: each state from its kind's lookup, an empty slot as dealing nothing.
type packLookup struct {
	kinds []Lookup
	empty *Outputs
}

func (l *packLookup) Outputs(s State) (*Outputs, error) {
	if s&emptySlotBit != 0 {
		return l.empty, nil
	}

	return l.kinds[packKind(s)].Outputs(s &^ (State(MaxPackKinds-1) << packKindShift))
}

func (l *packLookup) Calcs() int {
	n := 0
	for _, k := range l.kinds {
		n += k.Calcs()
	}

	return n
}

// PackTrace is one pack fight: each enemy's own trace, and the merged trace the account and the plot read.
type PackTrace struct {
	Merged *Trace
	Foes   []*Trace
	Kinds  []int
	// Alive is the count of living enemies as steps; Doomed the count not yet lethal.
	Alive  []result.Step
	Doomed []result.Step
	// Empty are the times with fewer enemies alive than one action hits.
	Empty []result.Span
}

type packRun struct {
	e       *engine
	req     *PackRequest
	foes    []foe
	kinds   []int
	player  foe
	cur     int
	targets int
	dead    []bool

	merged *Trace
	index  map[State]int
	empty  *Outputs
	pend   []float64
	empt   []result.Span
}

// use makes enemy j (-1 the player) the engine's foe, keeping the one it held.
func (p *packRun) use(j int) {
	if j == p.cur {
		return
	}

	if p.cur < 0 {
		p.player = p.e.foe
	} else {
		p.foes[p.cur] = p.e.foe
	}

	if j < 0 {
		p.e.foe = p.player
	} else {
		p.e.foe = p.foes[j]
	}

	p.cur = j
}

// live are the enemies the next action hits: the first living ones, up to the targets per action.
func (p *packRun) live() []int {
	var out []int

	for j := range p.foes {
		if !p.dead[j] && len(out) < p.targets {
			out = append(out, j)
		}
	}

	return out
}

func (p *packRun) allDead() bool {
	for _, d := range p.dead {
		if !d {
			return false
		}
	}

	return true
}

// pool is the pack's remaining pool.
func (p *packRun) pool() float64 {
	v := 0.0

	for j := range p.foes {
		if j == p.cur {
			v += p.e.pool
		} else {
			v += p.foes[j].pool
		}
	}

	return v
}

// pending is the damage committed to the living enemies and not yet dealt.
func (p *packRun) pending() float64 {
	v := 0.0

	for j := range p.foes {
		if !p.dead[j] {
			v += p.pend[j]
		}
	}

	return v
}

// mergedIndex is a foe state's index in the merged table.
func (p *packRun) mergedIndex(j, local int) int {
	tr := p.foes[j].tr
	if j == p.cur {
		tr = p.e.tr
	}

	s := packState(p.kinds[j], tr.States[local])

	return p.register(s, tr.Outputs[local])
}

func (p *packRun) register(s State, o *Outputs) int {
	if i, ok := p.index[s]; ok {
		return i
	}

	p.index[s] = len(p.merged.States)
	p.merged.States = append(p.merged.States, s)
	p.merged.Outputs = append(p.merged.Outputs, o)

	return p.index[s]
}

// kill notes enemy j's death at the clock, closes its side and turns on what a kill turns on.
func (p *packRun) kill(j int) {
	p.use(j)
	p.dead[j] = true
	p.e.tr.Killed = true
	p.e.finishFoe()

	if !p.allDead() {
		p.use(-1)
		p.e.recentKill()
		p.use(j)
	}
}

// mergeSegment folds the targets' segments of [t0, t1] into one: each target holds 1/targets of the time in its
// states, the slots no living enemy fills the rest, in the empty state.
func (p *packRun) mergeSegment(t0, t1 float64, delay bool, targets []int, before []int, pool0, pend0 float64) {
	if p.e.light || t1 <= t0 {
		return
	}

	k := float64(p.targets)
	sg := segment{t0: t0, t1: t1, delay: delay, pool0: pool0, pend0: pend0}

	for _, j := range targets {
		p.use(j)

		segs := p.e.tr.segments
		if len(segs) <= before[j] {
			continue
		}

		s := segs[len(segs)-1]
		sg.dotDamage += s.dotDamage
		sg.steady += s.steady
		sg.added += s.added
		sg.pend1 += s.pend1
		sg.immune = sg.immune || s.immune

		for a := range s.ail {
			sg.ail[a] += s.ail[a]
		}

		for _, sh := range s.mix {
			sg.mix = append(sg.mix, share{state: p.mergedIndex(j, sh.state), w: sh.w / k, dmg: sh.dmg, steady: sh.steady})
		}
	}

	if g := len(targets); g < p.targets {
		cfg := p.req.Kinds[0].Request.Scenario.ConfigState()
		sg.mix = append(sg.mix, share{state: p.register(cfg|emptySlotBit, p.empty), w: float64(p.targets-g) / k})

		if n := len(p.empt); n > 0 && p.empt[n-1].EndSeconds >= t0-eps {
			p.empt[n-1].EndSeconds = t1
		} else {
			p.empt = append(p.empt, result.Span{StartSeconds: t0, EndSeconds: t1})
		}
	}

	p.merged.segments = append(p.merged.segments, sg)
}

// mergeHits copies enemy j's hits from index from into the merged trace, with the pack's pool and pending.
func (p *packRun) mergeHits(j, from int) {
	if p.e.light {
		return
	}

	p.use(j)
	tr := p.e.tr
	others := p.pool() - p.e.pool
	p.pend[j] = p.e.pending()
	otherPending := p.pending() - p.pend[j]

	if p.dead[j] {
		otherPending = p.pending()
	}

	for _, h := range tr.hits[from:] {
		mix := make([]share, len(h.mix))
		for i, sh := range h.mix {
			mix[i] = sh
			mix[i].state = p.mergedIndex(j, sh.state)
		}

		h.mix = mix
		h.pool += others
		h.pending += otherPending
		p.merged.hits = append(p.merged.hits, h)
	}
}

// runPack plays one pack fight. Enemies are hit in order, each action hitting the first living ones up to the
// targets per action; the player's toggles, conditions and rotation are one for the whole pack.
func runPack(req *PackRequest, mode Mode, seed uint32, light bool) (*PackTrace, error) {
	kinds := req.enemies()
	if len(kinds) == 0 || req.TargetsPerAction < 1 {
		return nil, fmt.Errorf("%w: no enemies or no targets", ErrPackSetup)
	}

	p := &packRun{
		req: req, kinds: kinds, cur: -1, targets: req.TargetsPerAction, dead: make([]bool, len(kinds)),
		merged: &Trace{Mode: mode, Seed: seed}, index: map[State]int{}, empty: &Outputs{Skill: req.Kinds[0].Request.Skill, CullMultiplier: 1},
		pend: make([]float64, len(kinds)),
	}

	for _, k := range kinds {
		kr := req.Kinds[k].Request
		p.foes = append(p.foes, newFoe(&kr.Scenario, kr.Lookup, mode, seed))
		p.merged.PoolDamage += kr.Scenario.PoolDamage
	}

	base := &req.Kinds[0].Request.Scenario
	p.e = &engine{foe: newFoe(base, req.Kinds[0].Request.Lookup, mode, seed), mode: mode, light: light}
	p.player = p.e.foe

	if mode == Sampled {
		p.e.rng = newRNG(seed)
	}

	if err := p.loop(base.CapSeconds); err != nil {
		return nil, err
	}

	return p.finish(), nil
}

func (p *packRun) loop(capSeconds float64) error {
	e := p.e

	for j := range p.foes {
		p.use(j)
		e.startFoe()
	}

	p.use(-1)
	e.startPlayer()
	e.settle()

	targets := p.live()
	p.use(targets[0])

	m, err := e.moment()
	if err != nil {
		return err
	}

	hasHands := len(m.first().Hands) > 0
	if !hasHands && m.sum(func(o *Outputs) float64 { return o.RestDPS }) <= 0 {
		return fmt.Errorf("averaged fight: %w", ErrNoDamage)
	}

	e.startOthers(m.first())

	nextHit := math.Inf(1)
	actionStart := 0.0
	inDelay := false
	acting := -1
	firstDot := -1.0

	// A skill with no hits burns every target from the moment it is one.
	burn := func(ts []int) {
		if hasHands {
			return
		}

		for _, j := range ts {
			p.use(j)
			e.dotOn = true
		}

		firstDot = math.Max(firstDot, 0)
	}

	burn(targets)

	begin := func() error {
		wait := 0.0

		// A brand's cast is weighed against the main skill's action on the lead target.
		if e.hasBrands() {
			p.use(p.live()[0])

			lead, err := e.moment()
			if err != nil {
				return err
			}

			wait = e.actionSeconds(lead) + e.sc.ActionDelaySeconds
		}

		p.use(-1)

		acting = e.pick(wait)
		if acting >= 0 {
			nextHit = e.t + e.skills[acting].ActionSeconds

			return nil
		}

		e.empower()
		p.use(p.live()[0])

		lead, err := e.moment()
		if err != nil {
			return err
		}

		nextHit = e.t + e.actionSeconds(lead)

		return nil
	}

	if hasHands {
		if err := begin(); err != nil {
			return err
		}
	}

	for {
		targets = p.live()
		burn(targets)

		p.use(-1)
		next := math.Min(e.nextToggle(), capSeconds)
		next = math.Min(next, math.Min(e.nextOther(), e.nextRecent()))

		if inDelay {
			next = math.Min(next, actionStart)
		} else {
			next = math.Min(next, nextHit)
		}

		moments := make([]*moment, len(targets))
		bandAt := make([]float64, len(targets))
		bandTo := make([]Band, len(targets))

		for i, j := range targets {
			p.use(j)
			was := e.band

			if moments[i], err = e.moment(); err != nil {
				return err
			}

			bandAt[i], bandTo[i] = e.nextBand(e.lifeVelocity(moments[i]))
			if e.band != was {
				if moments[i], err = e.moment(); err != nil {
					return err
				}
			}

			next = math.Min(next, math.Min(bandAt[i], e.nextExpiry()))

			// An enemy damage over time kills ends the step, so every target's step covers the same time.
			if net := e.dotRate(moments[i]) - e.sc.RegenPerSecond; net > 0 {
				next = math.Min(next, e.t+e.pool/net)
			}
		}

		t0 := e.t
		pool0, pend0 := p.pool(), p.pending()
		before := make([]int, len(p.foes))

		for i, j := range targets {
			p.use(j)
			before[j] = len(e.tr.segments)
			e.t = t0

			if e.advance(next, moments[i], inDelay) {
				p.kill(j)
			}

			p.pend[j] = e.pending()
		}

		e.t = math.Max(t0, next)
		p.use(-1)
		e.gain(e.t - t0)
		p.mergeSegment(t0, e.t, inDelay, targets, before, pool0, pend0)

		for i, j := range targets {
			if p.dead[j] {
				continue
			}

			p.use(j)

			if e.t >= bandAt[i]-eps {
				e.moveBand(bandTo[i])
			}

			e.evalAilments()
			p.pend[j] = e.pending()
		}

		p.use(-1)
		e.noteRecent()

		if p.allDead() || e.t >= capSeconds-eps {
			break
		}

		if k := e.dueOther(); k >= 0 {
			e.settle()
			e.usedOther(k)

			if err := p.everyTarget(func(m *moment) bool { return e.otherOn(m, k) }); err != nil {
				return err
			}

			if p.allDead() {
				break
			}

			continue
		}

		if inDelay && e.t >= actionStart-eps {
			inDelay = false
			e.settle()

			if err := begin(); err != nil {
				return err
			}

			continue
		}

		if !inDelay && e.t >= nextHit-eps && hasHands {
			e.settle()

			if firstDot < 0 {
				firstDot = e.t
			}

			if err := p.act(acting); err != nil {
				return err
			}

			if p.allDead() {
				break
			}

			if e.sc.ActionDelaySeconds > 0 {
				inDelay = true
				actionStart = e.t + e.sc.ActionDelaySeconds
			} else if err := begin(); err != nil {
				return err
			}

			continue
		}

		e.settle()
	}

	p.finishLoop(firstDot)

	return nil
}

// everyTarget lands f on each target of the action starting now, in its own state.
func (p *packRun) everyTarget(f func(m *moment) bool) error {
	for _, j := range p.live() {
		p.use(j)
		from := len(p.e.tr.hits)

		m, err := p.e.moment()
		if err != nil {
			return err
		}

		if f(m) {
			p.kill(j)
		}

		p.mergeHits(j, from)
	}

	p.use(-1)

	return nil
}

// act lands one action on its targets: the main skill's, or rotation skill acting's.
func (p *packRun) act(acting int) error {
	e := p.e
	p.use(-1)

	if acting >= 0 && e.skills[acting].Role == RoleBrand {
		e.attach(acting)

		return nil
	}

	if acting >= 0 {
		e.usedOther(acting)

		return p.everyTarget(func(m *moment) bool { return e.otherOn(m, acting) })
	}

	turn, action := e.hand, e.tr.Actions
	e.hand++
	e.tr.Actions++

	none, noCrit := 1.0, 1.0

	err := p.everyTarget(func(m *moment) bool {
		dead, landed, crit := e.strike(m, turn, action)
		none *= 1 - landed
		noCrit *= 1 - crit

		return dead
	})
	if err != nil {
		return err
	}

	if !p.allDead() && (none < 1 || noCrit < 1) {
		e.recentHit(1-none, 1-noCrit)
	}

	return nil
}

// finishLoop closes every enemy still standing at the clock, then the player.
func (p *packRun) finishLoop(firstDot float64) {
	t := p.e.t

	for j := range p.foes {
		if !p.dead[j] {
			p.use(j)
			p.e.t = t
			p.e.finishFoe()
		}
	}

	p.use(-1)
	p.e.t = t
	p.e.tr.FirstDotSeconds = math.Max(0, firstDot)

	if !p.allDead() {
		p.e.t = p.req.Kinds[0].Request.Scenario.CapSeconds
	}

	p.e.finishPlayer()
}

// finish assembles the pack's traces: each enemy's, and the merged one.
func (p *packRun) finish() *PackTrace {
	p.use(-1)

	out := &PackTrace{Kinds: p.kinds}
	mt := p.merged
	pl := p.player.tr
	mt.Killed = p.allDead()
	mt.Actions = pl.Actions
	mt.Toggles, mt.Expiries, mt.Refills, mt.Recent, mt.waits, mt.Folded = pl.Toggles, pl.Expiries, pl.Refills, pl.Recent, pl.waits, pl.Folded
	mt.casts, mt.attached = pl.casts, pl.attached
	mt.FirstDotSeconds = pl.FirstDotSeconds
	mt.Stacks = make([][]result.Step, len(p.req.Kinds[0].Request.Scenario.Stacks))
	mt.StackCaps = make([]float64, len(mt.Stacks))
	mt.Timed = make([][]Interval, len(p.req.Kinds[0].Request.Scenario.Timed))

	type death struct {
		t      float64
		lethal bool
	}

	var deaths []death

	lethal := 0.0
	allLethal := true

	for j := range p.foes {
		tr := p.foes[j].tr
		out.Foes = append(out.Foes, tr)
		mt.EndPool += tr.EndPool
		mt.Overkill += tr.Overkill
		mt.Culled += tr.Culled
		mt.Hits += tr.Hits
		mt.Added += tr.Added
		mt.CommittedNeverDealt += tr.CommittedNeverDealt
		mt.Blended = mt.Blended || tr.Blended

		if tr.Culled > 0 {
			mt.CullSeconds = math.Max(mt.CullSeconds, tr.CullSeconds)
		}

		if tr.Killed {
			deaths = append(deaths, death{tr.EndSeconds, false})
		}

		if tr.LethalSeconds > 0 {
			deaths = append(deaths, death{tr.LethalSeconds, true})
			lethal = math.Max(lethal, tr.LethalSeconds)
		} else {
			allLethal = false
		}
	}

	mt.EndSeconds = p.e.t
	if mt.Killed {
		mt.EndSeconds = 0
		for _, tr := range out.Foes {
			mt.EndSeconds = math.Max(mt.EndSeconds, tr.EndSeconds)
		}
	}

	if allLethal {
		mt.LethalSeconds = math.Min(lethal, mt.EndSeconds)
	}

	sort.SliceStable(deaths, func(a, b int) bool { return deaths[a].t < deaths[b].t })

	n := float64(len(p.foes))
	alive, doomed := n, n
	out.Alive = []result.Step{{TimeSeconds: 0, Value: n}}
	out.Doomed = []result.Step{{TimeSeconds: 0, Value: n}}

	for _, d := range deaths {
		if d.lethal {
			doomed--
			out.Doomed = append(out.Doomed, result.Step{TimeSeconds: d.t, Value: doomed})
		} else {
			alive--
			out.Alive = append(out.Alive, result.Step{TimeSeconds: d.t, Value: alive})
		}
	}

	out.Merged = mt
	out.Empty = p.empt

	return out
}
