package sim

import (
	"fmt"
	"math"
	"sort"

	"github.com/Vilsol/go-pob/ttk/result"
)

// Reference holds the rates the time account starts from (section 7.6 of the design).
type Reference struct {
	SidebarDPS   float64
	SidebarLabel string
	// ConfigDPS is the calc against this enemy in the Config state, summed the way PoB sums and with cull.
	ConfigDPS float64
	// RotationDPS is R: the main skill in the Config state against this enemy, without cull.
	RotationDPS float64
	// CulledRotationDPS is R with the calc's cull multiplier, as PoB reports the main skill.
	CulledRotationDPS float64
	Shared            bool
	// CastFraction is the share of the rotation's time brands' casts take from the main skill, whose hits' rate in
	// the Config state is MainHitDPS.
	CastFraction float64
	MainHitDPS   float64
	// Gaps are the other reasons the rotation's rate differs from Full DPS, before cull; FullPreCullDPS is Full DPS
	// before its cull.
	Gaps           []rateGap
	FullPreCullDPS float64
}

func (r Reference) result() result.ReferenceRates {
	return result.ReferenceRates{
		SidebarDPS:       r.SidebarDPS,
		SidebarLabel:     r.SidebarLabel,
		ConfigDPS:        r.ConfigDPS,
		RotationDPS:      r.RotationDPS,
		SharedActionTime: r.Shared,
	}
}

// Cause names of the rows the engine writes.
const (
	CauseSidebar  = "sidebar"
	CauseEnemy    = "enemy"
	CauseRotation = "rotation"
	CauseBands    = "life-bands"
	CauseWhole    = "whole-hits"
	CauseDelays   = "delays"
	CauseSeveral  = "several"
	CauseAilments = "ailments"
	CauseImmune   = "immune"
	CauseRecovery = "recovery"
	CauseLuck     = "luck"
)

// Tracks of the enemy's life band, boss phases and immune windows.
const (
	TrackFullLife = "enemy:full-life"
	TrackLowLife  = "enemy:low-life"
	TrackPhase    = "enemy:phase"
	TrackImmune   = "enemy:immune"
)

// phaseEdges are a fight's boss phases as buckets: each from its start to the end of its immune window.
func phaseEdges(tr *Trace) ([]float64, []string) {
	edges, labels := []float64{0}, []string(nil)

	for i, p := range tr.Phases {
		end := math.Min(p.ImmuneEndSeconds, tr.EndSeconds)
		if i == len(tr.Phases)-1 || p.EndSeconds == 0 {
			end = tr.EndSeconds
		}

		if end <= edges[len(edges)-1] && i > 0 {
			continue
		}

		edges, labels = append(edges, end), append(labels, p.Name)

		if end >= tr.EndSeconds {
			break
		}
	}

	edges[len(edges)-1] = tr.EndSeconds

	return edges, labels
}

// immuneSpans are the fight's immune windows.
func immuneSpans(tr *Trace) []result.Span {
	var out []result.Span

	for _, p := range tr.Phases {
		if p.EndSeconds > 0 && p.ImmuneEndSeconds > p.EndSeconds {
			out = append(out, result.Span{StartSeconds: p.EndSeconds, EndSeconds: math.Min(p.ImmuneEndSeconds, tr.EndSeconds), Reason: result.ReasonImmune})
		}
	}

	return out
}

// splitBudget is the cause split's budget: states in order of deficit until this share is covered or this many calcs spent.
const (
	splitCoverFraction = 0.95
	splitCalcs         = 40
	// unstableFraction: shares are unstable when the log ratios' sum is below this part of their absolute sum.
	unstableFraction = 0.1
)

// builder turns traces into result fights; it shares the result's state table across fights.
type builder struct {
	sc       *Scenario
	dims     []dim
	lookup   Lookup
	ref      Reference
	states   []State
	index    map[State]int
	outputs  []*Outputs
	columns  int
	rawLimit int
	skill    string
	// names are the rotation's skills, the main one first; brands the entries of them that are brands.
	names  []string
	brands []int
	splits int
	// reactionDead and reactionLethal are what the reaction time before cooldown skills costs the averaged fight's
	// dead and lethal times: the "Delays you set" row takes them from "Whole hits".
	reactionDead, reactionLethal float64
	// noSplit sends every state where several owned values differ to "Several causes at once", paying no calc.
	noSplit bool
	// emptySpans are a pack's times with fewer enemies alive than targets per action.
	emptySpans []result.Span
}

func newBuilder(sc *Scenario, lookup Lookup, ref Reference, columns int, skill string, others []SkillUse) *builder {
	names := make([]string, 1, 1+len(others))
	names[0] = skill

	var brands []int

	for _, o := range others {
		names = append(names, o.Name)

		if o.Role == RoleBrand {
			brands = append(brands, len(names)-1)
		}
	}

	return &builder{sc: sc, dims: sc.dims(), lookup: lookup, ref: ref, index: map[State]int{}, columns: columns, rawLimit: 200, skill: skill, names: names, brands: brands}
}

// name is rotation entry i's label; an entry the builder was not told of is named by its index.
func (b *builder) name(i int) string {
	if i < len(b.names) {
		return b.names[i]
	}

	return fmt.Sprintf("Skill %d", i)
}

func (b *builder) stateIndex(s State, o *Outputs) int {
	if i, ok := b.index[s]; ok {
		return i
	}

	b.index[s] = len(b.states)
	b.states = append(b.states, s)
	b.outputs = append(b.outputs, o)

	return b.index[s]
}

// global maps a trace's state indices into the result's table.
func (b *builder) global(tr *Trace) []int {
	out := make([]int, len(tr.States))
	for i, s := range tr.States {
		out[i] = b.stateIndex(s, tr.Outputs[i])
	}

	return out
}

func (b *builder) visited() []result.VisitedState {
	out := make([]result.VisitedState, len(b.states))

	for i, s := range b.states {
		sig := make([]result.OwnedValue, 0, len(b.dims))

		for _, d := range b.dims {
			sig = append(sig, result.OwnedValue{Owned: d.cause, Value: float64(d.get(s))})
		}

		o := b.outputs[i]
		cs := result.CalcSummary{DPS: o.DPS()}

		if len(o.Hands) > 0 {
			h := o.Hands[0]
			cs.HitDamage = h.AverageHitDamage
			cs.CritChanceFraction = h.CritChanceFraction
			cs.HitChanceFraction = h.HitChanceFraction
		}

		out[i] = result.VisitedState{Signature: sig, Calc: cs}
	}

	return out
}

func quarters(end float64) []float64 {
	return []float64{0, end / 4, end / 2, 3 * end / 4, end}
}

func bucketsOf(edges []float64) []result.Bucket {
	labels := []string{"First quarter", "Second quarter", "Third quarter", "Last quarter"}
	out := make([]result.Bucket, len(edges)-1)

	for i := range out {
		out[i] = result.Bucket{StartSeconds: edges[i], EndSeconds: edges[i+1], Label: labels[i%len(labels)]}
	}

	return out
}

// differs lists the owned values that differ from Config's.
func (b *builder) differs(s State) []int {
	var out []int

	for i, d := range b.dims {
		if d.get(s) != d.config {
			out = append(out, i)
		}
	}

	return out
}

type rowAcc struct {
	row     result.CauseRow
	buckets []float64
}

func (r *rowAcc) add(label string, term result.Term, seconds float64, bucket []float64, track string) {
	r.row.Parts = append(r.row.Parts, result.Part{Label: label, Term: term, Seconds: seconds, Track: track})
	r.row.Seconds += seconds

	for i := range r.buckets {
		r.buckets[i] += bucket[i]
	}
}

