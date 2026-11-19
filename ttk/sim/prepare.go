package sim

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/data"
	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/result"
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

	toggles, skipped := Toggles(b, base)
	slots := make([]string, len(toggles))

	for i, t := range toggles {
		slots[i] = t.Slot
	}

	if st.CapSeconds <= 0 {
		st.CapSeconds = DefaultCapSeconds
	}

	sc := Scenario{
		PoolDamage:         enemy.LifeDamage + enemy.EnergyShieldDamage,
		LifeDamage:         enemy.LifeDamage,
		CapSeconds:         st.CapSeconds,
		ActionDelaySeconds: st.Encounter.ActionDelaySeconds,
		ReactionSeconds:    st.Encounter.ReactionSeconds,
		Warm:               st.Encounter.Start == result.StartWarm,
		Toggles:            toggles,
		LowLifeFraction:    data.LowPoolThreshold,
	}

	lookup := NewCalcLookup(misc, key, enemy, slots, st.Cache)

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

	if ref.SidebarDPS <= 0 || ref.ConfigDPS <= 0 {
		return nil, ErrNoDamage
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
		Mode:        st.Mode,
		Seed:        st.Seed,
		Samples:     st.Samples,
		Columns:     st.Columns,
		Owned:       owned(b, toggles, skipped),
		Assumed:     assumed(b),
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

	req.ApplyRanged = func(values map[string]float64) (*Scenario, Lookup, error) {
		e := enemy
		if v, ok := values["life"]; ok {
			e.LifeDamage = v
		}

		if v, ok := values["energy-shield"]; ok {
			e.EnergyShieldDamage = v
		}

		s := req.Scenario
		s.PoolDamage = e.LifeDamage + e.EnergyShieldDamage
		s.LifeDamage = e.LifeDamage

		return &s, NewCalcLookup(misc, key, e, slots, st.Cache), nil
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
	id, label string
	options   []string
}{
	{"life-bands", "Enemy on full life, low life and at the cull threshold", []string{"conditionEnemyFullLife", "conditionEnemyLowLife"}},
	{"ailments", "Damaging ailment stacks", []string{"multiplierPoisonOnEnemy", "multiplierBleedsOnEnemy", "overrideBleedStackPotential"}},
	{"stacks", "Wither, impale and rage stacks", []string{"multiplierWitheredStackCount", "multiplierImpalesOnEnemy", "multiplierRage"}},
	{"recently", "\"Recently\" conditions", []string{"conditionHitRecently", "conditionCritRecently", "conditionKilledRecently", "conditionUsedSkillRecently"}},
	{"charges", "Charges", []string{"usePowerCharges", "useFrenzyCharges", "useEnduranceCharges"}},
	{"stages", "Skill stages", nil},
	{"buffs", "Buffs with a duration", nil},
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

func owned(b *pob.PathOfBuilding, toggles []Toggle, skipped []Skipped) []result.OwnedState {
	var out []result.OwnedState

	for _, t := range toggles {
		out = append(out, result.OwnedState{ID: t.ID, Label: t.Label, Simulated: true, ConfigOption: t.Slot, ConfigValue: "always on", Track: t.ID})
	}

	for _, s := range skipped {
		out = append(out, result.OwnedState{ID: "flask:" + s.Slot, Label: s.Label + " (" + s.Reason + ")", ConfigOption: s.Slot, ConfigValue: "always on"})
	}

	inputs := configInputs(b)

	for _, n := range notSimulated {
		if len(n.options) == 0 {
			out = append(out, result.OwnedState{ID: n.id, Label: n.label, ConfigValue: "as Config asserts"})

			continue
		}

		for _, opt := range n.options {
			v, ok := inputs[opt]
			if !ok {
				v = "default"
			}

			out = append(out, result.OwnedState{ID: n.id + ":" + opt, Label: n.label, ConfigOption: opt, ConfigValue: v})
		}
	}

	return out
}

func assumed(b *pob.PathOfBuilding) []result.AssumedState {
	ownedOpts := map[string]bool{}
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
