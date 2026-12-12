package calculator2

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/data/poe2skills"
	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/moddb"
)

// triggerCase is one testdata/triggers_cases.json case, which testdata/triggers_oracle.lua builds the same way.
type triggerCase struct {
	Name      string                    `json:"name"`
	Mode      string                    `json:"mode"`
	WeaponSet int                       `json:"weaponSet"`
	Config    map[string]string         `json:"config"`
	ModDB     []triggerCaseMod          `json:"modDB"`
	Output    map[string]float64        `json:"output"`
	Breakdown bool                      `json:"breakdown"`
	Weapon1   string                    `json:"weapon1"`
	Weapon2   string                    `json:"weapon2"`
	Limited   []string                  `json:"limited"`
	Groups    []triggerCaseGroup        `json:"groups"`
	Gems      map[string]triggerCaseGem `json:"gems"`
	Main      string                    `json:"main"`
	Skills    []triggerCaseSkill        `json:"skills"`
}

type triggerCaseMod struct {
	Name   string          `json:"name"`
	Type   string          `json:"type"`
	Value  any             `json:"value"`
	Source string          `json:"source"`
	List   *triggerCaseMod `json:"list"`
}

type triggerCaseGroup struct {
	Key           string   `json:"key"`
	Slot          string   `json:"slot"`
	UsingSkillSet int      `json:"usingSkillSet"`
	Gems          []string `json:"gems"`
}

type triggerCaseGem struct {
	Triggered     bool    `json:"triggered"`
	TriggerChance float64 `json:"triggerChance"`
}

type triggerCaseSkill struct {
	Key          string           `json:"key"`
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	CastTime     *float64         `json:"castTime"`
	Group        string           `json:"group"`
	Gem          string           `json:"gem"`
	Types        []string         `json:"types"`
	Flags        map[string]bool  `json:"flags"`
	SkillData    map[string]any   `json:"skillData"`
	Mods         []triggerCaseMod `json:"mods"`
	Effects      []string         `json:"effects"`
	StatSetLabel string           `json:"statSetLabel"`
	TriggeredBy  *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Gem  string `json:"gem"`
	} `json:"triggeredBy"`
	Cached *struct {
		Speed         *float64           `json:"Speed"`
		HitSpeed      *float64           `json:"HitSpeed"`
		HitChance     *float64           `json:"HitChance"`
		CritChance    *float64           `json:"CritChance"`
		Output        map[string]float64 `json:"output"`
		MainHand      map[string]float64 `json:"mainHand"`
		OffHand       map[string]float64 `json:"offHand"`
		MainSkillData map[string]any     `json:"mainSkillData"`
		Mods          []triggerCaseMod   `json:"mods"`
	} `json:"cached"`
}

// triggerRow is one row testdata/triggers_oracle.lua writes; numbers PoB holds as inf or nan are strings.
type triggerRow struct {
	Name      string              `json:"name"`
	Output    map[string]any      `json:"output"`
	SkillData map[string]any      `json:"skillData"`
	AddedMods []map[string]any    `json:"addedMods"`
	Breakdown map[string][]string `json:"breakdown"`
}

func triggerTestMod(t *testing.T, m triggerCaseMod) mod.Mod {
	t.Helper()
	source := mod.Source(m.Source)
	if source == "" {
		source = "Test"
	}
	switch {
	case m.List != nil:
		return mod.NewList(m.Name, mod.ExtraSkillMod{Mod: triggerTestInnerMod(t, *m.List)}).Source(source)
	case m.Type == "FLAG":
		return newFlagMod(m.Name, source)
	}
	return newMod(m.Name, mod.Type(m.Type), m.Value.(float64), source)
}

func triggerTestInnerMod(t *testing.T, m triggerCaseMod) mod.Mod {
	t.Helper()
	return mod.NewFloat(m.Name, mod.Type(m.Type), m.Value.(float64))
}

