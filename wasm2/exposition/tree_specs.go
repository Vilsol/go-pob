package exposition

import (
	"slices"
	"strconv"
	"strings"

	"github.com/Vilsol/go-pob/calculator2"
	"github.com/Vilsol/go-pob/data/tree2"
	"github.com/Vilsol/go-pob/pob2"
)

// TreeSpecsView is the tree list: TreeTab:GetSpecList's labels and the active spec's 1-based index. Version is the tree
// the active spec is drawn and calculated on.
type TreeSpecsView struct {
	Labels  []string
	Active  int
	Version string
}

func treeVersionDisplay(v string) string { return tree2.TreeVersionDisplay(v) }

func specTitle(s *pob2.Spec) string {
	if s.Title == nil {
		return "Default"
	}
	return *s.Title
}

func specTreeVersion(s *pob2.Spec) string {
	if s.TreeVersion == nil {
		return tree2.DefaultTreeVersion
	}
	return *s.TreeVersion
}

//pob2:src/Classes/TreeTab.lua:488-494
func (c *Calculator) TreeSpecs() TreeSpecsView {
	out := TreeSpecsView{Active: c.activeSpecIndex(), Version: c.specCalcVersion(c.activeSpecIndex())}
	for i := range c.build.Tree.Specs {
		s := &c.build.Tree.Specs[i]
		label := specTitle(s)
		if v := specTreeVersion(s); v != LatestTreeVersion {
			label = "[" + treeVersionDisplay(v) + "] " + label
		}
		out.Labels = append(out.Labels, label)
	}
	return out
}

func (c *Calculator) activeSpecIndex() int {
	idx := c.build.Tree.ActiveSpec
	if idx < 1 || idx > len(c.build.Tree.Specs) {
		return 1
	}
	return idx
}

// TreeSpecRow is what PassiveSpecListControl's rows and the tree list's tooltip show of one spec; the Respec fields are
// the cost of switching to it from the active spec, zero for the active spec itself.
type TreeSpecRow struct {
	Title            string
	ClassName        string
	AscendClassName  string
	Used             int
	Sockets          int
	Version          string
	RespecGold       float64
	RespecPassives   int
	RespecAscendancy int
}

// TreeSpecRows loads every spec, as the tree list holds each as a PassiveSpec.
//
//pob2:block:src/Classes/PassiveSpecListControl.lua:77-85
//pob2:block:src/Classes/TreeTab.lua:67-79
func (c *Calculator) TreeSpecRows() ([]TreeSpecRow, error) {
	out := make([]TreeSpecRow, 0, len(c.build.Tree.Specs))
	active, err := c.specAt(c.activeSpecIndex())
	if err != nil {
		return nil, err
	}
	for i := range c.build.Tree.Specs {
		spec, err := c.specAt(i + 1)
		if err != nil {
			return nil, err
		}
		used, _, _, sockets, _, _, _ := spec.CountAllocNodes()
		row := TreeSpecRow{
			Title: specTitle(&c.build.Tree.Specs[i]), ClassName: spec.CurClassName, AscendClassName: spec.CurAscendClassName,
			Used: used, Sockets: sockets, Version: treeVersionDisplay(specTreeVersion(&c.build.Tree.Specs[i])),
		}
		if i+1 != c.activeSpecIndex() {
			respec := calculator2.TreeSpecRespecCost(active, spec, c.build.Build.Level)
			row.RespecGold, row.RespecPassives, row.RespecAscendancy = respec.Gold, respec.Passives, respec.Ascendancy
		}
		out = append(out, row)
	}
	return out, nil
}

// specAt is the PassiveSpec of the idx-th <Spec>: the calculated one for the active spec, else a fresh Load.
func (c *Calculator) specAt(idx int) (*tree2.PassiveSpec, error) {
	if idx == c.activeSpecIndex() && c.env != nil && c.env.Spec != nil {
		return c.env.Spec, nil
	}
	t, err := loadTree(c.specCalcVersion(idx))
	if err != nil {
		return nil, err
	}
	spec := newPassiveSpec(t)
	if c.items != nil {
		spec.Items = c.items.SpecItem
	}
	if err := spec.Load(specInput(&c.build.Tree.Specs[idx-1])); err != nil {
		return nil, err
	}
	return spec, nil
}

