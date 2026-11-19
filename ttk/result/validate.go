package result

import (
	"fmt"
	"math"
	"reflect"
	"strings"
)

// Rule names one identity a result must satisfy.
type Rule string

const (
	RuleFinite      Rule = "finite"      // no NaN or infinity: JSON cannot carry them
	RuleOutcome     Rule = "outcome"     // status, killed flags and end times agree
	RuleLedger      Rule = "ledger"      // damage by source sums to the pool flows (gate 2)
	RuleIdentity    Rule = "identity"    // the time account sums to the kill time, luck included (gate 8)
	RuleSplit       Rule = "split"       // log shares of a split state sum to one
	RuleBuckets     Rule = "buckets"     // buckets partition the fight and per-bucket figures sum
	RulePercentiles Rule = "percentiles" // percentiles, bands and bins are ordered
	RuleColumns     Rule = "columns"     // every column series has the stated column count
	RuleLethal      Rule = "lethal"      // lethal never after dead
	RuleIntervals   Rule = "intervals"   // every time span lies inside its fight or window
	RuleRefs        Rule = "refs"        // indices and track ids point at something
	RuleExact       Rule = "exact"       // the hits-to-kill distribution is a distribution
	RuleRanged      Rule = "ranged"      // ranged inputs sorted by swing, swings match
	RulePack        Rule = "pack"        // kills per second and the alive count agree
	RuleMap         Rule = "map"         // map lines add up
	RuleRanking     Rule = "ranking"     // time saved and hit changes match their runs
	RuleRotation    Rule = "rotation"    // a scheduled rotation's entries sum to its rate
)

type Violation struct {
	Rule   Rule
	Path   string
	Detail string
}

type RuleErrors []Violation

func (v RuleErrors) Error() string {
	lines := make([]string, len(v))
	for i, one := range v {
		lines[i] = fmt.Sprintf("%s: %s: %s", one.Rule, one.Path, one.Detail)
	}

	return strings.Join(lines, "\n")
}

// Has reports whether any violation breaks rule.
func (v RuleErrors) Has(rule Rule) bool {
	for _, one := range v {
		if one.Rule == rule {
			return true
		}
	}

	return false
}

// relTolerance absorbs float summation order, not modelling error.
const relTolerance = 1e-9

func near(a, b float64) bool {
	return math.Abs(a-b) <= relTolerance*math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
}

type checker struct {
	out RuleErrors
}

func (c *checker) fail(rule Rule, path string, format string, args ...any) {
	c.out = append(c.out, Violation{Rule: rule, Path: path, Detail: fmt.Sprintf(format, args...)})
}

func (c *checker) eq(rule Rule, path string, what string, got, want float64) {
	if !near(got, want) {
		c.fail(rule, path, "%s is %v, want %v", what, got, want)
	}
}

func (c *checker) span(path string, start, end, lo, hi float64) {
	if start > end || start < lo-relTolerance*math.Max(1, hi) || end > hi+relTolerance*math.Max(1, hi) {
		c.fail(RuleIntervals, path, "[%v, %v] outside [%v, %v]", start, end, lo, hi)
	}
}

func (c *checker) length(path string, n, columns int) {
	if n != columns {
		c.fail(RuleColumns, path, "%d values for %d columns", n, columns)
	}
}

// Validate checks every identity of a result; it returns RuleErrors or nil.
func Validate(r *Result) error {
	c := &checker{}
	c.finite("Result", reflect.ValueOf(r).Elem())
	c.result(r)

	if len(c.out) == 0 {
		return nil
	}

	return c.out
}

// ValidateWindow checks a queried window of fight f of r: its columns, tracks and, for a brushed window, its
// account and ledgers by the window's own buckets.
func ValidateWindow(r *Result, f *Fight, w *Window) error {
	c := &checker{}
	c.finite("Window", reflect.ValueOf(w).Elem())

	tracks := map[string]bool{}
	for _, l := range f.Tracks {
		tracks[l.ID] = true
	}

	c.window("Window", r, f, w, tracks)

	if len(c.out) == 0 {
		return nil
	}

	return c.out
}

