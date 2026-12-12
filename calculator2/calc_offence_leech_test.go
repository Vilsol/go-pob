package calculator2

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/moddb"
)

// offence_leech_luajit.json is LuaJIT running PoB-PoE2 1.0's own CalcOffence.lua lines (the leech helpers, Leech
// per-hand, combineStat with Leech combined, and the crit chance block), CalcBreakdown.lua's leech breakdowns and
// CalcPerform.lua's purpleFlameChaosGainPerFlame over the cases it lists, each with the pin's results. The mods
// run through a minimal ModList (BASE/INC/MORE sums, flags, a CriticalStrike-only marker).

type leechNum float64

func (n *leechNum) UnmarshalJSON(b []byte) error {
	switch string(b) {
	case `"NaN"`:
		*n = leechNum(math.NaN())
	case `"+Inf"`:
		*n = leechNum(math.Inf(1))
	case `"-Inf"`:
		*n = leechNum(math.Inf(-1))
	default:
		var f float64
		if err := json.Unmarshal(b, &f); err != nil {
			return fmt.Errorf("number: %w", err)
		}
		*n = leechNum(f)
	}
	return nil
}

// leechMap is a JSON object, where LuaJIT's encoder writes an empty table as [].
type leechMap[V any] map[string]V

func (m *leechMap[V]) UnmarshalJSON(raw []byte) error {
	if strings.TrimSpace(string(raw)) == "[]" {
		*m = leechMap[V]{}
		return nil
	}
	if err := json.Unmarshal(raw, (*map[string]V)(m)); err != nil {
		return fmt.Errorf("object: %w", err)
	}
	return nil
}

type leechCaseMod struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Value any    `json:"value"`
	Crit  bool   `json:"crit"`
}

type leechCaseRoll struct {
	CritEffective        leechNum `json:"critEffective"`
	NonCritEffective     leechNum `json:"nonCritEffective"`
	CritRollFactor       leechNum `json:"critRollFactor"`
	NonCritRollFactor    leechNum `json:"nonCritRollFactor"`
	CritInstances        leechNum `json:"critInstances"`
	NonCritRollInstances leechNum `json:"nonCritRollInstances"`
}

type leechCase struct {
	Kind          string                    `json:"kind"`
	Name          string                    `json:"name"`
	Args          []leechNum                `json:"args"`
	Want          json.RawMessage           `json:"want"`
	Roll          json.RawMessage           `json:"roll"`
	AffectsAllies *bool                     `json:"affectsAllies"`
	Doubled       *bool                     `json:"doubled"`
	Mods          []leechCaseMod            `json:"mods"`
	EnemyMods     []leechCaseMod            `json:"enemyMods"`
	BaseCrit      leechNum                  `json:"baseCrit"`
	Accuracy      leechNum                  `json:"accuracy"`
	Effective     *bool                     `json:"effective"`
	Inevitable    *bool                     `json:"inevitable"`
	NewMods       []leechCaseMod            `json:"newMods"`
	Output        leechMap[leechNum]        `json:"output"`
	MainHand      leechMap[leechNum]        `json:"mainHand"`
	OffHand       leechMap[leechNum]        `json:"offHand"`
	Flags         leechMap[bool]            `json:"flags"`
	SkillData     leechMap[bool]            `json:"skillData"`
	Cannot        leechMap[bool]            `json:"cannot"`
	TotalHitAvg   leechNum                  `json:"totalHitAvg"`
	TotalCritAvg  leechNum                  `json:"totalCritAvg"`
	TotalCritMax  leechNum                  `json:"totalCritMax"`
	HitRate       leechNum                  `json:"hitRate"`
	IsAttack      *bool                     `json:"isAttack"`
	EnemyLevel    int                       `json:"enemyLevel"`
	Breakdown     *bool                     `json:"breakdown"`
	WantFlags     leechMap[*bool]           `json:"wantFlags"`
	WantBreakdown leechMap[json.RawMessage] `json:"wantBreakdown"`
}

func loadLeechCases(t *testing.T) []leechCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "offence_leech_luajit.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []leechCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

func sameLuaNumber(got, want float64) bool {
	if math.IsNaN(want) {
		return math.IsNaN(got)
	}
	if got == want {
		return true
	}
	return math.Abs(got-want) <= 1e-12*math.Max(1, math.Abs(want))
}

func leechModType(t *testing.T, s string) mod.Type {
	switch s {
	case "BASE":
		return mod.TypeBase
	case "INC":
		return mod.TypeIncrease
	case "MORE":
		return mod.TypeMore
	case "FLAG":
		return mod.TypeFlag
	case "OVERRIDE":
		return mod.TypeOverride
	}
	t.Fatalf("mod type %q", s)
	return ""
}

