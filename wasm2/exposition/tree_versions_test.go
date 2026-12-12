package exposition

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"

	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/data/tree2"
	"github.com/Vilsol/go-pob/storage"
)

// treeFixture is testdata/tree_0_4_fixture.json: an older tree made from the From tree by giving nodes new ids and
// removing others, so a spec on it holds a node the newer tree lacks.
type treeFixture struct {
	Version  string         `json:"version"`
	From     string         `json:"from"`
	Renumber map[string]int `json:"renumber"`
	Remove   []int          `json:"remove"`
}

const fixtureTreeVersion = "0_4"

// useFixtureTree lists the fixture tree before the latest one and loads it, as if go-pob-data published it.
func useFixtureTree(t *testing.T) treeFixture {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "tree_0_4_fixture.json"))
	mustOK(t, err)
	var fx treeFixture
	mustOK(t, json.Unmarshal(raw, &fx))
	if fx.Version != fixtureTreeVersion {
		t.Fatalf("fixture version %s", fx.Version)
	}
	if _, err := loadTree(fx.From); err != nil {
		t.Skipf("go-pob-data's PoE2 tree not loadable: %v", err)
	}
	compressed, err := assetcache.AssetLoaderWrapper{Storage: storage.Get()}.Get(tree2.DataURL(fx.From))
	mustOK(t, err)
	if len(compressed) == 0 {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, tree2.DataURL(fx.From), nil)
		mustOK(t, err)
		resp, err := http.DefaultClient.Do(req)
		mustOK(t, err)
		defer resp.Body.Close()
		compressed, err = io.ReadAll(resp.Body)
		mustOK(t, err)
	}
	base, err := io.ReadAll(brotli.NewReader(bytes.NewReader(compressed)))
	mustOK(t, err)
	var doc map[string]any
	mustOK(t, json.Unmarshal(base, &doc))
	nodes := doc["nodes"].(map[string]any)
	removed := map[float64]bool{}
	for _, id := range fx.Remove {
		removed[float64(id)] = true
		delete(nodes, strconv.Itoa(id))
	}
	renumber := map[float64]float64{}
	for from, to := range fx.Renumber {
		id, _ := strconv.Atoi(from)
		renumber[float64(id)] = float64(to)
		n := nodes[from].(map[string]any)
		n["skill"] = float64(to)
		delete(nodes, from)
		nodes[strconv.Itoa(to)] = n
	}
	for _, v := range nodes {
		n, ok := v.(map[string]any)
		if !ok {
			continue
		}
		conns, _ := n["connections"].([]any)
		kept := conns[:0]
		for _, c := range conns {
			conn := c.(map[string]any)
			id := conn["id"].(float64)
			if removed[id] {
				continue
			}
			if to, ok := renumber[id]; ok {
				conn["id"] = to
			}
			kept = append(kept, conn)
		}
		if conns != nil {
			n["connections"] = kept
		}
	}
	for _, g := range doc["groups"].([]any) {
		group, ok := g.(map[string]any)
		if !ok {
			continue
		}
		ids, _ := group["nodes"].([]any)
		kept := ids[:0]
		for _, v := range ids {
			id := v.(float64)
			if removed[id] {
				continue
			}
			if to, ok := renumber[id]; ok {
				id = to
			}
			kept = append(kept, id)
		}
		if ids != nil {
			group["nodes"] = kept
		}
	}
	patched, err := json.Marshal(doc)
	mustOK(t, err)
	tree, err := tree2.Load(fx.Version, patched)
	mustOK(t, err)

	// the fixture draws with its base tree's art, which go-pob-data publishes
	art, _ := treeArtJSON(fx.From)

	list := tree2.TreeVersionList
	tree2.TreeVersionList = append([]string{fx.Version}, list...)
	treeMu.Lock()
	trees[fx.Version] = tree
	treeMu.Unlock()
	treeArtMu.Lock()
	treeArtDoc[fx.Version] = art
	treeArtMu.Unlock()
	t.Cleanup(func() {
		tree2.TreeVersionList = list
		treeMu.Lock()
		delete(trees, fx.Version)
		treeMu.Unlock()
		treeArtMu.Lock()
		delete(treeArtDoc, fx.Version)
		treeArtMu.Unlock()
	})
	return fx
}