// account is section 7.6 over [a, c] of one trace.
func (b *builder) account(tr *Trace, gi []int, a, c float64, basis result.Basis, edges []float64) result.Account {
	points := tr.Points()
	nb := len(edges) - 1
	lethal := basis == result.BasisLethal
	cells := tr.cells(a, c, edges, lethal)
	r := b.ref.RotationDPS

	acc := result.Account{
		Basis:           basis,
		StartSeconds:    a,
		EndSeconds:      c,
		StartPoolDamage: poolAt(points, a),
		EndPoolDamage:   poolAt(points, c),
		SidebarDPS:      b.ref.SidebarDPS,
		ConfigDPS:       b.ref.ConfigDPS,
		RotationDPS:     r,
	}

	if c >= tr.EndSeconds-eps {
		acc.EndPoolDamage = tr.EndPool
	}

	// Per state over the window; per bucket for the rows.
	type agg struct {
		cell
		bucket []cell
	}

	perState := make([]agg, len(tr.States))
	removedB := make([]float64, nb)
	luckB := make([]float64, nb)
	overkillB := make([]float64, nb)
	culledB := make([]float64, nb)
	addedB := make([]float64, nb)

	for s := range perState {
		perState[s].bucket = make([]cell, nb)
	}

	for k := range nb {
		for s := range tr.States {
			x := cells[k][s]
			p := &perState[s]
			p.bucket[k] = x
			p.tau += x.tau
			p.dmg += x.dmg
			p.exp += x.exp
			p.delayTau += x.delayTau
			p.delayDmg += x.delayDmg
			p.overkill += x.overkill
			p.culled += x.culled
			p.luck += x.luck
			p.ail += x.ail
			p.immuneTau += x.immuneTau
			p.added += x.added
			addedB[k] += x.added
			removedB[k] += x.dmg + x.delayDmg - x.overkill + x.culled - x.added
			luckB[k] += x.luck
			overkillB[k] += x.overkill
			culledB[k] += x.culled
		}
	}

	for s, p := range perState {
		if p.tau+p.delayTau+p.immuneTau == 0 && p.dmg+p.delayDmg == 0 {
			continue
		}

		acc.States = append(acc.States, result.StateUse{
			State:          gi[s],
			Seconds:        p.tau + p.delayTau + p.immuneTau,
			Damage:         p.dmg + p.delayDmg,
			ExpectedDamage: p.exp + p.delayDmg,
		})
		acc.OverkillDamage += p.overkill
		acc.CulledDamage += p.culled
		acc.AddedDamage += p.added
	}

	sort.Slice(acc.States, func(i, j int) bool { return acc.States[i].State < acc.States[j].State })

	// On committed damage the pool is spent at lethal; what was committed past it is that moment's overkill.
	if lethal {
		committed := 0.0
		for _, su := range acc.States {
			committed += su.Damage
		}

		acc.EndPoolDamage, acc.CulledDamage = 0, 0
		if tr.Killed && tr.Culled > 0 && tr.EndSeconds <= c+eps {
			acc.CulledDamage = tr.Culled
		}

		acc.OverkillDamage = math.Max(0, committed-acc.StartPoolDamage-acc.AddedDamage+acc.CulledDamage)
		overkillB[nb-1] += acc.OverkillDamage
		culledB[nb-1] += acc.CulledDamage
		removedB[nb-1] += acc.CulledDamage - acc.OverkillDamage
	}

	removed := acc.StartPoolDamage - acc.EndPoolDamage
	scaled := func(rate float64) []float64 {
		out := make([]float64, nb)
		for k := range nb {
			out[k] = removedB[k] / rate
		}

		return out
	}

	diff := func(x, y []float64) []float64 {
		out := make([]float64, nb)
		for k := range nb {
			out[k] = x[k] - y[k]
		}

		return out
	}

	newRow := func(cause string, group result.CauseGroup, label string) *rowAcc {
		return &rowAcc{row: result.CauseRow{Cause: cause, Group: group, Label: label}, buckets: make([]float64, nb)}
	}

	rows := map[string]*rowAcc{}
	var order []string

	row := func(cause string, group result.CauseGroup, label string) *rowAcc {
		if rr, ok := rows[cause]; ok {
			return rr
		}

		rows[cause] = newRow(cause, group, label)
		order = append(order, cause)

		return rows[cause]
	}

	rc := b.ref.CulledRotationDPS
	sidebarB := scaled(b.ref.SidebarDPS)
	configB := scaled(b.ref.ConfigDPS)
	rcB := scaled(rc)
	rB := scaled(r)

	row(CauseSidebar, result.GroupStart, "Pool / sidebar DPS").add("Pool over the sidebar's DPS", result.TermSidebar, removed/b.ref.SidebarDPS, sidebarB, "")
	row(CauseEnemy, result.GroupYours, "This enemy, not Config's").add("The calc against this enemy", result.TermEnemy, removed/b.ref.ConfigDPS-removed/b.ref.SidebarDPS, diff(configB, sidebarB), "")

	shareSec, shareB := removed/rc-removed/b.ref.ConfigDPS, diff(rcB, configB)
	if b.ref.Shared {
		label := "Only the main skill acts on this timeline"
		if len(b.names) > 1 {
			label = "The priority rotation against Full DPS's sum of every skill used all the time"
		}

		rot := row(CauseRotation, result.GroupYours, "Skills share action time")

		// Each reason the rotation's rate falls short of Full DPS, as a rate with Full DPS's cull: a part of the row in
		// proportion; what they leave is the rest.
		gaps := []rateGap{{"Brand casts take the main skill's action time", b.ref.MainHitDPS * b.ref.CastFraction}}
		if len(b.names) > 1 {
			gaps = append(gaps, b.ref.Gaps...)
		}

		culled := 1.0
		if pre := b.ref.FullPreCullDPS; pre > 0 {
			culled = b.ref.ConfigDPS / pre
		}

		for _, g := range gaps {
			if g.dps == 0 || len(b.names) < 2 {
				continue
			}

			gB := make([]float64, nb)
			for k := range nb {
				gB[k] = removedB[k] * g.dps * culled / (rc * b.ref.ConfigDPS)
			}

			gSec := removed * g.dps * culled / (rc * b.ref.ConfigDPS)
			rot.add(g.label, result.TermRotation, gSec, gB, "")
			shareSec, shareB = shareSec-gSec, diff(shareB, gB)
		}

		if len(rot.row.Parts) > 0 {
			label = "The rest: cull and Full DPS's other sums"
		}

		rot.add(label, result.TermRotation, shareSec, shareB, "")
	}

	for _, d := range b.dims {
		switch {
		case d.slots:
			row(d.cause, d.group, d.label)
		case d.folded >= 0:
			row(d.cause, d.group, d.label+" between uses")
		case d.stack >= 0:
			row(d.cause, d.group, d.label+" build up")
		case d.timed >= 0:
			row(d.cause, d.group, d.label+" active")
		case d.cause != CauseBands:
			row(d.cause, d.group, d.label+" downtime")
		}
	}

	bands := row(CauseBands, result.GroupYours, "Enemy life bands")
	bands.add("Cull is counted on the pool, not as a rate", result.TermRotation, removed/r-removed/rc, diff(rB, rcB), "")

	if !b.ref.Shared {
		bands.add("Config's DPS and the main skill's differ", result.TermRotation, shareSec, shareB, "")
	}

	culledSec := make([]float64, nb)
	for k := range nb {
		culledSec[k] = -culledB[k] / r
	}

	bands.add("Culled", result.TermCulled, -acc.CulledDamage/r, culledSec, "")

	ailments := row(CauseAilments, result.GroupYours, "Ailments build up")
	whole := row(CauseWhole, result.GroupYours, "Whole hits")
	okB := make([]float64, nb)

	for k := range nb {
		okB[k] = overkillB[k] / r
	}

	whole.add("Overkill and the first action's wind-up", result.TermOverkill, acc.OverkillDamage/r, okB, "")

	immune := row(CauseImmune, result.GroupEncounter, "Immune and guarded windows")
	recovery := row(CauseRecovery, result.GroupEncounter, "Enemy recovery and guard")
	recB := make([]float64, nb)

	for k := range nb {
		recB[k] = addedB[k] / r
	}

	recovery.add("Pool the enemy recovered or a guard added", result.TermAdded, acc.AddedDamage/r, recB, "")

	delays := row(CauseDelays, result.GroupSettings, "Delays you set")
	several := row(CauseSeveral, result.GroupNotSplit, "Several causes at once")

	// Deficits: delays first, then by the toggles that differ from Config.
	delayB := make([]float64, nb)
	delaySec := 0.0
	wholeB := make([]float64, nb)
	wholeSec := 0.0

	type multi struct {
		s       int
		deficit float64
		bucket  []float64
		diffs   []int
	}

	var multis []multi

	toggleDef := make([]float64, len(b.dims))
	toggleB := make([][]float64, len(b.dims))

	for i := range toggleB {
		toggleB[i] = make([]float64, nb)
	}

	ailB := make([]float64, nb)
	ailSec := 0.0
	immB := make([]float64, nb)
	immSec := 0.0

	for s, p := range perState {
		db := make([]float64, nb)
		def := 0.0
		steadyAil := 0.0

		for _, a := range tr.Outputs[s].Ailments {
			steadyAil += a.SteadyDPS
		}

		for k := range nb {
			x := p.bucket[k]
			dd := x.delayTau - x.delayDmg/r
			delayB[k] += dd
			delaySec += dd
			immB[k] += x.immuneTau
			immSec += x.immuneTau
			// Instanced ailments short of the calc's steady figure: they are building up.
			ad := (x.tau*steadyAil - x.ail) / r
			ailB[k] += ad
			ailSec += ad
			db[k] = x.tau - x.exp/r - ad
			def += db[k]
		}

		ds := b.differs(tr.States[s])

		switch len(ds) {
		case 0:
			wholeSec += def
			for k := range nb {
				wholeB[k] += db[k]
			}
		case 1:
			toggleDef[ds[0]] += def
			for k := range nb {
				toggleB[ds[0]][k] += db[k]
			}
		default:
			multis = append(multis, multi{s: s, deficit: def, bucket: db, diffs: ds})
		}
	}

	if cost := b.reactionCost(tr, a, c, basis); cost != 0 {
		moved := waitShares(tr.waits, a, c, edges)
		for k := range nb {
			wholeB[k] -= cost * moved[k]
		}

		wholeSec -= cost
		reaction := make([]float64, nb)

		for k := range nb {
			reaction[k] = cost * moved[k]
		}

		delays.add("Waiting out the reaction time before a cooldown skill", result.TermDeficit, cost, reaction, "")

		for _, sp := range tr.waits {
			if lo, hi := math.Max(sp.StartSeconds, a), math.Min(sp.EndSeconds, c); hi > lo {
				delays.row.Spans = append(delays.row.Spans, result.Span{StartSeconds: lo, EndSeconds: hi, Reason: sp.Reason})
			}
		}
	}

	whole.add("Damage that has not started yet", result.TermDeficit, wholeSec, wholeB, "")
	immune.add("The enemy could not be damaged", result.TermDeficit, immSec, immB, TrackImmune)

	for _, sp := range immuneSpans(tr) {
		if lo, hi := math.Max(sp.StartSeconds, a), math.Min(sp.EndSeconds, c); hi > lo {
			immune.row.Spans = append(immune.row.Spans, result.Span{StartSeconds: lo, EndSeconds: hi, Reason: sp.Reason})
		}
	}

	immune.row.Repeats = len(immune.row.Spans)
	ailments.add("Instances short of the calc's steady count", result.TermDeficit, ailSec, ailB, "")
	delays.add("Waiting out the action delay", result.TermDeficit, delaySec, delayB, "")
	delays.row.Repeats = len(delays.row.Spans)

	sort.Slice(multis, func(i, j int) bool { return math.Abs(multis[i].deficit) > math.Abs(multis[j].deficit) })

	total := 0.0
	for _, m := range multis {
		total += math.Abs(m.deficit)
	}

	covered := 0.0
	calcs0 := b.lookup.Calcs()
	severalSec := 0.0
	severalB := make([]float64, nb)

	for _, m := range multis {
		spent := b.lookup.Calcs() - calcs0
		if (total > 0 && covered >= splitCoverFraction*total) || spent >= splitCalcs || b.noSplit {
			severalSec += m.deficit
			for k := range nb {
				severalB[k] += m.bucket[k]
			}

			continue
		}

		split := result.Split{State: gi[m.s], DeficitSeconds: m.deficit}
		base := tr.Outputs[m.s].DPS()
		logs := make([]float64, len(m.diffs))
		sum, abs := 0.0, 0.0

		for j, ti := range m.diffs {
			o, err := b.lookup.Outputs(b.dims[ti].set(tr.States[m.s], b.dims[ti].config))
			ratio := math.NaN()

			if err == nil && base > 0 {
				ratio = o.DPS() / base
			}

			if ratio > 0 {
				logs[j] = math.Log(ratio)
			}

			sum += logs[j]
			abs += math.Abs(logs[j])
			split.Shares = append(split.Shares, result.Share{Cause: b.dims[ti].cause, RestoredRatio: ratio})
		}

		covered += math.Abs(m.deficit)

		if abs == 0 || math.Abs(sum) < unstableFraction*abs {
			split.Unstable = true
			for j := range split.Shares {
				split.Shares[j].RestoredRatio = finite(split.Shares[j].RestoredRatio)
			}

			acc.Splits = append(acc.Splits, split)
			severalSec += m.deficit

			for k := range nb {
				severalB[k] += m.bucket[k]
			}

			continue
		}

		for j, ti := range m.diffs {
			f := logs[j] / sum
			split.Shares[j].ShareFraction = f
			toggleDef[ti] += m.deficit * f

			for k := range nb {
				toggleB[ti][k] += m.bucket[k] * f
			}
		}

		acc.Splits = append(acc.Splits, split)
	}

	acc.SplitCalcs = b.lookup.Calcs() - calcs0
	acc.SplitCoveredFraction = 1

	if total > 0 {
		acc.SplitCoveredFraction = math.Min(1, covered/total)
	}

	several.add("Deficit no one cause could take", result.TermDeficit, severalSec, severalB, "")

	for i, d := range b.dims {
		rr := rows[d.cause]

		if d.slots {
			rr.add("Fewer enemies alive than the action hits", result.TermDeficit, toggleDef[i], toggleB[i], d.track)

			for _, sp := range b.emptySpans {
				if lo, hi := math.Max(sp.StartSeconds, a), math.Min(sp.EndSeconds, c); hi > lo {
					rr.row.Spans = append(rr.row.Spans, result.Span{StartSeconds: lo, EndSeconds: hi})
				}
			}

			rr.row.Repeats = len(rr.row.Spans)

			continue
		}

		if d.folded >= 0 {
			rr.add(d.label+" on or off against the calc's average", result.TermDeficit, toggleDef[i], toggleB[i], d.track)

			for _, iv := range tr.Folded[d.folded] {
				if lo, hi := math.Max(iv.StartSeconds, a), math.Min(iv.EndSeconds, c); iv.OnFraction == 0 && hi > lo {
					rr.row.Spans = append(rr.row.Spans, result.Span{StartSeconds: lo, EndSeconds: hi, Reason: result.ReasonExpired})
				}
			}

			rr.row.Repeats = len(rr.row.Spans)

			continue
		}

		if d.cause == CauseBands {
			rr.add("On full or low life where Config asserts otherwise", result.TermDeficit, toggleDef[i], toggleB[i], d.track)

			for _, sp := range tr.Bands {
				lo, hi := math.Max(sp.StartSeconds, a), math.Min(sp.EndSeconds, c)
				if int(sp.Band) == d.config || hi <= lo {
					continue
				}

				rr.row.Spans = append(rr.row.Spans, result.Span{StartSeconds: lo, EndSeconds: hi})
			}

			rr.row.Repeats = len(rr.row.Spans)

			continue
		}

		if d.stack >= 0 {
			rr.add(d.label+" below Config's count", result.TermDeficit, toggleDef[i], toggleB[i], d.track)

			steps := tr.Stacks[d.stack]
			for j, st := range steps {
				end := tr.EndSeconds
				if j+1 < len(steps) {
					end = steps[j+1].TimeSeconds
				}

				lo, hi := math.Max(st.TimeSeconds, a), math.Min(end, c)
				if st.Value >= float64(d.config)-1e-9 || hi <= lo {
					continue
				}

				reason := result.ReasonNotBuilt
				if rs := tr.StackReasons; d.stack < len(rs) && j < len(rs[d.stack]) && rs[d.stack][j] != result.ReasonNone {
					reason = rs[d.stack][j]
				}

				if n := len(rr.row.Spans); n > 0 && rr.row.Spans[n-1].EndSeconds >= lo-eps && rr.row.Spans[n-1].Reason == reason {
					rr.row.Spans[n-1].EndSeconds = hi
				} else {
					rr.row.Spans = append(rr.row.Spans, result.Span{StartSeconds: lo, EndSeconds: hi, Reason: reason})
				}
			}

			rr.row.Repeats = len(rr.row.Spans)

			continue
		}

		if d.timed >= 0 {
			rr.add(d.label+" while it holds", result.TermDeficit, toggleDef[i], toggleB[i], d.track)

			for _, iv := range tr.Timed[d.timed] {
				if lo, hi := math.Max(iv.StartSeconds, a), math.Min(iv.EndSeconds, c); iv.OnFraction > 0 && hi > lo {
					rr.row.Spans = append(rr.row.Spans, result.Span{StartSeconds: lo, EndSeconds: hi})
				}
			}

			rr.row.Repeats = len(rr.row.Spans)

			continue
		}

		rr.add(d.label+" off", result.TermDeficit, toggleDef[i], toggleB[i], d.track)

		ivs := tr.Toggles
		k := i

		if d.recent >= 0 {
			ivs, k = tr.Recent, d.recent
		}

		for _, iv := range ivs[k] {
			lo, hi := math.Max(iv.StartSeconds, a), math.Min(iv.EndSeconds, c)
			if iv.OnFraction >= 1-1e-12 || hi <= lo {
				continue
			}

			reason := iv.Reason
			if d.recent >= 0 {
				reason = result.ReasonNotBuilt

				// A chance-driven condition changes its chance at every hit: its stretches below certain are one span.
				if n := len(rr.row.Spans); n > 0 && rr.row.Spans[n-1].EndSeconds >= lo-eps {
					rr.row.Spans[n-1].EndSeconds = hi

					continue
				}
			}

			rr.row.Spans = append(rr.row.Spans, result.Span{StartSeconds: lo, EndSeconds: hi, Reason: reason})
		}

		rr.row.Repeats = len(rr.row.Spans)
	}

	if tr.Mode == Sampled {
		lb := make([]float64, nb)
		luck := 0.0

		for k := range nb {
			lb[k] = luckB[k] / r
			luck += lb[k]
		}

		row(CauseLuck, result.GroupLuck, "Luck in this fight").add("The dice against the expected damage of the same actions", result.TermLuck, luck, lb, "")
	}

	for _, cause := range order {
		rr := rows[cause]
		rr.row.BucketSeconds = rr.buckets
		rr.row.Kind = b.kindOf(cause)

		if rr.row.Repeats > 0 {
			rr.row.EachSeconds = rr.row.Seconds / float64(rr.row.Repeats)
		}

		acc.Rows = append(acc.Rows, rr.row)
	}

	b.splits += acc.SplitCalcs

	return acc
}

