package exposition

import (
	"context"
	"maps"
	"sync"

	"github.com/Vilsol/go-pob/calculator2"
	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/data/tree2"
	"github.com/Vilsol/go-pob/pob2"
	"github.com/Vilsol/go-pob/storage"
)

// LatestTreeVersion is the tree new builds and imports use, and the one a spec on a tree go-pob-data does not publish
// opens on.
var LatestTreeVersion = tree2.LatestTreeVersion

var (
	treeMu sync.Mutex
	trees  = map[string]*tree2.PassiveTree{}
)

// loadTree is main:LoadTree: a version's tree loads once, on first use, and a failed fetch is retried on the next call.
//
//pob2:src/Modules/Main.lua:348-359
func loadTree(treeVersion string) (*tree2.PassiveTree, error) {
	treeMu.Lock()
	defer treeMu.Unlock()
	if t := trees[treeVersion]; t != nil {
		return t, nil
	}
	t, err := tree2.LoadData(context.Background(), treeVersion, assetcache.AssetLoaderWrapper{Storage: storage.Get()})
	if err != nil {
		return nil, err
	}
	trees[treeVersion] = t
	return t, nil
}

// RegisterTree loads doc as treeVersion's tree and lists the version before the others, as if go-pob-data published
// it, so a build saved on a tree go-pob-data no longer serves can be held; the func it returns undoes both.
func RegisterTree(treeVersion string, doc []byte) (func(), error) {
	t, err := tree2.Load(treeVersion, doc)
	if err != nil {
		return nil, err
	}
	list := tree2.TreeVersionList
	tree2.TreeVersionList = append([]string{treeVersion}, list...)
	treeMu.Lock()
	trees[treeVersion] = t
	treeMu.Unlock()
	return func() {
		tree2.TreeVersionList = list
		treeMu.Lock()
		delete(trees, treeVersion)
		treeMu.Unlock()
	}, nil
}

// specCalcVersion is the tree the idx-th spec loads on: PassiveSpec:Init's main:LoadTree(treeVersion), or the latest
// tree when go-pob-data publishes none for the spec's version.
//
//pob2:block:src/Classes/PassiveSpec.lua:45-47
func (c *Calculator) specCalcVersion(idx int) string {
	if idx < 1 || idx > len(c.build.Tree.Specs) {
		return LatestTreeVersion
	}
	return tree2.HostedTreeVersion(specTreeVersion(&c.build.Tree.Specs[idx-1]))
}

// activeTree is the active spec's tree, which the build calculates on.
func (c *Calculator) activeTree() (*tree2.PassiveTree, error) {
	return loadTree(c.specCalcVersion(c.activeSpecIndex()))
}

// Preload loads the passive tree and the game data ahead of the first calculation.
func Preload(step func(stage string, done, total int)) error {
	if step != nil {
		step("Passive tree", 0, 0)
	}
	if _, err := loadTree(LatestTreeVersion); err != nil {
		return err
	}
	return calculator2.Preload(step)
}

// Calculator holds one parsed PoE2 build and its last calculation.
type Calculator struct {
	build *pob2.PathOfBuilding2
	env   *calculator2.Environment
	used  *calculator2.UsedTables
	// calcsEnv is calcsTab.calcsEnv over env, run when the Calcs page first reads it.
	calcsEnv *calculator2.Environment
	items    *calculator2.ItemsTab
	// undo is the spec's undo handler, reset on the first calculation as PassiveSpec:Load resets it.
	undo *tree2.UndoHandler
	// skillsEdited is set once the Skills tab has edited the build.
	skillsEdited bool
	// partyAppliedText is the party tab's buffers as last applied, by name; nil is the saved buffers.
	partyAppliedText map[string]string
}

