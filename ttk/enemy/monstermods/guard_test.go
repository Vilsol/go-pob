package monstermods

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/storage"
	"github.com/Vilsol/go-pob/ttk/enemy/monstermods/sheet"
)

// Re-record only after re-checking every sheet row the guard names against the new game data.
var updateWrittenAgainst = flag.Bool("update-written-against", false, "re-record the helper data the sheet was written against")

const writtenAgainstFile = "testdata/sheet-written-against.json"

type levelSnapshot struct {
	Level       int      `json:"level"`
	Requirement int      `json:"requirement"`
	CooldownMs  int      `json:"cooldownMs"`
	Stats       []string `json:"stats,omitempty"`
	Flags       []string `json:"flags,omitempty"`
}

type skillSnapshot struct {
	ID       string          `json:"id"`
	Constant []string        `json:"constant,omitempty"`
	Flags    []string        `json:"flags,omitempty"`
	Levels   []levelSnapshot `json:"levels"`
}

type rowSnapshot struct {
	Helper string          `json:"helper"`
	Skills []skillSnapshot `json:"skills,omitempty"`
}

type writtenAgainst struct {
	Version string                 `json:"version"`
	Rows    map[string]rowSnapshot `json:"rows"`
}

func statStrings(stats []SkillStat) []string {
	out := make([]string, 0, len(stats))
	for _, s := range stats {
		out = append(out, fmt.Sprintf("%s=%g", s.ID, s.Value))
	}
	return out
}

func snapshotOf(tb *Tables, rows []sheet.Row) map[string]rowSnapshot {
	out := map[string]rowSnapshot{}
	for _, r := range rows {
		m, _ := tb.Mod(r.Mod)
		snap := rowSnapshot{Helper: m.HelperMonster}
		for _, s := range tb.Helpers[m.HelperMonster].Skills {
			ss := skillSnapshot{ID: s.ID, Constant: statStrings(s.Constant), Flags: s.Flags}
			for _, l := range s.Levels {
				ss.Levels = append(ss.Levels, levelSnapshot{Level: l.Level, Requirement: l.LevelRequirement, CooldownMs: l.CooldownMs, Stats: statStrings(l.Stats), Flags: l.Flags})
			}
			snap.Skills = append(snap.Skills, ss)
		}
		out[r.Mod] = snap
	}
	return out
}

// guardProblems lists every way the game data differs from what the sheet was written against.
func guardProblems(tb *Tables, rows []sheet.Row, against map[string]rowSnapshot) []string {
	var out []string
	known := map[string]bool{}
	for _, r := range rows {
		known[r.Mod] = true
	}
	for _, m := range tb.Mods {
		if g := GroupOf(m); (g == GroupPrefix || g == GroupSuffix) && m.NoStats() && !known[m.ID] {
			out = append(out, "new no-stats mod "+m.ID+": classify it in the sheet")
		}
	}
	now := snapshotOf(tb, rows)
	for _, r := range rows {
		if p := tb.buffCheck(r); r.Buff != "" && len(p) > 0 {
			out = append(out, r.Mod+": "+strings.Join(p, "; "))
		}
	}
	for _, r := range rows {
		m, ok := tb.Mod(r.Mod)
		if !ok || !m.NoStats() {
			out = append(out, r.Mod+": no longer a no-stats monster mod")
			continue
		}
		was, cur := against[r.Mod], now[r.Mod]
		if was.Helper != cur.Helper {
			out = append(out, fmt.Sprintf("%s: helper monster %q, written against %q", r.Mod, cur.Helper, was.Helper))
			continue
		}
		ids := func(s []skillSnapshot) []string {
			o := make([]string, 0, len(s))
			for _, x := range s {
				o = append(o, x.ID)
			}
			return o
		}
		if !slices.Equal(ids(was.Skills), ids(cur.Skills)) {
			out = append(out, fmt.Sprintf("%s: skills %v, written against %v", r.Mod, ids(cur.Skills), ids(was.Skills)))
			continue
		}
		for i, ws := range was.Skills {
			cs := cur.Skills[i]
			cd := func(s skillSnapshot) []string {
				o := make([]string, 0, len(s.Levels))
				for _, l := range s.Levels {
					o = append(o, fmt.Sprintf("L%d:%d", l.Level, l.CooldownMs))
				}
				return o
			}
			if !slices.Equal(cd(ws), cd(cs)) {
				out = append(out, fmt.Sprintf("%s: %s cooldowns %v, written against %v", r.Mod, ws.ID, cd(cs), cd(ws)))
			}
			st := func(s skillSnapshot) string {
				parts := make([]string, 0, 2+len(s.Levels))
				parts = append(parts, strings.Join(s.Constant, ","), strings.Join(s.Flags, ","))
				for _, l := range s.Levels {
					parts = append(parts, fmt.Sprintf("L%d req%d %s %s", l.Level, l.Requirement, strings.Join(l.Stats, ","), strings.Join(l.Flags, ",")))
				}
				return strings.Join(parts, "; ")
			}
			if st(ws) != st(cs) {
				out = append(out, fmt.Sprintf("%s: %s stats changed", r.Mod, ws.ID))
			}
		}
	}
	return out
}