// causeKinds are the kinds of the rows every account has.
var causeKinds = map[string]result.CauseKind{
	CauseSidebar: result.CauseKindSidebar, CauseEnemy: result.CauseKindEnemy, CauseRotation: result.CauseKindRotation,
	CauseBands: result.CauseKindLifeBands, CauseWhole: result.CauseKindWholeHits, CauseDelays: result.CauseKindDelays,
	CauseSeveral: result.CauseKindSeveral, CauseAilments: result.CauseKindAilments, CauseImmune: result.CauseKindImmune,
	CauseRecovery: result.CauseKindRecovery, CauseLuck: result.CauseKindLuck,
}

// kindOf is a row's kind: an owned value's by what it holds, else the fixed row's.
func (b *builder) kindOf(cause string) result.CauseKind {
	for _, d := range b.dims {
		if d.cause != cause || cause == CauseBands {
			continue
		}

		switch {
		case d.slots:
			return result.CauseKindTargets
		case d.stack >= 0:
			return result.CauseKindStacks
		case d.timed >= 0:
			return result.CauseKindMonsterMod
		case d.recent >= 0:
			return result.CauseKindRecently
		default:
			return result.CauseKindFlask
		}
	}

	return causeKinds[cause]
}

func finite(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}

	return v
}

// reactionCost is the part of [a, c] the reaction time before cooldown skills cost: the averaged fight's cost on
// the dead and lethal bases, and a window's share of it by the waits inside the window.
func (b *builder) reactionCost(tr *Trace, a, c float64, basis result.Basis) float64 {
	if len(tr.waits) == 0 {
		return 0
	}

	switch basis {
	case result.BasisDead:
		return b.reactionDead
	case result.BasisLethal:
		return b.reactionLethal
	default:
		all, in := 0.0, 0.0

		for _, sp := range tr.waits {
			all += math.Max(0, math.Min(sp.EndSeconds, tr.EndSeconds)-sp.StartSeconds)
			in += math.Max(0, math.Min(sp.EndSeconds, c)-math.Max(sp.StartSeconds, a))
		}

		if all <= 0 {
			return 0
		}

		return b.reactionDead * in / all
	}
}