// onFixtureTree is the build file with its spec moved onto the fixture tree: the version, and the renumbered nodes'
// new ids.
func onFixtureTree(t *testing.T, xml string, fx treeFixture) string {
	t.Helper()
	out := strings.Replace(xml, `treeVersion="0_5"`, `treeVersion="`+fx.Version+`"`, 1)
	m := specNodes.FindStringSubmatch(out)
	if m == nil || out == xml {
		t.Fatal("the fixture's spec was not rewritten")
	}
	ids := strings.Split(m[1], ",")
	for i, id := range ids {
		if to, ok := fx.Renumber[id]; ok {
			ids[i] = strconv.Itoa(to)
		}
	}
	return strings.Replace(out, `nodes="`+m[1]+`"`, `nodes="`+strings.Join(ids, ",")+`"`, 1)
}

func sameOutput(a, b map[string]float64) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		w, ok := b[k]
		if !ok || (v != w && !(math.IsNaN(v) && math.IsNaN(w))) {
			return false
		}
	}
	return true
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	mustOK(t, err)
	return string(raw)
}

// PassiveSpec.lua:45-47, Main.lua:348-359 (PoB-PoE2): a spec loads on the tree it was saved with, not on the latest
func TestSpecCalculatesOnItsOwnTree(t *testing.T) {
	fx := useFixtureTree(t)
	latest := calculatedFixture(t, "sorceress_items.xml")
	calc, err := ParseBuild(onFixtureTree(t, readFixture(t, "sorceress_items.xml"), fx))
	mustOK(t, err)
	res, err := calc.Calculate()
	mustOK(t, err)
	if v := calc.env.Spec.Tree.TreeVersion; v != fx.Version {
		t.Fatalf("calculated on tree %s, want %s", v, fx.Version)
	}
	if _, ok := calc.env.Spec.AllocNodes[fx.Renumber["4739"]]; !ok {
		t.Fatalf("node %d is not allocated on the fixture tree", fx.Renumber["4739"])
	}
	if !sameOutput(res.Output, latest.env.Player.Output) {
		t.Fatal("the spec on the fixture tree does not calculate as the same spec on the latest tree")
	}
	if v := calc.TreeSpecs().Version; v != fx.Version {
		t.Fatalf("TreeSpecs().Version = %s", v)
	}
	if v, err := calc.TreeConversion(); err != nil || v != (TreeConversionView{}) {
		t.Fatalf("TreeConversion = %+v, %v; want none, the spec opened on its own tree", v, err)
	}
	if labels := calc.TreeSpecs().Labels; !strings.HasPrefix(labels[0], "["+fx.Version+"] ") {
		t.Fatalf("label %q lacks the version", labels[0])
	}
	raw, err := PassiveTreeJSON(fx.Version)
	mustOK(t, err)
	var drawn treeJSON
	mustOK(t, json.Unmarshal([]byte(raw), &drawn))
	if drawn.Version != fx.Version || drawn.ArtBase != "https://data.pob.gg/data/0.4" ||
		!slices.ContainsFunc(drawn.Nodes, func(n treeNodeJSON) bool { return n.ID == fx.Renumber["4739"] }) {
		t.Fatalf("PassiveTreeJSON(%s) is not the fixture tree: version %s, art %s", fx.Version, drawn.Version, drawn.ArtBase)
	}
}