func leechCaseMods(t *testing.T, mods []leechCaseMod) []mod.Mod {
	out := make([]mod.Mod, 0, len(mods))
	for _, m := range mods {
		var built mod.Mod
		if m.Type == "FLAG" {
			built = FLAG(m.Name)
		} else {
			built = MOD(m.Name, leechModType(t, m.Type), m.Value.(float64))
		}
		if m.Crit {
			built = built.Tag(mod.Condition("CriticalStrike"))
		}
		out = append(out, built)
	}
	return out
}

func leechModList(t *testing.T, mods []leechCaseMod) *moddb.ModList {
	ml := moddb.NewModList()
	for _, m := range leechCaseMods(t, mods) {
		ml.AddMod(m)
	}
	return ml
}

func leechModDB(t *testing.T, mods []leechCaseMod) *moddb.ModDB {
	db := moddb.NewModDB()
	for _, m := range leechCaseMods(t, mods) {
		db.AddMod(m)
	}
	return db
}

func plainOutput(in leechMap[leechNum]) map[string]float64 {
	if in == nil {
		return nil
	}
	out := make(map[string]float64, len(in))
	for k, v := range in {
		out[k] = float64(v)
	}
	return out
}

func compareLeechOutput(t *testing.T, label string, got map[string]float64, wantRaw json.RawMessage, exhaustive bool) {
	t.Helper()
	var want map[string]leechNum
	if err := json.Unmarshal(wantRaw, &want); err != nil {
		t.Fatalf("%s: %v", label, err)
	}
	keys := make([]string, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		g, ok := got[k]
		if !ok {
			t.Errorf("%s: %s missing, want %v", label, k, float64(want[k]))
			continue
		}
		if !sameLuaNumber(g, float64(want[k])) {
			t.Errorf("%s: %s = %v, want %v", label, k, g, float64(want[k]))
		}
	}
	if exhaustive {
		for k, v := range got {
			if _, ok := want[k]; !ok {
				t.Errorf("%s: %s = %v, which PoB leaves nil", label, k, v)
			}
		}
	}
}

// luaBreakdown is one breakdown table: its array part, label and table columns.
type luaBreakdown struct {
	Lines   []string            `json:"lines"`
	Label   string              `json:"label"`
	ColList []BreakdownCol      `json:"colList"`
	RowList []map[string]string `json:"rowList"`
}

func (b *luaBreakdown) UnmarshalJSON(raw []byte) error {
	if strings.HasPrefix(strings.TrimSpace(string(raw)), "[") {
		if err := json.Unmarshal(raw, &b.Lines); err != nil {
			return fmt.Errorf("breakdown lines: %w", err)
		}
		return nil
	}
	type plain luaBreakdown
	if err := json.Unmarshal(raw, (*plain)(b)); err != nil {
		return fmt.Errorf("breakdown: %w", err)
	}
	return nil
}

func compareLeechBreakdown(t *testing.T, label string, got *Breakdown, want map[string]json.RawMessage) {
	t.Helper()
	for key, raw := range want {
		var w luaBreakdown
		if err := json.Unmarshal(raw, &w); err != nil {
			t.Fatalf("%s: %s: %v", label, key, err)
		}
		e := got.Entries[key]
		if e == nil {
			t.Errorf("%s: breakdown %s missing", label, key)
			continue
		}
		if strings.Join(e.Lines, "\n") != strings.Join(w.Lines, "\n") {
			t.Errorf("%s: breakdown %s lines\n got %q\nwant %q", label, key, e.Lines, w.Lines)
		}
		if e.Label != w.Label {
			t.Errorf("%s: breakdown %s label %q, want %q", label, key, e.Label, w.Label)
		}
		if len(e.ColList) != len(w.ColList) || len(e.RowList) != len(w.RowList) {
			t.Errorf("%s: breakdown %s table %d cols %d rows, want %d cols %d rows", label, key, len(e.ColList), len(e.RowList), len(w.ColList), len(w.RowList))
			continue
		}
		for i := range w.ColList {
			if e.ColList[i] != w.ColList[i] {
				t.Errorf("%s: breakdown %s col %d = %v, want %v", label, key, i, e.ColList[i], w.ColList[i])
			}
		}
		for i := range w.RowList {
			for k, v := range w.RowList[i] {
				if e.RowList[i][k] != v {
					t.Errorf("%s: breakdown %s row %d %s = %q, want %q", label, key, i, k, e.RowList[i][k], v)
				}
			}
			if len(e.RowList[i]) != len(w.RowList[i]) {
				t.Errorf("%s: breakdown %s row %d has %d cells, want %d", label, key, i, len(e.RowList[i]), len(w.RowList[i]))
			}
		}
	}
	for key := range got.Entries {
		if _, ok := want[key]; !ok {
			t.Errorf("%s: breakdown %s, which PoB leaves nil", label, key)
		}
	}
}