// waitShares splits the waits inside [a, c] by bucket, as shares summing to one.
func waitShares(waits []result.Span, a, c float64, edges []float64) []float64 {
	nb := len(edges) - 1
	out := make([]float64, nb)
	total := 0.0

	for _, sp := range waits {
		for k := range nb {
			lo, hi := math.Max(math.Max(sp.StartSeconds, a), edges[k]), math.Min(math.Min(sp.EndSeconds, c), edges[k+1])
			if hi > lo {
				out[k] += hi - lo
				total += hi - lo
			}
		}
	}

	if total <= 0 {
		out[nb-1] = 1

		return out
	}

	for k := range out {
		out[k] /= total
	}

	return out
}

// ledger is damage by source over the fight's buckets.
func (b *builder) ledger(tr *Trace, edges []float64) result.Ledger {
	nb := len(edges) - 1
	l := result.Ledger{PoolDamage: tr.PoolDamage, EndPoolDamage: tr.EndPool, CulledDamage: tr.Culled}

	for _, h := range tr.hits {
		if h.t > edges[0] || (edges[0] == 0 && h.t == 0) {
			if h.t <= edges[nb] {
				l.OverkillDamage += h.overkill
			}
		}
	}

	for _, s := range tr.segments {
		if lo, hi := math.Max(s.t0, edges[0]), math.Min(s.t1, edges[nb]); hi > lo && s.t1 > s.t0 {
			l.AddedDamage += s.added * (hi - lo) / (s.t1 - s.t0)
		}
	}

	for _, ad := range tr.adds {
		if ad.t > edges[0] && ad.t <= edges[nb] {
			l.AddedDamage += ad.amount
		}
	}
	idx := map[string]int{}

	src := func(name string) *result.LedgerSource {
		if i, ok := idx[name]; ok {
			return &l.Sources[i]
		}

		idx[name] = len(l.Sources)
		l.Sources = append(l.Sources, result.LedgerSource{Source: name, BucketDamage: make([]float64, nb)})

		return &l.Sources[idx[name]]
	}

	src(b.skill + " hits")

	for _, s := range tr.segments {
		if s.dotDamage == 0 {
			continue
		}

		for k := range nb {
			lo, hi := math.Max(s.t0, edges[k]), math.Min(s.t1, edges[k+1])
			if hi <= lo {
				continue
			}

			frac := (hi - lo) / (s.t1 - s.t0)

			for _, sh := range s.mix {
				o := tr.Outputs[sh.state]
				steady := o.SteadyDPS()

				for _, r := range o.Rest {
					if o.instances(r.Name) || steady <= 0 {
						continue
					}

					ls := src(r.Name)
					v := sh.steady * frac * r.DPS / steady
					ls.BucketDamage[k] += v
					ls.Damage += v
				}
			}

			for a, d := range s.ail {
				if d == 0 {
					continue
				}

				ls := src(AilmentKind(a).String())
				ls.BucketDamage[k] += d * frac
				ls.Damage += d * frac
			}
		}
	}

	for _, h := range tr.hits {
		if (h.t <= edges[0] && edges[0] > 0) || h.t > edges[nb] {
			continue
		}

		k := min(max(sort.SearchFloat64s(edges[1:], h.t), 0), nb-1)
		ls := src(b.name(h.skill) + " hits")
		ls.BucketDamage[k] += h.damage
		ls.Damage += h.damage
	}

	return l
}