// ValidateRanking checks a ranking and its board previews.
func ValidateRanking(k *Ranking) error {
	c := &checker{}
	c.finite("Ranking", reflect.ValueOf(k).Elem())

	for i, row := range k.Rows {
		p := fmt.Sprintf("Rows[%d]", i)
		c.eq(RuleRanking, p, "SavedSeconds", row.SavedSeconds, k.BaseDeadSeconds-row.DeadSeconds)
		c.eq(RuleRanking, p, "DeltaExpectedHits", row.DeltaExpectedHits, row.ExpectedHits-k.BaseExpectedHits)

		if i > 0 && row.SavedSeconds > k.Rows[i-1].SavedSeconds {
			c.fail(RuleRanking, p, "not sorted by time saved")
		}
	}

	if k.Done > k.Total || len(k.Rows) > k.Done {
		c.fail(RuleRanking, "Done", "%d rows, %d done of %d", len(k.Rows), k.Done, k.Total)
	}

	for i, pv := range k.Previews {
		for j, row := range pv.Rows {
			c.eq(RuleRanking, fmt.Sprintf("Previews[%d].Rows[%d]", i, j), "ChangeSeconds", row.ChangeSeconds, row.DeadSeconds-row.BaseDeadSeconds)
		}
	}

	if len(c.out) == 0 {
		return nil
	}

	return c.out
}

func (c *checker) finite(path string, v reflect.Value) {
	switch v.Kind() {
	case reflect.Float32, reflect.Float64:
		if math.IsNaN(v.Float()) || math.IsInf(v.Float(), 0) {
			c.fail(RuleFinite, path, "%v", v.Float())
		}
	case reflect.Pointer:
		if !v.IsNil() {
			c.finite(path, v.Elem())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			c.finite(path+"."+v.Type().Field(i).Name, v.Field(i))
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			c.finite(fmt.Sprintf("%s[%d]", path, i), v.Index(i))
		}
	default:
	}
}

func (c *checker) result(r *Result) {
	switch r.Status.Outcome {
	case OutcomeFailed, OutcomeCancelled:
		return
	case OutcomeKilled, OutcomeNotKilled:
	default:
		c.fail(RuleOutcome, "Status.Outcome", "unknown outcome %q", r.Status.Outcome)

		return
	}

	if r.Map != nil {
		c.mapIndex(r.Map)

		return
	}

	if r.Averaged == nil {
		c.fail(RuleOutcome, "Averaged", "missing")

		return
	}

	if r.Averaged.Killed != (r.Status.Outcome == OutcomeKilled) {
		c.fail(RuleOutcome, "Averaged.Killed", "%v with outcome %s", r.Averaged.Killed, r.Status.Outcome)
	}

	c.rotation(r)
	c.fight("Averaged", r, r.Averaged)

	if r.Median != nil {
		c.fight("Median", r, r.Median)
	}

	if r.Sampled != nil {
		c.sampled(r.Sampled)
	}

	c.hits("Hits", r.Hits)
	c.ranged(r)
	c.holds(r)

	if r.Pack != nil {
		c.pack(r)
	}
}

// rotation checks a scheduled rotation: its entries' rates sum to RotationDPS. A result whose entries carry no
// scheduled rate predates the rotation and is not checked.
func (c *checker) rotation(r *Result) {
	sum, scheduled := 0.0, false

	for _, e := range r.Rotation {
		sum += e.ScheduledDPS
		scheduled = scheduled || e.ScheduledDPS != 0
	}

	if scheduled {
		c.eq(RuleRotation, "Rotation", "ScheduledDPS", sum, r.Reference.RotationDPS)
	}
}