// newPassiveSpec is a PassiveSpec that reads its nodes' mods as the calculation's does.
func newPassiveSpec(t *tree2.PassiveTree) *tree2.PassiveSpec {
	spec := tree2.NewPassiveSpec(t)
	calculator2.SetSpecNodeMods(spec, calculator2.WithParser(calculator2.ParseMod))
	return spec
}

// specInput is the <Spec> as PassiveSpec:Load reads it; calculator2's loadSpec reads the active one the same way.
func specInput(s *pob2.Spec) tree2.SpecInput {
	in := tree2.SpecInput{
		Nodes:                s.Nodes,
		MasteryEffects:       s.MasteryEffects,
		AscendancyInternalID: s.AscendancyInternalID,
		WeaponSets:           map[int]string{},
	}
	if s.Title != nil {
		in.Title = *s.Title
	}
	if s.TreeVersion != nil {
		in.TreeVersion = *s.TreeVersion
	}
	itoa := func(v *int) *string {
		if v == nil {
			return nil
		}
		out := strconv.Itoa(*v)
		return &out
	}
	in.ClassID = itoa(s.ClassID)
	in.AscendClassID = itoa(s.AscendClassID)
	in.ClassInternalID = itoa(s.ClassInternalID)
	if !s.SecondaryAscendClassID.IsNil {
		in.SecondaryAscendClassID = itoa(&s.SecondaryAscendClassID.V)
	}
	if s.URL != nil {
		in.URL = &s.URL.Text
	}
	if s.WeaponSet1 != nil {
		in.WeaponSets[1] = s.WeaponSet1.Nodes
	}
	if s.WeaponSet2 != nil {
		in.WeaponSets[2] = s.WeaponSet2.Nodes
	}
	if s.WeaponSet3 != nil {
		in.WeaponSets[3] = s.WeaponSet3.Nodes
	}
	if s.Sockets != nil {
		for _, sock := range s.Sockets.Sockets {
			in.Sockets = append(in.Sockets, tree2.SocketInput{NodeID: strconv.Itoa(sock.NodeID), ItemID: strconv.Itoa(sock.ItemID)})
		}
	}
	if s.Overrides != nil {
		for _, o := range s.Overrides.AttributeOverrides {
			in.AttributeOverrides = append(in.AttributeOverrides, tree2.AttributeOverrideInput{StrNodes: o.StrNodes, DexNodes: o.DexNodes, IntNodes: o.IntNodes})
		}
	}
	return in
}

// newSpecElement is PassiveSpec:Save of a spec the tree list made, into a fresh <Spec>.
func newSpecElement(spec *tree2.PassiveSpec, title string, notes *pob2.NodeNotes) pob2.Spec {
	version := spec.TreeVersion
	out := pob2.Spec{Title: &title, TreeVersion: &version, SecondaryAscendClassID: pob2.Nil[int]{IsNil: true}, NodeNotes: notes}
	writeSpec(&out, spec)
	save := spec.Save()
	out.Sockets = &pob2.Sockets{}
	for _, sock := range save.Sockets {
		node, _ := strconv.Atoi(sock.NodeID)
		item, _ := strconv.Atoi(sock.ItemID)
		out.Sockets.Sockets = append(out.Sockets.Sockets, pob2.Socket{NodeID: node, ItemID: item})
	}
	return out
}

// SetActiveTreeSpec is the tree list's selection; the build recalculates against the spec.
//
//pob2:src/Classes/TreeTab.lua:544-582
func (c *Calculator) SetActiveTreeSpec(specID int) {
	c.build.Tree.ActiveSpec = max(1, min(specID, len(c.build.Tree.Specs)))
	// Go must differ: the undo history is one handler, so a switch starts the spec's afresh
	c.undo = nil
}

// NewTreeSpec is the tree list's New: a spec of the current class and ascendancy, added at the end.
//
//pob2:src/Classes/PassiveSpecListControl.lua:39-46
//pob2:block:src/Classes/PassiveSpecListControl.lua:57-67
func (c *Calculator) NewTreeSpec(title string) error {
	t, err := loadTree(LatestTreeVersion)
	if err != nil {
		return err
	}
	cur, err := c.spec()
	if err != nil {
		return err
	}
	spec := tree2.NewPassiveSpec(t)
	spec.SelectClass(cur.CurClassID)
	spec.SelectAscendClass(cur.CurAscendClassID)
	spec.SelectSecondaryAscendClass(0)
	c.build.Tree.Specs = append(c.build.Tree.Specs, newSpecElement(spec, title, nil))
	return nil
}