var loadLatest = sync.OnceValues(func() (*Tables, error) {
	return Load(context.Background(), raw.LatestVersion, assetcache.AssetLoaderWrapper{Storage: storage.Get()})
})

func readWrittenAgainst(t *testing.T) writtenAgainst {
	t.Helper()
	b, err := os.ReadFile(filepath.FromSlash(writtenAgainstFile))
	if err != nil {
		t.Fatal(err)
	}
	var w writtenAgainst
	if err := json.Unmarshal(b, &w); err != nil {
		t.Fatal(err)
	}
	return w
}

// TestSheetGuard fails when the game data the sheet rests on changes: a new no-stats prefix or
// suffix, or a row whose helper monster, skills, cooldowns or stats differ from what it was
// written against.
func TestSheetGuard(t *testing.T) {
	tb, err := loadLatest()
	if err != nil {
		t.Fatalf("loading %s monster mods: %v", raw.LatestVersion, err)
	}
	if *updateWrittenAgainst {
		b, err := json.MarshalIndent(writtenAgainst{Version: raw.LatestVersion, Rows: snapshotOf(tb, sheet.Rows)}, "", "\t")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.FromSlash(writtenAgainstFile), append(b, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	w := readWrittenAgainst(t)
	if len(w.Rows) != len(sheet.Rows) {
		t.Errorf("%d rows recorded for %d sheet rows", len(w.Rows), len(sheet.Rows))
	}
	for _, p := range guardProblems(tb, sheet.Rows, w.Rows) {
		t.Errorf("%s (sheet written against %s, data %s)", p, w.Version, raw.LatestVersion)
	}
}

// TestSheetGuardCatchesChanges mutates a copy of the tables once per thing the guard watches.
func TestSheetGuardCatchesChanges(t *testing.T) {
	tb, err := loadLatest()
	if err != nil {
		t.Fatal(err)
	}
	against := readWrittenAgainst(t).Rows
	if p := guardProblems(tb, sheet.Rows, against); len(p) != 0 {
		t.Fatalf("REFUSING: the unmutated tables already differ: %v", p)
	}
	const row = "MonsterModConsecratedGround"
	clone := func() *Tables {
		c := *tb
		c.Mods = slices.Clone(tb.Mods)
		c.Helpers = map[string]Helper{}
		for k, h := range tb.Helpers {
			h.Skills = slices.Clone(h.Skills)
			for i := range h.Skills {
				h.Skills[i].Constant = slices.Clone(h.Skills[i].Constant)
				h.Skills[i].Levels = slices.Clone(h.Skills[i].Levels)
			}
			c.Helpers[k] = h
		}
		return &c
	}
	helperOf := func(c *Tables) (string, Helper) {
		m, _ := c.Mod(row)
		return m.HelperMonster, c.Helpers[m.HelperMonster]
	}
	for _, c := range []struct {
		name   string
		mutate func(*Tables)
		want   string
	}{
		{"new no-stats mod", func(c *Tables) {
			c.Mods = append(c.Mods, Mod{ID: "MonsterModSomethingNew", GenerationType: 1})
		}, "new no-stats mod MonsterModSomethingNew"},
		{"helper monster", func(c *Tables) {
			i := c.byID[row]
			c.Mods[i].HelperMonster += "2"
		}, row + ": helper monster"},
		{"skills", func(c *Tables) {
			k, h := helperOf(c)
			h.Skills = append(h.Skills, Skill{ID: "ArchnemesisConsecrateSecond"})
			c.Helpers[k] = h
		}, row + ": skills"},
		{"cooldown", func(c *Tables) {
			_, h := helperOf(c)
			h.Skills[0].Levels[0].CooldownMs = 7000
		}, "ArchnemesisConsecrate cooldowns"},
		{"stats", func(c *Tables) {
			_, h := helperOf(c)
			h.Skills[0].Constant[1].Value = 180
		}, "ArchnemesisConsecrate stats changed"},
		{"buff stats", func(c *Tables) {
			c.Buffs = buffStats{"archnemesis_rampage": {"damage_+%"}}
		}, "MonsterModFrenzied: buff archnemesis_rampage no longer carries damage_taken_+%_final_from_archnemesis_rampage"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := clone()
			c.mutate(m)
			if after := snapshotOf(m, sheet.Rows); c.name != "new no-stats mod" && c.name != "buff stats" && fmt.Sprint(after[row]) == fmt.Sprint(against[row]) {
				t.Fatal("REFUSING: the mutation did not land")
			}
			p := guardProblems(m, sheet.Rows, against)
			if !slices.ContainsFunc(p, func(s string) bool { return strings.Contains(s, c.want) }) {
				t.Errorf("guard says %v, want %q", p, c.want)
			}
			if again := guardProblems(tb, sheet.Rows, against); len(again) != 0 {
				t.Fatalf("the mutation leaked into the shared tables: %v", again)
			}
		})
	}
}