func (c *checker) fight(path string, r *Result, f *Fight) {
	if f.Kind == FightAveraged && f.Seed != 0 {
		c.fail(RuleOutcome, path+".Seed", "an averaged fight has no seed")
	}

	if f.Killed {
		c.eq(RuleOutcome, path, "EndSeconds", f.EndSeconds, f.DeadSeconds)
		c.eq(RuleOutcome, path, "EndPoolDamage", f.EndPoolDamage, 0)

		if f.LethalSeconds <= 0 || f.LethalSeconds > f.DeadSeconds+relTolerance*f.DeadSeconds {
			c.fail(RuleLethal, path, "lethal %v, dead %v", f.LethalSeconds, f.DeadSeconds)
		}
	} else {
		c.eq(RuleOutcome, path, "DeadSeconds", f.DeadSeconds, 0)
		c.eq(RuleOutcome, path, "EndSeconds", f.EndSeconds, r.Status.CapSeconds)

		if f.LethalSeconds > f.EndSeconds {
			c.fail(RuleLethal, path, "lethal %v after the end %v", f.LethalSeconds, f.EndSeconds)
		}
	}

	if (f.Lethal != nil) != (f.LethalSeconds > 0) {
		c.fail(RuleLethal, path+".Lethal", "account present %v, lethal at %v", f.Lethal != nil, f.LethalSeconds)
	}

	c.buckets(path, f)
	c.account(path+".Dead", r, f, &f.Dead, BasisDead, 0, f.EndSeconds)
	c.eq(RuleIdentity, path+".Dead", "StartPoolDamage", f.Dead.StartPoolDamage, f.PoolDamage)
	c.eq(RuleIdentity, path+".Dead", "EndPoolDamage", f.Dead.EndPoolDamage, f.EndPoolDamage)

	if f.Lethal != nil {
		c.account(path+".Lethal", r, f, f.Lethal, BasisLethal, 0, f.LethalSeconds)
	}

	c.ledgers(path, f)

	for i, a := range f.Annotations {
		c.span(fmt.Sprintf("%s.Annotations[%d]", path, i), a.StartSeconds, a.EndSeconds, 0, f.EndSeconds)
	}

	tracks := map[string]bool{}
	for i, l := range f.Tracks {
		tracks[l.ID] = true

		if l.Group == TrackActions && (l.Skill < 0 || l.Skill >= len(r.Rotation)) {
			c.fail(RuleRefs, fmt.Sprintf("%s.Tracks[%d]", path, i), "skill %d of %d", l.Skill, len(r.Rotation))
		}
	}

	c.window(path+".Overview", r, f, &f.Overview, tracks)
	c.eq(RuleIntervals, path+".Overview", "StartSeconds", f.Overview.StartSeconds, 0)
	c.eq(RuleIntervals, path+".Overview", "EndSeconds", f.Overview.EndSeconds, f.EndSeconds)
}

func (c *checker) buckets(path string, f *Fight) {
	at := 0.0
	for i, b := range f.Buckets {
		if !near(b.StartSeconds, at) || b.EndSeconds < b.StartSeconds {
			c.fail(RuleBuckets, fmt.Sprintf("%s.Buckets[%d]", path, i), "[%v, %v] does not follow %v", b.StartSeconds, b.EndSeconds, at)
		}

		at = b.EndSeconds
	}

	if len(f.Buckets) == 0 || !near(at, f.EndSeconds) {
		c.fail(RuleBuckets, path+".Buckets", "end at %v, fight ends at %v", at, f.EndSeconds)
	}
}

func (c *checker) account(path string, r *Result, f *Fight, a *Account, basis Basis, start, end float64) {
	if a.Basis != basis {
		c.fail(RuleIdentity, path+".Basis", "%s, want %s", a.Basis, basis)
	}

	c.eq(RuleIdentity, path, "StartSeconds", a.StartSeconds, start)
	c.eq(RuleIdentity, path, "EndSeconds", a.EndSeconds, end)
	c.accountBody(path, r, f, a)
}

func (c *checker) accountBody(path string, r *Result, f *Fight, a *Account) {
	c.accountBuckets(path, r, f, a, len(f.Buckets))
}

