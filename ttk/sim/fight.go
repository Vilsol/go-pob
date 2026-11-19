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
	CauseLuck     = "luck"
)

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
	lookup   Lookup
	ref      Reference
	states   []State
	index    map[State]int
	outputs  []*Outputs
	columns  int
	rawLimit int
	skill    string
	splits   int
}

func newBuilder(sc *Scenario, lookup Lookup, ref Reference, columns int, skill string) *builder {
	return &builder{sc: sc, lookup: lookup, ref: ref, index: map[State]int{}, columns: columns, rawLimit: 200, skill: skill}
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
		sig := make([]result.OwnedValue, 0, len(b.sc.Toggles))

		for t := range b.sc.Toggles {
			v := 0.0
			if s.On(t) {
				v = 1
			}

			sig = append(sig, result.OwnedValue{Owned: b.sc.Toggles[t].ID, Value: v})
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

// differs lists the toggles that are off where Config has them on.
func (b *builder) differs(s State) []int {
	var out []int

	for i := range b.sc.Toggles {
		if !s.On(i) {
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
	cells := tr.cells(a, c, edges)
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
			removedB[k] += x.dmg + x.delayDmg - x.overkill + x.culled
			luckB[k] += x.luck
			overkillB[k] += x.overkill
			culledB[k] += x.culled
		}
	}

	for s, p := range perState {
		if p.tau+p.delayTau == 0 && p.dmg+p.delayDmg == 0 {
			continue
		}

		acc.States = append(acc.States, result.StateUse{
			State:          gi[s],
			Seconds:        p.tau + p.delayTau,
			Damage:         p.dmg + p.delayDmg,
			ExpectedDamage: p.exp + p.delayDmg,
		})
		acc.OverkillDamage += p.overkill
		acc.CulledDamage += p.culled
	}

	sort.Slice(acc.States, func(i, j int) bool { return acc.States[i].State < acc.States[j].State })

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
		row(CauseRotation, result.GroupYours, "Skills share action time").add("Only the main skill acts on this timeline", result.TermRotation, shareSec, shareB, "")
	}

	for _, t := range b.sc.Toggles {
		row(t.ID, result.GroupYours, t.Label+" downtime")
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

	whole := row(CauseWhole, result.GroupYours, "Whole hits")
	okB := make([]float64, nb)

	for k := range nb {
		okB[k] = overkillB[k] / r
	}

	whole.add("Overkill and the first action's wind-up", result.TermOverkill, acc.OverkillDamage/r, okB, "")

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

	toggleDef := make([]float64, len(b.sc.Toggles))
	toggleB := make([][]float64, len(b.sc.Toggles))

	for i := range toggleB {
		toggleB[i] = make([]float64, nb)
	}

	for s, p := range perState {
		db := make([]float64, nb)
		def := 0.0

		for k := range nb {
			x := p.bucket[k]
			dd := x.delayTau - x.delayDmg/r
			delayB[k] += dd
			delaySec += dd
			db[k] = x.tau - x.exp/r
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

	whole.add("Damage that has not started yet", result.TermDeficit, wholeSec, wholeB, "")
	delays.add("Waiting out the action delay", result.TermDeficit, delaySec, delayB, "")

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
		if (total > 0 && covered >= splitCoverFraction*total) || spent >= splitCalcs {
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
			o, err := b.lookup.Outputs(tr.States[m.s].With(ti, true))
			ratio := math.NaN()

			if err == nil && base > 0 {
				ratio = o.DPS() / base
			}

			if ratio > 0 {
				logs[j] = math.Log(ratio)
			}

			sum += logs[j]
			abs += math.Abs(logs[j])
			split.Shares = append(split.Shares, result.Share{Cause: b.sc.Toggles[ti].ID, RestoredRatio: ratio})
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

	for i, t := range b.sc.Toggles {
		rr := rows[t.ID]
		rr.add(t.Label+" off", result.TermDeficit, toggleDef[i], toggleB[i], t.ID)

		for _, iv := range tr.Toggles[i] {
			lo, hi := math.Max(iv.StartSeconds, a), math.Min(iv.EndSeconds, c)
			if iv.OnFraction >= 1-1e-12 || hi <= lo {
				continue
			}

			rr.row.Spans = append(rr.row.Spans, result.Span{StartSeconds: lo, EndSeconds: hi, Reason: iv.Reason})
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
		acc.Rows = append(acc.Rows, rr.row)
	}

	b.splits += acc.SplitCalcs

	return acc
}

func finite(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}

	return v
}

// ledger is damage by source over the fight's buckets.
func (b *builder) ledger(tr *Trace, edges []float64) result.Ledger {
	nb := len(edges) - 1
	l := result.Ledger{PoolDamage: tr.PoolDamage, EndPoolDamage: tr.EndPool, CulledDamage: tr.Culled, OverkillDamage: tr.Overkill}
	idx := map[string]int{}

	src := func(name string) *result.LedgerSource {
		if i, ok := idx[name]; ok {
			return &l.Sources[i]
		}

		idx[name] = len(l.Sources)
		l.Sources = append(l.Sources, result.LedgerSource{Source: name, BucketDamage: make([]float64, nb)})

		return &l.Sources[idx[name]]
	}

	hitName := b.skill + " hits"
	src(hitName)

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

				for _, r := range o.Rest {
					ls := src(r.Name)
					v := sh.dmg * frac * r.DPS / o.RestDPS
					ls.BucketDamage[k] += v
					ls.Damage += v
				}
			}
		}
	}

	for _, h := range tr.hits {
		if (h.t <= edges[0] && edges[0] > 0) || h.t > edges[nb] {
			continue
		}

		k := min(max(sort.SearchFloat64s(edges[1:], h.t), 0), nb-1)
		ls := src(hitName)
		ls.BucketDamage[k] += h.damage
		ls.Damage += h.damage
	}

	return l
}

// fight is one trace as the page reads it.
func (b *builder) fight(tr *Trace, kind result.FightKind) result.Fight {
	gi := b.global(tr)
	edges := quarters(tr.EndSeconds)

	f := result.Fight{
		Kind:          kind,
		Killed:        tr.Killed,
		EndSeconds:    tr.EndSeconds,
		PoolDamage:    tr.PoolDamage,
		EndPoolDamage: tr.EndPool,
		Actions:       tr.Actions,
		Hits:          tr.Hits,
		Buckets:       bucketsOf(edges),
	}

	if kind == result.FightSampled {
		f.Seed = tr.Seed
	}

	if tr.Killed {
		f.DeadSeconds = tr.EndSeconds
		// Nothing this engine version simulates commits damage ahead of dealing it, so lethal is dead.
		f.LethalSeconds = tr.EndSeconds
	}

	f.Dead = b.account(tr, gi, 0, tr.EndSeconds, result.BasisDead, edges)

	if f.LethalSeconds > 0 {
		lethal := b.account(tr, gi, 0, f.LethalSeconds, result.BasisLethal, edges)
		f.Lethal = &lethal
	}

	f.Ledgers = []result.Ledger{b.ledger(tr, edges)}
	f.Enemy = result.EnemySide{CulledDamage: tr.Culled}
	f.Annotations = b.annotations(tr)
	f.Tracks = b.tracks(tr)
	f.Overview = b.window(tr, gi, 0, tr.EndSeconds, b.columns, false)

	return f
}

func (b *builder) annotations(tr *Trace) []result.Annotation {
	var out []result.Annotation

	if b.sc.LowLifeFraction > 0 && b.sc.LifeDamage > 0 {
		out = append(out, result.Annotation{
			Kind: result.AnnotationLowLife, Label: "Low life", StartSeconds: 0, EndSeconds: tr.EndSeconds,
			LevelFraction: b.sc.LowLifeFraction * b.sc.LifeDamage / tr.PoolDamage, Source: "the enemy's life band, drawn only: Config still asserts it",
		})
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

func (b *builder) tracks(tr *Trace) []result.Track {
	out := make([]result.Track, 0, 1+len(b.sc.Toggles))
	out = append(out, result.Track{
		ID: skillTrackID(0), Group: result.TrackActions, Kind: result.TrackMarks, Label: b.skill,
		RatePerSecond: float64(tr.Actions) / math.Max(tr.EndSeconds, eps),
	})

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

	return out
}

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
	sk := result.SkillColumns{Skill: 0, Hits: make([]int, n), Crits: make([]int, n), Misses: make([]int, n)}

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

	w.CommittedMinDamage = append([]float64(nil), w.PoolMinDamage...)
	w.CommittedMaxDamage = append([]float64(nil), w.PoolMaxDamage...)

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

		switch h.kind {
		case result.HitCrit:
			sk.Crits[k]++
		case result.HitMiss:
			sk.Misses[k]++
		default:
			sk.Hits[k]++
		}

		marks = append(marks, result.HitMark{TimeSeconds: h.t, Ordinal: i + 1, Skill: 0, Kind: h.kind, Damage: h.damage, PoolDamage: h.pool})
	}

	w.Skills = []result.SkillColumns{sk}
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

	if account {
		edges := []float64{a, c}
		acc := b.account(tr, gi, a, c, result.BasisWindow, edges)
		w.Account = &acc
		w.Ledgers = []result.Ledger{b.windowLedger(tr, a, c)}
	}

	return w
}

func (b *builder) windowLedger(tr *Trace, a, c float64) result.Ledger {
	points := tr.Points()
	l := b.ledger(tr, []float64{a, c})
	l.PoolDamage = poolAt(points, a)
	l.EndPoolDamage = poolAt(points, c)

	if !(tr.Killed && tr.EndSeconds > a && tr.EndSeconds <= c) {
		l.OverkillDamage, l.CulledDamage = 0, 0
	}

	return l
}
