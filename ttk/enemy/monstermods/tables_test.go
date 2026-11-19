package monstermods

import (
	"context"
	"sync"
	"testing"

	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/storage"
)

// testVersion is the game data every count below was taken from.
const testVersion = "3.30"

var loadTables = sync.OnceValues(func() (*Tables, error) {
	return Load(context.Background(), testVersion, assetcache.AssetLoaderWrapper{Storage: storage.Get()})
})

func tables(t *testing.T) *Tables {
	t.Helper()
	tb, err := loadTables()
	if err != nil {
		t.Fatalf("loading %s monster mods: %v", testVersion, err)
	}
	return tb
}

// TestGroupCounts: the monster-domain Mods rows of 3.30 by group, read with a separate script
// from the dumped JSON. The rarity group is the 36 hidden mods the game gives magic, rare and
// unique monsters; the two Hillock rows that share the prefix are a monster's own.
func TestGroupCounts(t *testing.T) {
	tb := tables(t)
	got := map[Group]int{}
	for _, m := range tb.Mods {
		got[GroupOf(m)]++
	}
	want := map[Group]int{
		GroupPrefix: 70, GroupSuffix: 56, GroupRarity: 36, GroupInnate: 1932 - 36,
		GroupBestiary: 24, GroupDelirium: 49, GroupOther: 36 + 47 + 87 + 51 + 149 + 5 + 6,
	}
	if len(tb.Mods) != 2512 {
		t.Errorf("%d monster-domain rows, want 2512", len(tb.Mods))
	}
	for g, w := range want {
		if got[g] != w {
			t.Errorf("%s: %d rows, want %d", g, got[g], w)
		}
	}
}

// TestNoStatsPrefixesAndSuffixes: 36 prefix and suffix rows carry no stats, granted effect, buff
// template or on-death monster.
func TestNoStatsPrefixesAndSuffixes(t *testing.T) {
	n := 0
	for _, m := range tables(t).Mods {
		if g := GroupOf(m); (g == GroupPrefix || g == GroupSuffix) && m.NoStats() {
			n++
		}
	}
	if n != 36 {
		t.Errorf("%d no-stats prefixes and suffixes, want 36", n)
	}
}

func TestHelperSkillsRead(t *testing.T) {
	tb := tables(t)
	m, ok := tb.Mod("MonsterModMagmaBarrier")
	if !ok {
		t.Fatal("no MonsterModMagmaBarrier")
	}
	h, ok := tb.Helpers[m.HelperMonster]
	if !ok {
		t.Fatalf("no helper %s", m.HelperMonster)
	}
	s, ok := h.Skill("ArchnemesisBubbleShield")
	if !ok || len(s.Levels) != 6 {
		t.Fatalf("barrier skill %v with %d levels, want 6", ok, len(s.Levels))
	}
	top := s.Levels[5]
	if top.LevelRequirement != 84 || statValue(top.Stats, "quick_guard_damage_absorb_limit") != 850_000 {
		t.Errorf("top level: requirement %d, limit %v; want 84 and 850000", top.LevelRequirement, statValue(top.Stats, "quick_guard_damage_absorb_limit"))
	}
	if statValue(s.Constant, "quick_guard_damage_absorbed_%") != 90 {
		t.Errorf("absorbed share %v, want 90", statValue(s.Constant, "quick_guard_damage_absorbed_%"))
	}
}

func statValue(stats []SkillStat, id string) float64 {
	for _, s := range stats {
		if s.ID == id {
			return s.Value
		}
	}
	return -1
}
