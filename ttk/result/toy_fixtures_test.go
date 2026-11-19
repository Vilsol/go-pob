package result

import (
	"fmt"
	"math"
	"sort"
)

func bossSpec() toySpec {
	return toySpec{
		name: "boss", label: "Uber Elder (toy)", kind: KindBoss, areaLevel: 85, start: StartCold,
		tags: []string{"70% less taken"}, skill: "Cobra Lash",
		action: 0.15, hit: 100000, hitChance: 0.95, critChance: 0.3, critMult: 2,
		poisonFraction: 0.5, poisonSeconds: 1.5,
		flaskUp: 4, flaskDown: 2, flaskLoss: 0.25,
		phaseFraction: 0.5, immuneSeconds: 1.5,
		capSeconds: 600, sidebarRatio: 1.1,
		kinds: []toyKind{{"Uber Elder", 6e6, 1}}, targets: 1,
		columns: 120, samples: 201, seed: 0x5eed0001, spread: SpreadHistogram,
	}
}

func twoHitSpec() toySpec {
	return toySpec{
		name: "two-hit", label: "T16 white monster (toy)", kind: KindBoss, areaLevel: 83, start: StartWarm,
		skill:  "Cobra Lash",
		action: 0.15, hit: 1.45e6 * 0.93 * 1.18, hitChance: 0.93, critChance: 0.12, critMult: 2.5,
		capSeconds: 600, sidebarRatio: 1,
		kinds: []toyKind{{"Goatman", 2.51e6, 1}}, targets: 1,
		columns: 60, samples: 201, seed: 0x5eed0002, exact: true, spread: SpreadHits,
	}
}

func longSpec() toySpec {
	return toySpec{
		name: "four-minute", label: "Pinnacle boss, long fight (toy)", kind: KindBoss, areaLevel: 85, start: StartCold,
		skill:  "Cobra Lash",
		action: 0.1, hit: 50000, hitChance: 0.9, critChance: 0.25, critMult: 2,
		flaskUp: 5, flaskDown: 3, flaskLoss: 0.3,
		cullFraction: 0.1,
		capSeconds:   600, sidebarRatio: 1.05,
		kinds: []toyKind{{"Pinnacle boss", 118e6, 1}}, targets: 1,
		columns: 240, samples: 101, seed: 0x5eed0003, spread: SpreadFigure,
	}
}

func rangedSpec() toySpec {
	return toySpec{
		name: "ranged", label: "T16 rare, Magma Barrier (toy)", kind: KindBoss, areaLevel: 83, start: StartCold,
		tags: []string{"Magma Barrier"}, skill: "Cobra Lash",
		action: 0.2, hit: 400000, hitChance: 0.95, critChance: 0.2, critMult: 2.2,
		barrier:    50000,
		capSeconds: 600, sidebarRatio: 1,
		kinds: []toyKind{{"Rare monster", 2.4e6, 1}}, targets: 1,
		columns: 60, samples: 201, seed: 0x5eed0004, spread: SpreadHistogram,
	}
}

func packSpec() toySpec {
	return toySpec{
		name: "pack", label: "T16 pack of six (toy)", kind: KindPack, areaLevel: 83, start: StartWarm,
		skill:  "Cobra Lash",
		action: 0.2, hit: 16000, hitChance: 0.9, critChance: 0.15, critMult: 2,
		capSeconds: 600, sidebarRatio: 1,
		kinds: []toyKind{{"Goatman", 40000, 3}, {"Goatman Shaman", 60000, 3}}, targets: 3,
		columns: 60, samples: 201, seed: 0x5eed0005, spread: SpreadHistogram,
	}
}

func notKilledSpec() toySpec {
	return toySpec{
		name: "not-killed", label: "Regenerating rare (toy)", kind: KindBoss, areaLevel: 83, start: StartCold,
		tags: []string{"of Recovery"}, skill: "Cobra Lash",
		action: 0.25, hit: 50000, hitChance: 0.95, critChance: 0.1, critMult: 2,
		regen:      250000,
		capSeconds: 600, sidebarRatio: 1,
		kinds: []toyKind{{"Rare monster", 3e6, 1}}, targets: 1,
		columns: 120, samples: 51, seed: 0x5eed0006, spread: SpreadFigure,
	}
}