// Outputs is the player's output table, the main skill's minion's when it has one, and the build's
// class and level as the calculation resolved them, with what the sidebar and config page read.
type Outputs struct {
	Output map[string]float64
	// ReqItemNames is output.ReqStrItem, ReqDexItem and ReqIntItem as the requirement warnings name them.
	ReqItemNames    map[string]string
	Minion          map[string]float64
	ClassName       string
	AscendClassName string
	Level           int
	// SkillFlags is the main skill's activeEffect.statSet.skillFlags; MinionSkillFlags the minion's.
	SkillFlags       map[string]bool
	MinionSkillFlags map[string]bool
	// SkillData is the main skill's skillData keys Lua reads as truthy.
	SkillData    map[string]bool
	SocketGroups []calculator2.SocketGroupView
	// MainSocketGroup and MainActiveSkill are 1-based, as the calculation resolved them.
	MainSocketGroup int
	MainActiveSkill int
	// MainSkill is the sidebar's skill select controls.
	MainSkill    calculator2.SkillSelectControls
	ConfigInputs map[string]calculator2.ConfigValue
	// SkillDPS is output.SkillDPS, the Full DPS rows.
	SkillDPS []calculator2.SkillDPS
}

func ParseBuild(xml string) (*Calculator, error) {
	build, err := pob2.ParseBuild([]byte(xml))
	if err != nil {
		return nil, err
	}
	return &Calculator{build: build}, nil
}

// NewBuild is the build Build:Init makes with no file, given Main's default level and gem quality.
//
//pob2:block:src/Modules/Build.lua:52-55
//pob2:block:src/Classes/SkillsTab.lua:75-80
//pob2:block:src/Classes/TreeTab.lua:47-49
//pob2:block:src/Modules/Main.lua:1138
func NewBuild(defaultCharLevel, defaultGemQuality int) (*Calculator, error) {
	t, err := loadTree(LatestTreeVersion)
	if err != nil {
		return nil, err
	}
	spec := newSpecElement(tree2.NewPassiveSpec(t), "", nil)
	spec.Title = nil
	level := min(max(defaultCharLevel, 1), 100)
	gemLevel, supportTypes, sortField := "normalMaximum", "ALL", "CombinedDPS"
	build := &pob2.PathOfBuilding2{
		Build: pob2.Build{
			TargetVersion:          "0_1",
			ViewMode:               "TREE",
			Level:                  level,
			MainSocketGroup:        1,
			CharacterLevelAutoMode: defaultCharLevel == 1,
		},
		Skills: pob2.Skills{
			ActiveSkillSet:      1,
			DefaultGemLevel:     &gemLevel,
			DefaultGemQuality:   pob2.Nil[int]{V: min(defaultGemQuality, 23)},
			SortGemsByDPS:       true,
			ShowSupportGemTypes: &supportTypes,
			SortGemsByDPSField:  &sortField,
			SkillSets:           []pob2.SkillSet{{ID: 1}},
		},
		Tree:   pob2.Tree{ActiveSpec: 1, Specs: []pob2.Spec{spec}},
		Items:  pob2.Items{ActiveItemSet: 1, ItemSets: []pob2.ItemSet{{ID: 1}}},
		Config: pob2.Config{ActiveConfigSet: 1, ConfigSets: []pob2.ConfigSet{{ID: 1}}},
	}
	return &Calculator{build: build}, nil
}

// syncClass is Save's className and ascendClassName, read from the calculated spec.
//
//pob2:block:src/Modules/Build.lua:1194-1195
func (c *Calculator) syncClass() {
	if c.env != nil && c.env.Spec != nil {
		c.build.Build.ClassName, c.build.Build.AscendClassName = c.env.Spec.CurClassName, c.env.Spec.CurAscendClassName
	}
}