// accountBuckets checks an account whose rows carry buckets columns.
func (c *checker) accountBuckets(path string, r *Result, f *Fight, a *Account, buckets int) {
	if a.SidebarDPS <= 0 || a.ConfigDPS <= 0 || a.RotationDPS <= 0 {
		c.fail(RuleIdentity, path, "rates must be positive: %v %v %v", a.SidebarDPS, a.ConfigDPS, a.RotationDPS)

		return
	}

	targets := 1.0
	if r.Pack != nil {
		targets = float64(r.Pack.TargetsPerAction)
	}

	c.eq(RuleIdentity, path, "SidebarDPS", a.SidebarDPS, r.Reference.SidebarDPS*targets)
	c.eq(RuleIdentity, path, "ConfigDPS", a.ConfigDPS, r.Reference.ConfigDPS*targets)
	c.eq(RuleIdentity, path, "RotationDPS", a.RotationDPS, r.Reference.RotationDPS*targets)

	rate := a.RotationDPS
	span := a.EndSeconds - a.StartSeconds
	removed := a.StartPoolDamage - a.EndPoolDamage

	var tau, damage, expected, deficit, luck float64

	for i, s := range a.States {
		if s.State < 0 || s.State >= len(r.States) {
			c.fail(RuleRefs, fmt.Sprintf("%s.States[%d]", path, i), "state %d of %d", s.State, len(r.States))
		}

		if f.Kind == FightAveraged && !near(s.ExpectedDamage, s.Damage) {
			c.fail(RuleIdentity, fmt.Sprintf("%s.States[%d]", path, i), "an averaged fight has luck: expected %v, dealt %v", s.ExpectedDamage, s.Damage)
		}

		tau += s.Seconds
		damage += s.Damage
		expected += s.ExpectedDamage
		deficit += s.Seconds - s.ExpectedDamage/rate
		luck += (s.ExpectedDamage - s.Damage) / rate
	}

	c.eq(RuleIdentity, path, "time in states", tau, span)
	c.eq(RuleIdentity, path, "damage in states", damage, removed+a.AddedDamage-a.CulledDamage+a.OverkillDamage)

	terms := map[Term]float64{}
	total := 0.0

	for i, row := range a.Rows {
		rp := fmt.Sprintf("%s.Rows[%d]", path, i)
		sum := 0.0

		for _, p := range row.Parts {
			sum += p.Seconds
			terms[p.Term] += p.Seconds
		}

		c.eq(RuleIdentity, rp, "Seconds against its parts", row.Seconds, sum)
		total += row.Seconds

		if row.EachSeconds != 0 {
			c.eq(RuleIdentity, rp, "EachSeconds times Repeats", row.EachSeconds*float64(row.Repeats), row.Seconds)
		}

		if row.Kind != "" && !causeKinds[row.Kind] {
			c.fail(RuleRefs, rp+".Kind", "unknown kind %q", row.Kind)
		}

		if row.BucketSeconds != nil {
			if len(row.BucketSeconds) != buckets {
				c.fail(RuleBuckets, rp, "%d bucket values for %d buckets", len(row.BucketSeconds), buckets)
			}

			bs := 0.0
			for _, v := range row.BucketSeconds {
				bs += v
			}

			c.eq(RuleBuckets, rp, "sum of BucketSeconds", bs, row.Seconds)
		}

		for j, sp := range row.Spans {
			c.span(fmt.Sprintf("%s.Spans[%d]", rp, j), sp.StartSeconds, sp.EndSeconds, a.StartSeconds, a.EndSeconds)
		}
	}

	c.eq(RuleIdentity, path, "sum of rows", total, span)
	c.eq(RuleIdentity, path, "sidebar term", terms[TermSidebar], removed/a.SidebarDPS)
	c.eq(RuleIdentity, path, "enemy term", terms[TermEnemy], removed/a.ConfigDPS-removed/a.SidebarDPS)
	c.eq(RuleIdentity, path, "rotation term", terms[TermRotation], removed/a.RotationDPS-removed/a.ConfigDPS)
	c.eq(RuleIdentity, path, "added term", terms[TermAdded], a.AddedDamage/rate)
	c.eq(RuleIdentity, path, "culled term", terms[TermCulled], -a.CulledDamage/rate)
	c.eq(RuleIdentity, path, "overkill term", terms[TermOverkill], a.OverkillDamage/rate)
	c.eq(RuleIdentity, path, "deficit terms", terms[TermDeficit], deficit)
	c.eq(RuleIdentity, path, "luck term", terms[TermLuck], luck)

	// Gate 8 as section 9 states it.
	c.eq(RuleIdentity, path, "pool + added - culled + overkill + R x deficits",
		removed+a.AddedDamage-a.CulledDamage+a.OverkillDamage+rate*(terms[TermDeficit]+terms[TermLuck]), rate*span)

	for i, sp := range a.Splits {
		sp2 := fmt.Sprintf("%s.Splits[%d]", path, i)
		if sp.State < 0 || sp.State >= len(r.States) {
			c.fail(RuleRefs, sp2, "state %d of %d", sp.State, len(r.States))
		}

		if sp.Unstable {
			continue
		}

		sum := 0.0
		for _, sh := range sp.Shares {
			sum += sh.ShareFraction
		}

		c.eq(RuleSplit, sp2, "sum of shares", sum, 1)
	}

	if a.SplitCoveredFraction < 0 || a.SplitCoveredFraction > 1 {
		c.fail(RuleSplit, path+".SplitCoveredFraction", "%v", a.SplitCoveredFraction)
	}
}

