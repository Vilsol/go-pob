package sim

import (
	"strconv"

	"github.com/Vilsol/go-pob/ttk/result"
)

// State packs the owned values of one moment: the toggles, the enemy's life band, stack counts and
// timed enemy states. The zero value is every toggle off, normal life, no stacks.
type State uint64

const (
	maxToggles = 16
	bandShift  = 16
	bandBits   = 2
	stackShift = bandShift + bandBits
	stackBits  = 6
	// MaxStackTypes is how many counts one state can carry; MaxStackCount the most one count can be.
	MaxStackTypes = 4
	MaxStackCount = 1<<stackBits - 1
	timedShift    = stackShift + MaxStackTypes*stackBits
	// MaxTimed is how many timed enemy states one state can carry.
	MaxTimed = 12
)

// On reports whether toggle i is on.
func (s State) On(i int) bool { return s&(1<<i) != 0 }

// With returns s with toggle i set to on.
func (s State) With(i int, on bool) State {
	if on {
		return s | 1<<i
	}

	return s &^ (1 << i)
}

// Band is the enemy's life band, as the calc's conditions see it.
type Band uint8

const (
	BandNormal Band = iota
	BandFull
	BandLow
)

func (b Band) String() string {
	switch b {
	case BandFull:
		return "full life"
	case BandLow:
		return "low life"
	default:
		return "neither full nor low life"
	}
}

func (s State) Band() Band { return Band(s >> bandShift & (1<<bandBits - 1)) }

func (s State) WithBand(b Band) State {
	return s&^(State(1<<bandBits-1)<<bandShift) | State(b)<<bandShift
}

// Stack is the count of stack type k.
func (s State) Stack(k int) int {
	return int(s >> (stackShift + k*stackBits) & (1<<stackBits - 1))
}

func (s State) WithStack(k, n int) State {
	shift := stackShift + k*stackBits
	n = min(max(n, 0), 1<<stackBits-1)

	return s&^(State(1<<stackBits-1)<<shift) | State(n)<<shift //nolint:gosec // n is clamped to the field
}

// Timed reports whether timed enemy state k is active.
func (s State) Timed(k int) bool { return s&(1<<(timedShift+k)) != 0 }

func (s State) WithTimed(k int, on bool) State {
	if on {
		return s | 1<<(timedShift+k)
	}

	return s &^ (1 << (timedShift + k))
}

func (s State) key() string { return strconv.FormatUint(uint64(s), 36) }

// dim is one owned value of a state as the account sees it: a cause that can differ from Config.
type dim struct {
	cause string
	group result.CauseGroup
	label string
	track string
	get   func(State) int
	set   func(State, int) State
	// config is the value Config asserts; held reports the mask field that holds it.
	config int
	held   func(mask State) bool
	// stack is the stack ramp's index, timed the timed state's, recent the recently condition's; -1 otherwise.
	stack, timed, recent int
	// slots marks a pack's target slots left empty: a state of its own that deals nothing. folded is the folded
	// effect's index, -1 otherwise.
	slots  bool
	folded int
}

func boolInt(b bool) int {
	if b {
		return 1
	}

	return 0
}

// dims lists the owned values of the scenario in a fixed order.
func (sc *Scenario) dims() []dim {
	out := make([]dim, 0, len(sc.Toggles)+1+len(sc.Stacks)+len(sc.Timed)+len(sc.Recent))

	for i, t := range sc.Toggles {
		out = append(out, dim{
			cause: t.ID, group: result.GroupYours, label: t.Label, track: t.ID, config: 1,
			get:  func(s State) int { return boolInt(s.On(i)) },
			set:  func(s State, v int) State { return s.With(i, v != 0) },
			held: func(m State) bool { return m.On(i) }, stack: -1, timed: -1, recent: -1,
		})
	}

	if sc.Bands {
		out = append(out, dim{
			cause: CauseBands, group: result.GroupYours, label: "Enemy life bands", track: TrackFullLife, config: int(sc.ConfigBand),
			get:  func(s State) int { return int(s.Band()) },
			set:  func(s State, v int) State { return s.WithBand(Band(v)) }, //nolint:gosec // a band value
			held: func(m State) bool { return m.Band() != 0 }, stack: -1, timed: -1, recent: -1,
		})
	}

	for k := range sc.Stacks {
		st := &sc.Stacks[k]
		out = append(out, dim{
			cause: st.ID, group: result.GroupYours, label: st.Label, track: st.ID, config: st.Config,
			get:  func(s State) int { return s.Stack(k) },
			set:  func(s State, v int) State { return s.WithStack(k, v) },
			held: func(m State) bool { return m.Stack(k) != 0 }, stack: k, timed: -1, recent: -1,
		})
	}

	for k := range sc.Timed {
		tm := &sc.Timed[k]
		out = append(out, dim{
			cause: tm.ID, group: result.GroupEncounter, label: tm.Label, track: tm.ID, config: 0,
			get:  func(s State) int { return boolInt(s.Timed(k)) },
			set:  func(s State, v int) State { return s.WithTimed(k, v != 0) },
			held: func(m State) bool { return m.Timed(k) }, stack: -1, timed: k, recent: -1,
		})
	}

	for k := range sc.Recent {
		r := &sc.Recent[k]
		out = append(out, dim{
			cause: r.ID, group: result.GroupYours, label: r.Label, track: r.ID, config: boolInt(r.Config),
			get:  func(s State) int { return boolInt(s.Recent(k)) },
			set:  func(s State, v int) State { return s.WithRecent(k, v != 0) },
			held: func(m State) bool { return m.Recent(k) }, stack: -1, timed: -1, recent: k,
		})
	}

	for k := range sc.Folded {
		f := &sc.Folded[k]
		out = append(out, dim{
			cause: f.ID, group: result.GroupYours, label: f.Label, track: f.ID, config: FoldedAveraged,
			get:  func(s State) int { return s.Folded(k) },
			set:  func(s State, v int) State { return s.WithFolded(k, v) },
			held: func(m State) bool { return m.Folded(k) != 0 }, stack: -1, timed: -1, recent: -1, folded: k,
		})
	}

	for i := range out {
		if i < len(out)-len(sc.Folded) {
			out[i].folded = -1
		}
	}

	return out
}

// HoldEverything is the mask that holds every owned value.
func (sc *Scenario) HoldEverything() State {
	var m State

	for i := range sc.Toggles {
		m = m.With(i, true)
	}

	if sc.Bands {
		m = m.WithBand(Band(1<<bandBits - 1))
	}

	for k := range sc.Stacks {
		m = m.WithStack(k, 1)
	}

	for k := range sc.Recent {
		m = m.WithRecent(k, true)
	}

	for k := range sc.Folded {
		m = m.WithFolded(k, 1)
	}

	return m
}