func (s *toySpec) owned() []OwnedState {
	var out []OwnedState
	if s.flaskDown > 0 {
		out = append(out, OwnedState{ID: "flask", Label: "Flask uptime", Simulated: true, ConfigOption: "conditionUsingFlask", ConfigValue: "yes", Track: "flask"})
	}

	if s.poisonFraction > 0 {
		out = append(out, OwnedState{ID: "poison", Label: "Poison stacks", Simulated: true, ConfigOption: "multiplierPoisonOnEnemy", ConfigValue: fmt.Sprint(s.steadyStacks()), Track: "poison"})
	}

	return append(out,
		OwnedState{ID: "life-band", Label: "Enemy on low life", ConfigOption: "conditionEnemyLowLife", ConfigValue: "no"},
		OwnedState{ID: "power-charges", Label: "Power charges", ConfigOption: "usePowerCharges", ConfigValue: "yes"})
}

var toyAssumed = []AssumedState{
	{Label: "Enemy is shocked", ConfigOption: "conditionEnemyShocked", Value: "yes"},
	{Label: "Shock effect", ConfigOption: "conditionShockEffect", Value: "15%"},
	{Label: "Onslaught", ConfigOption: "buffOnslaught", Value: "yes"},
}

func (s *toySpec) summary() EncounterSummary {
	var settings []string
	if s.start == StartWarm && s.kind == KindBoss || s.start == StartCold && s.kind == KindPack {
		settings = append(settings, string(s.start)+" start")
	}

	return EncounterSummary{Name: s.label, Kind: s.kind, AreaLevel: s.areaLevel, Start: s.start, MonsterMods: len(s.tags), Tags: s.tags, Settings: settings}
}

func (s *toySpec) fingerprint() Fingerprint {
	return Fingerprint{Build: "toy-build", Encounter: s.name, Enemy: s.label, Data: "3.30", Engine: "toy"}
}

func (s *toySpec) build() *Result {
	reg := newToyStates()
	avg := s.runAveraged(reg)
	runs := s.samplesRun()
	sampled := s.sampled(runs)

	med := newToyRun(s, s.rng(sampled.MedianSeed), reg)
	med.run(true)

	outcome := OutcomeNotKilled
	if avg.killed {
		outcome = OutcomeKilled
	}

	rate := s.rate()
	res := &Result{
		Schema:      Schema,
		Fingerprint: s.fingerprint(),
		Encounter:   s.summary(),
		Status:      Status{Outcome: outcome, Phases: []Phase{PhaseAveraged, PhaseSampled, PhaseSplit, PhaseRanged, PhaseHolds}, CapSeconds: s.capSeconds},
		Spread:      s.spread,
		Reference:   ReferenceRates{SidebarDPS: rate * s.sidebarRatio, SidebarLabel: "Full DPS", ConfigDPS: rate, RotationDPS: rate},
		Rotation:    []RotationEntry{{Skill: s.skill, SkillGroup: 1}},
		Owned:       s.owned(),
		Assumed:     toyAssumed,
		Sampled:     sampled,
	}

	res.Averaged = avg.fight(FightAveraged, 0, PickNone, 0)
	res.Median = med.fight(FightSampled, sampled.MedianSeed, PickMedian, 0.5)
	res.States = reg.list

	if s.exact {
		res.Hits = s.exactHits(s.kinds[0].pool, s.hitChance, 1)
	} else {
		res.Hits = HitsToKill{ExpectedHits: avg.fractionalHits()}
	}

	res.Levers = s.levers(avg)
	res.Holds = s.holds(avg, res.Averaged)

	if len(s.kinds) > 1 || s.kinds[0].count > 1 {
		res.Pack = s.pack(avg)
	}

	return res
}

