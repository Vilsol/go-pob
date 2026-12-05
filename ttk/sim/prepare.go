package sim

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/data"
	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/enemy/monstermods"
	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/utils"
)

// LifeRange is the enemy's life when only a range is known; Nominal is the value the headline uses.
type LifeRange struct {
	Low, Nominal, High float64
	Why, Settle        string
}

// Setup is everything Prepare needs besides the build.
type Setup struct {
	Encounter result.Encounter
	Enemy     Enemy
	// Life and EnergyShield, when set, make the enemy's life or energy shield a ranged input.
	Life         *LifeRange
	EnergyShield *LifeRange
	Cache        *Cache
	Run          string
	Mode         result.RunMode
	Seed         uint32
	Samples      int
	Columns      int
	CapSeconds   float64
	// Phases are the boss's, from its sheet entry (PhasesFromSheet) or the encounter; none is one phase.
	Phases []Phase
	// MonsterMods resolves the encounter's monster mods; without it they are not applied.
	MonsterMods *monstermods.Tables
}

// monsterMods is what an encounter's monster mods do in a fight.
type monsterMods struct {
	pool              monstermods.Pool
	timedLow, timedHi []Timed
	ranged            []result.RangedInput
	unread, skipped   []string
}

func readMonsterMods(st Setup, enemy *Enemy) (*monsterMods, error) {
	ids := st.Encounter.MonsterMods
	if st.MonsterMods == nil || len(ids) == 0 {
		return &monsterMods{}, nil
	}

	n, err := st.MonsterMods.Numeric(ids)
	if err != nil {
		return nil, fmt.Errorf("monster mods: %w", err)
	}

	level := enemy.Level
	if level == 0 {
		level = st.Encounter.Enemy.AreaLevel
	}

	states, err := st.MonsterMods.TimedStates(ids, level)
	if err != nil {
		return nil, fmt.Errorf("monster mods: %w", err)
	}

	out := &monsterMods{pool: n.Pool}
	for _, u := range n.Unread {
		out.unread = append(out.unread, u.Mod+": "+u.Stat)
	}

	enemy.Mods = append(enemy.Mods, n.EnemyMods...)
	enemy.ModsKey = strings.Join(ids, ",")

	// The pool stats scale life after the encounter's own reading of it.
	life := enemy.LifeDamage * (1 + n.Pool.LifeIncreasePercent/100)
	out.timedLow, out.ranged, out.skipped = TimedFromMods(states, life, false)
	out.timedHi, _, _ = TimedFromMods(states, life, true)

	return out, nil
}

// apply scales an enemy's pool by the mods' pool stats; it returns the regeneration per second.
func (m *monsterMods) apply(e *Enemy) float64 {
	e.LifeDamage *= 1 + m.pool.LifeIncreasePercent/100
	e.EnergyShieldDamage += e.LifeDamage * m.pool.LifeAsEnergyShieldPercent / 100

	return e.LifeDamage * m.pool.LifeRegenPercentPerSecond / 100
}