func (c *Calculator) Serialize() (string, error) {
	c.syncSkills()
	c.syncClass()
	out, err := pob2.SerializeBuild(c.build)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// SavedStat is one PlayerStat or MinionStat row; SavedFullDPS one FullDPSSkill row.
type SavedStat struct {
	Stat  string
	Value float64
}

type SavedFullDPS struct {
	Stat      string
	Value     float64
	SkillPart string
	Source    string
}

// SerializeWithStats writes the build with the stat rows Save lists from the calculated output in place of the ones
// it was loaded with.
//
//pob2:block:src/Modules/Build.lua:1205-1253
func (c *Calculator) SerializeWithStats(player []SavedStat, fullDPS []SavedFullDPS, minion []SavedStat) (string, error) {
	c.syncSkills()
	c.syncClass()
	out := *c.build
	// Save writes every row afresh, after Spectre and BeastCompanion and before Buffs
	out.Build.Order = nil
	out.Build.PlayerStats = make([]pob2.PlayerStat, len(player))
	for i, s := range player {
		out.Build.PlayerStats[i] = pob2.PlayerStat{Stat: s.Stat, Value: s.Value}
	}
	out.Build.FullDPSSkills = make([]pob2.FullDPSSkill, len(fullDPS))
	for i, s := range fullDPS {
		out.Build.FullDPSSkills[i] = pob2.FullDPSSkill{Stat: s.Stat, Value: s.Value, SkillPart: s.SkillPart, Source: s.Source}
	}
	out.Build.MinionStats = make([]pob2.PlayerStat, len(minion))
	for i, s := range minion {
		out.Build.MinionStats[i] = pob2.PlayerStat{Stat: s.Stat, Value: s.Value}
	}
	text, err := pob2.SerializeBuild(&out)
	if err != nil {
		return "", err
	}
	return string(text), nil
}

func statSetFlags(skill *calculator2.ActiveSkill) map[string]bool {
	out := map[string]bool{}
	if skill == nil || skill.ActiveEffect == nil || skill.ActiveEffect.StatSet == nil {
		return out
	}
	for k, v := range skill.ActiveEffect.StatSet.SkillFlags {
		if v {
			out[k] = true
		}
	}
	return out
}

func truthySkillData(skill *calculator2.ActiveSkill) map[string]bool {
	out := map[string]bool{}
	if skill == nil {
		return out
	}
	for k, v := range skill.SkillData {
		if b, ok := v.(bool); v != nil && (!ok || b) {
			out[k] = true
		}
	}
	return out
}

func (c *Calculator) calcOptions(t *tree2.PassiveTree, items *calculator2.ItemsTab) calculator2.Options {
	opts := c.partyOptions()
	opts.Tree, opts.Items = t, items
	return opts
}

func (c *Calculator) Calculate() (*Outputs, error) {
	t, err := c.activeTree()
	if err != nil {
		return nil, err
	}
	items := calculator2.NewItemsTab(c.build, t, nil)
	if c.items != nil {
		items.DisplayItem = c.items.DisplayItem
	}
	env, err := calculator2.BuildOutput(c.build, c.calcOptions(t, items))
	if err != nil {
		return nil, err
	}
	// PoB keeps the socket group list the pass left, and mainSocketGroup now indexes it; the next pass reads it back
	calculator2.SyncSocketGroups(c.build, env)
	c.env, c.used, c.items, c.calcsEnv = env, calculator2.BuildOutputUsed(env), items, nil
	// Go must differ: PoB sets the level after the pass and shows that pass's stats; this calculates again at it
	//pob2:block:src/Modules/Build.lua:1045-1049
	if c.build.Build.CharacterLevelAutoMode {
		if level := calculator2.EstimatePlayerProgress(env.Spec, env.Player.Output, weaponSetCount(items, env)).Level; level != c.build.Build.Level {
			c.build.Build.Level = level
			env, err = calculator2.BuildOutput(c.build, c.calcOptions(t, items))
			if err != nil {
				return nil, err
			}
			calculator2.SyncSocketGroups(c.build, env)
			c.env, c.used, c.calcsEnv = env, calculator2.BuildOutputUsed(env), nil
		}
	}
	if c.undo == nil {
		c.undo = &tree2.UndoHandler{}
		c.undo.ResetUndo(env.Spec)
	}
	// the sidebar sorts output.SkillDPS in place before Save writes it
	calculator2.SortSkillDPS(env.Player.SkillDPS)
	res := &Outputs{
		Output:          env.Player.Output,
		ReqItemNames:    maps.Clone(env.Player.ReqItemNames),
		ClassName:       env.Spec.CurClassName,
		AscendClassName: env.Spec.CurAscendClassName,
		Level:           env.Player.Level,
		SkillFlags:      statSetFlags(env.Player.MainSkill),
		SkillData:       truthySkillData(env.Player.MainSkill),
		SocketGroups:    calculator2.SocketGroupViews(env),
		MainSocketGroup: env.MainSocketGroup,
		MainSkill:       calculator2.SkillSelect(c.build, env, env.MainSocketGroup, false),
		ConfigInputs:    calculator2.ConfigInputs(c.build),
		SkillDPS:        env.Player.SkillDPS,
	}
	if i := env.MainSocketGroup; i >= 1 && i <= len(env.SocketGroupList) {
		res.MainActiveSkill = env.SocketGroupList[i-1].MainActiveSkill
	}
	if main := env.Player.MainSkill; main != nil && main.Minion != nil {
		res.Minion = main.Minion.Output
		res.MinionSkillFlags = statSetFlags(main.Minion.MainSkill)
	}
	return res, nil
}

// SetConfigInput sets one config option of the active config set; isDefault drops it instead.
func (c *Calculator) SetConfigInput(name string, value calculator2.ConfigValue, isDefault bool) {
	calculator2.SetConfigInput(c.build, name, value, isDefault)
}

// SetLevel is the level box: it clamps to 1-100 and turns the automatic level off.
//
//pob2:block:src/Modules/Build.lua:209-216
func (c *Calculator) SetLevel(level int) {
	c.build.Build.Level = min(max(level, 1), 100)
	c.build.Build.CharacterLevelAutoMode = false
}

//pob2:block:src/Modules/Build.lua:202-208
func (c *Calculator) SetCharacterLevelAutoMode(auto bool) {
	c.build.Build.CharacterLevelAutoMode = auto
}

// ConfigSetsView is the config set list in its order and the active set's id.
type ConfigSetsView struct {
	Sets   []calculator2.ConfigSetView
	Active int
}

func (c *Calculator) ConfigSets() ConfigSetsView {
	sets, active := calculator2.ConfigSetList(c.build)
	return ConfigSetsView{Sets: sets, Active: active}
}

func (c *Calculator) SetActiveConfigSet(id int) {
	calculator2.SetActiveConfigSet(c.build, id)
}

func (c *Calculator) NewConfigSet(title string) int {
	return calculator2.NewConfigSet(c.build, title)
}

func (c *Calculator) CopyConfigSet(id int, title string) int {
	return calculator2.CopyConfigSet(c.build, id, title)
}

func (c *Calculator) RenameConfigSet(id int, title string) {
	calculator2.RenameConfigSet(c.build, id, title)
}

func (c *Calculator) DeleteConfigSet(id int) {
	calculator2.DeleteConfigSet(c.build, id)
}

func (c *Calculator) MoveConfigSet(from, to int) {
	calculator2.MoveConfigSet(c.build, from, to)
}

func (c *Calculator) SetMainSocketGroup(index int) {
	calculator2.SetMainSocketGroup(c.build, index)
}

func (c *Calculator) SetMainActiveSkill(index int) {
	calculator2.SetMainActiveSkill(c.build, index)
}

type notCalculatedError struct{}

func (notCalculatedError) Error() string { return "the build has not been calculated" }

// ConfigRelevance answers a config visibility query against the last calculation.
func (c *Calculator) ConfigRelevance(query calculator2.ConfigRelevance) (calculator2.ConfigRelevance, error) {
	if c.env == nil {
		return calculator2.ConfigRelevance{}, notCalculatedError{}
	}
	return c.env.ConfigRelevance(c.used, query), nil
}