func triggerTestModList(t *testing.T, mods []triggerCaseMod) *moddb.ModList {
	t.Helper()
	list := newModList()
	for _, m := range mods {
		list.AddMod(triggerTestMod(t, m))
	}
	return list
}

func cloneAnyMap(in map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneFloatMap(in map[string]float64) map[string]float64 {
	if in == nil {
		return nil
	}
	out := map[string]float64{}
	for k, v := range in {
		out[k] = v
	}
	return out
}

// buildTriggerCase builds the env, scope and main skill a case describes.
func buildTriggerCase(t *testing.T, c triggerCase) (*Environment, *triggerScope) {
	t.Helper()
	env := &Environment{Mode: c.Mode, WeaponSet: c.WeaponSet, ConfigInput: map[string]ConfigValue{}}
	if env.Mode == "" {
		env.Mode = "MAIN"
	}
	if env.WeaponSet == 0 {
		env.WeaponSet = 1
	}
	for k, v := range c.Config {
		env.ConfigInput[k] = ConfigValue{String: v, IsString: true}
	}
	env.ModDB = moddb.NewModDB()
	env.ModDB.Rules = kernelRules
	for _, m := range c.ModDB {
		env.ModDB.AddMod(triggerTestMod(t, m))
	}
	gems := map[string]*GemInstance{}
	for key, g := range c.Gems {
		gems[key] = &GemInstance{Triggered: g.Triggered, TriggerChance: g.TriggerChance}
	}
	groups := map[string]*SocketGroup{}
	for _, g := range c.Groups {
		group := &SocketGroup{Slot: g.Slot, UsingSkillSet: g.UsingSkillSet, GemList: []*GemInstance{}}
		for _, key := range g.Gems {
			group.GemList = append(group.GemList, gems[key])
		}
		groups[g.Key] = group
		env.SocketGroupList = append(env.SocketGroupList, group)
	}
	output := cloneFloatMap(c.Output)
	if output == nil {
		output = map[string]float64{}
	}
	player := &Actor{ModDB: env.ModDB, Output: output, WeaponData1Type: c.Weapon1, WeaponData2Type: c.Weapon2}
	if c.Breakdown {
		player.Breakdown = newBreakdown(env.ModDB, output, player)
	}
	env.Player = player
	skills := map[string]*ActiveSkill{}
	for _, s := range c.Skills {
		grantedEffect := &poe2skills.GrantedEffect{ID: s.ID, Name: s.Name}
		if s.CastTime != nil {
			grantedEffect.CastTime, grantedEffect.HasCastTime = *s.CastTime, true
		}
		flags := map[string]bool{}
		for k, v := range s.Flags {
			flags[k] = v
		}
		choice := &StatSetChoice{SkillFlags: flags}
		if s.StatSetLabel != "" {
			choice.StatSet = &poe2skills.StatSet{Label: s.StatSetLabel, HasLabel: true}
		}
		skill := &ActiveSkill{
			ActiveEffect: &GemEffect{GrantedEffect: grantedEffect, SrcInstance: gems[s.Gem], StatSet: choice},
			SkillTypes:   map[string]bool{},
			SkillData:    cloneAnyMap(s.SkillData),
			SkillModList: triggerTestModList(t, s.Mods),
			SkillCfg:     &moddb.ListCfg{},
			SocketGroup:  groups[s.Group],
		}
		for _, name := range s.Types {
			skill.SkillTypes[name] = true
		}
		for _, key := range s.Effects {
			skill.EffectList = append(skill.EffectList, &GemEffect{SrcInstance: gems[key]})
		}
		if s.TriggeredBy != nil {
			skill.TriggeredBy = &GemEffect{GrantedEffect: &poe2skills.GrantedEffect{ID: s.TriggeredBy.ID, Name: s.TriggeredBy.Name}, SrcInstance: gems[s.TriggeredBy.Gem]}
		}
		skills[s.Key] = skill
		player.ActiveSkillList = append(player.ActiveSkillList, skill)
	}
	player.MainSkill = skills[c.Main]
	scope := newTriggerScope()
	if c.Limited != nil {
		scope.limitedSkills = map[string]bool{}
		for _, key := range c.Limited {
			scope.limitedSkills[cacheSkillUUID(skills[key], env)] = true
		}
	}
	for _, s := range c.Skills {
		cached := s.Cached
		if cached == nil {
			continue
		}
		sourceActor := &Actor{Output: cloneFloatMap(cached.Output), OutputMainHand: cloneFloatMap(cached.MainHand), OutputOffHand: cloneFloatMap(cached.OffHand),
			MainSkill: &ActiveSkill{SkillData: cloneAnyMap(cached.MainSkillData)}}
		if sourceActor.Output == nil {
			sourceActor.Output = map[string]float64{}
		}
		entry := &cachedSkillData{
			ActiveSkill: &ActiveSkill{SkillModList: triggerTestModList(t, cached.Mods), SkillCfg: &moddb.ListCfg{}, SkillData: cloneAnyMap(skills[s.Key].SkillData)},
			Env:         &Environment{Player: sourceActor},
		}
		for _, f := range []struct {
			v   *float64
			out *float64
			has *bool
		}{{cached.Speed, &entry.Speed, &entry.hasSpeed}, {cached.HitSpeed, &entry.HitSpeed, &entry.hasHitSpeed}, {cached.HitChance, &entry.HitChance, &entry.hasHitChance}, {cached.CritChance, &entry.CritChance, &entry.hasCritChance}} {
			if f.v != nil {
				*f.out, *f.has = *f.v, true
			}
		}
		scope.cachedData[cacheSkillUUID(skills[s.Key], env)] = entry
	}
	return env, scope
}

func loadTriggerCases(t *testing.T) []triggerCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "triggers_cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []triggerCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

func loadTriggerRows(t *testing.T) map[string]triggerRow {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "triggers_pob.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows := map[string]triggerRow{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		var row triggerRow
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		rows[row.Name] = row
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return rows
}

// triggerNumber is a row number as Go holds it: inf and nan come as strings.
func triggerNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		switch x {
		case "inf":
			return math.Inf(1), true
		case "-inf":
			return math.Inf(-1), true
		case "nan", "-nan":
			return math.NaN(), true
		}
	}
	return 0, false
}