func (s *toySpec) levers(avg *toyRun) *Levers {
	l := &Levers{CullSeconds: avg.cullCross, CullFraction: s.cullFraction}

	cum := make([]float64, 0, len(avg.actions))

	total, di := 0.0, 0
	for _, a := range avg.actions {
		for di < len(avg.deliveries) && avg.deliveries[di].t1 <= a.t+timeEps {
			total += avg.deliveries[di].damage
			di++
		}

		cum = append(cum, total)
	}

	k := min(5, len(cum))
	l.CumulativeDamage = cum[len(cum)-k:]
	l.FirstHit = len(cum) - k + 1

	if s.poisonFraction > 0 {
		top := StackCap{Track: "poison"}
		for _, st := range avg.stackSteps {
			if st.Value > top.MaxValue {
				top.MaxValue, top.CapSeconds = st.Value, st.TimeSeconds
			}
		}

		l.StackCaps = []StackCap{top}
	}

	if s.flaskDown > 0 {
		ft := FlaskTimes{Track: "flask", DurationSeconds: s.flaskUp, CoverSeconds: math.Min(avg.end, s.flaskUp+s.flaskDown)}
		for _, iv := range avg.flaskIntervals() {
			if iv.StartSeconds > 0 {
				ft.RefillSeconds = append(ft.RefillSeconds, iv.StartSeconds)
			}

			if iv.EndSeconds < avg.end {
				ft.ExpirySeconds = append(ft.ExpirySeconds, iv.EndSeconds)
			}
		}

		l.Flasks = []FlaskTimes{ft}
	}

	more := *s
	more.scale = s.scaleOr1() * 1.01

	if r := more.runAveraged(newToyStates()); r.killed && avg.killed {
		l.OnePercentSeconds = r.end - avg.end
	}

	if s.exact {
		pool := s.kinds[0].pool
		base := s.exactHits(pool, s.hitChance, 1)
		n := s.hit * s.scaleOr1() * s.normalHit()
		f := pool/n - 1

		if f > 0 {
			after := s.exactHits(pool, s.hitChance, (1+f)*(1+1e-12))
			l.Breakpoints = append(l.Breakpoints, Breakpoint{
				Label: "one hit without a critical strike", MoreDamageFraction: f,
				FromSeconds: base.ExpectedHits * s.action, ToSeconds: after.ExpectedHits * s.action, KillsFraction: moved(base, after),
			})
		}

		if s.hitChance < 1 {
			sure := *s
			sure.scale = s.scaleOr1() / s.hitChance
			sure.hitChance = 1
			after := sure.exactHits(pool, 1, 1)
			l.Breakpoints = append(l.Breakpoints, Breakpoint{
				Label: "never a miss", HitChanceFraction: 1,
				FromSeconds: base.ExpectedHits * s.action, ToSeconds: after.ExpectedHits * s.action, KillsFraction: moved(base, after),
			})
		}
	}

	return l
}

// moved is the share of kills whose hit count changes: the total variation between two distributions.
func moved(a, b HitsToKill) float64 {
	p := map[int]float64{}
	for _, o := range a.Outcomes {
		p[o.Hits] += o.ProbabilityFraction
	}

	for _, o := range b.Outcomes {
		p[o.Hits] -= o.ProbabilityFraction
	}

	keys := make([]int, 0, len(p))
	for k := range p {
		keys = append(keys, k)
	}

	sort.Ints(keys)

	sum := 0.0
	for _, k := range keys {
		sum += math.Abs(p[k])
	}

	return sum / 2
}

type toyHold struct {
	cause string
	apply func(*toySpec)
	when  bool
}

func (s *toySpec) holds(avg *toyRun, f *Fight) []Hold {
	seconds := map[string]float64{}
	for _, row := range f.Dead.Rows {
		seconds[row.Cause] = row.Seconds
	}

	all := []toyHold{
		{causeStacks.id, func(t *toySpec) { t.warmStacks = true }, s.poisonFraction > 0},
		{causeFlask.id, func(t *toySpec) { t.flaskDown = 0 }, s.flaskDown > 0},
		{causeImmune.id, func(t *toySpec) { t.immuneSeconds = 0 }, s.phaseFraction > 0},
		{causeRecovery.id, func(t *toySpec) { t.regen, t.barrier = 0, 0 }, s.regen > 0 || s.barrier > 0},
	}

	var cand []toyHold
	for _, h := range all {
		if h.when {
			cand = append(cand, h)
		}
	}

	sort.SliceStable(cand, func(i, j int) bool { return seconds[cand[i].cause] > seconds[cand[j].cause] })

	if len(cand) == 0 {
		return nil
	}

	out := make([]Hold, 0, min(3, len(cand)))
	for _, h := range cand[:min(3, len(cand))] {
		v := *s
		h.apply(&v)
		r := v.runAveraged(newToyStates())
		hold := Hold{Cause: h.cause, Killed: r.killed, LethalSeconds: r.lethal}

		if r.killed {
			hold.DeadSeconds = r.end
			if avg.killed {
				hold.SavedSeconds = avg.end - r.end
			}
		}

		out = append(out, hold)
	}

	return out
}