// fight is one trace as the page reads it.
func (b *builder) fight(tr *Trace, kind result.FightKind) result.Fight {
	gi := b.global(tr)
	edges, buckets := fightBuckets(tr)

	f := result.Fight{
		Kind:          kind,
		Killed:        tr.Killed,
		EndSeconds:    tr.EndSeconds,
		PoolDamage:    tr.PoolDamage,
		EndPoolDamage: tr.EndPool,
		Actions:       tr.Actions,
		Hits:          tr.Hits,
		Buckets:       buckets,
	}

	if kind == result.FightSampled {
		f.Seed = tr.Seed
	}

	if tr.Killed {
		f.DeadSeconds = tr.EndSeconds
	}

	f.LethalSeconds = tr.LethalSeconds

	f.Dead = b.account(tr, gi, 0, tr.EndSeconds, result.BasisDead, edges)

	if f.LethalSeconds > 0 {
		lethal := b.account(tr, gi, 0, f.LethalSeconds, result.BasisLethal, edges)
		f.Lethal = &lethal
	}

	f.Ledgers = []result.Ledger{b.ledger(tr, edges)}
	f.Ledgers[0].CommittedNeverDealtDamage = tr.CommittedNeverDealt
	f.Enemy = result.EnemySide{CulledDamage: tr.Culled}

	guard := 0.0
	for _, ad := range tr.adds {
		guard += ad.amount
	}

	if rec := tr.Added - guard; rec > 0 {
		f.Enemy.Added = append(f.Enemy.Added, result.PoolFlow{Source: "Recovery", Damage: rec})
	}

	if guard > 0 {
		f.Enemy.Added = append(f.Enemy.Added, result.PoolFlow{Source: "Guard", Damage: guard})
	}
	f.Annotations = b.annotations(tr)
	f.Tracks = b.tracks(tr)
	f.Overview = b.window(tr, gi, 0, tr.EndSeconds, b.columns, false)

	return f
}

// fightBuckets are a fight's buckets: its boss phases when it has several, else its quarters.
func fightBuckets(tr *Trace) ([]float64, []result.Bucket) {
	edges := quarters(tr.EndSeconds)
	buckets := bucketsOf(edges)

	if len(tr.Phases) > 1 {
		var labels []string

		edges, labels = phaseEdges(tr)
		buckets = make([]result.Bucket, len(labels))

		for i := range buckets {
			buckets[i] = result.Bucket{StartSeconds: edges[i], EndSeconds: edges[i+1], Label: labels[i]}
		}
	}

	return edges, buckets
}

// cutBuckets cuts a fight's buckets to [a, c].
func cutBuckets(buckets []result.Bucket, a, c float64) ([]float64, []result.Bucket) {
	edges := []float64{a}

	var out []result.Bucket

	for _, bk := range buckets {
		lo, hi := math.Max(bk.StartSeconds, a), math.Min(bk.EndSeconds, c)
		if hi <= lo {
			continue
		}

		out = append(out, result.Bucket{StartSeconds: lo, EndSeconds: hi, Label: bk.Label})
		edges = append(edges, hi)
	}

	if len(out) == 0 {
		return []float64{a, c}, []result.Bucket{{StartSeconds: a, EndSeconds: c}}
	}

	out[len(out)-1].EndSeconds, edges[len(edges)-1] = c, c

	return edges, out
}

func (b *builder) annotations(tr *Trace) []result.Annotation {
	var out []result.Annotation

	if b.sc.LowLifeFraction > 0 && b.sc.LifeDamage > 0 {
		src := "the enemy's life band, drawn only: Config still asserts it"
		if b.sc.Bands {
			src = "the enemy's life band: below it the calc runs with the enemy on low life"
		}

		out = append(out, result.Annotation{
			Kind: result.AnnotationLowLife, Label: "Low life", StartSeconds: 0, EndSeconds: tr.EndSeconds,
			LevelFraction: b.sc.LowLifeFraction * b.sc.LifeDamage / tr.PoolDamage, Source: src,
		})
	}

	for k, tm := range b.sc.Timed {
		for _, iv := range tr.Timed[k] {
			if iv.OnFraction > 0 && tm.PeriodSeconds+tm.ReturnSeconds > 0 {
				out = append(out, result.Annotation{Kind: result.AnnotationModCycle, Label: tm.Label, StartSeconds: iv.StartSeconds, EndSeconds: iv.EndSeconds, Source: tm.Source})
			}
		}
	}

	for i, p := range tr.Phases {
		src := ""
		if i < len(b.sc.Phases) {
			src = b.sc.Phases[i].Source
		}

		end := p.EndSeconds
		if end == 0 || i == len(tr.Phases)-1 {
			end = tr.EndSeconds
		}

		if p.StartSeconds < tr.EndSeconds {
			out = append(out, result.Annotation{Kind: result.AnnotationPhase, Label: p.Name, StartSeconds: p.StartSeconds, EndSeconds: math.Min(end, tr.EndSeconds), Source: src})
		}

		if p.EndSeconds > 0 && p.ImmuneEndSeconds > p.EndSeconds && p.EndSeconds < tr.EndSeconds {
			out = append(out, result.Annotation{Kind: result.AnnotationImmune, Label: p.Name + ": immune", StartSeconds: p.EndSeconds, EndSeconds: math.Min(p.ImmuneEndSeconds, tr.EndSeconds), Source: src})
		}
	}

	if len(tr.Outputs) > 0 {
		if cull := tr.Outputs[0].CullFraction; cull > 0 {
			out = append(out, result.Annotation{
				Kind: result.AnnotationCull, Label: "Cull", StartSeconds: 0, EndSeconds: tr.EndSeconds,
				LevelFraction: cull * b.sc.LifeDamage / tr.PoolDamage, Source: "the calc's cull percent",
			})
		}
	}

	return out
}

