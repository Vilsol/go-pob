// Package gains holds the rules that say when a counted state (charges, rage, wither stacks, skill stages) gains
// or loses a count during a fight. The game's calc has no such rate; every rule here is written by hand from the
// game's own stats. A rule never says what a count is worth: the fight asks the calc, with the count asserted.
package gains

// Event is what adds to a count.
type Event string

const (
	// OnLanded is each hit that lands on the enemy.
	OnLanded Event = "hit"
	// OnCrit is each critical strike that lands; OnNonCrit each landed hit that is not one.
	OnCrit    Event = "crit"
	OnNonCrit Event = "non-crit"
	// OnUse is each use of the main skill, landed or not.
	OnUse Event = "use"
	// PerSecond adds Amount every second, steadily.
	PerSecond Event = "second"
)

// Gain is one source of a count.
type Gain struct {
	Event Event
	// Amount is what one event adds; for PerSecond, what a second adds.
	Amount float64
	// ChanceFraction is the chance one event adds it.
	ChanceFraction float64
	// CooldownSeconds is the least time between two gains from this source; 0 is none.
	CooldownSeconds float64
	// Source names the game data the figures come from.
	Source string
}

// Loss is how a count goes down.
type Loss string

const (
	// LossNone keeps the count for the whole fight.
	LossNone Loss = ""
	// LossAllExpire drops every count DurationSeconds after the last gain; a gain refreshes them all.
	LossAllExpire Loss = "expire-all"
	// LossEachExpires ends each count DurationSeconds after it was gained.
	LossEachExpires Loss = "expire-each"
	// LossDecay loses DecayPerSecond each second once DecayDelaySeconds pass without a gain.
	LossDecay Loss = "decay"
)

// Rule is when one counted state changes.
type Rule struct {
	Gains           []Gain
	Loss            Loss
	DurationSeconds float64
	// DecayDelaySeconds and DecayPerSecond are LossDecay's.
	DecayDelaySeconds, DecayPerSecond float64
}
