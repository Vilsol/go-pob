package tree2

import (
	"slices"
	"strconv"
	"strings"
)

// TreeVersionList is treeVersionList, from the first version go-pob-data publishes a tree for: PoB-PoE2's starts at
// 0_1. Appending a version makes it the latest.
//
//pob2:block:src/GameVersions.lua:9-11
var TreeVersionList = []string{"0_5", "1_0"}

// LatestTreeVersion is latestTreeVersion, the tree new builds and imports use.
//
//pob2:block:src/GameVersions.lua:12-13
var LatestTreeVersion = TreeVersionList[len(TreeVersionList)-1]

// DefaultTreeVersion is defaultTreeVersion, PoB-PoE2's treeVersionList[1]: the version Load gives a <Spec> without a
// treeVersion.
//
//pob2:block:src/GameVersions.lua:14-15
const DefaultTreeVersion = "0_1"

// TreeVersionDisplay is treeVersions[v].display, which GameVersions.lua sets to the version key itself.
//
//pob2:block:src/GameVersions.lua:16-43
func TreeVersionDisplay(v string) string { return v }

// TreeVersionNum is treeVersions[v].num, the key read as major.minor.
//
//pob2:block:src/GameVersions.lua:16-43
func TreeVersionNum(v string) float64 {
	num, _ := strconv.ParseFloat(strings.Replace(v, "_", ".", 1), 64)
	return num
}

// HostedTreeVersion is v when go-pob-data publishes its tree, else LatestTreeVersion: a spec on a tree go-pob cannot
// load opens on the latest one.
func HostedTreeVersion(v string) string {
	if slices.Contains(TreeVersionList, v) {
		return v
	}
	return LatestTreeVersion
}