func skillTrackID(i int) string { return fmt.Sprintf("skill:%d", i) }

// Tracks of a brand at rotation entry i: the times a copy is attached, and its casts.
func attachedTrackID(i int) string { return fmt.Sprintf("skill:%d:attached", i) }
func castTrackID(i int) string     { return fmt.Sprintf("skill:%d:cast", i) }

// brandIntervals are brand entry i's attached times and casts, a cast carrying why it was needed: the first,
// after the brand came off, or a refresh while attached (no reason).
func (b *builder) brandIntervals(tr *Trace, i int) ([]result.Interval, []result.Interval) {
	var attached, casts []result.Interval

	for _, sp := range tr.attached {
		if sp.skill+1 == i && sp.end > sp.start {
			attached = append(attached, result.Interval{StartSeconds: sp.start, EndSeconds: math.Min(sp.end, tr.EndSeconds), ProbabilityFraction: 1, Label: b.name(i) + " attached"})
		}
	}

	for _, c := range tr.casts {
		if c.skill+1 == i && c.end > c.start {
			casts = append(casts, result.Interval{StartSeconds: c.start, EndSeconds: c.end, ProbabilityFraction: 1, Label: b.name(i) + " cast", Reason: c.reason})
		}
	}

	sort.SliceStable(attached, func(x, y int) bool { return attached[x].StartSeconds < attached[y].StartSeconds })

	return attached, casts
}

// covered is the time intervals cover, overlaps counted once, over end.
func covered(ivs []result.Interval, end float64) float64 {
	on, reach := 0.0, 0.0

	for _, iv := range ivs {
		lo := math.Max(iv.StartSeconds, reach)
		if iv.EndSeconds > lo {
			on += iv.EndSeconds - lo
		}

		reach = math.Max(reach, iv.EndSeconds)
	}

	return on / math.Max(end, eps)
}

func (b *builder) tracks(tr *Trace) []result.Track {
	out := make([]result.Track, 0, len(b.names)+len(b.sc.Toggles))
	uses := make([]int, len(b.names))
	uses[0] = tr.Actions

	for _, h := range tr.hits {
		if h.skill > 0 && h.skill < len(uses) {
			uses[h.skill]++
		}
	}

	for i := range b.names {
		out = append(out, result.Track{
			ID: skillTrackID(i), Group: result.TrackActions, Kind: result.TrackMarks, Label: b.name(i), Skill: i,
			RatePerSecond: float64(uses[i]) / math.Max(tr.EndSeconds, eps), Constant: uses[i] == 0,
		})
	}

	for _, i := range b.brands {
		attached, casts := b.brandIntervals(tr, i)
		up, busy := covered(attached, tr.EndSeconds), covered(casts, tr.EndSeconds)
		out = append(out,
			result.Track{ID: attachedTrackID(i), Group: result.TrackBuffs, Kind: result.TrackIntervals, Label: b.name(i) + " attached", Owned: CauseRotation, UptimeFraction: math.Min(1, up), Constant: up >= 1-1e-12 || up <= 1e-12},
			result.Track{ID: castTrackID(i), Group: result.TrackBuffs, Kind: result.TrackIntervals, Label: b.name(i) + " casts", Owned: CauseRotation, UptimeFraction: math.Min(1, busy), Constant: busy <= 1e-12})
	}

	for i, t := range b.sc.Toggles {
		on := 0.0
		chance := false

		for _, iv := range tr.Toggles[i] {
			on += iv.OnFraction * (iv.EndSeconds - iv.StartSeconds)
			chance = chance || (iv.OnFraction > 1e-12 && iv.OnFraction < 1-1e-12)
		}

		up := on / math.Max(tr.EndSeconds, eps)
		out = append(out, result.Track{
			ID: t.ID, Group: result.TrackBuffs, Kind: result.TrackIntervals, Label: t.Label, Owned: t.ID,
			Constant: up >= 1-1e-12 || up <= 1e-12, ChanceDriven: chance, UptimeFraction: math.Min(1, up),
		})
	}

	for k, r := range b.sc.Recent {
		on, chance := 0.0, false

		for _, iv := range tr.Recent[k] {
			on += iv.OnFraction * (iv.EndSeconds - iv.StartSeconds)
			chance = chance || (iv.OnFraction > 1e-12 && iv.OnFraction < 1-1e-12)
		}

		up := on / math.Max(tr.EndSeconds, eps)
		out = append(out, result.Track{
			ID: r.ID, Group: result.TrackBuffs, Kind: result.TrackIntervals, Label: r.Label, Owned: r.ID,
			Constant: up >= 1-1e-12 || up <= 1e-12, ChanceDriven: chance, UptimeFraction: math.Min(1, up),
		})
	}

	for k, f := range b.sc.Folded {
		on := 0.0
		for _, iv := range tr.Folded[k] {
			on += iv.OnFraction * (iv.EndSeconds - iv.StartSeconds)
		}

		up := on / math.Max(tr.EndSeconds, eps)
		out = append(out, result.Track{
			ID: f.ID, Group: result.TrackBuffs, Kind: result.TrackIntervals, Label: f.Label, Owned: f.ID,
			Constant: up >= 1-1e-12 || up <= 1e-12, UptimeFraction: math.Min(1, up),
		})
	}

	for k, tm := range b.sc.Timed {
		on := 0.0
		for _, iv := range tr.Timed[k] {
			on += iv.OnFraction * (iv.EndSeconds - iv.StartSeconds)
		}

		up := on / math.Max(tr.EndSeconds, eps)
		out = append(out, result.Track{ID: tm.ID, Group: result.TrackEnemy, Kind: result.TrackIntervals, Label: tm.Label, Owned: tm.ID, UptimeFraction: math.Min(1, up), Constant: up >= 1-1e-12 || up <= 1e-12})
	}

	if len(tr.Phases) > 0 {
		imm := 0.0
		for _, sp := range immuneSpans(tr) {
			imm += sp.EndSeconds - sp.StartSeconds
		}

		out = append(out,
			result.Track{ID: TrackPhase, Group: result.TrackEnemy, Kind: result.TrackIntervals, Label: "Boss phase", Owned: CauseImmune, UptimeFraction: 1, Constant: len(tr.Phases) <= 1},
			result.Track{ID: TrackImmune, Group: result.TrackEnemy, Kind: result.TrackIntervals, Label: "Immune", Owned: CauseImmune, UptimeFraction: math.Min(1, imm/math.Max(tr.EndSeconds, eps)), Constant: imm == 0})
	}

	for k, r := range b.sc.Stacks {
		most := 0.0
		for _, st := range tr.Stacks[k] {
			most = math.Max(most, st.Value)
		}

		out = append(out, result.Track{ID: r.ID, Group: result.TrackStacks, Kind: result.TrackSteps, Label: r.Label, Owned: r.ID, MaxValue: most, Constant: len(tr.Stacks[k]) <= 1})
	}

	for k, steps := range tr.Instances {
		if len(steps) == 0 {
			continue
		}

		most, chance := 0.0, false
		for _, st := range steps {
			most = math.Max(most, st.Value)
			chance = chance || st.Value != math.Trunc(st.Value)
		}

		id := AilmentTrack(AilmentKind(k))
		out = append(out, result.Track{
			ID: id, Group: result.TrackStacks, Kind: result.TrackSteps, Label: AilmentKind(k).String() + " instances", Owned: id,
			ChanceDriven: chance, MaxValue: most,
		})
	}

	if b.sc.Bands {
		for _, bt := range bandTracks {
			on := 0.0
			for _, sp := range tr.Bands {
				if sp.Band == bt.band {
					on += sp.EndSeconds - sp.StartSeconds
				}
			}

			up := on / math.Max(tr.EndSeconds, eps)
			out = append(out, result.Track{
				ID: bt.id, Group: result.TrackEnemy, Kind: result.TrackIntervals, Label: bt.label, Owned: CauseBands,
				Constant: up >= 1-1e-12 || up <= 1e-12, UptimeFraction: math.Min(1, up),
			})
		}
	}

	return out
}

