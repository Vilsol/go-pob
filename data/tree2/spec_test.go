package tree2

import (
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func strp(s string) *string { return &s }

// druidSpec is a Druid/Oracle <Spec> on tree 0_5; the expectations below are PoB-PoE2's own
// allocNodes, allocMode and hashOverrides after loading the same element headless.
func druidSpec(nodes string, weaponSets map[int]string, dex, intel string) SpecInput {
	return SpecInput{
		TreeVersion: "0_5", Nodes: strp(nodes), ClassID: strp("11"), AscendClassID: strp("1"),
		ClassInternalID: strp("11"), AscendancyInternalID: strp("Druid1"), SecondaryAscendClassID: strp("nil"),
		MasteryEffects: strp(""), WeaponSets: weaponSets,
		AttributeOverrides: []AttributeOverrideInput{{DexNodes: dex, IntNodes: intel}},
	}
}

// oracleRadiusRows stands in for the calc's mod parse of the one AllocateFromNodeRadius row.
//
//pob2:block:src/Modules/ModParser.lua:5623-5625
func oracleRadiusRows(node *SpecNode) []NodeRadius {
	var out []NodeRadius
	for _, line := range node.Sd {
		if strings.EqualFold(line, "Non-Keystone Passive Skills in Medium Radius of allocated Keystone Passive Skills can be allocated without being connected to your tree") {
			out = append(out, NodeRadius{From: "Keystone", RadiusIndex: 2, To: []string{"Notable", "Normal"}})
		}
	}
	return out
}

var alternateClassStartRE = regexp.MustCompile(`(?i)^can allocate passive skills from the (\w+)'s starting point$`)

// oracleAlternateClassStart stands in for the calc's mod parse of the AlternateClassStart row.
//
//pob2:block:src/Modules/ModParser.lua:2841
func oracleAlternateClassStart(node *SpecNode) []string {
	var out []string
	for _, line := range node.Sd {
		if m := alternateClassStartRE.FindStringSubmatch(line); m != nil {
			out = append(out, strings.ToUpper(m[1][:1])+m[1][1:])
		}
	}
	return out
}

func loadSpec(t *testing.T, in SpecInput) *PassiveSpec {
	t.Helper()
	spec := NewPassiveSpec(dataTree(t))
	spec.AllocateFromNodeRadius = oracleRadiusRows
	spec.AlternateClassStart = oracleAlternateClassStart
	if err := spec.Load(in); err != nil {
		t.Fatal(err)
	}
	return spec
}

func TestSpecPrunesNodesWithNoPathToAStart(t *testing.T) {
	spec := loadSpec(t, druidSpec("722,1143,99999", map[int]string{1: "722"}, "", "722"))
	if got := sortedKeys(spec.AllocNodes); !reflect.DeepEqual(got, []int{42761, 61525}) {
		t.Errorf("allocNodes = %v, PoB [42761 61525]", got)
	}
	if spec.CurClassName != "Druid" || spec.CurAscendClassName != "Oracle" {
		t.Errorf("class = %s/%s, PoB Druid/Oracle", spec.CurClassName, spec.CurAscendClassName)
	}
	if o := spec.HashOverrides[722]; o == nil || o.Dn != "Intelligence" {
		t.Errorf("override 722 = %+v, PoB keeps Intelligence after the prune", o)
	}
	if !reflect.DeepEqual(spec.AllocSubgraphNodes, []int{99999}) {
		t.Errorf("allocSubgraphNodes = %v, want [99999]", spec.AllocSubgraphNodes)
	}
}

func TestSpecWeaponSetNodesPathOnlyThroughTheirOwnSet(t *testing.T) {
	// 1143 (mode 0) reaches the start only through 50084, a weapon set 1 node, so PoB prunes it;
	// 64370 (weapon set 2) paths through 13855 (mode 0).
	spec := loadSpec(t, druidSpec("13855,64370,50084,1143,722,99999", map[int]string{1: "50084", 2: "64370"}, "64370", "722"))
	if got := sortedKeys(spec.AllocNodes); !reflect.DeepEqual(got, []int{13855, 42761, 50084, 61525, 64370}) {
		t.Errorf("allocNodes = %v, PoB [13855 42761 50084 61525 64370]", got)
	}
	modes := map[int]int{}
	for id, n := range spec.AllocNodes {
		if n.AllocMode != 0 {
			modes[id] = n.AllocMode
		}
	}
	if !reflect.DeepEqual(modes, map[int]int{50084: 1, 64370: 2}) {
		t.Errorf("allocModes = %v, PoB map[50084:1 64370:2]", modes)
	}
	if got := spec.AllocNodes[64370].Dn; got != "Dexterity" {
		t.Errorf("64370 = %q, PoB Dexterity", got)
	}
	// A switchable node takes the option named for the class even unallocated.
	if got := spec.Nodes[1143].Dn; got != "Life Regeneration" {
		t.Errorf("1143 for a Druid = %q, want its Druid option Life Regeneration", got)
	}
	used, asc, _, _, ws1, ws2, _ := spec.CountAllocNodes()
	if used != 3 || asc != 0 || ws1 != 1 || ws2 != 1 {
		t.Errorf("CountAllocNodes = used %d asc %d ws1 %d ws2 %d, want 3 0 1 1", used, asc, ws1, ws2)
	}
}

func TestSpecLoadRefusesAMissingClass(t *testing.T) {
	spec := NewPassiveSpec(dataTree(t))
	if err := spec.Load(SpecInput{Nodes: strp("1"), AscendClassID: strp("0")}); err == nil {
		t.Fatal("a <Spec> with no class loaded")
	}
}

func TestResolveGrantedPassiveNodes(t *testing.T) {
	spec := NewPassiveSpec(dataTree(t))
	for name, want := range map[string]int{"  Saqawal's Guidance ": 42070, "giant's blood": 32349} {
		got := spec.ResolveGrantedPassiveNodes(GrantedPassive{Name: name})
		if len(got) != 1 || got[0].ID != want {
			t.Errorf("%q -> %v, want node %d", name, got, want)
		}
	}
	if got := spec.ResolveGrantedPassiveNodes(GrantedPassive{Name: "no such passive"}); len(got) != 0 {
		t.Errorf("unknown name resolved to %v", got)
	}
}

// specDump is spec_ops.lua's two lines: allocated id:allocMode, and hashOverrides id=dn.
func specDump(spec *PassiveSpec) (string, string) {
	alloc := make([]string, 0, len(spec.AllocNodes))
	for _, id := range sortedKeys(spec.AllocNodes) {
		alloc = append(alloc, strconv.Itoa(id)+":"+strconv.Itoa(spec.AllocNodes[id].AllocMode))
	}
	overrides := make([]string, 0, len(spec.HashOverrides))
	for id, node := range spec.HashOverrides {
		overrides = append(overrides, strconv.Itoa(id)+"="+node.Dn)
	}
	sort.Strings(overrides)
	return strings.Join(alloc, ","), strings.Join(overrides, ",")
}

// The expectations are testdata/spec_ops.lua's output from PoB-PoE2 on the same fixture and operation.
func TestSpecAllocationVsPoBOps(t *testing.T) {
	tree := dataTree(t)
	for _, c := range []struct {
		build, op            string
		alloc, overrides     string
		opAlloc, opOverrides string
	}{
		// Path of the Sorceress (12795) lets the Pathfinder path from the Witch's start (PassiveSpec.lua:1632-1640).
		{
			build: "pathfinder_alternate_start.xml", op: "dealloc:12795",
			alloc:   "1583:0,4739:0,9798:0,12183:0,12795:0,16433:0,18845:0,24868:0,33736:0,36676:0,46454:0,50459:0,61991:0",
			opAlloc: "1583:0,9798:0,12183:0,16433:0,24868:0,33736:0,36676:0,46454:0,50459:0,61991:0",
		},
		// A weapon set path cannot run through an unallocated jewel socket (PassiveSpec.lua:990-1002, 1055, 1077-1081).
		{
			build: "from_nothing_leap_attribute.xml", op: "alloc1:1040",
			opAlloc:     "290:1,1040:1,1207:0,1913:0,2864:0,3936:0,4665:0,5710:0,6839:0,8553:1,13397:0,13693:1,16725:0,17468:1,19936:1,22558:1,22616:1,22928:0,23570:0,26725:0,27373:0,28002:1,32194:1,33556:0,34331:1,36709:0,37415:1,37619:1,38323:0,38646:0,39581:0,41031:0,46325:0,47175:0,49938:1,51052:1,51328:1,53405:1,54232:0,54811:0,55473:0,55933:1,57703:0,61534:0,62455:0,63393:0,63579:0",
			opOverrides: "1207=Dexterity,13397=Strength,16725=Strength,17468=Strength,22558=Strength,22616=Strength,22928=Strength,23570=Strength,27373=Strength,28002=Strength,2864=Strength,32194=Strength,41031=Intelligence,49938=Strength,51052=Strength,53405=Strength,54811=Strength,55933=Strength,57703=Strength",
		},
		{
			build: "from_nothing_leap_attribute.xml", op: "alloc1:2211",
			opAlloc:     "1207:0,1913:0,2864:0,3936:0,4665:0,5710:0,6839:0,13397:0,16725:0,22928:0,23570:0,26725:0,27373:0,33556:0,36709:0,38323:0,38646:0,39581:0,41031:0,46325:0,47175:0,54232:0,54811:0,55473:0,57703:0,61534:0,62455:0,63393:0,63579:0",
			opOverrides: "1207=Dexterity,13397=Strength,16725=Strength,22928=Strength,23570=Strength,27373=Strength,2864=Strength,41031=Intelligence,54099=Strength,54811=Strength,57703=Strength,64471=Strength,8493=Strength",
		},
		{
			build: "from_nothing_leap_attribute.xml", op: "alloc0:2211",
			opAlloc:     "1207:0,1913:0,2211:0,2491:0,2864:0,3446:0,3936:0,4665:0,5710:0,6839:0,7473:0,13397:0,16725:0,21387:0,22928:0,23570:0,26725:0,27082:0,27373:0,28175:0,33556:0,36709:0,38323:0,38646:0,39581:0,41031:0,46325:0,47175:0,51561:0,53719:0,54232:0,54811:0,55473:0,57703:0,61534:0,62455:0,62498:0,63114:0,63393:0,63579:0,64471:0",
			opOverrides: "1207=Dexterity,13397=Strength,16725=Strength,21387=Strength,22928=Strength,23570=Strength,27082=Strength,27373=Strength,28175=Strength,2864=Strength,3446=Strength,41031=Intelligence,51561=Strength,53719=Strength,54811=Strength,57703=Strength,62498=Strength,63114=Strength,64471=Strength",
		},
	} {
		spec := specFromBuild("testdata")(t, tree, pathsRow{Build: c.build})
		if c.alloc != "" {
			if alloc, overrides := specDump(spec); alloc != c.alloc || overrides != c.overrides {
				t.Errorf("%s loaded:\n alloc %s\n  PoB %s\n overrides %q, PoB %q", c.build, alloc, c.alloc, overrides, c.overrides)
			}
		}
		op, arg, _ := strings.Cut(c.op, ":")
		id, _ := strconv.Atoi(arg)
		switch op {
		case "dealloc":
			spec.DeallocNode(spec.Nodes[id])
		case "alloc0", "alloc1":
			spec.AllocMode = int(op[len(op)-1] - '0')
			if err := spec.AllocNode(spec.Nodes[id], nil); err != nil {
				t.Fatal(err)
			}
			spec.AllocMode = 0
		}
		if alloc, overrides := specDump(spec); alloc != c.opAlloc || overrides != c.opOverrides {
			t.Errorf("%s %s:\n alloc %s\n  PoB %s\n overrides %q\n      PoB %q", c.build, c.op, alloc, c.opAlloc, overrides, c.opOverrides)
		}
	}
}

// TreeTab:ModifyAttributePopup's Allocate takes the option named by the dropdown and allocates in the click's
// allocMode, restoring the spec's own after.
func TestAllocateAttributeNodeByNameRestoresAllocMode(t *testing.T) {
	spec := loadSpec(t, druidSpec("13855", nil, "", ""))
	wantIndex := 0
	for i, option := range spec.Tree.Nodes[64370].AttributeOptions {
		if option.Dn == "Intelligence" {
			wantIndex = i + 1
		}
	}
	if wantIndex == 0 {
		t.Fatal("64370 has no Intelligence option")
	}
	if got := spec.GetUnlockedAttributeListForNodeID(64370); len(got) != len(spec.Tree.Nodes[64370].AttributeOptions) {
		t.Fatalf("64370's unlocked attributes %v", got)
	}
	if err := spec.AllocateAttributeNode(spec.Nodes[64370], "Intelligence", 2); err != nil {
		t.Fatal(err)
	}
	node := spec.AllocNodes[64370]
	if node == nil || node.Dn != "Intelligence" || node.AllocMode != 2 {
		t.Fatalf("64370 allocated as %+v", node)
	}
	if spec.AllocMode != 0 || spec.AttributeIndex != wantIndex {
		t.Errorf("allocMode %d attributeIndex %d, want 0 and %d", spec.AllocMode, spec.AttributeIndex, wantIndex)
	}
}