func triggerNumbersEqual(a, b float64) bool {
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.IsNaN(a) && math.IsNaN(b)
	}
	if a == b {
		return true
	}
	return math.Abs(a-b) <= 1e-12*math.Max(math.Abs(a), math.Abs(b))
}

func triggerValuesEqual(want, got any) bool {
	if wn, ok := triggerNumber(want); ok {
		gn, ok := got.(float64)
		return ok && triggerNumbersEqual(wn, gn)
	}
	return want == got
}

// The Go calcs.triggers leaves the outputs, skill data, granted mods and breakdowns PoB-PoE2's does on every case.
func TestTriggersMatchPoB(t *testing.T) {
	rows := loadTriggerRows(t)
	cases := loadTriggerCases(t)
	if len(rows) != len(cases) {
		t.Fatalf("%d cases, %d PoB rows", len(cases), len(rows))
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			want, ok := rows[c.Name]
			if !ok {
				t.Fatalf("no PoB row")
			}
			env, scope := buildTriggerCase(t, c)
			main := env.Player.MainSkill
			modCount := len(main.SkillModList.Mods())
			triggers(env, scope, env.Player)

			for k, w := range want.Output {
				g, ok := env.Player.Output[k]
				if !ok || !triggerValuesEqual(w, g) {
					t.Errorf("output.%s = %v (set %v), PoB %v", k, g, ok, w)
				}
			}
			for k, g := range env.Player.Output {
				if _, ok := want.Output[k]; !ok {
					t.Errorf("output.%s = %v, PoB has none", k, g)
				}
			}
			for _, k := range []string{"triggered", "triggerRate", "triggerSourceUUID", "triggerOverlapsDuration", "ignoresTickRate"} {
				w, wok := want.SkillData[k]
				g, gok := main.SkillData[k]
				if wok != gok || wok && !triggerValuesEqual(w, g) {
					t.Errorf("skillData.%s = %v (set %v), PoB %v (set %v)", k, g, gok, w, wok)
				}
			}
			added := main.SkillModList.Mods()[modCount:]
			if len(added) != len(want.AddedMods) {
				t.Fatalf("%d mods added, PoB %d", len(added), len(want.AddedMods))
			}
			for i, m := range added {
				w := want.AddedMods[i]
				if m.Name() != w["name"] || string(m.Type()) != w["type"] || string(m.GetSource()) != w["source"] || !triggerValuesEqual(w["value"], m.Value().Float()) {
					t.Errorf("added mod %d = %s %s %v %s, PoB %v", i, m.Name(), m.Type(), m.Value().Float(), m.GetSource(), w)
				}
			}
			var gotBreakdown map[string]*BreakdownEntry
			if env.Player.Breakdown != nil {
				gotBreakdown = env.Player.Breakdown.Entries
			}
			for k, w := range want.Breakdown {
				g := gotBreakdown[k]
				if g == nil {
					t.Errorf("breakdown.%s missing, PoB %q", k, w)
					continue
				}
				if strings.Join(g.Lines, "\n") != strings.Join(w, "\n") {
					t.Errorf("breakdown.%s =\n%s\nPoB\n%s", k, strings.Join(g.Lines, "\n"), strings.Join(w, "\n"))
				}
			}
			for k := range gotBreakdown {
				if _, ok := want.Breakdown[k]; !ok {
					t.Errorf("breakdown.%s set, PoB has none", k)
				}
			}
		})
	}
}