// intervalWindow reduces intervals to columns of [a, c]: the share of each column they cover.
func intervalWindow(id string, ivs []result.Interval, a, c float64, n int, colSeconds float64, raw int) result.TrackWindow {
	tw := result.TrackWindow{Track: id, CoverageFraction: make([]float64, n)}

	var in []result.Interval

	for _, iv := range ivs {
		lo, hi := math.Max(iv.StartSeconds, a), math.Min(iv.EndSeconds, c)
		if hi <= lo {
			continue
		}

		iv.StartSeconds, iv.EndSeconds = lo, hi
		in = append(in, iv)

		if colSeconds <= 0 {
			continue
		}

		for k := min(max(int((lo-a)/colSeconds), 0), n-1); k < n; k++ {
			x0 := a + float64(k)*colSeconds
			if x0 >= hi {
				break
			}

			if ov := math.Min(hi, x0+colSeconds) - math.Max(lo, x0); ov > 0 {
				tw.CoverageFraction[k] = math.Min(1, tw.CoverageFraction[k]+iv.ProbabilityFraction*ov/colSeconds)
			}
		}
	}

	tw.ElementCount = len(in)
	if len(in) <= raw {
		tw.Intervals = in
	}

	return tw
}

// stepWindow reduces a step series to columns of [a, c]: each column's lowest and highest value.
func stepWindow(id string, steps []result.Step, a, c float64, n int, colSeconds float64, raw int) result.TrackWindow {
	tw := result.TrackWindow{Track: id, MinValue: make([]float64, n), MaxValue: make([]float64, n)}
	at := func(t float64) float64 {
		i := sort.Search(len(steps), func(i int) bool { return steps[i].TimeSeconds > t })
		if i == 0 {
			return 0
		}

		return steps[i-1].Value
	}

	for k := range n {
		x0 := a + float64(k)*colSeconds
		v := at(x0)
		tw.MinValue[k], tw.MaxValue[k] = v, v
	}

	var in []result.Step

	for _, st := range steps {
		if st.TimeSeconds < a || st.TimeSeconds > c {
			continue
		}

		in = append(in, st)

		if colSeconds > 0 {
			k := min(max(int((st.TimeSeconds-a)/colSeconds), 0), n-1)
			tw.MinValue[k] = math.Min(tw.MinValue[k], st.Value)
			tw.MaxValue[k] = math.Max(tw.MaxValue[k], st.Value)
		}
	}

	tw.ElementCount = len(in)
	if len(in) <= raw {
		tw.Steps = in
	}

	return tw
}

var bandTracks = []struct {
	id, label string
	band      Band
}{{TrackFullLife, "Enemy on full life", BandFull}, {TrackLowLife, "Enemy on low life", BandLow}}