func (c *checker) ledgers(path string, f *Fight) {
	var delivered, pool float64

	for i, l := range f.Ledgers {
		lp := fmt.Sprintf("%s.Ledgers[%d]", path, i)
		sum := 0.0

		for j, s := range l.Sources {
			sum += s.Damage

			if len(s.BucketDamage) != len(f.Buckets) {
				c.fail(RuleBuckets, fmt.Sprintf("%s.Sources[%d]", lp, j), "%d bucket values for %d buckets", len(s.BucketDamage), len(f.Buckets))

				continue
			}

			bs := 0.0
			for _, v := range s.BucketDamage {
				bs += v
			}

			c.eq(RuleLedger, fmt.Sprintf("%s.Sources[%d]", lp, j), "sum of BucketDamage", bs, s.Damage)
		}

		c.eq(RuleLedger, lp, "damage by source", sum, l.PoolDamage-l.EndPoolDamage+l.AddedDamage-l.CulledDamage+l.OverkillDamage)
		delivered += sum
		pool += l.PoolDamage
	}

	stateDamage := 0.0
	for _, s := range f.Dead.States {
		stateDamage += s.Damage
	}

	c.eq(RuleLedger, path+".Ledgers", "damage of all ledgers against the account", delivered, stateDamage)
	c.eq(RuleLedger, path+".Ledgers", "pool of all ledgers", pool, f.PoolDamage)
}