// Prepare builds a request for one encounter of a build. It pays the Config state's calc.
func Prepare(b *pob.PathOfBuilding, st Setup) (*Request, error) {
	misc := calculator.GetMiscCalculator(b)
	base := misc.Base()

	key, err := BuildFingerprint(b)
	if err != nil {
		return nil, err
	}

	if st.Cache == nil {
		st.Cache = NewCache()
	}

	enemy := st.Enemy
	if st.Life != nil {
		enemy.LifeDamage = st.Life.Nominal
	}

	if st.EnergyShield != nil {
		enemy.EnergyShieldDamage = st.EnergyShield.Nominal
	}

	if enemy.LifeDamage <= 0 {
		return nil, fmt.Errorf("the enemy has no life")
	}

	mm, err := readMonsterMods(st, &enemy)
	if err != nil {
		return nil, err
	}

	unscaled := enemy
	regen := mm.apply(&enemy)

	figures := misc.Calc(&calculator.CalcOverride{PerHitOutputs: true})
	toggles, skipped := Toggles(b, figures)
	folded, foldedSkipped := readFolded(misc, figures.Player.Output)
	slots := make([]string, len(toggles))

	for i, t := range toggles {
		slots[i] = t.Slot
	}

	if st.CapSeconds <= 0 {
		st.CapSeconds = DefaultCapSeconds
	}

	stacks := stackRamps(b, base.Player.Output)
	ruled, ruledOwned := ruledCounts(b, misc, figures, MaxStackTypes-len(stacks))
	stacks = append(stacks, ruled...)

	sc := Scenario{
		PoolDamage:         enemy.LifeDamage + enemy.EnergyShieldDamage,
		LifeDamage:         enemy.LifeDamage,
		CapSeconds:         st.CapSeconds,
		ActionDelaySeconds: st.Encounter.ActionDelaySeconds,
		ReactionSeconds:    st.Encounter.ReactionSeconds,
		Warm:               st.Encounter.Start == result.StartWarm,
		Toggles:            toggles,
		LowLifeFraction:    data.LowPoolThreshold,
		Bands:              true,
		ConfigBand:         configBand(b),
		Stacks:             stacks,
		Phases:             st.Phases,
		RegenPerSecond:     regen,
		Timed:              mm.timedLow,
		Recent:             recentRuns(b, misc, base.Player.Output["CombinedDPS"]),
		Folded:             folded,
	}

	mk := func(fs []Folded) *CalcLookup {
		return NewCalcLookup(misc, key, enemy, slots, st.Cache).OwnLifeBands().OwnStacks(sc.Stacks).OwnTimed(sc.Timed).OwnRecent(sc.Recent).OwnFolded(fs)
	}

	folded, lookup, foldedNotes, err := checkFolded(&sc, mk)
	if err != nil {
		return nil, err
	}

	sc.Folded = folded
	foldedSkipped = append(foldedSkipped, foldedNotes...)

	checks, err := checkAilments(&sc, lookup)
	if err != nil {
		return nil, err
	}

	cfg, err := lookup.Outputs(sc.ConfigState())
	if err != nil {
		return nil, err
	}

	if cfg.DPS() <= 0 {
		return nil, ErrNoDamage
	}

	sidebar := base.Player.Output
	ref := Reference{
		SidebarDPS: sidebar["CombinedDPS"], SidebarLabel: "Combined DPS",
		ConfigDPS: cfg.CombinedDPS, RotationDPS: cfg.DPS(), CulledRotationDPS: cfg.CombinedDPS,
	}

	if len(base.Player.SkillDPS) > 0 && sidebar["FullDPS"] > 0 {
		ref.SidebarDPS, ref.SidebarLabel, ref.ConfigDPS = sidebar["FullDPS"], "Full DPS", cfg.FullDPS
		ref.Shared = len(base.Player.SkillDPS) > 1
	}

	rotation, err := scheduleRotation(&sc, lookup, cfg, &ref, b.Build.MainSocketGroup)
	if err != nil {
		return nil, err
	}

	if ref.SidebarDPS <= 0 || ref.ConfigDPS <= 0 {
		return nil, ErrNoDamage
	}

	var cullOwned []result.OwnedState
	if len(rotation) > 0 {
		cullOwned = append(cullOwned,
			result.OwnedState{
				ID: "rotation", Label: "Full DPS skills on a priority list: cooldown skills when ready, a brand when it would come off, else the main skill; triggered skills, totems, traps, mines, minions, mirages and attached brands on their own clock, by the kind the calc gives each",
				Simulated: true, ConfigValue: "Full DPS adds every skill as if used all the time",
			},
			result.OwnedState{
				ID: "rotation:averaged", Label: "Skills besides the main one deal their calc's damage per use, crits and misses averaged, and their ailments and damage over time are not on the timeline",
				ConfigValue: "Full DPS's per-skill figures",
				Why:         "the timeline schedules each use of these skills but takes its damage from the skill's own calc, which averages it",
			})
	}

	for _, u := range cfg.Skills {
		if u.Role != RoleBrand {
			continue
		}

		st := result.OwnedState{
			ID: "rotation:brand:" + u.Name, Simulated: true, ConfigValue: "Full DPS counts each attached brand as always attached",
			Label: fmt.Sprintf("%s: %g attached, each placed by a %.3g s cast and recast before it comes off after %.3g s; it activates every %.3g s while attached, keeping its count through a recast",
				u.Name, u.Brands, u.ActionSeconds, u.DurationSeconds, u.interval()),
		}

		if u.DurationSeconds <= 0 {
			st.Label = fmt.Sprintf("%s: %g attached, each placed once by a %.3g s cast, since the calc keeps it attached without end; it activates every %.3g s",
				u.Name, u.Brands, u.ActionSeconds, u.interval())
		}

		cullOwned = append(cullOwned, st)
	}

	if cfg.CullCriticalFraction > cfg.CullRegularFraction {
		cullOwned = append(cullOwned, result.OwnedState{
			ID: "cull:critical", Label: "Critical cull: a sampled crit culls at its own threshold; the averaged fight keeps the calc's fold",
			Simulated: true, ConfigValue: "the calc's fold by the chance of a crit in a second",
		})
	}

	req := &Request{
		Run:         st.Run,
		Fingerprint: fingerprint(key, st.Encounter, enemy),
		Encounter:   summary(st.Encounter, enemy),
		Scenario:    sc,
		Lookup:      lookup,
		Reference:   ref,
		Skill:       cfg.Skill,
		SkillGroup:  b.Build.MainSocketGroup,
		Skills:      cfg.Skills,
		Rotation:    rotation,
		Mode:        st.Mode,
		Seed:        st.Seed,
		Samples:     st.Samples,
		Columns:     st.Columns,
		Owned:       append(append(append(append(append(owned(b, toggles, skipped, sc.Stacks, sc.Recent, ruledOwned), ruledOwned...), recentOwned(sc.Recent)...), ailmentsOwned(checks)...), modsOwned(mm, sc.Timed)...), append(foldedOwned(folded, foldedSkipped), cullOwned...)...),
		Ailments:    checks,
		Assumed:     assumed(b),
		EnemyDiffs:  enemyDifferences(b, st.Enemy),
	}

	ranged := []struct {
		id, label string
		r         *LifeRange
	}{{"life", "Enemy life", st.Life}, {"energy-shield", "Enemy energy shield", st.EnergyShield}}

	for _, in := range ranged {
		if in.r != nil && in.r.Low < in.r.High {
			req.Ranged = append(req.Ranged, RangedInput{
				ID: in.id, Label: in.label, Unit: "damage", Why: in.r.Why, Settle: in.r.Settle, Cause: CauseSidebar,
				Low: in.r.Low, Nominal: in.r.Nominal, High: in.r.High,
			})
		}
	}

	for _, r := range mm.ranged {
		req.Ranged = append(req.Ranged, RangedInput{ID: r.ID, Label: r.Label, Unit: "value", Why: r.Why, Settle: "an in-game check of the monster mod", Cause: r.Cause, Low: r.LowValue, Nominal: r.NominalValue, High: r.HighValue})
	}

	req.ApplyRanged = func(values map[string]float64) (*Scenario, Lookup, error) {
		e := unscaled
		if v, ok := values["life"]; ok {
			e.LifeDamage = v
		}

		if v, ok := values["energy-shield"]; ok {
			e.EnergyShieldDamage = v
		}

		reg := mm.apply(&e)
		s := req.Scenario
		s.PoolDamage = e.LifeDamage + e.EnergyShieldDamage
		s.LifeDamage = e.LifeDamage
		s.RegenPerSecond = reg
		s.Timed = append([]Timed(nil), s.Timed...)

		for k := range s.Timed {
			for _, r := range mm.ranged {
				if v, ok := values[r.ID]; ok && r.ID == s.Timed[k].ID && v >= r.HighValue {
					s.Timed[k] = mm.timedHi[k]
				}
			}
		}

		l := NewCalcLookup(misc, key, e, slots, st.Cache).OwnLifeBands().OwnStacks(s.Stacks).OwnTimed(s.Timed).OwnRecent(s.Recent).OwnFolded(s.Folded)
		l.steady = lookup.steady

		return &s, l, nil
	}

	return req, nil
}