func TestOffenceLeechRollsMatchLua(t *testing.T) {
	n := 0
	for _, c := range loadLeechCases(t) {
		a := make([]float64, len(c.Args))
		for i, v := range c.Args {
			a[i] = float64(v)
		}
		switch c.Kind {
		case "roll":
			var want []leechNum
			mustNil(t, json.Unmarshal(c.Want, &want))
			e, f := getEffectiveRoll(a[0], a[1], a[2], a[3])
			if !sameLuaNumber(e, float64(want[0])) || !sameLuaNumber(f, float64(want[1])) {
				t.Errorf("getEffectiveRoll%v = %v, %v, want %v, %v", a, e, f, float64(want[0]), float64(want[1]))
			}
		case "instance":
			var want []leechNum
			mustNil(t, json.Unmarshal(c.Want, &want))
			e, inst, crit, roll := calcEffectiveInstanceRoll(a[0], a[1], a[2], a[3], a[4], a[5], a[6], true)
			if !sameLuaNumber(e, float64(want[0])) || !sameLuaNumber(inst, float64(want[1])) || !sameLuaNumber(crit, float64(want[2])) {
				t.Errorf("calcEffectiveInstanceRoll%v = %v, %v, %v, want %v", a, e, inst, crit, want)
			}
			if string(c.Roll) == "false" {
				if roll != nil {
					t.Errorf("calcEffectiveInstanceRoll%v rollData %+v, want nil", a, *roll)
				}
				break
			}
			var w leechCaseRoll
			mustNil(t, json.Unmarshal(c.Roll, &w))
			if roll == nil {
				t.Errorf("calcEffectiveInstanceRoll%v rollData nil, want %+v", a, w)
				break
			}
			got := leechRollData{critEffective: float64(w.CritEffective), nonCritEffective: float64(w.NonCritEffective), critRollFactor: float64(w.CritRollFactor),
				nonCritRollFactor: float64(w.NonCritRollFactor), critInstances: float64(w.CritInstances), nonCritRollInstances: float64(w.NonCritRollInstances)}
			for _, p := range [][2]float64{{roll.critEffective, got.critEffective}, {roll.nonCritEffective, got.nonCritEffective}, {roll.critRollFactor, got.critRollFactor},
				{roll.nonCritRollFactor, got.nonCritRollFactor}, {roll.critInstances, got.critInstances}, {roll.nonCritRollInstances, got.nonCritRollInstances}} {
				if !sameLuaNumber(p[0], p[1]) {
					t.Errorf("calcEffectiveInstanceRoll%v rollData %+v, want %+v", a, *roll, got)
					break
				}
			}
		case "flame":
			var want []leechNum
			mustNil(t, json.Unmarshal(c.Want, &want))
			ml := moddb.NewModList()
			if *c.Doubled {
				ml.AddMod(FLAG("BreachFlameEffectDoubled"))
			}
			g, m := purpleFlameChaosGainPerFlame(ml, nil, a[0], a[1], c.AffectsAllies != nil && *c.AffectsAllies)
			if g != float64(want[0]) || m != float64(want[1]) {
				t.Errorf("purpleFlameChaosGainPerFlame%v = %v, %v, want %v", a, g, m, want)
			}
		default:
			continue
		}
		n++
	}
	if n == 0 {
		t.Fatal("no roll cases")
	}
}

func TestOffenceCritChanceMatchesLua(t *testing.T) {
	n := 0
	for _, c := range loadLeechCases(t) {
		if c.Kind != "crit" {
			continue
		}
		n++
		skillModList := leechModList(t, c.Mods)
		cfg := &moddb.ListCfg{SkillCond: map[string]bool{}}
		output := map[string]float64{"AccuracyHitChance": float64(c.Accuracy)}
		actor := &Actor{ModDB: moddb.NewModDB(), Enemy: &Actor{ModDB: leechModDB(t, c.EnemyMods)}, Output: map[string]float64{}}
		activeSkill := &ActiveSkill{SkillModList: skillModList, SkillCfg: cfg, SkillData: map[string]any{}}
		h := &offenceHit{env: &Environment{ModeEffective: c.Effective != nil && *c.Effective}, actor: actor, activeSkill: activeSkill, skillFlags: map[string]bool{}, state: &offenceHitState{}}
		h.offenceCrit(&offencePass{source: &passSource{weapon: map[string]float64{"CritChance": float64(c.BaseCrit)}}, output: output, cfg: cfg})
		compareLeechOutput(t, c.Name, output, c.Want, false)

		var added []moddb.ModResult
		for _, r := range skillModList.Tabulate(mod.TypeMore, cfg, "CritMultiplier") {
			if r.Mod.GetSource() == "Tree:55135" {
				added = append(added, r)
			}
		}
		if len(added) != len(c.NewMods) {
			t.Errorf("%s: %d inevitable crit mods, want %d", c.Name, len(added), len(c.NewMods))
			continue
		}
		for i, w := range c.NewMods {
			if v := added[i].Mod.Value().Float(); v != w.Value.(float64) {
				t.Errorf("%s: less crit bonus %v, want %v", c.Name, v, w.Value)
			}
		}
	}
	if n == 0 {
		t.Fatal("no crit cases")
	}
}