func (c *checker) window(path string, r *Result, f *Fight, w *Window, tracks map[string]bool) {
	n := w.Columns
	if n <= 0 {
		c.fail(RuleColumns, path, "%d columns", n)

		return
	}

	c.eq(RuleColumns, path, "ColumnSeconds x Columns", w.ColumnSeconds*float64(n), w.EndSeconds-w.StartSeconds)
	c.length(path+".PoolMinDamage", len(w.PoolMinDamage), n)
	c.length(path+".PoolMaxDamage", len(w.PoolMaxDamage), n)
	c.length(path+".CommittedMinDamage", len(w.CommittedMinDamage), n)
	c.length(path+".CommittedMaxDamage", len(w.CommittedMaxDamage), n)
	c.length(path+".PaceFraction", len(w.PaceFraction), n)
	c.length(path+".DominantState", len(w.DominantState), n)

	if w.GhostPoolDamage != nil || w.GhostCommittedDamage != nil {
		c.length(path+".GhostPoolDamage", len(w.GhostPoolDamage), n)
		c.length(path+".GhostCommittedDamage", len(w.GhostCommittedDamage), n)
	}

	for i := range min(len(w.PoolMinDamage), len(w.PoolMaxDamage)) {
		if w.PoolMinDamage[i] > w.PoolMaxDamage[i] {
			c.fail(RulePercentiles, fmt.Sprintf("%s.PoolMinDamage[%d]", path, i), "min %v above max %v", w.PoolMinDamage[i], w.PoolMaxDamage[i])
		}
	}

	for i, s := range w.DominantState {
		if s < 0 || s >= len(r.States) {
			c.fail(RuleRefs, fmt.Sprintf("%s.DominantState[%d]", path, i), "state %d of %d", s, len(r.States))
		}
	}

	hits := 0
	for i, sk := range w.Skills {
		sp := fmt.Sprintf("%s.Skills[%d]", path, i)
		if sk.Skill < 0 || sk.Skill >= len(r.Rotation) {
			c.fail(RuleRefs, sp, "skill %d of %d", sk.Skill, len(r.Rotation))
		}

		c.length(sp+".Hits", len(sk.Hits), n)
		c.length(sp+".Crits", len(sk.Crits), n)
		c.length(sp+".Misses", len(sk.Misses), n)

		for _, set := range [][]int{sk.Hits, sk.Crits, sk.Misses} {
			for _, v := range set {
				hits += v
			}
		}
	}

	if hits != w.HitCount {
		c.fail(RuleColumns, path+".Skills", "columns hold %d marks, HitCount %d", hits, w.HitCount)
	}

	c.raw(path+".HitMarks", len(w.HitMarks), w.HitCount, w.RawLimit)
	c.raw(path+".Points", len(w.Points), w.PointCount, w.RawLimit)
	c.raw(path+".StateSpans", len(w.StateSpans), w.SpanCount, w.RawLimit)

	for i, h := range w.HitMarks {
		hp := fmt.Sprintf("%s.HitMarks[%d]", path, i)
		c.span(hp, h.TimeSeconds, h.TimeSeconds, w.StartSeconds, w.EndSeconds)

		if h.Skill < 0 || h.Skill >= len(r.Rotation) {
			c.fail(RuleRefs, hp, "skill %d of %d", h.Skill, len(r.Rotation))
		}
	}

	for i, p := range w.Points {
		c.span(fmt.Sprintf("%s.Points[%d]", path, i), p.TimeSeconds, p.TimeSeconds, w.StartSeconds, w.EndSeconds)
	}

	for i, s := range w.StateSpans {
		c.span(fmt.Sprintf("%s.StateSpans[%d]", path, i), s.StartSeconds, s.EndSeconds, w.StartSeconds, w.EndSeconds)
	}

	for i, lw := range w.Tracks {
		lp := fmt.Sprintf("%s.Tracks[%d]", path, i)
		if !tracks[lw.Track] {
			c.fail(RuleRefs, lp, "track %q is not a track of the fight", lw.Track)
		}

		if lw.CoverageFraction != nil {
			c.length(lp+".CoverageFraction", len(lw.CoverageFraction), n)
		}

		if lw.MinValue != nil || lw.MaxValue != nil {
			c.length(lp+".MinValue", len(lw.MinValue), n)
			c.length(lp+".MaxValue", len(lw.MaxValue), n)
		}

		raw := len(lw.Intervals) + len(lw.Steps)
		c.raw(lp, raw, lw.ElementCount, w.RawLimit)

		for j, iv := range lw.Intervals {
			c.span(fmt.Sprintf("%s.Intervals[%d]", lp, j), iv.StartSeconds, iv.EndSeconds, w.StartSeconds, w.EndSeconds)
		}

		for j, st := range lw.Steps {
			c.span(fmt.Sprintf("%s.Steps[%d]", lp, j), st.TimeSeconds, st.TimeSeconds, w.StartSeconds, w.EndSeconds)
		}
	}

	if w.Band != nil {
		c.band(path+".Band", w.Band)
		c.eq(RuleColumns, path+".Band", "Columns", float64(w.Band.Columns), float64(w.Columns))
		c.eq(RuleIntervals, path+".Band", "StartSeconds", w.Band.StartSeconds, w.StartSeconds)
		c.eq(RuleIntervals, path+".Band", "EndSeconds", w.Band.EndSeconds, w.EndSeconds)
	}

	if w.Account != nil {
		if w.Account.Basis != BasisWindow {
			c.fail(RuleIdentity, path+".Account.Basis", "%s, want %s", w.Account.Basis, BasisWindow)
		}

		c.eq(RuleIdentity, path+".Account", "StartSeconds", w.Account.StartSeconds, w.StartSeconds)
		c.eq(RuleIdentity, path+".Account", "EndSeconds", w.Account.EndSeconds, w.EndSeconds)

		if w.Buckets == nil {
			c.accountBody(path+".Account", r, f, w.Account)

			return
		}

		at := w.StartSeconds
		for i, b := range w.Buckets {
			if !near(b.StartSeconds, at) || b.EndSeconds < b.StartSeconds {
				c.fail(RuleBuckets, fmt.Sprintf("%s.Buckets[%d]", path, i), "[%v, %v] does not follow %v", b.StartSeconds, b.EndSeconds, at)
			}

			at = b.EndSeconds
		}

		if !near(at, w.EndSeconds) {
			c.fail(RuleBuckets, path+".Buckets", "end at %v, window ends at %v", at, w.EndSeconds)
		}

		c.accountBuckets(path+".Account", r, f, w.Account, len(w.Buckets))

		for i, l := range w.Ledgers {
			for j, src := range l.Sources {
				if len(src.BucketDamage) != len(w.Buckets) {
					c.fail(RuleBuckets, fmt.Sprintf("%s.Ledgers[%d].Sources[%d]", path, i, j), "%d bucket values for %d buckets", len(src.BucketDamage), len(w.Buckets))
				}
			}
		}
	}
}

