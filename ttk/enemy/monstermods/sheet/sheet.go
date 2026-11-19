// Package sheet is the hand-written part of the monster mod data: the prefixes and suffixes whose
// Mods row carries no stats, what each does to a fight, and the numbers no game table holds.
// Nothing here is generated. A number the tables hold is named here (skill and stat) and read at
// build time, never copied; a hand-written number names its source; a number with neither is absent.
package sheet

import "github.com/Vilsol/go-pob/mod"

// Relevance is how a mod can change the time to kill.
type Relevance string

const (
	DamageTaken  Relevance = "damage taken"
	Recovery     Relevance = "recovery"
	ExtraPool    Relevance = "extra pool"
	Avoidance    Relevance = "avoidance"
	AddsTargets  Relevance = "adds targets"
	PlayerDebuff Relevance = "player debuff"
	None         Relevance = "none"
	Unclassified Relevance = "unclassified"
)

// Kind is the shape of a mod's schedule.
type Kind string

const (
	Always        Kind = "always"
	Cooldown      Kind = "cooldown"       // starts every Period, lasts Active
	Periodic      Kind = "periodic"       // starts every Period, lasts Active, with no skill behind it
	UntilDepleted Kind = "until depleted" // present until its pool is used up, back Return seconds later
	Unknown       Kind = "unknown"
)

// Number is one quantity: a helper skill's cooldown or stat in the game tables, or a value written
// here with its source.
type Number struct {
	Skill  string  // GrantedEffects.Id of a helper skill
	Stat   string  // a stat of Skill; "" reads its cooldown
	Scale  float64 // multiplies the table value; 0 is 1
	Value  float64
	Source string
}

// Absent reports a number with no table reading and no source.
func (n Number) Absent() bool { return n.Skill == "" && n.Source == "" }

// Schedule is when a mod's effect is on, in seconds.
type Schedule struct {
	Kind   Kind
	Period Number
	Active Number
	Return Number
}

// EffectKind is what an effect changes.
type EffectKind string

const (
	EnemyMod     EffectKind = "enemy mod"                    // ModName, ModType; Amount is the value
	AddedPool    EffectKind = "added pool"                   // a pool in front of life; Amount is its size
	PoolShare    EffectKind = "share of hits the pool takes" // percent
	LifeRegen    EffectKind = "life regenerated per second"  // percent of maximum life
	HitAvoid     EffectKind = "chance to avoid hits"         // percent
	MinionLife   EffectKind = "minion maximum life increase" // percent
	Charges      EffectKind = "charges gained"
	PlayerEffect EffectKind = "on the player" // Note says what; Amount when known
)

// While is when an effect holds within a schedule.
type While string

const (
	WhileActive   While = "active"
	WhileInactive While = "inactive"
)

// Effect is one thing a mod does.
type Effect struct {
	Kind    EffectKind
	While   While
	ModName string
	ModType mod.Type
	Amount  Number
	Note    string
}

// Row is one no-stats mod.
type Row struct {
	Mod       string // Mods.Id
	Relevance Relevance
	AppliesTo string
	Schedule  Schedule
	Effects   []Effect
	// Buff names a buff the helper monster preloads, for a mod whose numbers have no skill.
	Buff     string
	BuffStat string
	Text     []string // the wiki's lines for the mod
	Unknown  []string
}

// For is the row of a Mods.Id.
func For(id string) (Row, bool) {
	for _, r := range Rows {
		if r.Mod == id {
			return r, true
		}
	}
	return Row{}, false
}
