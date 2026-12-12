package exposition

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/Vilsol/go-pob/calculator2"
	"github.com/Vilsol/go-pob/data/tree2"
	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/moddb"
	"github.com/Vilsol/go-pob/pob2"
)

type treeNodeJSON struct {
	ID                int                `json:"id"`
	X                 float64            `json:"x"`
	Y                 float64            `json:"y"`
	Angle             float64            `json:"angle"`
	Group             int                `json:"group"`
	Orbit             int                `json:"orbit"`
	Type              string             `json:"type"`
	Name              string             `json:"name"`
	Stats             []string           `json:"stats"`
	Ascendancy        string             `json:"ascendancy,omitempty"`
	IsAttribute       bool               `json:"isAttribute,omitempty"`
	IsAscendancyStart bool               `json:"isAscendancyStart,omitempty"`
	ContainJewel      bool               `json:"containJewelSocket,omitempty"`
	ClassesStart      []string           `json:"classesStart,omitempty"`
	Connections       []tree2.Connection `json:"connections"`
	// NodesInRadius is a radius socket's node ids in each jewel radius, by radius index - 1.
	NodesInRadius [][]int `json:"nodesInRadius,omitempty"`
	// UnlockConstraint is the nodes that must all be allocated before the view shows this one.
	UnlockConstraint []int `json:"unlockConstraint,omitempty"`
}

type jewelRadiusJSON struct {
	Inner     float64 `json:"inner"`
	Outer     float64 `json:"outer"`
	Col       string  `json:"col"`
	Increased bool    `json:"increased,omitempty"`
}