func TestOffenceHandLeechMatchesLua(t *testing.T) {
	n := 0
	for _, c := range loadLeechCases(t) {
		if c.Kind != "hand" {
			continue
		}
		n++
		skillModList := leechModList(t, c.Mods)
		cfg := &moddb.ListCfg{SkillCond: map[string]bool{}}
		output := plainOutput(c.Output)
		skillData := map[string]any{}
		for k, v := range c.SkillData {
			skillData[k] = v
		}
		actor := &Actor{ModDB: moddb.NewModDB(), Enemy: &Actor{ModDB: leechModDB(t, c.EnemyMods)}, Output: output}
		activeSkill := &ActiveSkill{SkillModList: skillModList, SkillCfg: cfg, SkillData: skillData}
		actor.MainSkill = activeSkill
		canDeal := map[string]bool{}
		for _, damageType := range dmgTypeList {
			canDeal[damageType] = !c.Cannot[damageType]
		}
		h := &offenceHit{env: &Environment{}, actor: actor, activeSkill: activeSkill, skillFlags: map[string]bool(c.Flags), state: &offenceHitState{canDeal: canDeal}}
		pass := &offencePass{output: output, cfg: cfg}
		if c.Breakdown != nil && *c.Breakdown {
			pass.breakdown = newBreakdown(skillModList, output, actor)
		}
		h.offenceHandLeech(pass, float64(c.HitRate), float64(c.TotalHitAvg), float64(c.TotalCritAvg), float64(c.TotalCritMax))
		compareLeechOutput(t, c.Name, output, c.Want, true)
		if cfg.SkillCond["CriticalStrike"] {
			t.Errorf("%s: cfg.skillCond.CriticalStrike left true", c.Name)
		}
		if pass.breakdown != nil {
			compareLeechBreakdown(t, c.Name, pass.breakdown, c.WantBreakdown)
		}
	}
	if n == 0 {
		t.Fatal("no hand cases")
	}
}

func TestOffenceCombinedLeechMatchesLua(t *testing.T) {
	n := 0
	for _, c := range loadLeechCases(t) {
		if c.Kind != "combined" {
			continue
		}
		n++
		skillModList := leechModList(t, c.Mods)
		output := plainOutput(c.Output)
		skillData := map[string]any{}
		for k, v := range c.SkillData {
			skillData[k] = v
		}
		skillFlags := map[string]bool{}
		for k, v := range c.Flags {
			skillFlags[k] = v
		}
		actor := &Actor{ModDB: moddb.NewModDB(), Enemy: &Actor{ModDB: moddb.NewModDB()}, Output: output}
		activeSkill := &ActiveSkill{SkillModList: skillModList, SkillCfg: &moddb.ListCfg{}, SkillData: skillData}
		actor.MainSkill = activeSkill
		if c.Breakdown != nil && *c.Breakdown {
			actor.Breakdown = newBreakdown(skillModList, output, actor)
		}
		state := &offenceHitState{isAttack: c.IsAttack != nil && *c.IsAttack, mainHand: plainOutput(c.MainHand), offHand: plainOutput(c.OffHand)}
		h := &offenceHit{env: &Environment{EnemyLevel: c.EnemyLevel}, actor: actor, activeSkill: activeSkill, skillFlags: skillFlags, state: state}
		h.offenceLeechRates()
		compareLeechOutput(t, c.Name, output, c.Want, true)
		for _, flag := range []string{"leechLife", "leechES", "leechMana"} {
			want := c.WantFlags[flag] != nil && *c.WantFlags[flag]
			if skillFlags[flag] != want {
				t.Errorf("%s: skillFlags.%s = %v, want %v", c.Name, flag, skillFlags[flag], want)
			}
		}
		if actor.Breakdown != nil {
			compareLeechBreakdown(t, c.Name, actor.Breakdown, c.WantBreakdown)
		}
	}
	if n == 0 {
		t.Fatal("no combined cases")
	}
}

func mustNil(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