// window reduces [a, c] of a trace to columns; account adds the window's account and ledger.
func (b *builder) window(tr *Trace, gi []int, a, c float64, columns int, account bool) result.Window {
	n := max(columns, 1)
	w := result.Window{StartSeconds: a, EndSeconds: c, Columns: n, ColumnSeconds: (c - a) / float64(n), RawLimit: b.rawLimit}
	points := tr.Points()
	r := b.ref.RotationDPS

	w.PoolMinDamage = make([]float64, n)
	w.PoolMaxDamage = make([]float64, n)
	w.PaceFraction = make([]float64, n)
	w.DominantState = make([]int, n)
	w.Skills = make([]result.SkillColumns, len(b.names))
	for i := range w.Skills {
		w.Skills[i] = result.SkillColumns{Skill: i, Hits: make([]int, n), Crits: make([]int, n), Misses: make([]int, n)}
	}

	col := func(t float64) int {
		if w.ColumnSeconds <= 0 {
			return 0
		}

		return min(max(int((t-a)/w.ColumnSeconds), 0), n-1)
	}

	for k := range n {
		x0 := a + float64(k)*w.ColumnSeconds
		x1 := x0 + w.ColumnSeconds
		w.PoolMaxDamage[k] = poolAt(points, x0)
		w.PoolMinDamage[k] = math.Min(poolAt(points, x1), w.PoolMaxDamage[k])

		if r > 0 && w.ColumnSeconds > 0 {
			w.PaceFraction[k] = tr.damageIn(x0, x1) / (r * w.ColumnSeconds)
		}
	}

	w.CommittedMinDamage = make([]float64, n)
	w.CommittedMaxDamage = make([]float64, n)

	for k := range n {
		x0 := a + float64(k)*w.ColumnSeconds
		w.CommittedMaxDamage[k] = committedAt(points, x0)
		w.CommittedMinDamage[k] = math.Min(committedAt(points, x0+w.ColumnSeconds), w.CommittedMaxDamage[k])
	}

	// Dominant state: the state with the most time in each column.
	best := make([]float64, n)
	last := 0

	for _, s := range tr.segments {
		lo, hi := math.Max(s.t0, a), math.Min(s.t1, c)
		if hi <= lo {
			continue
		}

		last = gi[dominant(s.mix)]

		for k := col(lo); k <= col(hi) && k < n; k++ {
			x0 := a + float64(k)*w.ColumnSeconds
			ov := math.Min(hi, x0+w.ColumnSeconds) - math.Max(lo, x0)

			if ov > best[k] {
				best[k] = ov
				w.DominantState[k] = gi[dominant(s.mix)]
			}
		}
	}

	for k := range n {
		if best[k] == 0 {
			w.DominantState[k] = last
		}
	}

	var marks []result.HitMark

	for i, h := range tr.hits {
		if h.t < a || h.t > c {
			continue
		}

		k := col(h.t)
		sk := &w.Skills[min(h.skill, len(w.Skills)-1)]

		switch h.kind {
		case result.HitCrit:
			sk.Crits[k]++
		case result.HitMiss:
			sk.Misses[k]++
		default:
			sk.Hits[k]++
		}

		marks = append(marks, result.HitMark{TimeSeconds: h.t, Ordinal: i + 1, Skill: h.skill, Kind: h.kind, Damage: h.damage, PoolDamage: h.pool})
	}
	w.HitCount = len(marks)

	if len(marks) <= w.RawLimit {
		w.HitMarks = marks
	}

	var pts []result.PoolPoint

	for _, p := range points {
		if p.TimeSeconds >= a && p.TimeSeconds <= c {
			pts = append(pts, p)
		}
	}

	w.PointCount = len(pts)
	if len(pts) <= w.RawLimit {
		w.Points = pts
	}

	var spans []result.StateSpan

	for _, s := range tr.segments {
		lo, hi := math.Max(s.t0, a), math.Min(s.t1, c)
		if hi <= lo {
			continue
		}

		if m := len(spans); m > 0 && spans[m-1].State == gi[dominant(s.mix)] && spans[m-1].EndSeconds >= lo-eps {
			spans[m-1].EndSeconds = hi

			continue
		}

		spans = append(spans, result.StateSpan{StartSeconds: lo, EndSeconds: hi, State: gi[dominant(s.mix)]})
	}

	w.SpanCount = len(spans)
	if len(spans) <= w.RawLimit {
		w.StateSpans = spans
	}

	for i, t := range b.sc.Toggles {
		tw := result.TrackWindow{Track: t.ID, CoverageFraction: make([]float64, n)}

		var ivs []result.Interval

		for _, iv := range tr.Toggles[i] {
			lo, hi := math.Max(iv.StartSeconds, a), math.Min(iv.EndSeconds, c)
			if iv.OnFraction <= 1e-12 || hi <= lo {
				continue
			}

			ivs = append(ivs, result.Interval{StartSeconds: lo, EndSeconds: hi, ProbabilityFraction: iv.OnFraction, Label: t.Label})

			for k := col(lo); k <= col(hi) && k < n; k++ {
				x0 := a + float64(k)*w.ColumnSeconds
				if ov := math.Min(hi, x0+w.ColumnSeconds) - math.Max(lo, x0); ov > 0 && w.ColumnSeconds > 0 {
					tw.CoverageFraction[k] += iv.OnFraction * ov / w.ColumnSeconds
				}
			}
		}

		for k := range n {
			tw.CoverageFraction[k] = math.Min(1, tw.CoverageFraction[k])
		}

		tw.ElementCount = len(ivs)
		if len(ivs) <= w.RawLimit {
			tw.Intervals = ivs
		}

		w.Tracks = append(w.Tracks, tw)
	}

	for _, i := range b.brands {
		attached, casts := b.brandIntervals(tr, i)
		w.Tracks = append(w.Tracks, intervalWindow(attachedTrackID(i), attached, a, c, n, w.ColumnSeconds, w.RawLimit), intervalWindow(castTrackID(i), casts, a, c, n, w.ColumnSeconds, w.RawLimit))
	}

	for k, r := range b.sc.Recent {
		ivs := make([]result.Interval, 0, len(tr.Recent[k]))
		for _, iv := range tr.Recent[k] {
			if iv.OnFraction > 1e-12 {
				ivs = append(ivs, result.Interval{StartSeconds: iv.StartSeconds, EndSeconds: iv.EndSeconds, ProbabilityFraction: iv.OnFraction, Label: r.Label})
			}
		}

		w.Tracks = append(w.Tracks, intervalWindow(r.ID, ivs, a, c, n, w.ColumnSeconds, w.RawLimit))
	}

	for k, f := range b.sc.Folded {
		ivs := make([]result.Interval, 0, len(tr.Folded[k]))
		for _, iv := range tr.Folded[k] {
			if iv.OnFraction > 0 {
				ivs = append(ivs, result.Interval{StartSeconds: iv.StartSeconds, EndSeconds: iv.EndSeconds, ProbabilityFraction: 1, Label: f.Label})
			}
		}

		w.Tracks = append(w.Tracks, intervalWindow(f.ID, ivs, a, c, n, w.ColumnSeconds, w.RawLimit))
	}

	for k, tm := range b.sc.Timed {
		ivs := make([]result.Interval, 0, len(tr.Timed[k]))
		for _, iv := range tr.Timed[k] {
			if iv.OnFraction > 0 {
				ivs = append(ivs, result.Interval{StartSeconds: iv.StartSeconds, EndSeconds: iv.EndSeconds, ProbabilityFraction: 1, Label: tm.Label})
			}
		}

		w.Tracks = append(w.Tracks, intervalWindow(tm.ID, ivs, a, c, n, w.ColumnSeconds, w.RawLimit))
	}

	if len(tr.Phases) > 0 {
		phases := make([]result.Interval, 0, len(tr.Phases))

		for i, p := range tr.Phases {
			end := p.ImmuneEndSeconds
			if i == len(tr.Phases)-1 || p.EndSeconds == 0 {
				end = tr.EndSeconds
			}

			phases = append(phases, result.Interval{StartSeconds: p.StartSeconds, EndSeconds: end, ProbabilityFraction: 1, Label: p.Name})
		}

		spans := immuneSpans(tr)
		immune := make([]result.Interval, 0, len(spans))

		for _, sp := range spans {
			immune = append(immune, result.Interval{StartSeconds: sp.StartSeconds, EndSeconds: sp.EndSeconds, ProbabilityFraction: 1, Label: "Immune", Reason: result.ReasonImmune})
		}

		w.Tracks = append(w.Tracks, intervalWindow(TrackPhase, phases, a, c, n, w.ColumnSeconds, w.RawLimit), intervalWindow(TrackImmune, immune, a, c, n, w.ColumnSeconds, w.RawLimit))
	}

	for k, r := range b.sc.Stacks {
		w.Tracks = append(w.Tracks, stepWindow(r.ID, tr.Stacks[k], a, c, n, w.ColumnSeconds, w.RawLimit))
	}

	for k, steps := range tr.Instances {
		if len(steps) > 0 {
			w.Tracks = append(w.Tracks, stepWindow(AilmentTrack(AilmentKind(k)), steps, a, c, n, w.ColumnSeconds, w.RawLimit))
		}
	}

	if b.sc.Bands {
		for _, bt := range bandTracks {
			tw := result.TrackWindow{Track: bt.id, CoverageFraction: make([]float64, n)}

			var ivs []result.Interval

			for _, sp := range tr.Bands {
				lo, hi := math.Max(sp.StartSeconds, a), math.Min(sp.EndSeconds, c)
				if sp.Band != bt.band || hi <= lo {
					continue
				}

				ivs = append(ivs, result.Interval{StartSeconds: lo, EndSeconds: hi, ProbabilityFraction: 1, Label: bt.label})

				for k := col(lo); k <= col(hi) && k < n; k++ {
					x0 := a + float64(k)*w.ColumnSeconds
					if ov := math.Min(hi, x0+w.ColumnSeconds) - math.Max(lo, x0); ov > 0 && w.ColumnSeconds > 0 {
						tw.CoverageFraction[k] = math.Min(1, tw.CoverageFraction[k]+ov/w.ColumnSeconds)
					}
				}
			}

			tw.ElementCount = len(ivs)
			if len(ivs) <= w.RawLimit {
				tw.Intervals = ivs
			}

			w.Tracks = append(w.Tracks, tw)
		}
	}

	if account {
		_, fb := fightBuckets(tr)
		edges, buckets := cutBuckets(fb, a, c)
		acc := b.account(tr, gi, a, c, result.BasisWindow, edges)
		w.Account = &acc
		w.Ledgers = []result.Ledger{b.windowLedger(tr, edges)}
		w.Buckets = buckets
	}

	return w
}

func (b *builder) windowLedger(tr *Trace, edges []float64) result.Ledger {
	points := tr.Points()
	a, c := edges[0], edges[len(edges)-1]
	l := b.ledger(tr, edges)
	l.PoolDamage = poolAt(points, a)
	l.EndPoolDamage = poolAt(points, c)

	if !(tr.Killed && tr.EndSeconds > a && tr.EndSeconds <= c) {
		l.CulledDamage = 0
	}

	return l
}
