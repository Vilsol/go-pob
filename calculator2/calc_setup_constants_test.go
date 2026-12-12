package calculator2

import "testing"

// Path of Exile 2 1.0 dropped base_number_of_traps_allowed and base_number_of_remote_mines_allowed, and
// TrapBaseLimit is a game constant, not a character constant, so PoB's ActiveTrapLimit and ActiveMineLimit
// bases fall through to 0.
func TestCharacterConstantOrFallsThrough(t *testing.T) {
	if got := characterConstantOr(0, "base_number_of_traps_allowed", "TrapBaseLimit"); got != 0 {
		t.Errorf("ActiveTrapLimit base = %v, want 0", got)
	}
	if got := characterConstantOr(0, "base_number_of_remote_mines_allowed"); got != 0 {
		t.Errorf("ActiveMineLimit base = %v, want 0", got)
	}
	if got := characterConstantOr(0, "no_such_constant", "unarmed_base_critical_strike_chance"); got != 500 {
		t.Errorf("second name = %v, want 500", got)
	}
}