func hash(v any) string {
	data, _ := json.Marshal(v)
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:8])
}

func fingerprint(build string, enc result.Encounter, enemy Enemy) result.Fingerprint {
	return result.Fingerprint{Build: build, Encounter: hash(enc), Enemy: hash(enemy.Key()), Data: raw.LatestVersion, Engine: EngineVersion}
}

func summary(enc result.Encounter, enemy Enemy) result.EncounterSummary {
	s := result.EncounterSummary{Name: enc.Name, Kind: enc.Kind, AreaLevel: enc.Enemy.AreaLevel, Start: enc.Start, MonsterMods: len(enc.MonsterMods)}
	if s.AreaLevel == 0 {
		s.AreaLevel = enemy.Level
	}

	if s.Kind == "" {
		s.Kind = result.KindBoss
	}

	if s.Start == "" {
		s.Start = result.StartCold
	}

	if enemy.DamageTakenMorePercent != 0 {
		s.Tags = append(s.Tags, fmt.Sprintf("%g%% %s taken", abs(enemy.DamageTakenMorePercent), map[bool]string{true: "more", false: "less"}[enemy.DamageTakenMorePercent > 0]))
	}

	if enc.ActionDelaySeconds > 0 {
		s.Settings = append(s.Settings, fmt.Sprintf("action delay %g s", enc.ActionDelaySeconds))
	}

	if enc.ReactionSeconds > 0 {
		s.Settings = append(s.Settings, fmt.Sprintf("reaction %g s", enc.ReactionSeconds))
	}

	return s
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}

	return v
}