func (s *toySpec) pack(avg *toyRun) *Pack {
	p := &Pack{TargetsPerAction: s.targets, Alive: avg.alive}

	for _, k := range s.kinds {
		p.Count += k.count
		p.Kinds = append(p.Kinds, PackKind{Label: k.label, Count: k.count, PoolDamage: k.pool, Hits: s.exactHits(k.pool, s.hitChance, 1)})
	}

	for _, e := range avg.enemies {
		p.Enemies = append(p.Enemies, PackEnemy{Kind: e.kind, LethalSeconds: e.lethalAt, DeadSeconds: e.deadAt})
	}

	p.KillsPerSecond = float64(p.Count) / avg.lethal

	return p
}

type toyRanged struct {
	in    RangedInput
	apply func(*toySpec, float64)
}

func rangedInputs() []toyRanged {
	return []toyRanged{
		{
			in: RangedInput{
				ID: "barrier", Label: "Magma Barrier size", Unit: "damage", LowValue: 50000, NominalValue: 50000, HighValue: 800000,
				Why: "stored per skill level with no interpolation flag", Settle: "count hits to break the barrier on a rare in a tier 16 map",
				Cause: causeRecovery.id,
			},
			apply: func(t *toySpec, v float64) { t.barrier = v },
		},
		{
			in: RangedInput{
				ID: "life", Label: "Life table", Unit: "damage", LowValue: 2.0e6, NominalValue: 2.4e6, HighValue: 3.0e6,
				Why: "whether the map-boss row adds to the life table is unknown", Settle: "time a kill with a build of known steady damage",
				Cause: causeStart.id,
			},
			apply: func(t *toySpec, v float64) { t.kinds = []toyKind{{t.kinds[0].label, v, 1}} },
		},
	}
}

func (s *toySpec) variant(inputs []toyRanged, which string, bound Bound) (*toyRun, *Fight) {
	v := *s
	for _, in := range inputs {
		value := in.in.NominalValue

		if which == AllInputs || which == in.in.ID {
			switch bound {
			case BoundLow:
				value = in.in.LowValue
			case BoundHigh:
				value = in.in.HighValue
			default:
			}
		}

		in.apply(&v, value)
	}

	r := v.runAveraged(newToyStates())

	return r, r.fight(FightAveraged, 0, PickNone, 0)
}

func runSummary(run string, which string, bound Bound, r *toyRun) RunSummary {
	out := RunSummary{Fight: FightRef{Run: run, Kind: FightAveraged, Ranged: which, Bound: bound}, Killed: r.killed, LethalSeconds: r.lethal}
	if r.killed {
		out.DeadSeconds = r.end
	}

	return out
}

func rowSeconds(f *Fight, cause string) float64 {
	for _, row := range f.Dead.Rows {
		if row.Cause == cause {
			return row.Seconds
		}
	}

	return 0
}

func (s *toySpec) ranged() *Ranged {
	inputs := rangedInputs()
	out := &Ranged{}

	for _, in := range inputs {
		lo, lf := s.variant(inputs, in.in.ID, BoundLow)
		hi, hf := s.variant(inputs, in.in.ID, BoundHigh)
		ri := in.in
		ri.Low = runSummary(s.name, ri.ID, BoundLow, lo)
		ri.High = runSummary(s.name, ri.ID, BoundHigh, hi)
		ri.SwingSeconds = math.Abs(ri.High.DeadSeconds - ri.Low.DeadSeconds)
		ri.CauseLowSeconds, ri.CauseHighSeconds = rowSeconds(lf, ri.Cause), rowSeconds(hf, ri.Cause)
		out.Inputs = append(out.Inputs, ri)
	}

	sort.SliceStable(out.Inputs, func(i, j int) bool { return out.Inputs[i].SwingSeconds > out.Inputs[j].SwingSeconds })

	lo, _ := s.variant(inputs, AllInputs, BoundLow)
	hi, _ := s.variant(inputs, AllInputs, BoundHigh)
	out.AllLow = runSummary(s.name, AllInputs, BoundLow, lo)
	out.AllHigh = runSummary(s.name, AllInputs, BoundHigh, hi)

	return out
}

func toyResults() map[string]*Result {
	out := map[string]*Result{}

	for _, s := range []toySpec{bossSpec(), twoHitSpec(), longSpec(), packSpec(), notKilledSpec()} {
		out[s.name] = s.build()
	}

	rs := rangedSpec()
	r := rs.build()
	r.Ranged = rs.ranged()
	out[rs.name] = r

	out["map"] = toyMap(out)

	return out
}