type treeGroupJSON struct {
	ID int     `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
}

type treeJSON struct {
	Version    string          `json:"version"`
	ArtBase    string          `json:"artBase"`
	Nodes      []treeNodeJSON  `json:"nodes"`
	Groups     []treeGroupJSON `json:"groups"`
	OrbitRadii []float64       `json:"orbitRadii"`
	MinX       float64         `json:"minX"`
	MinY       float64         `json:"minY"`
	MaxX       float64         `json:"maxX"`
	MaxY       float64         `json:"maxY"`
	// JewelRadius is data.jewelRadius with PassiveTreeJewelDistanceMultiplier applied, as
	// PassiveTreeView.lua:1321-1323 draws it; Col is "#rrggbb".
	JewelRadius []jewelRadiusJSON `json:"jewelRadius"`
	// Art is the art the view draws by name; absent when the tree's data could not be read for it.
	Art json.RawMessage `json:"art,omitempty"`
}

// TreeClasses is the tree's class names in class id order (PassiveTree.lua:104 keys them by integerId).
func TreeClasses(treeVersion string) ([]string, error) {
	t, err := loadTree(treeVersion)
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(t.Classes))
	for id := range t.Classes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = t.Classes[id].Name
	}
	return out, nil
}

// PassiveTreeJSON is the tree the view draws, as one JSON document: the nodes a spec holds (PassiveSpec:Init's
// filter) with their positions, names, stat lines and connections, the group centres and the orbit radii, of
// treeVersion's tree; ArtBase is where its art loads from.
func PassiveTreeJSON(treeVersion string) (string, error) {
	t, err := loadTree(treeVersion)
	if err != nil {
		return "", err
	}
	spec := tree2.NewPassiveSpec(t)
	out := treeJSON{Version: treeVersion, ArtBase: tree2.DataRoot(treeVersion), OrbitRadii: t.OrbitRadii, MinX: t.MinX, MinY: t.MinY, MaxX: t.MaxX, MaxY: t.MaxY}
	for _, r := range t.JewelRadius {
		out.JewelRadius = append(out.JewelRadius, jewelRadiusJSON{
			Inner: r.Inner * tree2.PassiveTreeJewelDistanceMultiplier, Outer: r.Outer * tree2.PassiveTreeJewelDistanceMultiplier,
			Col: "#" + strings.ToLower(strings.TrimPrefix(r.Col, "^x")), Increased: r.Increased,
		})
	}
	ids := make([]int, 0, len(spec.Nodes))
	for id := range spec.Nodes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	groups := map[int]bool{}
	for _, id := range ids {
		n := spec.Nodes[id].Node
		node := treeNodeJSON{
			ID: n.ID, X: n.X, Y: n.Y, Angle: n.Angle, Group: n.GroupID, Orbit: n.Orbit, Type: n.Type, Name: n.Dn, Stats: n.Sd,
			Ascendancy: n.AscendancyName, IsAttribute: n.IsAttribute, IsAscendancyStart: n.IsAscendancyStart, ContainJewel: n.ContainJewelSocket,
			ClassesStart: n.ClassesStart, Connections: n.Connections,
		}
		if n.UnlockConstraint != nil {
			node.UnlockConstraint = n.UnlockConstraint.Nodes
		}
		if n.Type == "Socket" && n.NodesInRadius != nil {
			node.NodesInRadius = make([][]int, len(n.NodesInRadius))
			for i, in := range n.NodesInRadius {
				node.NodesInRadius[i] = make([]int, 0, len(in))
				for nodeID := range in {
					node.NodesInRadius[i] = append(node.NodesInRadius[i], nodeID)
				}
				slices.Sort(node.NodesInRadius[i])
			}
		}
		out.Nodes = append(out.Nodes, node)
		if !groups[n.GroupID] {
			groups[n.GroupID] = true
			out.Groups = append(out.Groups, treeGroupJSON{ID: n.GroupID, X: n.Group.X, Y: n.Group.Y})
		}
	}
	if art, err := treeArtJSON(treeVersion); err == nil {
		out.Art = art
	} else {
		slog.Warn("the passive tree's art is unavailable", slog.Any("error", err))
	}
	b, err := json.Marshal(out)
	return string(b), err
}

// TreeNodeText is a spec node's name and stat lines where they differ from the tree's (a switched,
// attribute or conquered node).
type TreeNodeText struct {
	ID    int
	Name  string
	Stats []string
}

// TreeState is the spec as the view reads it after the last calculation.
type TreeState struct {
	Alloc []int
	// AllocMode lists the allocated nodes on a weapon set, as id, set pairs.
	AllocMode []int
	Text      []TreeNodeText
	ClassName string
	// AscendClassBaseName is spec.curAscendClassBaseName, which the view greys other ascendancies against.
	AscendClassBaseName string
	Used                int
	AscUsed             int
	AttributeIndex      int
	// JewelRadiusIndex lists the sockets whose jewel has a radius, as socket id, spec:GetJewelRadiusIndex pairs.
	JewelRadiusIndex []int
	// Jewels is the jewel in each socket that holds one, for the socket's jewel art.
	Jewels []TreeJewel
	// Notes is the spec's author note on each node that has one.
	Notes         []TreeNote
	LevelAutoMode bool
	Progress      calculator2.PlayerProgress
}

func (c *Calculator) spec() (*tree2.PassiveSpec, error) {
	if c.env == nil || c.env.Spec == nil {
		return nil, notCalculatedError{}
	}
	return c.env.Spec, nil
}

func (c *Calculator) TreeState() (*TreeState, error) {
	spec, err := c.spec()
	if err != nil {
		return nil, err
	}
	used, ascUsed, _, _, _, _, _ := spec.CountAllocNodes()
	st := &TreeState{
		ClassName: spec.CurClassName, AscendClassBaseName: spec.CurAscendClassBaseName,
		Used: used, AscUsed: ascUsed, AttributeIndex: spec.AttributeIndex,
		LevelAutoMode: c.build.Build.CharacterLevelAutoMode, Progress: calculator2.EstimatePlayerProgress(spec, c.env.Player.Output, weaponSetCount(c.items, c.env)),
	}
	ids := make([]int, 0, len(spec.Nodes))
	for id := range spec.Nodes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		n := spec.Nodes[id]
		if n.Alloc {
			st.Alloc = append(st.Alloc, id)
			if n.AllocMode != 0 {
				st.AllocMode = append(st.AllocMode, id, n.AllocMode)
			}
		}
		if n.Dn != n.Node.Dn || !slices.Equal(n.Sd, n.Node.Sd) {
			st.Text = append(st.Text, TreeNodeText{ID: id, Name: n.Dn, Stats: n.Sd})
		}
	}
	//pob2:block:src/Classes/PassiveTreeView.lua:1321
	//pob2:block:src/Classes/PassiveTreeView.lua:1350
	if spec.Items != nil {
		sockets := make([]int, 0, len(spec.Jewels))
		for id := range spec.Jewels {
			sockets = append(sockets, id)
		}
		slices.Sort(sockets)
		for _, id := range sockets {
			if item := spec.Items(spec.Jewels[id]); item != nil && item.JewelRadiusIndex != 0 {
				st.JewelRadiusIndex = append(st.JewelRadiusIndex, id, c.jewelRadiusIndex(spec, spec.Jewels[id], item.JewelRadiusIndex))
			}
		}
		//pob2:block:src/Classes/PassiveTreeView.lua:983-991
		if c.items != nil {
			for _, id := range sockets {
				if item := c.items.Items[spec.Jewels[id]]; item != nil {
					st.Jewels = append(st.Jewels, TreeJewel{Socket: id, Title: item.Title, BaseName: item.BaseName, Unique: item.Rarity == "UNIQUE"})
				}
			}
		}
	}
	//pob2:block:src/Classes/PassiveTreeView.lua:2130-2137
	if notes := c.build.Tree.Specs[c.activeSpecIndex()-1].NodeNotes; notes != nil {
		for _, n := range notes.Notes {
			if text := c.TreeNodeNote(n.NodeID); text != "" {
				st.Notes = append(st.Notes, TreeNote{ID: n.NodeID, Text: text})
			}
		}
	}
	return st, nil
}

// jewelRadiusIndex is spec:GetJewelRadiusIndex(item).
//
//pob2:src/Classes/PassiveSpec.lua:1597-1604
func (c *Calculator) jewelRadiusIndex(spec *tree2.PassiveSpec, itemID int, radiusIndex int) int {
	if c.items == nil {
		return radiusIndex
	}
	if item := c.items.Items[itemID]; item != nil && item.Base != nil && item.Base.SubType == "Radius" &&
		item.Rarity != "UNIQUE" && item.Rarity != "RELIC" {
		return tree2.ResolveTimeLostRadiusIndex(radiusIndex, timeLostJewelRadiusIncrease(spec))
	}
	return radiusIndex
}

// timeLostJewelRadiusIncrease is spec.timeLostJewelRadiusIncrease as BuildAllDependsAndPaths sums it; each node's
// modList is its stat lines parsed one by one.
//
//pob2:block:src/Classes/PassiveSpec.lua:1642-1654
func timeLostJewelRadiusIncrease(spec *tree2.PassiveSpec) float64 {
	modList := moddb.NewModList()
	for _, id := range slices.Sorted(maps.Keys(spec.AllocNodes)) {
		if node := spec.AllocNodes[id]; node.AscendancyName != "" {
			for _, line := range node.Sd {
				mods, _ := calculator2.ParseMod(line)
				for _, m := range mods {
					modList.AddMod(m)
				}
			}
		}
	}
	return modList.Sum(mod.TypeIncrease, nil, "NonUniqueTimeLostJewelRadius")
}

// TreeJewel is a socketed jewel's names, which PassiveTreeView.lua:961-969 picks the socket's jewel art by.
type TreeJewel struct {
	Socket   int
	Title    string
	BaseName string
	Unique   bool
}

// TreeNote is a node's author note, which the node tooltip shows (PassiveTreeView.lua:2130-2137).
type TreeNote struct {
	ID   int
	Text string
}

// TreeHover is what the view highlights over a node: the path an allocation would take and the nodes that
// depend on it.
type TreeHover struct {
	Path    []int
	Depends []int
}

func nodeIDs(list []*tree2.SpecNode) []int {
	out := make([]int, 0, len(list))
	for _, n := range list {
		out = append(out, n.ID)
	}
	return out
}

// HoverNode takes no trace path; allocMode is spec.allocMode, the weapon set Alt+wheel picked.
//
//pob2:block:src/Classes/PassiveTreeView.lua:371-388
func (c *Calculator) HoverNode(id int, allocMode int) TreeHover {
	spec, err := c.spec()
	if err != nil {
		return TreeHover{}
	}
	spec.AllocMode = allocMode
	node, ok := spec.Nodes[id]
	if !ok || !node.HasPath {
		return TreeHover{}
	}
	var hover TreeHover
	if len(node.IntuitiveLeapLikesAffecting) == 0 {
		path := node.Path
		if !node.Alloc {
			path, _ = spec.GetEffectiveAllocationPath(node, nil)
		}
		hover.Path = nodeIDs(path)
	}
	hover.Depends = nodeIDs(node.Depends)
	return hover
}

type unknownNodeError int

func (e unknownNodeError) Error() string { return fmt.Sprintf("node %d is not on the tree", int(e)) }

// ClickNode clicks a node (right for a right click; hotkey is the attribute index a held key picks, 0 for
// none; allocMode is spec.allocMode; trace is the Shift-traced path, empty when not tracing) and, when the click
// changed the spec, adds an undo state and saves the spec into the build. It returns the tree2.ClickResult.
//
//pob2:block:src/Classes/PassiveTreeView.lua:463
//pob2:block:src/Classes/PassiveTreeView.lua:569
//pob2:block:src/Classes/PassiveTreeView.lua:612
func (c *Calculator) ClickNode(id int, right bool, hotkey int, confirmClassChange bool, allocMode int, trace []int) (int, error) {
	spec, err := c.spec()
	if err != nil {
		return 0, err
	}
	node, ok := spec.Nodes[id]
	if !ok {
		return 0, unknownNodeError(id)
	}
	tracePath, err := c.specNodes(trace, len(trace) > 0)
	if err != nil {
		return 0, err
	}
	spec.AllocMode = allocMode
	var result tree2.ClickResult
	if right {
		result, err = spec.RightClickNode(node, hotkey, tracePath)
	} else {
		result, err = spec.LeftClickNode(node, hotkey, confirmClassChange, tracePath)
	}
	if result == tree2.ClickChanged {
		c.undo.AddUndoState(spec, false)
		c.saveSpec(spec)
	}
	return int(result), err
}

// ascendancyClass is the class whose ascendancies hold node's, -1 when none does (PassiveTreeView.lua:478-488).
func ascendancyClass(spec *tree2.PassiveSpec, node *tree2.SpecNode) int {
	if node.AscendancyName == "" {
		return -1
	}
	ids := make([]int, 0, len(spec.Tree.Classes))
	for id := range spec.Tree.Classes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		for _, a := range spec.Tree.Classes[id].Classes {
			if a.ID == node.AscendancyName {
				return id
			}
		}
	}
	return -1
}

// ClickNodeConnectPath is the Class Change popup's Connect Path for a click on another class's ascendancy node: it
// connects the tree to that class, then makes the click; it returns the tree2.ClickResult, Nothing when no path
// connects.
//
//pob2:block:src/Classes/PassiveTreeView.lua:540-548
func (c *Calculator) ClickNodeConnectPath(id int, hotkey int, allocMode int) (int, error) {
	spec, err := c.spec()
	if err != nil {
		return 0, err
	}
	node, ok := spec.Nodes[id]
	if !ok {
		return 0, unknownNodeError(id)
	}
	classID := ascendancyClass(spec, node)
	if classID < 0 {
		return int(tree2.ClickNothing), nil
	}
	spec.AllocMode = allocMode
	if ok, err := spec.ConnectToClass(classID); err != nil || !ok {
		return int(tree2.ClickNothing), err
	}
	result, err := spec.LeftClickNode(node, hotkey, true, nil)
	if result == tree2.ClickChanged {
		c.undo.AddUndoState(spec, false)
		c.saveSpec(spec)
	}
	return int(result), err
}

// AllocateAttributeNode allocates an attribute node as the attributeIndex'th entry of its popup's dropdown, the
// node's unlocked attributes (1 Strength, 2 Dexterity, 3 Intelligence when all are), on the weapon set allocMode
// names.
//
//pob2:block:src/Classes/TreeTab.lua:906-924
func (c *Calculator) AllocateAttributeNode(id int, attributeIndex int, allocMode int) error {
	spec, err := c.spec()
	if err != nil {
		return err
	}
	node, ok := spec.Nodes[id]
	if !ok {
		return unknownNodeError(id)
	}
	attributes := spec.GetUnlockedAttributeListForNodeID(id)
	if attributeIndex < 1 || attributeIndex > len(attributes) {
		return fmt.Errorf("node %d has no attribute %d", id, attributeIndex)
	}
	err = spec.AllocateAttributeNode(node, attributes[attributeIndex-1], allocMode)
	c.undo.AddUndoState(spec, false)
	c.saveSpec(spec)
	return err
}

// AttributeChoice is one attribute an attribute node's popup offers; Index is spec:GetAttributeIndexForNodeId of it,
// the attribute hotkey that picks it.
type AttributeChoice struct {
	Name  string
	Index int
}

// AttributeChoices is the attribute popup's dropdown for node id (spec:GetUnlockedAttributeListForNodeId), empty for
// a node that is not an attribute node.
func AttributeChoices(c *Calculator, id int) ([]AttributeChoice, error) {
	spec, err := c.spec()
	if err != nil {
		return nil, err
	}
	var out []AttributeChoice
	for _, name := range spec.GetUnlockedAttributeListForNodeID(id) {
		out = append(out, AttributeChoice{Name: name, Index: spec.GetAttributeIndexForNodeID(id, name)})
	}
	return out, nil
}

// SpecAllocations is each <Spec>'s allocated node ids once PassiveSpec:Load has read it on version, or on the tree it
// calculates on when version is "".
func SpecAllocations(c *Calculator, version string) ([][]int, error) {
	out := make([][]int, 0, len(c.build.Tree.Specs))
	for i := range c.build.Tree.Specs {
		v := version
		if v == "" {
			v = c.specCalcVersion(i + 1)
		}
		t, err := loadTree(v)
		if err != nil {
			return nil, err
		}
		spec := tree2.NewPassiveSpec(t)
		if c.items != nil {
			spec.Items = c.items.SpecItem
		}
		if err := spec.Load(specInput(&c.build.Tree.Specs[i])); err != nil {
			return nil, err
		}
		ids := make([]int, 0, len(spec.AllocNodes))
		for id := range spec.AllocNodes {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		out = append(out, ids)
	}
	return out, nil
}

// TreeCheckpoint is the spec as an undo state records it (PassiveSpec:CreateUndoState); RestoreTree returns the spec
// to it. Neither touches the undo buffers.
func TreeCheckpoint(c *Calculator) (*tree2.UndoState, error) {
	spec, err := c.spec()
	if err != nil {
		return nil, err
	}
	return spec.CreateUndoState(), nil
}

// RestoreTree is spec:RestoreUndoState(state) on a copy of the state's overrides, which the restored spec then edits,
// and saves the spec into the build.
func RestoreTree(c *Calculator, state *tree2.UndoState) error {
	spec, err := c.spec()
	if err != nil {
		return err
	}
	st := *state
	st.HashOverrides = maps.Clone(state.HashOverrides)
	spec.RestoreUndoState(&st, "")
	c.saveSpec(spec)
	return nil
}

// Undo is spec:Undo on Ctrl+Z; it reports whether a state was restored, and saves the spec when one was.
//
//pob2:block:src/Classes/TreeTab.lua:359-362
func (c *Calculator) Undo() (bool, error) {
	spec, err := c.spec()
	if err != nil {
		return false, err
	}
	if !c.undo.Undo(spec) {
		return false, nil
	}
	c.saveSpec(spec)
	return true, nil
}

// Redo is spec:Redo on Ctrl+Y.
//
//pob2:block:src/Classes/TreeTab.lua:363-366
func (c *Calculator) Redo() (bool, error) {
	spec, err := c.spec()
	if err != nil {
		return false, err
	}
	if !c.undo.Redo(spec) {
		return false, nil
	}
	c.saveSpec(spec)
	return true, nil
}

// ResetTree is the Reset Tree popup's Reset: attribute nodes go back to "Attribute" and every node but the class
// starts is deallocated.
//
//pob2:block:src/Classes/TreeTab.lua:149-156
func (c *Calculator) ResetTree() error {
	spec, err := c.spec()
	if err != nil {
		return err
	}
	clear(spec.HashOverrides)
	spec.ResetNodes()
	spec.BuildAllDependsAndPaths()
	c.undo.AddUndoState(spec, false)
	c.saveSpec(spec)
	return nil
}

// saveSpec writes the spec back into the active <Spec>, as TreeTab:Save would on the next save.
func (c *Calculator) saveSpec(spec *tree2.PassiveSpec) {
	specs := c.build.Tree.Specs
	idx := c.build.Tree.ActiveSpec
	if idx < 1 || idx > len(specs) {
		idx = 1
	}
	writeSpec(&specs[idx-1], spec)
}

// writeSpec writes the spec's class, nodes, weapon sets and attribute overrides into s.
func writeSpec(s *pob2.Spec, spec *tree2.PassiveSpec) {
	save := spec.Save()
	s.ClassID, s.AscendClassID, s.ClassInternalID = &save.ClassID, &save.AscendClassID, &save.ClassInternalID
	s.AscendancyInternalID, s.Nodes, s.MasteryEffects = &save.AscendancyInternalID, &save.Nodes, &save.MasteryEffects
	weaponSet := func(set int) *pob2.WeaponSet {
		if nodes, ok := save.WeaponSets[set]; ok {
			return &pob2.WeaponSet{Nodes: nodes}
		}
		return nil
	}
	s.WeaponSet1, s.WeaponSet2, s.WeaponSet3 = weaponSet(1), weaponSet(2), weaponSet(3)
	if s.Overrides == nil {
		s.Overrides = &pob2.Overrides{}
	}
	s.Overrides.AttributeOverrides = []pob2.AttributeOverride{{StrNodes: save.StrNodes, DexNodes: save.DexNodes, IntNodes: save.IntNodes}}
}

// TreeNode is one node PassiveTreeJSON draws, without its position, connections or art.
type TreeNode struct {
	ID                int
	Type              string
	Name              string
	Stats             []string
	Ascendancy        string
	IsAttribute       bool
	IsAscendancyStart bool
	// Linked is the spec node's linked nodes, by id.
	Linked []int
}

// TreeNodes is the nodes of treeVersion's tree a spec holds, by id.
func TreeNodes(treeVersion string) ([]TreeNode, error) {
	t, err := loadTree(treeVersion)
	if err != nil {
		return nil, err
	}
	spec := tree2.NewPassiveSpec(t)
	ids := make([]int, 0, len(spec.Nodes))
	for id := range spec.Nodes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := make([]TreeNode, 0, len(ids))
	for _, id := range ids {
		n := spec.Nodes[id].Node
		out = append(out, TreeNode{ID: n.ID, Type: n.Type, Name: n.Dn, Stats: n.Sd, Ascendancy: n.AscendancyName,
			IsAttribute: n.IsAttribute, IsAscendancyStart: n.IsAscendancyStart, Linked: nodeIDs(spec.Nodes[id].Linked)})
	}
	return out, nil
}
