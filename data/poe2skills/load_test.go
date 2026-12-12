package poe2skills

import "testing"

// Data.lua strips "(<<support_context_x>>)" from the name and keeps x as supportContext.
func TestLoadGrantedEffectSupportContext(t *testing.T) {
	for _, c := range []struct{ name, wantName, wantContext string }{
		{"Fan the Flames (<<support_context_attack>>)", "Fan the Flames", "attack"},
		{"Mana Flare (<<support_context_spell>>)", "Mana Flare", "spell"},
		{"Fireball", "Fireball", ""},
	} {
		ge := &GrantedEffect{Name: c.name}
		loadGrantedEffect(ge, "X")
		if ge.Name != c.wantName || ge.SupportContext != c.wantContext {
			t.Errorf("%q: name %q context %q, want %q %q", c.name, ge.Name, ge.SupportContext, c.wantName, c.wantContext)
		}
	}
}