// notSimulated are the owned states of the design this engine version leaves to Config, with the
// Config options they read.
var notSimulated = []struct {
	id, label, why string
	options        []string
}{
	{"ailments", "Damaging ailment stacks as mods count them", "the stack count a mod reads is the calc's, from Config", []string{"multiplierPoisonOnEnemy", "multiplierBleedsOnEnemy", "overrideBleedStackPotential"}},
	{"stacks", "Wither stacks", "Path of Building gives the effect of a stack and the most there can be, not the rate a hit or cast applies one; the build does not wither, or Config asserts none", []string{"multiplierWitheredStackCount"}},
	{"stacks", "Rage", "Path of Building has rage on hit, kill or crit only as a flag, with no rate; the build has no rage, or Config asserts none", []string{"multiplierRage"}},
	{"recently", "\"Recently\" conditions", "turning it on or off changes nothing in this build's calc", []string{"conditionHitRecently", "conditionCritRecently", "conditionKilledRecently"}},
	{"recently", "Used a skill recently", "the fight does not turn it on from its own skill uses in this version", []string{"conditionUsedSkillRecently"}},
	{"charges", "Charges", "Path of Building models no source that gains a charge, so the count is Config's; Config does not assert them above their least in this build", []string{"usePowerCharges", "useFrenzyCharges", "useEnduranceCharges"}},
	{"stages", "Skill stages", "Path of Building has a stage gain rate only for Blight and Penance Brand of Dissipation, from their speed and duration in their sustained part, and none for any other staged skill; this version runs stages by rule where the skill's own stats give the interval, and the main skill has none, or Config asserts its first", nil},
	{"buffs", "Buffs with a duration", "Path of Building's calc has no duration and refresh model for them", nil},
	{"averaged", "Warcry buffs, repeats, pulses, Sacred Wisps and General's Cry, and folded effects a build has not scheduled", "averaged over their uptime as the calc folds them; for warcry buffs the calc reports a buff's uptime, not its duration and cooldown", nil},
}

func inputValue(in pob.Input) string {
	switch {
	case in.Boolean != nil:
		return strconv.FormatBool(*in.Boolean)
	case in.Number != nil:
		return strconv.FormatFloat(*in.Number, 'g', -1, 64)
	case in.String != nil:
		return *in.String
	default:
		return ""
	}
}

func configInputs(b *pob.PathOfBuilding) map[string]string {
	out := map[string]string{}
	for _, in := range b.Config.Inputs {
		out[in.Name] = inputValue(in)
	}

	return out
}