var causeKinds = map[CauseKind]bool{
	CauseKindSidebar: true, CauseKindEnemy: true, CauseKindRotation: true, CauseKindFlask: true, CauseKindStacks: true,
	CauseKindLifeBands: true, CauseKindAilments: true, CauseKindWholeHits: true, CauseKindImmune: true,
	CauseKindRecovery: true, CauseKindMonsterMod: true, CauseKindRecently: true, CauseKindDelays: true, CauseKindSeveral: true, CauseKindLuck: true,
	CauseKindTargets: true,
}

func (c *checker) raw(path string, got, count, limit int) {
	switch {
	case got != 0 && got != count:
		c.fail(RuleColumns, path, "%d raw elements, count %d", got, count)
	case got == 0 && count > 0 && count <= limit:
		c.fail(RuleColumns, path, "count %d within the raw limit %d, none listed", count, limit)
	}
}

func (c *checker) sampled(s *Sampled) {
	if s.KilledRuns > s.Runs {
		c.fail(RulePercentiles, "Sampled.KilledRuns", "%d of %d runs", s.KilledRuns, s.Runs)
	}

	p := s.Percentiles
	ps := []float64{p.P5Seconds, p.P25Seconds, p.P50Seconds, p.P75Seconds, p.P95Seconds}

	for i := 1; i < len(ps); i++ {
		if ps[i] < ps[i-1] {
			c.fail(RulePercentiles, "Sampled.Percentiles", "not ordered: %v", ps)

			break
		}
	}

	runs := 0
	for i, b := range s.Bins {
		bp := fmt.Sprintf("Sampled.Bins[%d]", i)
		if b.EndSeconds < b.StartSeconds || (i > 0 && b.StartSeconds < s.Bins[i-1].EndSeconds-relTolerance*b.EndSeconds) {
			c.fail(RulePercentiles, bp, "bin [%v, %v] out of order", b.StartSeconds, b.EndSeconds)
		}

		runs += b.Runs
	}

	if s.Bins != nil && runs != s.KilledRuns {
		c.fail(RulePercentiles, "Sampled.Bins", "%d runs in bins, %d killed", runs, s.KilledRuns)
	}

	c.band("Sampled.Band", &s.Band)
}

func (c *checker) band(path string, b *Band) {
	n := b.Columns
	c.eq(RuleColumns, path, "ColumnSeconds x Columns", b.ColumnSeconds*float64(n), b.EndSeconds-b.StartSeconds)

	bands := [][]float64{b.P5Damage, b.P25Damage, b.P50Damage, b.P75Damage, b.P95Damage}
	for i, band := range bands {
		c.length(fmt.Sprintf("%s[%d]", path, i), len(band), n)
	}

	for col := range n {
		for i := 1; i < len(bands); i++ {
			if col < len(bands[i]) && col < len(bands[i-1]) && bands[i][col] < bands[i-1][col] {
				c.fail(RulePercentiles, fmt.Sprintf("%s column %d", path, col), "quantile %d below quantile %d", i, i-1)
			}
		}
	}
}

func (c *checker) hits(path string, h HitsToKill) {
	if !h.Exact {
		return
	}

	var sum, mean, one float64

	for i, o := range h.Outcomes {
		if i > 0 && (o.Hits <= h.Outcomes[i-1].Hits || o.Seconds < h.Outcomes[i-1].Seconds) {
			c.fail(RuleExact, fmt.Sprintf("%s.Outcomes[%d]", path, i), "not ascending")
		}

		sum += o.ProbabilityFraction
		mean += float64(o.Hits) * o.ProbabilityFraction

		if o.Hits == 1 {
			one = o.ProbabilityFraction
		}
	}

	c.eq(RuleExact, path, "sum of probabilities", sum, 1)
	c.eq(RuleExact, path, "ExpectedHits", h.ExpectedHits, mean)
	c.eq(RuleExact, path, "OneShotFraction", h.OneShotFraction, one)
}