// CopyTreeSpec is the tree list's Copy of the specID-th spec, added at the end under title.
//
//pob2:src/Classes/PassiveSpecListControl.lua:16-23
//pob2:block:src/Classes/PassiveSpecListControl.lua:57-67
func (c *Calculator) CopyTreeSpec(specID int, title string) error {
	if specID < 1 || specID > len(c.build.Tree.Specs) {
		return nil
	}
	from, err := c.specAt(specID)
	if err != nil {
		return err
	}
	spec := newPassiveSpec(from.Tree)
	spec.Items = from.Items
	for node, item := range from.Jewels {
		spec.Jewels[node] = item
	}
	spec.RestoreUndoState(from.CreateUndoState(), "")
	var notes *pob2.NodeNotes
	if n := c.build.Tree.Specs[specID-1].NodeNotes; n != nil {
		notes = &pob2.NodeNotes{Notes: slices.Clone(n.Notes)}
	}
	c.build.Tree.Specs = append(c.build.Tree.Specs, newSpecElement(spec, title, notes))
	return nil
}

// RenameTreeSpec is the rename popup's Save.
//
//pob2:block:src/Classes/PassiveSpecListControl.lua:57-58
func (c *Calculator) RenameTreeSpec(specID int, title string) {
	if specID >= 1 && specID <= len(c.build.Tree.Specs) {
		c.build.Tree.Specs[specID-1].Title = &title
	}
}

// DeleteTreeSpec is the tree list's Delete; the last spec is never deleted.
//
//pob2:src/Classes/PassiveSpecListControl.lua:100-116
func (c *Calculator) DeleteTreeSpec(specID int) {
	specs := c.build.Tree.Specs
	if len(specs) <= 1 || specID < 1 || specID > len(specs) {
		return
	}
	active := c.activeSpecIndex()
	c.build.Tree.Specs = slices.Delete(specs, specID-1, specID)
	switch {
	case specID == active:
		c.SetActiveTreeSpec(max(1, specID-1))
	case specID < active:
		c.build.Tree.ActiveSpec = active - 1
	}
}

// MoveTreeSpec is a drag in the tree list: the spec at from (1-based) ends up at to.
//
//pob2:block:src/Classes/ListControl.lua:440-448
//pob2:src/Classes/PassiveSpecListControl.lua:87-92
func (c *Calculator) MoveTreeSpec(from, to int) {
	specs := c.build.Tree.Specs
	if from == to || from < 1 || to < 1 || from > len(specs) || to > len(specs) {
		return
	}
	active := c.activeSpecIndex()
	order := make([]int, len(specs))
	for i := range order {
		order[i] = i + 1
	}
	order = slices.Insert(slices.Delete(order, from-1, from), to-1, from)
	moved := make([]pob2.Spec, len(specs))
	for i, was := range order {
		moved[i] = specs[was-1]
		if was == active {
			c.build.Tree.ActiveSpec = i + 1
		}
	}
	c.build.Tree.Specs = moved
}

