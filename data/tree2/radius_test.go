package tree2

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/storage"
)

type pobRadiusTree struct {
	maxJewelRadius float64
	radii          []JewelRadius
	// nodes maps a socket or keystone id to its nodesInRadius, one sorted id list per radius index.
	nodes map[int][][]int
}

// readPoBRadius reads testdata/jewel_radius.txt, which testdata/jewel_radius.lua writes from PoB-PoE2.
func readPoBRadius(t *testing.T) map[string]*pobRadiusTree {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "jewel_radius.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	num := func(s string) float64 {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	out := map[string]*pobRadiusTree{}
	var cur *pobRadiusTree
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<22)
	for sc.Scan() {
		fields := strings.Split(sc.Text(), " ")
		switch fields[0] {
		case "tree":
			cur = &pobRadiusTree{maxJewelRadius: num(fields[2]), nodes: map[int][][]int{}}
			out[fields[1]] = cur
		case "radius":
			cur.radii = append(cur.radii, JewelRadius{Inner: num(fields[2]), Outer: num(fields[3]), InnerSquared: num(fields[4]),
				OuterSquared: num(fields[5]), Increased: fields[6] == "true"})
		case "node":
			id, _ := strconv.Atoi(fields[1])
			var ids []int
			if len(fields) > 3 && fields[3] != "" {
				for _, s := range strings.Split(fields[3], ",") {
					v, _ := strconv.Atoi(s)
					ids = append(ids, v)
				}
			}
			cur.nodes[id] = append(cur.nodes[id], ids)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// treeDataRadiusDivergence lists the (node/radius) lists that differ because go-pob-data's tree differs from
// PoB-PoE2's tree.lua, not because of the radius code. On 1_0, go-pob-data leaves out isOnlyImage node 63710,
// which PoB counts in socket 2491's radius, and keeps one more decimal of group positions (groups 1207 and 1256 at
// y 11423.83 and 10339.26, PoB 11423.8 and 10339.3), which moves node 54675 out of socket 54127's radius 9.
var treeDataRadiusDivergence = map[string][]string{
	"1_0": {"2491/13", "2491/14", "2491/15", "2491/16", "2491/3", "2491/4", "2491/7", "2491/8", "54127/9"},
}

// TestNodesInRadiusVsPoB checks data.jewelRadius, data.maxJewelRadius and every socket's and keystone's
// nodesInRadius against PoB-PoE2's own, on each tree go-pob-data publishes.
func TestNodesInRadiusVsPoB(t *testing.T) {
	want := readPoBRadius(t)
	for _, version := range TreeVersionList {
		t.Run(version, func(t *testing.T) {
			w, ok := want[version]
			if !ok {
				t.Fatalf("testdata/jewel_radius.txt has no tree %s", version)
			}
			tree, err := LoadData(context.Background(), version, assetcache.AssetLoaderWrapper{Storage: storage.Get()})
			if err != nil {
				t.Skipf("go-pob-data's PoE2 tree %s not loadable: %v", version, err)
			}
			if tree.MaxJewelRadius != w.maxJewelRadius {
				t.Errorf("maxJewelRadius = %v, PoB %v", tree.MaxJewelRadius, w.maxJewelRadius)
			}
			if len(tree.JewelRadius) != len(w.radii) {
				t.Fatalf("%d jewel radii, PoB %d", len(tree.JewelRadius), len(w.radii))
			}
			for i, r := range tree.JewelRadius {
				p := w.radii[i]
				if r.Inner != p.Inner || r.Outer != p.Outer || r.InnerSquared != p.InnerSquared || r.OuterSquared != p.OuterSquared || r.Increased != p.Increased {
					t.Errorf("radius %d = %+v, PoB %+v", i+1, r, p)
				}
			}
			var centres int
			var wrong []string
			for id, node := range tree.Nodes {
				pobRadius, isCentre := w.nodes[id]
				if node.NodesInRadius == nil {
					if isCentre {
						t.Errorf("node %d has no nodesInRadius; PoB's has %d lists", id, len(pobRadius))
					}
					continue
				}
				centres++
				if !isCentre {
					t.Errorf("node %d has nodesInRadius; PoB's has none", id)
					continue
				}
				for ri, m := range node.NodesInRadius {
					if ri >= len(pobRadius) || !slices.Equal(sortedKeys(m), pobRadius[ri]) {
						wrong = append(wrong, strconv.Itoa(id)+"/"+strconv.Itoa(ri+1))
					}
				}
			}
			if centres != len(w.nodes) {
				t.Errorf("%d nodes carry nodesInRadius, PoB %d", centres, len(w.nodes))
			}
			slices.Sort(wrong)
			if want := treeDataRadiusDivergence[version]; !slices.Equal(wrong, want) {
				t.Errorf("(node/radius) lists that differ from PoB: %v, known tree data divergence %v", wrong, want)
			}
		})
	}
}

// The cases follow data.nonUniqueTimeLostJewelRadiusUpgrades' only tier, 40%.
func TestResolveTimeLostRadiusIndex(t *testing.T) {
	for _, c := range []struct {
		base int
		pct  float64
		want int
	}{{3, 40, 15}, {3, 39, 3}, {4, 100, 16}, {5, 40, 5}, {2, 0, 2}, {0, 40, 0}} {
		if got := ResolveTimeLostRadiusIndex(c.base, c.pct); got != c.want {
			t.Errorf("ResolveTimeLostRadiusIndex(%d, %v) = %d, PoB %d", c.base, c.pct, got, c.want)
		}
	}
}