// ailmentsOwned lists each damaging ailment the build applies: run as instances, or kept at the calc's
// steady rate when its instances do not reproduce the calc's figure.
func ailmentsOwned(checks []AilmentCheck) []result.OwnedState {
	out := make([]result.OwnedState, 0, len(checks))

	for _, c := range checks {
		st := result.OwnedState{ID: AilmentTrack(c.Kind), Label: c.Kind.String() + " instances", Simulated: c.Instanced, Track: AilmentTrack(c.Kind), ConfigValue: "the calc's steady stack count"}

		// The calc's own terms for the strongest instances, when it averages them from a mean count above the cap.
		terms := ""
		if c.Potential() > 1 {
			terms = fmt.Sprintf("; the calc places the strongest %d of %.2f at %.1f%% of their roll, from the mean count, where the instances take the strongest of a count that varies about it",
				c.MaxActive, c.Stacks, c.RollAverageFraction*100)
		}

		switch {
		case !c.Instanced:
			st.Label = fmt.Sprintf("%s at the calc's steady rate", c.Kind)
			st.Why = fmt.Sprintf("instances at their steady count deal %+.2f%% of it%s", c.GapFraction*100, terms)
			st.Track = ""
		case terms != "":
			st.Label = fmt.Sprintf("%s instances, %+.3f%% from the calc's figure%s", c.Kind, c.GapFraction*100, terms)
		}

		out = append(out, st)
	}

	return out
}

// TrackImpale is the impale ramp's track and cause.
const TrackImpale = "stacks:impale"

// stackRamps are the counts on the enemy the build's hits build: impales, one per landed hit up to the most
// the calc allows; each keeps the calc's impale chance.
func stackRamps(b *pob.PathOfBuilding, out map[string]float64) []StackRamp {
	if out["ImpaleDPS"] <= 0 || out["ImpaleStacksMax"] <= 0 {
		return nil
	}

	most := int(math.Ceil(out["ImpaleStacksMax"] - 1e-9))
	cfg := most

	if v, err := strconv.ParseFloat(configInputs(b)["multiplierImpalesOnEnemy"], 64); err == nil && v > 0 {
		cfg = min(most, int(math.Ceil(v-1e-9)))
	}

	return []StackRamp{{ID: TrackImpale, Label: "Impale stacks", Option: "multiplierImpalesOnEnemy", Config: cfg, Cap: most, PerLanded: 1, Source: "Impale"}}
}

// modsOwned lists the encounter's monster mods the fight runs, and the ones it cannot.
func modsOwned(mm *monsterMods, ts []Timed) []result.OwnedState {
	out := make([]result.OwnedState, 0, len(ts)+len(mm.skipped)+len(mm.unread))

	for _, tm := range ts {
		out = append(out, result.OwnedState{ID: tm.ID, Label: tm.Label + " on its cycle", Simulated: true, ConfigValue: "not in Config", Track: tm.ID})
	}

	for _, s := range mm.skipped {
		label, why := splitWhy(s)
		out = append(out, result.OwnedState{ID: "mod-skipped:" + s, Label: label, ConfigValue: "not in Config", Why: why})
	}

	for _, u := range mm.unread {
		out = append(out, result.OwnedState{ID: "mod-unread:" + u, Label: u, ConfigValue: "not in Config", Why: "nothing in the fight reads it yet"})
	}

	return out
}

// configBand is the life band the build's Config asserts.
func configBand(b *pob.PathOfBuilding) Band {
	in := configInputs(b)

	switch {
	case in["conditionEnemyLowLife"] == "true":
		return BandLow
	case in["conditionEnemyFullLife"] == "true":
		return BandFull
	default:
		return BandNormal
	}
}

// lifeBandOptions are the Config options the owned life band replaces, with the track that shows each.
var lifeBandOptions = []struct{ option, label, track string }{
	{"conditionEnemyFullLife", "Enemy on full life", TrackFullLife},
	{"conditionEnemyLowLife", "Enemy on low life", TrackLowLife},
}