// TreeSpecAlloc is the specID-th spec's allocated nodes, which the view draws as its compared spec; specID past the
// list is the last spec.
//
//pob2:block:src/Classes/TreeTab.lua:446
//pob2:block:src/Classes/TreeTab.lua:584-589
func (c *Calculator) TreeSpecAlloc(specID int) ([]int, error) {
	specID = min(specID, len(c.build.Tree.Specs))
	if specID < 1 {
		return nil, nil
	}
	spec, err := c.specAt(specID)
	if err != nil {
		return nil, err
	}
	out := make([]int, 0, len(spec.AllocNodes))
	for id, n := range spec.Nodes {
		if n.Alloc {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out, nil
}

// TreeConversionView is what go-pob tells the user when the active spec was saved on a tree go-pob-data does not
// publish: the spec opened on LatestTreeVersion, as ConvertToVersion would have moved it. Saved is how many nodes the
// spec saved, Lost how many of those are not allocated on LatestTreeVersion.
type TreeConversionView struct {
	From  string
	To    string
	Saved int
	Lost  int
}

// TreeConversion is the zero view (From empty) when the active spec opened on its own tree.
//
//pob2:src/Classes/TreeTab.lua:591-614
func (c *Calculator) TreeConversion() (TreeConversionView, error) {
	if len(c.build.Tree.Specs) == 0 {
		return TreeConversionView{}, nil
	}
	saved := &c.build.Tree.Specs[c.activeSpecIndex()-1]
	from := specTreeVersion(saved)
	to := c.specCalcVersion(c.activeSpecIndex())
	if from == to {
		return TreeConversionView{}, nil
	}
	spec, err := c.spec()
	if err != nil {
		return TreeConversionView{}, err
	}
	view := TreeConversionView{From: treeVersionDisplay(from), To: treeVersionDisplay(to)}
	if saved.Nodes != nil {
		for _, field := range strings.Split(*saved.Nodes, ",") {
			id, err := strconv.Atoi(strings.TrimSpace(field))
			if err != nil {
				continue
			}
			view.Saved++
			if _, ok := spec.AllocNodes[id]; !ok {
				view.Lost++
			}
		}
	}
	return view, nil
}

// TreeVersionOption is one entry of the tree's Version dropdown.
type TreeVersionOption struct {
	Value string
	Label string
}

//pob2:block:src/Classes/TreeTab.lua:163-171
func TreeVersionOptions() []TreeVersionOption {
	out := make([]TreeVersionOption, 0, len(tree2.TreeVersionList))
	for _, v := range tree2.TreeVersionList {
		out = append(out, TreeVersionOption{Value: v, Label: treeVersionDisplay(v)})
	}
	return out
}

// ConvertTreeSpec is ConvertToVersion: the active spec rebuilt on version's tree, inserted after it and made active;
// remove replaces the active spec. The result is the popup's message, empty on success.
//
//pob2:src/Classes/TreeTab.lua:591-614
func (c *Calculator) ConvertTreeSpec(version string, remove bool) (string, error) {
	idx := c.activeSpecIndex()
	if idx > len(c.build.Tree.Specs) {
		return "", nil
	}
	saved := &c.build.Tree.Specs[idx-1]
	if strings.Contains(specTreeVersion(saved), "ruthless") && !strings.Contains(version, "ruthless") {
		if slices.Contains(tree2.TreeVersionList, version+"_ruthless") {
			version += "_ruthless"
		}
	}
	// Go must differ: PoB-PoE2 lists only versions it ships, go-pob only those go-pob-data publishes
	if !slices.Contains(tree2.TreeVersionList, version) {
		return "Tree version " + version + " is not available", nil
	}
	t, err := loadTree(version)
	if err != nil {
		return "", err
	}
	from, err := c.specAt(idx)
	if err != nil {
		return "", err
	}
	newSpec := newPassiveSpec(t)
	newSpec.Items = from.Items
	for node, item := range from.Jewels {
		newSpec.Jewels[node] = item
	}
	newSpec.RestoreUndoState(from.CreateUndoState(), version)
	var notes *pob2.NodeNotes
	if saved.NodeNotes != nil {
		notes = &pob2.NodeNotes{Notes: slices.Clone(saved.NodeNotes.Notes)}
	}
	converted := newSpecElement(newSpec, "", notes)
	converted.Title = saved.Title
	c.build.Tree.Specs = slices.Insert(c.build.Tree.Specs, idx, converted)
	if remove {
		c.build.Tree.Specs = slices.Delete(c.build.Tree.Specs, idx-1, idx)
		c.SetActiveTreeSpec(idx)
	} else {
		c.SetActiveTreeSpec(idx + 1)
	}
	return "", nil
}

// ConvertAllTreeSpecs is ConvertAllToVersion: every spec not on version is replaced by its conversion.
//
//pob2:src/Classes/TreeTab.lua:616-629
func (c *Calculator) ConvertAllTreeSpecs(version string) (string, error) {
	active := c.activeSpecIndex()
	versions := make([]string, 0, len(c.build.Tree.Specs))
	for i := range c.build.Tree.Specs {
		versions = append(versions, specTreeVersion(&c.build.Tree.Specs[i]))
	}
	for index, v := range versions {
		if v != version {
			c.SetActiveTreeSpec(index + 1)
			if msg, err := c.ConvertTreeSpec(version, true); msg != "" || err != nil {
				return msg, err
			}
		}
	}
	c.SetActiveTreeSpec(active)
	return "", nil
}