func (c *checker) ranged(r *Result) {
	g := r.Ranged
	if g == nil {
		return
	}

	runs := []RunSummary{g.AllLow, g.AllHigh}

	for i, in := range g.Inputs {
		ip := fmt.Sprintf("Ranged.Inputs[%d]", i)
		if in.LowValue > in.NominalValue || in.NominalValue > in.HighValue {
			c.fail(RuleRanged, ip, "values not ordered: %v %v %v", in.LowValue, in.NominalValue, in.HighValue)
		}

		c.eq(RuleRanged, ip, "SwingSeconds", in.SwingSeconds, math.Abs(in.High.DeadSeconds-in.Low.DeadSeconds))

		if i > 0 && in.SwingSeconds > g.Inputs[i-1].SwingSeconds {
			c.fail(RuleRanged, ip, "not sorted by swing")
		}

		runs = append(runs, in.Low, in.High)
	}

	for i, run := range runs {
		if run.Killed && run.LethalSeconds > run.DeadSeconds {
			c.fail(RuleLethal, fmt.Sprintf("Ranged run %d", i), "lethal %v, dead %v", run.LethalSeconds, run.DeadSeconds)
		}
	}
}

func (c *checker) holds(r *Result) {
	for i, h := range r.Holds {
		hp := fmt.Sprintf("Holds[%d]", i)
		if h.Killed && h.LethalSeconds > h.DeadSeconds {
			c.fail(RuleLethal, hp, "lethal %v, dead %v", h.LethalSeconds, h.DeadSeconds)
		}

		if h.Killed && r.Averaged.Killed {
			c.eq(RuleRanking, hp, "SavedSeconds", h.SavedSeconds, r.Averaged.DeadSeconds-h.DeadSeconds)
		}
	}
}

func (c *checker) pack(r *Result) {
	p := r.Pack
	f := r.Averaged

	kinds := 0
	for _, k := range p.Kinds {
		kinds += k.Count
	}

	if kinds != p.Count || len(p.Enemies) != p.Count {
		c.fail(RulePack, "Pack.Count", "%d, kinds hold %d, %d enemies", p.Count, kinds, len(p.Enemies))
	}

	if f.Killed {
		c.eq(RulePack, "Pack", "KillsPerSecond", p.KillsPerSecond, float64(p.Count)/f.LethalSeconds)
	}

	var lastDead, lastLethal float64

	for i, e := range p.Enemies {
		ep := fmt.Sprintf("Pack.Enemies[%d]", i)
		if e.Kind < 0 || e.Kind >= len(p.Kinds) {
			c.fail(RuleRefs, ep, "kind %d of %d", e.Kind, len(p.Kinds))
		}

		if e.LethalSeconds > e.DeadSeconds {
			c.fail(RuleLethal, ep, "lethal %v, dead %v", e.LethalSeconds, e.DeadSeconds)
		}

		c.span(ep, e.LethalSeconds, e.DeadSeconds, 0, f.EndSeconds)
		lastDead = math.Max(lastDead, e.DeadSeconds)
		lastLethal = math.Max(lastLethal, e.LethalSeconds)
	}

	if f.Killed {
		c.eq(RulePack, "Pack", "last enemy's death", lastDead, f.DeadSeconds)
		c.eq(RulePack, "Pack", "last enemy's lethal", lastLethal, f.LethalSeconds)
	}

	alive := float64(p.Count)
	for i, s := range p.Alive {
		if s.Value > alive || s.Value < 0 {
			c.fail(RulePack, fmt.Sprintf("Pack.Alive[%d]", i), "%v alive after %v", s.Value, alive)
		}

		c.span(fmt.Sprintf("Pack.Alive[%d]", i), s.TimeSeconds, s.TimeSeconds, 0, f.EndSeconds)
		alive = s.Value
	}

	if f.Killed && alive != 0 {
		c.fail(RulePack, "Pack.Alive", "ends at %v alive", alive)
	}

	for i, k := range p.Kinds {
		c.hits(fmt.Sprintf("Pack.Kinds[%d].Hits", i), k.Hits)
	}
}

func (c *checker) mapIndex(m *MapIndex) {
	total := 0.0

	for i, l := range m.Lines {
		c.eq(RuleMap, fmt.Sprintf("Map.Lines[%d]", i), "TotalSeconds", l.TotalSeconds, float64(l.Count)*l.EachSeconds+l.TravelSeconds)
		total += l.TotalSeconds
	}

	c.eq(RuleMap, "Map", "TotalSeconds", m.TotalSeconds, total)
}
