package mcp

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/data/poe2"
	exposition2 "github.com/Vilsol/go-pob/wasm2/exposition"
)

// For every 500th build of the local PoE2 corpus, by file name, every stat get_stats reports equals what the PoE2
// app's calculator gives for the build file directly, before and after an export round trip.
func TestPoE2CorpusStatsMatchCalculator(t *testing.T) {
	dir := filepath.Join("..", "testdata", "corpus-poe2-"+poe2.DataVersion)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Skipf("no local PoE2 corpus: %v", err)
	}
	var files []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".xml") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	var picked []string
	for i := 0; i < len(files); i += 500 {
		picked = append(picked, files[i])
	}
	if len(picked) < 20 {
		t.Skipf("the corpus holds %d builds; the check takes every 500th of at least 10000", len(files))
	}
	keys := slices.Clone(summaryKeys2)
	for _, g := range groupNames {
		for _, k := range statGroups2[g] {
			if !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	s := testServer2(t)
	compared := 0
	for _, name := range picked {
		path, _ := filepath.Abs(filepath.Join(dir, name))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		c, err := exposition2.ParseBuild(string(raw))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out, err := c.Calculate()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		direct := func(k string) (float64, bool) {
			if k == mainDPS {
				return out.Output["CombinedDPS"] + out.Minion["CombinedDPS"], true
			}
			if v, ok := out.Output[k]; ok {
				return v, true
			}
			if m, ok := strings.CutPrefix(k, "Minion"); ok {
				v, ok := out.Minion[m]
				return v, ok
			}
			return 0, false
		}
		h := call(t, s, "import_build", map[string]any{"source": path})["handle"].(string)
		xml := call(t, s, "export_build", map[string]any{"handle": h, "format": "xml"})["xml"].(string)
		again := call(t, s, "import_build", map[string]any{"source": xml})["handle"].(string)
		for _, handle := range []string{h, again} {
			for i := 0; i < len(keys); i += 20 {
				got := stats2(t, s, handle, keys[i:min(i+20, len(keys))]...)
				for _, k := range keys[i:min(i+20, len(keys))] {
					want, ok := direct(k)
					if !ok {
						continue
					}
					compared++
					if got[k] != round(want) {
						t.Errorf("%s (%s) %s: calculator %v, MCP %v", name, handle, k, round(want), got[k])
					}
				}
			}
		}
	}
	if compared == 0 {
		t.Fatal("no stat was compared")
	}
	t.Logf("%d builds, %d stat values compared", len(picked), compared)
}