// TreeTab.lua:588-626 (PoB-PoE2): Convert adds the spec rebuilt on the latest tree after it, or replaces it
func TestConvertTreeSpec(t *testing.T) {
	fx := useFixtureTree(t)
	moved := fx.Renumber["4739"]
	open := func() *Calculator {
		calc, err := ParseBuild(onFixtureTree(t, readFixture(t, "sorceress_items.xml"), fx))
		mustOK(t, err)
		_, err = calc.Calculate()
		mustOK(t, err)
		return calc
	}

	calc := open()
	msg, err := calc.ConvertTreeSpec(LatestTreeVersion, false)
	if err != nil || msg != "" {
		t.Fatalf("ConvertTreeSpec = %q, %v", msg, err)
	}
	if n := len(calc.build.Tree.Specs); n != 2 || calc.build.Tree.ActiveSpec != 2 {
		t.Fatalf("%d specs, active %d; want 2, 2", n, calc.build.Tree.ActiveSpec)
	}
	if v := specTreeVersion(&calc.build.Tree.Specs[0]); v != fx.Version {
		t.Fatalf("the old spec moved to %s", v)
	}
	if v := specTreeVersion(&calc.build.Tree.Specs[1]); v != LatestTreeVersion {
		t.Fatalf("the converted spec is on %s", v)
	}
	if specTitle(&calc.build.Tree.Specs[1]) != specTitle(&calc.build.Tree.Specs[0]) {
		t.Fatal("the converted spec lost its title")
	}
	if calc.build.Tree.Specs[1].ClassID == nil || *calc.build.Tree.Specs[1].ClassID != *calc.build.Tree.Specs[0].ClassID {
		t.Fatal("the converted spec changed class")
	}
	_, err = calc.Calculate()
	mustOK(t, err)
	if calc.env.Spec.Tree.TreeVersion != LatestTreeVersion {
		t.Fatalf("the converted spec calculates on %s", calc.env.Spec.Tree.TreeVersion)
	}
	if _, ok := calc.env.Spec.AllocNodes[moved]; ok {
		t.Fatalf("node %d is allocated on %s, which lacks it", moved, LatestTreeVersion)
	}

	calc = open()
	_, err = calc.ConvertTreeSpec(LatestTreeVersion, true)
	mustOK(t, err)
	if n := len(calc.build.Tree.Specs); n != 1 || specTreeVersion(&calc.build.Tree.Specs[0]) != LatestTreeVersion || calc.build.Tree.ActiveSpec != 1 {
		t.Fatalf("Convert with remove left %d specs, the first on %s", n, specTreeVersion(&calc.build.Tree.Specs[0]))
	}

	calc = open()
	mustOK(t, calc.NewTreeSpec("New Tree"))
	if v := specTreeVersion(&calc.build.Tree.Specs[1]); v != LatestTreeVersion {
		t.Fatalf("New made a spec on %s, want %s", v, LatestTreeVersion)
	}
	calc.SetActiveTreeSpec(1)
	_, err = calc.ConvertAllTreeSpecs(LatestTreeVersion)
	mustOK(t, err)
	if n := len(calc.build.Tree.Specs); n != 2 || calc.build.Tree.ActiveSpec != 1 {
		t.Fatalf("Convert all left %d specs, active %d", n, calc.build.Tree.ActiveSpec)
	}
	for i := range calc.build.Tree.Specs {
		if v := specTreeVersion(&calc.build.Tree.Specs[i]); v != LatestTreeVersion {
			t.Fatalf("spec %d is on %s after Convert all", i+1, v)
		}
	}

	if msg, err := open().ConvertTreeSpec("9_9", false); err != nil || msg == "" {
		t.Fatalf("converting to an unlisted version: %q, %v", msg, err)
	}
}

// TreeTab.lua:528-539, 503-515 (PoB-PoE2): every spec saves and loads with its own tree version
func TestTwoTreeVersionsRoundTrip(t *testing.T) {
	fx := useFixtureTree(t)
	calc, err := ParseBuild(onFixtureTree(t, readFixture(t, "sorceress_items.xml"), fx))
	mustOK(t, err)
	_, err = calc.Calculate()
	mustOK(t, err)
	_, err = calc.ConvertTreeSpec(LatestTreeVersion, false)
	mustOK(t, err)
	_, err = calc.Calculate()
	mustOK(t, err)
	xml, err := calc.Serialize()
	mustOK(t, err)

	back, err := ParseBuild(xml)
	mustOK(t, err)
	got := []string{specTreeVersion(&back.build.Tree.Specs[0]), specTreeVersion(&back.build.Tree.Specs[1])}
	if !slices.Equal(got, []string{fx.Version, LatestTreeVersion}) || back.build.Tree.ActiveSpec != 2 {
		t.Fatalf("reloaded versions %v, active %d", got, back.build.Tree.ActiveSpec)
	}
	for idx, want := range map[int]string{1: fx.Version, 2: LatestTreeVersion} {
		back.SetActiveTreeSpec(idx)
		_, err := back.Calculate()
		mustOK(t, err)
		if v := back.env.Spec.Tree.TreeVersion; v != want {
			t.Fatalf("reloaded spec %d calculates on %s, want %s", idx, v, want)
		}
	}
}

func TestTreeVersionList(t *testing.T) {
	if tree2.TreeVersionList[len(tree2.TreeVersionList)-1] != LatestTreeVersion {
		t.Fatalf("latest %s is not the list's last entry", LatestTreeVersion)
	}
	if got := TreeVersionOptions(); len(got) != len(tree2.TreeVersionList) || got[len(got)-1].Value != LatestTreeVersion {
		t.Fatalf("TreeVersionOptions = %+v", got)
	}
	for v, want := range map[string]float64{"0_1": 0.1, "0_5": 0.5, "1_0": 1} {
		if got := tree2.TreeVersionNum(v); got != want {
			t.Fatalf("TreeVersionNum(%s) = %v, want %v", v, got, want)
		}
	}
	if tree2.HostedTreeVersion("0_3") != LatestTreeVersion || tree2.HostedTreeVersion(LatestTreeVersion) != LatestTreeVersion {
		t.Fatal("HostedTreeVersion")
	}
}