func owned(b *pob.PathOfBuilding, toggles []Toggle, skipped []Skipped, stacks []StackRamp, recent []Recent, ruled []result.OwnedState) []result.OwnedState {
	simulated := map[string]bool{}
	for _, r := range recent {
		simulated[r.Option] = true
	}

	stagesRuled := false

	for _, r := range ruled {
		simulated[r.ConfigOption] = true
		stagesRuled = stagesRuled || r.ID == RuledTrack("stages")
	}

	var out []result.OwnedState

	for _, t := range toggles {
		out = append(out, result.OwnedState{ID: t.ID, Label: t.Label, Simulated: true, ConfigOption: t.Slot, ConfigValue: "always on", Track: t.ID})
	}

	for _, s := range skipped {
		out = append(out, result.OwnedState{ID: "flask:" + s.Slot, Label: s.Label, ConfigOption: s.Slot, ConfigValue: "always on", Why: s.Reason})
	}

	inputs := configInputs(b)

	for _, r := range stacks {
		if r.ruled() {
			continue
		}

		v, ok := inputs[r.Option]
		if !ok {
			v = "default"
		}

		out = append(out, result.OwnedState{ID: r.ID, Label: r.Label, Simulated: true, ConfigOption: r.Option, ConfigValue: v, Track: r.ID})
	}

	for _, o := range lifeBandOptions {
		v, ok := inputs[o.option]
		if !ok {
			v = "default"
		}

		out = append(out, result.OwnedState{ID: CauseBands + ":" + o.option, Label: o.label, Simulated: true, ConfigOption: o.option, ConfigValue: v, Track: o.track})
	}

	for _, n := range notSimulated {
		if n.id == "stages" && stagesRuled {
			continue
		}

		if len(n.options) == 0 {
			out = append(out, result.OwnedState{ID: n.id, Label: n.label, ConfigValue: "as Config asserts", Why: n.why})

			continue
		}

		for _, opt := range n.options {
			if simulated[opt] {
				continue
			}

			v, ok := inputs[opt]
			if !ok {
				v = "default"
			}

			out = append(out, result.OwnedState{ID: n.id + ":" + opt, Label: n.label, ConfigOption: opt, ConfigValue: v, Why: n.why})
		}
	}

	return out
}

func assumed(b *pob.PathOfBuilding) []result.AssumedState {
	ownedOpts := map[string]bool{}
	for _, o := range lifeBandOptions {
		ownedOpts[o.option] = true
	}

	for _, n := range notSimulated {
		for _, o := range n.options {
			ownedOpts[o] = true
		}
	}

	var out []result.AssumedState

	for _, in := range b.Config.Inputs {
		if ownedOpts[in.Name] || strings.HasPrefix(in.Name, "gopob") {
			continue
		}

		out = append(out, result.AssumedState{Label: in.Name, ConfigOption: in.Name, Value: inputValue(in)})
	}

	return out
}

// enemyDifferences lists the encounter's enemy values that differ from the Config options they replace.
func enemyDifferences(b *pob.PathOfBuilding, e Enemy) []result.EnemyDifference {
	inputs := configInputs(b)

	var out []result.EnemyDifference

	add := func(label, option string, v *float64) {
		if v == nil {
			return
		}

		d := result.EnemyDifference{Label: label, ConfigOption: option, EncounterValue: *v}

		cfg, err := strconv.ParseFloat(inputs[option], 64)
		if err != nil {
			d.ConfigDefault = true
		} else if d.ConfigValue = cfg; cfg == *v {
			return
		}

		out = append(out, d)
	}

	if e.Level > 0 {
		add("Enemy level", "enemyLevel", utils.Ptr(float64(e.Level)))
	}

	add("Fire resistance", "enemyFireResist", e.FireResist)
	add("Cold resistance", "enemyColdResist", e.ColdResist)
	add("Lightning resistance", "enemyLightningResist", e.LightningResist)
	add("Chaos resistance", "enemyChaosResist", e.ChaosResist)
	add("Armour", "enemyArmour", e.Armour)
	add("Evasion", "enemyEvasion", e.Evasion)

	if e.DamageTakenMorePercent != 0 {
		out = append(out, result.EnemyDifference{Label: "More damage taken, percent", ConfigDefault: true, EncounterValue: e.DamageTakenMorePercent})
	}

	return out
}

// splitWhy is a "name: reason" line as its name and its reason.
func splitWhy(s string) (string, string) {
	name, why, ok := strings.Cut(s, ": ")
	if !ok {
		return s, "not simulated in this version"
	}

	return name, why
}
