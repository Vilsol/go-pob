package bosssheet

import (
	"strings"
	"testing"
)

func TestEveryValueHasASource(t *testing.T) {
	seen := map[string]bool{}
	for _, b := range Bosses {
		if b.Stock == "" || seen[b.Stock] {
			t.Errorf("entry %q is unnamed or repeated", b.Stock)
		}
		seen[b.Stock] = true
		if len(b.Phases) == 0 && strings.TrimSpace(b.Missing) == "" {
			t.Errorf("%s has no phases and does not say why", b.Stock)
		}
		for _, p := range b.Phases {
			for _, v := range []Value{p.LifeFraction, p.ImmuneSeconds} {
				if strings.TrimSpace(v.Source) == "" {
					t.Errorf("%s phase %q: a value without a source", b.Stock, p.Name)
				}
			}
		}
		for _, f := range b.Facts {
			if strings.TrimSpace(f.Source) == "" {
				t.Errorf("%s: fact %q without a source", b.Stock, f.Text)
			}
		}
	}
}
