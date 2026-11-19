// Package bosssheet is the hand-written part of the boss data: the fight structure no game table
// holds (phases, the share of the pool each phase takes, the time the boss cannot be damaged).
// Nothing here is generated. Every value names its source, and a value without a source is not
// written; a boss with no entry, or an entry without phases, is fought as one pool.
package bosssheet

// Value is one hand-written number and where it comes from.
type Value struct {
	Value  float64
	Source string
}

// Phase is one stretch of a fight.
type Phase struct {
	Name string
	// LifeFraction is the share of the boss's pool this phase removes.
	LifeFraction Value
	// ImmuneSeconds is how long the boss cannot be damaged once the phase ends.
	ImmuneSeconds Value
}

// Fact is a scripted behaviour known without numbers.
type Fact struct {
	Text   string
	Source string
}

// Boss is one stock boss's entry.
type Boss struct {
	Stock  string // the stock entry's ID
	Phases []Phase
	Facts  []Fact
	// Missing says what the entry does not know.
	Missing string
}

// For is the entry of stock entry id.
func For(id string) (Boss, bool) {
	for _, b := range Bosses {
		if b.Stock == id {
			return b, true
		}
	}
	return Boss{}, false
}