func toyMap(results map[string]*Result) *Result {
	line := func(kind MapLineKind, name string, count int) MapLine {
		r := results[name]
		each := r.Averaged.DeadSeconds

		return MapLine{Kind: kind, Label: r.Encounter.Name, Encounter: name, Count: count, EachSeconds: each, TotalSeconds: float64(count) * each}
	}

	m := &MapIndex{Label: "Standard map (index, not a prediction)", Lines: []MapLine{
		line(MapPack, "pack", 12),
		line(MapRare, "ranged", 4),
		{Kind: MapTravel, Label: "Travel at your movement speed", Count: 1, TravelSeconds: 60, TotalSeconds: 60},
		line(MapBoss, "boss", 1),
	}}

	for _, l := range m.Lines {
		m.TotalSeconds += l.TotalSeconds
	}

	return &Result{
		Schema:      Schema,
		Fingerprint: Fingerprint{Build: "toy-build", Encounter: "map", Enemy: "map", Data: "3.30", Engine: "toy"},
		Encounter:   EncounterSummary{Name: "Standard map (toy)", Kind: KindMap, AreaLevel: 83, Start: StartWarm},
		Status:      Status{Outcome: OutcomeKilled, Phases: []Phase{PhaseAveraged}, CapSeconds: 600},
		Spread:      SpreadFigure,
		Map:         m,
	}
}

type toyWhatIf struct {
	label, category string
	apply           func(*toySpec)
}

func toyRanking() *Ranking {
	base := bossSpec()
	b := base.runAveraged(newToyStates())
	bf := b.fight(FightAveraged, 0, PickNone, 0)
	k := &Ranking{Encounter: base.name, BaseDeadSeconds: b.end, BaseExpectedHits: b.fractionalHits()}

	whatIfs := []toyWhatIf{
		{"10% more damage", "tree", func(t *toySpec) { t.scale = 1.1 }},
		{"5% more damage", "tree", func(t *toySpec) { t.scale = 1.05 }},
		{"Flask duration +50%", "items", func(t *toySpec) { t.flaskUp *= 1.5 }},
		{"Never miss", "tree", func(t *toySpec) { t.scale = 1 / t.hitChance }},
		{"Poison duration +20%", "tree", func(t *toySpec) { t.poisonSeconds *= 1.2 }},
	}

	for _, w := range whatIfs {
		v := base
		w.apply(&v)
		r := v.runAveraged(newToyStates())
		f := r.fight(FightAveraged, 0, PickNone, 0)
		row := RankRow{WhatIf: w.label, Category: w.category, DeadSeconds: r.end, SavedSeconds: b.end - r.end, ExpectedHits: r.fractionalHits()}
		row.DeltaExpectedHits = row.ExpectedHits - k.BaseExpectedHits

		shrink := 0.0
		for i, br := range bf.Dead.Rows {
			if i < len(f.Dead.Rows) && br.Cause == f.Dead.Rows[i].Cause && br.Seconds-f.Dead.Rows[i].Seconds > shrink {
				shrink, row.Shrinks = br.Seconds-f.Dead.Rows[i].Seconds, br.Cause
			}
		}

		if n := len(r.actions); n > 1 {
			lv := v.levers(r)
			before := lv.CumulativeDamage[len(lv.CumulativeDamage)-2]
			row.Breakpoint = Breakpoint{
				Label: "removes one hit", MoreDamageFraction: v.kinds[0].pool/before - 1,
				FromSeconds: r.end, ToSeconds: r.end - v.action,
			}
		}

		k.Rows = append(k.Rows, row)
	}

	sort.SliceStable(k.Rows, func(i, j int) bool { return k.Rows[i].SavedSeconds > k.Rows[j].SavedSeconds })
	k.Done, k.Total = len(k.Rows), len(k.Rows)

	preview := BoardPreview{WhatIf: whatIfs[0].label}
	for _, s := range []toySpec{bossSpec(), twoHitSpec(), packSpec(), longSpec()} {
		before := s.runAveraged(newToyStates())
		v := s
		whatIfs[0].apply(&v)
		after := v.runAveraged(newToyStates())
		preview.Rows = append(preview.Rows, PreviewRow{Encounter: s.name, BaseDeadSeconds: before.end, DeadSeconds: after.end, ChangeSeconds: after.end - before.end})
	}

	k.Previews = []BoardPreview{preview}

	return k
}
