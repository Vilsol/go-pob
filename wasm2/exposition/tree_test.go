package exposition

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/data/tree2"
)

func openFixture(t *testing.T, name string) (*Calculator, *Outputs) {
	t.Helper()
	xml, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	calc, err := ParseBuild(string(xml))
	if err != nil {
		t.Fatal(err)
	}
	out, err := calc.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	return calc, out
}

func click(t *testing.T, calc *Calculator, id int, hotkey int) tree2.ClickResult {
	t.Helper()
	res, err := calc.ClickNode(id, false, hotkey, false, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	return tree2.ClickResult(res)
}

// PoB-PoE2's sidebar for the fixture with node 44871 (+10 to maximum Energy Shield) allocated, from
// oracle/poe2_sidebar.lua: Energy Shield 10, Effective Hit Pool 546 (542 without it).
func TestClickNodeAllocatesAndRecalculates(t *testing.T) {
	calc, before := openFixture(t, "sorceress_spark.xml")
	if before.Output["EnergyShield"] != 0 {
		t.Fatalf("EnergyShield %v before the click", before.Output["EnergyShield"])
	}
	if got := calc.HoverNode(44871, 0); !slices.Equal(got.Path, []int{44871}) {
		t.Fatalf("hover path %v, want [44871]", got.Path)
	}
	if res := click(t, calc, 44871, 0); res != tree2.ClickChanged {
		t.Fatalf("click result %d", res)
	}
	after, err := calc.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	assertClose(t, "sorceress_spark.xml +44871", "EnergyShield", after.Output["EnergyShield"], 10)
	assertClose(t, "sorceress_spark.xml +44871", "TotalEHP", float64(int(after.Output["TotalEHP"]+0.5)), 546)
	xml, err := calc.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(xml, `nodes="44871,54447"`) {
		t.Fatalf("the saved spec does not carry the allocation:\n%s", xml)
	}
	st, err := calc.TreeState()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(st.Alloc, []int{44871, 54447}) || st.Used != 1 {
		t.Fatalf("tree state alloc %v used %d", st.Alloc, st.Used)
	}

	if dep := calc.HoverNode(44871, 0).Depends; !slices.Equal(dep, []int{44871}) {
		t.Fatalf("depends %v, want [44871]", dep)
	}
	if res := click(t, calc, 44871, 0); res != tree2.ClickChanged {
		t.Fatalf("second click result %d", res)
	}
	again, err := calc.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	assertClose(t, "sorceress_spark.xml", "EnergyShield", again.Output["EnergyShield"], 0)
}

// An attribute node asks for its attribute (TreeTab:ModifyAttributePopup); the choice is saved as an override.
func TestClickAttributeNodeAsksThenAllocates(t *testing.T) {
	calc, _ := openFixture(t, "sorceress_spark.xml")
	if res := click(t, calc, 56216, 0); res != tree2.ClickChooseAttribute {
		t.Fatalf("click result %d, want ClickChooseAttribute", res)
	}
	if err := calc.AllocateAttributeNode(56216, 3, 0); err != nil {
		t.Fatal(err)
	}
	xml, err := calc.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(xml, `nodes="44871,54447,56216"`) || !strings.Contains(xml, `intNodes="56216"`) {
		t.Fatalf("the saved spec lacks the attribute allocation:\n%s", xml)
	}
	if _, err := calc.Calculate(); err != nil {
		t.Fatal(err)
	}
	st, _ := calc.TreeState()
	if i := slices.IndexFunc(st.Text, func(n TreeNodeText) bool { return n.ID == 56216 }); i < 0 || st.Text[i].Name != "Intelligence" {
		t.Fatalf("node 56216 text %+v", st.Text)
	}
}

// A node of another ascendancy of the same class switches to it (PassiveTreeView.lua:461-475).
func TestClickOtherAscendancySwitches(t *testing.T) {
	calc, _ := openFixture(t, "sorceress_spark.xml")
	if res := click(t, calc, 64789, 0); res != tree2.ClickChanged {
		t.Fatalf("click result %d", res)
	}
	out, err := calc.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	if out.AscendClassName != "Stormweaver" {
		t.Fatalf("ascendancy %q, want Stormweaver", out.AscendClassName)
	}
	st, _ := calc.TreeState()
	if !slices.Contains(st.Alloc, 64789) || st.AscUsed != 1 {
		t.Fatalf("alloc %v ascUsed %d", st.Alloc, st.AscUsed)
	}
}

func TestPassiveTreeJSON(t *testing.T) {
	raw, err := PassiveTreeJSON(LatestTreeVersion)
	if err != nil {
		t.Fatal(err)
	}
	var tj treeJSON
	if err := json.Unmarshal([]byte(raw), &tj); err != nil {
		t.Fatal(err)
	}
	if len(tj.OrbitRadii) != 10 || len(tj.Nodes) < 4000 || len(tj.Groups) < 1000 {
		t.Fatalf("%d orbit radii, %d nodes, %d groups", len(tj.OrbitRadii), len(tj.Nodes), len(tj.Groups))
	}
	i := slices.IndexFunc(tj.Nodes, func(n treeNodeJSON) bool { return n.ID == 44871 })
	if i < 0 || tj.Nodes[i].Name != "Energy Shield" || tj.Nodes[i].Type != "Normal" {
		t.Fatalf("node 44871 %+v", tj.Nodes[i])
	}
}

// PoB-PoE2's TreeData/0_5/tree.lua: node 10636's icon, connection art and unlock constraint, node 10100's attribute
// options, and the nodeOverlay entry for Normal nodes
func TestPassiveTreeJSONCarriesTheArtNames(t *testing.T) {
	raw, err := PassiveTreeJSON(LatestTreeVersion)
	if err != nil {
		t.Fatal(err)
	}
	var tj treeJSON
	if err := json.Unmarshal([]byte(raw), &tj); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(tj.Nodes, func(n treeNodeJSON) bool { return n.ID == 10636 })
	if i < 0 || !slices.Equal(tj.Nodes[i].UnlockConstraint, []int{5571}) {
		t.Fatalf("node 10636 unlock constraint %+v", tj.Nodes[i].UnlockConstraint)
	}
	var art struct {
		Sprites     map[string]map[string]json.RawMessage `json:"sprites"`
		NodeOverlay map[string]map[string]string          `json:"nodeOverlay"`
		Nodes       map[string]treeArtNode                `json:"nodes"`
	}
	if err := json.Unmarshal(tj.Art, &art); err != nil {
		t.Fatal(err)
	}
	if n := art.Nodes["10636"]; n.Icon != "Art/2DArt/SkillIcons/passives/dmgreduction.dds" || n.ConnectionArt != "CharacterPlanned" {
		t.Fatalf("node 10636 art %+v", n)
	}
	want := []treeArtOption{
		{Name: "Strength", Icon: "Art/2DArt/SkillIcons/passives/plusstrength.dds"},
		{Name: "Dexterity", Icon: "Art/2DArt/SkillIcons/passives/plusdexterity.dds"},
		{Name: "Intelligence", Icon: "Art/2DArt/SkillIcons/passives/plusintelligence.dds"},
	}
	if got := art.Nodes["10100"].Options; !slices.Equal(got, want) {
		t.Fatalf("node 10100 options %+v", got)
	}
	if got := art.NodeOverlay["Normal"]; got["alloc"] != "PSSkillFrameActive" || got["unalloc"] != "PSSkillFrame" {
		t.Fatalf("Normal overlay %v", got)
	}
	if _, ok := art.Sprites["frame"]; !ok {
		t.Fatalf("no frame sheet among %d sprite groups", len(art.Sprites))
	}
}

// PoB-PoE2's TreeData/1_0/tree.lua classes, by integerId
func TestTreeClassesAreTheTreesClasses(t *testing.T) {
	got, err := TreeClasses(LatestTreeVersion)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Witch", "Ranger", "Duelist", "Shadow", "Warrior", "Sorceress", "Huntress", "Mercenary", "Monk", "Druid"}
	if !slices.Equal(got, want) {
		t.Errorf("classes %v, want %v", got, want)
	}
}

// savedSpec is the active <Spec>'s nodes and weapon sets as the build would save them.
func savedSpec(calc *Calculator) string {
	s := calc.build.Tree.Specs[calc.build.Tree.ActiveSpec-1]
	out := "nodes=" + *s.Nodes
	if s.WeaponSet1 != nil {
		out += " WeaponSet1=" + s.WeaponSet1.Nodes
	}
	if s.WeaponSet2 != nil {
		out += " WeaponSet2=" + s.WeaponSet2.Nodes
	}
	return out
}

// PoB-PoE2 on sorceress_spark.xml: AllocNode under spec.allocMode 1, 2 and 0, each followed by AddUndoState,
// then Undo, Undo, Redo and three more Undos, with PassiveSpec:Save and the calculated Energy Shield after
// each step (PoB-PoE2's Lua under the deterministic LuaJIT).
func TestWeaponSetAllocationUndoRedo(t *testing.T) {
	calc, _ := openFixture(t, "sorceress_spark.xml")
	step := func(name string, want string, es float64) {
		t.Helper()
		if got := savedSpec(calc); got != want {
			t.Fatalf("%s: saved %q, PoB %q", name, got, want)
		}
		out, err := calc.Calculate()
		if err != nil {
			t.Fatal(err)
		}
		assertClose(t, name, "EnergyShield", out.Output["EnergyShield"], es)
	}
	alloc := func(id, allocMode int) {
		t.Helper()
		if res, err := calc.ClickNode(id, false, 0, false, allocMode, nil); err != nil || tree2.ClickResult(res) != tree2.ClickChanged {
			t.Fatalf("click %d: %d %v", id, res, err)
		}
	}
	undo := func(f func() (bool, error)) {
		t.Helper()
		if ok, err := f(); err != nil || !ok {
			t.Fatalf("undo/redo: %v %v", ok, err)
		}
	}
	if got := calc.HoverNode(18845, 2).Path; !slices.Equal(got, []int{18845, 4739}) {
		t.Fatalf("hover path %v, PoB [18845 4739]", got)
	}
	alloc(44871, 1)
	step("ws1 +44871", "nodes=44871,54447 WeaponSet1=44871", 10)
	alloc(18845, 2)
	step("ws2 +18845", "nodes=4739,18845,44871,54447 WeaponSet1=44871 WeaponSet2=4739,18845", 10)
	alloc(6686, 0)
	step("ws0 +6686", "nodes=4739,6686,18845,44871,54447,55807 WeaponSet1=44871", 10)
	undo(calc.Undo)
	step("undo1", "nodes=4739,18845,44871,54447 WeaponSet1=44871 WeaponSet2=4739,18845", 10)
	undo(calc.Undo)
	step("undo2", "nodes=44871,54447 WeaponSet1=44871", 10)
	undo(calc.Redo)
	step("redo1", "nodes=4739,18845,44871,54447 WeaponSet1=44871 WeaponSet2=4739,18845", 10)
	undo(calc.Undo)
	undo(calc.Undo)
	if ok, _ := calc.Undo(); ok {
		t.Fatal("an undo past the loaded state restored something")
	}
	step("undo x3", "nodes=54447", 0)
}

// A hand-made save in PassiveSpec:Save's format, with nodes on both weapon sets; PoB-PoE2 loads it with
// allocMode 2, 2, 1, 0 on 4739, 18845, 44871, 54447, counts 3 used (1 on set 1, 2 on set 2), Energy Shield 10,
// and saves it back unchanged.
func TestWeaponSetSaveRoundTrip(t *testing.T) {
	calc, out := openFixture(t, "sorceress_spark_weapon_sets.xml")
	assertClose(t, "sorceress_spark_weapon_sets.xml", "EnergyShield", out.Output["EnergyShield"], 10)
	st, err := calc.TreeState()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(st.AllocMode, []int{4739, 2, 18845, 2, 44871, 1}) || st.Used != 3 {
		t.Fatalf("alloc modes %v used %d", st.AllocMode, st.Used)
	}
	if _, w1, w2 := countSets(calc); w1 != 1 || w2 != 2 {
		t.Fatalf("weapon set counts %d %d", w1, w2)
	}
	calc.saveSpec(calc.env.Spec)
	if got := savedSpec(calc); got != "nodes=4739,18845,44871,54447 WeaponSet1=44871 WeaponSet2=4739,18845" {
		t.Fatalf("saved %q", got)
	}
	xml, err := calc.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(xml, `<WeaponSet1 nodes="44871"`) || !strings.Contains(xml, `<WeaponSet2 nodes="4739,18845"`) {
		t.Fatalf("the serialized spec lacks the weapon sets:\n%s", xml)
	}
}

func countSets(calc *Calculator) (int, int, int) {
	used, _, _, _, w1, w2, _ := calc.env.Spec.CountAllocNodes()
	return used, w1, w2
}

// PoB-PoE2's radius_jewel.xml: socket 26725 holds a Large (radius index 3) jewel, socket 62152 a jewel with
// no radius; node ids in radius 3 of socket 26725 from its nodesInRadius on tree 1_0.
func TestJewelRadiusData(t *testing.T) {
	xml, err := os.ReadFile(filepath.Join("..", "..", "calculator2", "testdata", "radius_jewel.xml"))
	if err != nil {
		t.Fatal(err)
	}
	calc, err := ParseBuild(string(xml))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := calc.Calculate(); err != nil {
		t.Fatal(err)
	}
	st, err := calc.TreeState()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(st.JewelRadiusIndex, []int{26725, 3}) {
		t.Fatalf("jewel radius index %v, PoB [26725 3]", st.JewelRadiusIndex)
	}
	// the fixture's <Socket> items 8 and 16
	jewels := map[int]TreeJewel{}
	for _, j := range st.Jewels {
		jewels[j.Socket] = j
	}
	if jewels[26725] != (TreeJewel{Socket: 26725, Title: "Sol Spark", BaseName: "Time-Lost Ruby"}) || jewels[62152].BaseName != "Sapphire" {
		t.Fatalf("jewels %+v", st.Jewels)
	}
	raw, err := PassiveTreeJSON(LatestTreeVersion)
	if err != nil {
		t.Fatal(err)
	}
	var tj treeJSON
	if err := json.Unmarshal([]byte(raw), &tj); err != nil {
		t.Fatal(err)
	}
	// Data.lua:681-700 times PassiveTreeJewelDistanceMultiplier (Misc.lua:38)
	if len(tj.JewelRadius) != 16 || tj.JewelRadius[0] != (jewelRadiusJSON{Inner: 0, Outer: 840, Col: "#bb6600"}) ||
		tj.JewelRadius[4] != (jewelRadiusJSON{Inner: 546, Outer: 798, Col: "#d35400"}) {
		t.Fatalf("jewel radii %+v", tj.JewelRadius)
	}
	i := slices.IndexFunc(tj.Nodes, func(n treeNodeJSON) bool { return n.ID == 26725 })
	want := []int{526, 2645, 4331, 6153, 8987, 12276, 13937, 13980, 14511, 14693, 14832, 17112, 17791, 18684, 30780, 33590, 43235, 52659, 52829,
		54999, 59777, 64900}
	if i < 0 || len(tj.Nodes[i].NodesInRadius) != 16 || !slices.Equal(tj.Nodes[i].NodesInRadius[2], want) {
		t.Fatalf("socket 26725 nodes in radius 3: %v", tj.Nodes[i].NodesInRadius)
	}
	if j := slices.IndexFunc(tj.Nodes, func(n treeNodeJSON) bool { return n.Type == "Keystone" }); tj.Nodes[j].NodesInRadius != nil {
		t.Fatal("a keystone carries nodesInRadius")
	}
}

// PassiveSpec.lua:1597-1604 and 1642-1654 (PoB-PoE2): a non-unique Time-Lost jewel's radius is the upgraded one
// once Baryanic Leylines (node 36891, "Non-Unique Time-Lost Jewels have 40% increased radius") is allocated;
// Data.lua:707-709 maps Large (3) to Increased Large (15), whose ring is 1820 times PassiveTreeJewelDistanceMultiplier
// (Data.lua:698, Misc.lua:38).
func TestJewelRadiusIndexIsTheUpgradedRadius(t *testing.T) {
	xml, err := os.ReadFile(filepath.Join("testdata", "sorceress_spark.xml"))
	mustOK(t, err)
	s := strings.Replace(string(xml), `ascendClassId="0" classId="7"`, `ascendClassId="3" classId="7"`, 1)
	s = strings.Replace(s, `		<ItemSet id="1"`, `		<Item id="2">
			Rarity: RARE
Sol Spark
Time-Lost Ruby
Item Level: 80
LevelReq: 0
Radius: Large
Implicits: 0
Small Passive Skills in Radius also grant +7 to Strength
		</Item>
		<ItemSet id="1"`, 1)
	s = strings.Replace(s, `treeVersion="0_5">`, `treeVersion="0_5"><Sockets><Socket itemId="2" nodeId="61419"/></Sockets>`, 1)
	calc, err := ParseBuild(s)
	mustOK(t, err)
	recalc(t, calc)
	click(t, calc, 61419, 0)
	recalc(t, calc)
	st, err := calc.TreeState()
	mustOK(t, err)
	if !slices.Equal(st.JewelRadiusIndex, []int{61419, 3}) {
		t.Fatalf("without Baryanic Leylines: jewel radius index %v, PoB [61419 3]", st.JewelRadiusIndex)
	}
	click(t, calc, 36891, 0)
	recalc(t, calc)
	if !calc.env.Spec.Nodes[36891].Alloc {
		t.Fatal("Baryanic Leylines is not allocated")
	}
	st, err = calc.TreeState()
	mustOK(t, err)
	if !slices.Equal(st.JewelRadiusIndex, []int{61419, 15}) {
		t.Fatalf("with Baryanic Leylines: jewel radius index %v, PoB [61419 15]", st.JewelRadiusIndex)
	}
	raw, err := PassiveTreeJSON("0_5")
	mustOK(t, err)
	var tj treeJSON
	mustOK(t, json.Unmarshal([]byte(raw), &tj))
	r := tj.JewelRadius[15-1]
	if !r.Increased || r.Inner != 0 || math.Abs(r.Outer-1820*0.84) > 1e-9 || r.Col != "#2222cc" {
		t.Fatalf("radius 15 %+v, PoB Increased Large: outer %v", r, 1820*0.84)
	}
	if tj.JewelRadius[3-1].Increased {
		t.Fatal("radius 3 is marked increased")
	}
}

// TreeTab.lua:149-156: Reset leaves the class and ascendancy starts (PassiveSpec.lua:884-892), drops attribute
// choices, and is an undo state of its own.
func TestResetTree(t *testing.T) {
	calc, _ := openFixture(t, "sorceress_spark.xml")
	click(t, calc, 56216, 0)
	if err := calc.AllocateAttributeNode(56216, 3, 0); err != nil {
		t.Fatal(err)
	}
	click(t, calc, 64789, 0)
	if _, err := calc.Calculate(); err != nil {
		t.Fatal(err)
	}
	if err := calc.ResetTree(); err != nil {
		t.Fatal(err)
	}
	out, err := calc.Calculate()
	if err != nil {
		t.Fatal(err)
	}
	st, _ := calc.TreeState()
	if !slices.Equal(st.Alloc, []int{40721, 54447}) || st.Used != 0 || st.AscUsed != 0 || out.Output["EnergyShield"] != 0 {
		t.Fatalf("after reset: alloc %v used %d asc %d ES %v", st.Alloc, st.Used, st.AscUsed, out.Output["EnergyShield"])
	}
	if i := slices.IndexFunc(st.Text, func(n TreeNodeText) bool { return n.ID == 56216 }); i >= 0 {
		t.Fatalf("node 56216 kept its attribute: %+v", st.Text[i])
	}
	xml, _ := calc.Serialize()
	if !strings.Contains(xml, `nodes="40721,54447"`) || strings.Contains(xml, `intNodes="56216"`) {
		t.Fatalf("the saved spec still carries the allocation:\n%s", xml)
	}
	if ok, err := calc.Undo(); err != nil || !ok {
		t.Fatalf("undo %v %v", ok, err)
	}
	if !strings.Contains(savedSpec(calc), "64789") {
		t.Fatalf("undo did not restore the tree: %s", savedSpec(calc))
	}
}

// PassiveTreeView.lua:503-529 (PoB-PoE2): with a point spent off the Warrior's start, a click on Titan's start asks
// first; Connect Path then paths the tree to the Warrior, keeps the spent point and allocates the clicked node.
func TestClickNodeConnectPathConnectsTheTreeToTheClickedClass(t *testing.T) {
	calc, _ := openFixture(t, "sorceress_spark.xml")
	if res := click(t, calc, 44871, 0); res != tree2.ClickChanged {
		t.Fatalf("click 44871: %d", res)
	}
	if res := click(t, calc, 32534, 0); res != tree2.ClickConfirmClassChange {
		t.Fatalf("click on Titan's start: %d, want the Class Change popup", res)
	}
	res, err := calc.ClickNodeConnectPath(32534, 0, 0)
	if err != nil || tree2.ClickResult(res) != tree2.ClickChanged {
		t.Fatalf("Connect Path: %d %v", res, err)
	}
	spec, _ := calc.spec()
	if spec.CurClass.Name != "Warrior" || !spec.Nodes[32534].Alloc || !spec.Nodes[44871].Alloc {
		t.Fatalf("class %s, Titan start %v, 44871 %v", spec.CurClass.Name, spec.Nodes[32534].Alloc, spec.Nodes[44871].Alloc)
	}
	if !spec.IsClassConnected(spec.CurClassID) {
		t.Fatal("the tree is not connected to the Warrior start")
	}
}

// PassiveTreeView.lua:2086-2093 (PoB-PoE2): the tree state carries the note a node's tooltip shows
func TestTreeStateCarriesNodeNotes(t *testing.T) {
	calc, _ := openFixture(t, "sorceress_spark.xml")
	calc.SetTreeNodeNote(44871, "take this first")
	st, err := calc.TreeState()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(st.Notes, []TreeNote{{ID: 44871, Text: "take this first"}}) {
		t.Fatalf("notes %+v", st.Notes)
	}
}

// PassiveTreeView.lua:513-530 (PoB-PoE2): Continue on the Class Change popup changes the class and allocates the
// clicked node, and the click ends there: a held attribute key does not set the spec's attribute (378-389, 543-545)
func TestConfirmedClassChangeEndsTheClick(t *testing.T) {
	calc, _ := openFixture(t, "sorceress_spark.xml")
	if res := click(t, calc, 44871, 0); res != tree2.ClickChanged {
		t.Fatalf("click 44871: %d", res)
	}
	spec, _ := calc.spec()
	before := spec.AttributeIndex
	hotkey := 1
	if before == 1 {
		hotkey = 2
	}
	res, err := calc.ClickNode(32534, false, hotkey, true, 0, nil)
	if err != nil || tree2.ClickResult(res) != tree2.ClickChanged {
		t.Fatalf("confirmed click: %d %v", res, err)
	}
	spec, _ = calc.spec()
	if spec.CurClass.Name != "Warrior" || !spec.Nodes[32534].Alloc {
		t.Fatalf("class %s, Titan start %v", spec.CurClass.Name, spec.Nodes[32534].Alloc)
	}
	if spec.AttributeIndex != before {
		t.Fatalf("attribute index %d, want %d: the click went on past the popup", spec.AttributeIndex, before)
	}
}

// PassiveTreeView.lua:546, 590 (PoB-PoE2): a click on the end of the Shift-traced path allocates the traced path, not
// the node's shortest one; a click on any other node ignores the trace
func TestClickAllocatesTheTracedPath(t *testing.T) {
	calc, _ := openFixture(t, "sorceress_spark.xml")
	spec, _ := calc.spec()
	var trace []int
	var target, detour int
	for _, n := range sortedSpecNodes(spec) {
		if n.Alloc || !n.HasPath || len(n.Path) < 2 || n.AscendancyName != "" || n.IsAttribute {
			continue
		}
		for _, m := range n.Linked {
			if m.Alloc || !m.HasPath || m.IsAttribute || m.AscendancyName != "" || slices.Contains(n.Path, m) || slices.Contains(m.Path, n) {
				continue
			}
			for i := len(m.Path) - 1; i >= 0; i-- {
				trace = append(trace, m.Path[i].ID)
			}
			trace = append(trace, n.ID)
			target, detour = n.ID, m.ID
			break
		}
		if target != 0 {
			break
		}
	}
	if target == 0 {
		t.Fatal("no node with a detour on the fixture's tree")
	}
	if res, err := calc.ClickNode(detour, false, 0, false, 0, trace); err != nil || tree2.ClickResult(res) != tree2.ClickChanged {
		t.Fatalf("click off the trace's end: %d %v", res, err)
	}
	spec, _ = calc.spec()
	if spec.Nodes[target].Alloc {
		t.Fatal("a click on another node allocated the trace")
	}
	if ok, err := calc.Undo(); err != nil || !ok {
		t.Fatalf("undo %v %v", ok, err)
	}
	if res, err := calc.ClickNode(target, false, 0, false, 0, trace); err != nil || tree2.ClickResult(res) != tree2.ClickChanged {
		t.Fatalf("click on the trace's end: %d %v", res, err)
	}
	spec, _ = calc.spec()
	for _, id := range trace {
		if !spec.Nodes[id].Alloc {
			t.Fatalf("traced node %d is not allocated (trace %v)", id, trace)
		}
	}
}

func sortedSpecNodes(spec *tree2.PassiveSpec) []*tree2.SpecNode {
	ids := make([]int, 0, len(spec.Nodes))
	for id := range spec.Nodes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := make([]*tree2.SpecNode, len(ids))
	for i, id := range ids {
		out[i] = spec.Nodes[id]
	}
	return out
}