// The committed rows are what testdata/triggers_oracle.lua writes from PoB-PoE2; CORPUS=true runs it. A pin whose
// CalcTriggers.lua predates the meta gem rewrite has no calcs.triggers for these cases.
func TestTriggersOracleIsCurrent(t *testing.T) {
	if os.Getenv("CORPUS") != "true" {
		t.Skip("CORPUS=true runs PoB-PoE2")
	}
	pob, luajit := pobPoE2Probe(t)
	source, err := os.ReadFile(filepath.Join(pob, "src", "Modules", "CalcTriggers.lua")) //nolint:gosec // the pinned checkout
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(source, []byte("local function metaGemTriggerHandler")) {
		t.Skipf("SKIP: %s predates the CalcTriggers.lua these cases grade", pob)
	}
	probe, err := filepath.Abs(filepath.Join("testdata", "triggers_oracle.lua"))
	if err != nil {
		t.Fatal(err)
	}
	cases, err := filepath.Abs(filepath.Join("testdata", "triggers_cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "triggers.jsonl")
	cmd := exec.CommandContext(context.Background(), "setarch", "-R", luajit, probe, out, cases)
	cmd.Dir = filepath.Join(pob, "src")
	cmd.Env = append(os.Environ(),
		"LUA_PATH="+pob+"/runtime/lua/?.lua;"+pob+"/runtime/lua/?/init.lua;"+pob+"/.luarocks/share/lua/5.1/?.lua;"+pob+"/.luarocks/share/lua/5.1/?/init.lua;;",
		"LUA_CPATH="+pob+"/.luarocks/lib/lua/5.1/?.so;;")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("the trigger oracle failed: %v\n%s", err, stderr.String())
	}
	got, err := os.ReadFile(out) //nolint:gosec // the test's own temp dir
	if err != nil {
		t.Fatal(err)
	}
	if recordPoE2Oracle(t, filepath.Join("testdata", "triggers_pob.jsonl"), got) {
		return
	}
	want, err := os.ReadFile(filepath.Join("testdata", "triggers_pob.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("testdata/triggers_pob.jsonl is stale; PoB-PoE2 now writes:\n%s", got)
	}
}
