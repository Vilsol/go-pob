package monstermods

import "testing"

func TestCatalogueCoversEveryMonsterMod(t *testing.T) {
	tb := tables(t)
	list := tb.Catalogue()
	if len(list) != len(tb.Mods) {
		t.Fatalf("%d entries for %d monster mods", len(list), len(tb.Mods))
	}
	seen := map[string]bool{}
	counts := map[string]int{}
	for _, e := range list {
		if seen[e.ID] {
			t.Errorf("%s listed twice", e.ID)
		}
		seen[e.ID] = true
		if e.Name == "" {
			t.Errorf("%s has no name", e.ID)
		}
		for flag, on := range map[string]bool{"kill time": e.ChangesKillTime, "timed": e.Timed, "wiki only": e.WikiOnly, "unclassified": e.Unclassified} {
			if on {
				counts[flag]++
			}
		}
	}
	// Timed: Charged, Enraging, Recovery, Consecrated Ground, Cursing, the Barrier and Fleeing.
	// Wiki only: every one of those but Cursing, plus Baroness's.
	for flag, want := range map[string]int{"timed": 7, "wiki only": 7, "unclassified": 5} {
		if counts[flag] != want {
			t.Errorf("%d %s entries, want %d", counts[flag], flag, want)
		}
	}
}

func TestCatalogueEntries(t *testing.T) {
	byID := map[string]Entry{}
	for _, e := range tables(t).Catalogue() {
		byID[e.ID] = e
	}
	for _, c := range []Entry{
		{ID: "MonsterModMagmaBarrier", Name: "of the Barrier", Group: GroupSuffix, GenerationType: 2, Level: 34, ChangesKillTime: true, Timed: true, WikiOnly: true},
		{ID: "MonsterModHexingEffigy", Name: "Cursing", Group: GroupPrefix, GenerationType: 1, Level: 24, ChangesKillTime: true, Timed: true},
		{ID: "MonsterModIncreasedLife", Name: "Fecund", Group: GroupPrefix, GenerationType: 1, Level: 1, ChangesKillTime: true},
		{ID: "MonsterModIcePrison", Name: "Ice Prison", Group: GroupPrefix, GenerationType: 1, Level: 18},
		{ID: "MonsterModAbyssalGround", Name: "Wasting Well", Group: GroupPrefix, GenerationType: 1, Level: 1, Unclassified: true},
		{ID: "MonsterRare2", Name: "MonsterRare2", Group: GroupRarity, GenerationType: 3, Level: 1},
	} {
		if got := byID[c.ID]; got != c {
			t.Errorf("%s:\n got %+v\nwant %+v", c.ID, got, c)
		}
	}
}
