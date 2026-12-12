package calculator2

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/pob2"
)

type threeWeaponSetsOracle struct {
	WeaponSet      int    `json:"weaponSet"`
	WeaponSetCount int    `json:"weaponSetCount"`
	MainSkill      string `json:"mainSkill"`
	Groups         []struct {
		Set1  bool   `json:"set1"`
		Set2  bool   `json:"set2"`
		Set3  bool   `json:"set3"`
		Label string `json:"label"`
	} `json:"groups"`
	Outputs  map[string]float64 `json:"outputs"`
	Points   [4]int             `json:"points"`
	Warnings []string           `json:"warnings"`
}

// A build on its third weapon set imports, calculates and exports as PoB-PoE2 does: testdata/three_weapon_sets_pob.json
// and three_weapon_sets_pob_saved.xml are what testdata/three_weapon_sets_oracle.lua writes from the pinned PoB-PoE2.
func TestThreeWeaponSetsMatchPoB(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "three_weapon_sets_pob.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want threeWeaponSetsOracle
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	xml, err := os.ReadFile(filepath.Join("testdata", "three_weapon_sets.xml"))
	if err != nil {
		t.Fatal(err)
	}
	build, err := pob2.ParseBuild(xml)
	if err != nil {
		t.Fatal(err)
	}
	tree := loadTestTree(t)
	items := NewItemsTab(build, tree, nil)
	env, err := BuildOutput(build, Options{Tree: tree, Items: items})
	if err != nil {
		t.Fatal(err)
	}

	if env.WeaponSet != want.WeaponSet || items.GetWeaponSetCount(env.ModDB) != want.WeaponSetCount {
		t.Errorf("weapon set %d of %d, PoB-PoE2 %d of %d", env.WeaponSet, items.GetWeaponSetCount(env.ModDB), want.WeaponSet, want.WeaponSetCount)
	}
	if env.Player.MainSkill == nil || env.Player.MainSkill.ActiveEffect.GrantedEffect.ID != want.MainSkill {
		t.Errorf("main skill %v, PoB-PoE2 %s", env.Player.MainSkill, want.MainSkill)
	}
	if len(env.SocketGroupList) != len(want.Groups) {
		t.Fatalf("%d groups, PoB-PoE2 %d", len(env.SocketGroupList), len(want.Groups))
	}
	for i, g := range want.Groups {
		group := env.SocketGroupList[i]
		if label := weaponSetLabel(env, group); group.Set1 != g.Set1 || group.Set2 != g.Set2 || group.Set3 != g.Set3 || label != g.Label {
			t.Errorf("group %d: sets %v/%v/%v %q, PoB-PoE2 %v/%v/%v %q", i+1, group.Set1, group.Set2, group.Set3, label, g.Set1, g.Set2, g.Set3, g.Label)
		}
	}
	for key, v := range want.Outputs {
		if got := env.Player.Output[key]; math.Abs(got-v) > 1e-6*math.Max(1, math.Abs(v)) {
			t.Errorf("%s %v, PoB-PoE2 %v", key, got, v)
		}
	}
	used, _, _, _, ws1, ws2, ws3 := env.Spec.CountAllocNodes()
	if got := [4]int{used, ws1, ws2, ws3}; got != want.Points {
		t.Errorf("points used, weapon sets 1-3: %v, PoB-PoE2 %v", got, want.Points)
	}
	var warnings []string
	for _, line := range EstimatePlayerProgress(env.Spec, env.Player.Output, items.GetWeaponSetCount(env.ModDB)).Warnings {
		if strings.Contains(strings.ToLower(line), "weapon set") {
			warnings = append(warnings, line)
		}
	}
	if !reflect.DeepEqual(warnings, want.Warnings) {
		t.Errorf("weapon set warnings %q, PoB-PoE2 %q", warnings, want.Warnings)
	}

	items.Save(build)
	exported, err := pob2.SerializeBuild(build)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pob2.ParseBuild(exported)
	if err != nil {
		t.Fatal(err)
	}
	savedRaw, err := os.ReadFile(filepath.Join("testdata", "three_weapon_sets_pob_saved.xml"))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := pob2.ParseBuild(savedRaw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Items.UseSecondWeaponSet != nil || got.Items.WeaponSet == nil || *got.Items.WeaponSet != *saved.Items.WeaponSet {
		t.Errorf("exported Items weaponSet %v useSecondWeaponSet %v, PoB-PoE2 %v", got.Items.WeaponSet, got.Items.UseSecondWeaponSet, *saved.Items.WeaponSet)
	}
	gotSet, savedSet := got.Items.ItemSets[0], saved.Items.ItemSets[0]
	if gotSet.UseSecondWeaponSet != nil || gotSet.WeaponSet == nil || *gotSet.WeaponSet != *savedSet.WeaponSet {
		t.Errorf("exported ItemSet weaponSet %v, PoB-PoE2 %v", gotSet.WeaponSet, *savedSet.WeaponSet)
	}
	slotItems := func(set pob2.ItemSet) map[string]int {
		out := map[string]int{}
		for _, s := range set.Slots {
			if s.ItemID != 0 {
				out[s.Name] = s.ItemID
			}
		}
		return out
	}
	if a, b := slotItems(gotSet), slotItems(savedSet); !reflect.DeepEqual(a, b) {
		t.Errorf("exported slots %v, PoB-PoE2 %v", a, b)
	}
	sets := func(b *pob2.PathOfBuilding2) [][3]bool {
		out := make([][3]bool, 0, len(b.Skills.SkillSets[0].Skills))
		for i := range b.Skills.SkillSets[0].Skills {
			s1, s2, s3 := loadSocketGroupSets(&b.Skills.SkillSets[0].Skills[i])
			out = append(out, [3]bool{s1, s2, s3})
		}
		return out
	}
	if a, b := sets(got), sets(saved); !reflect.DeepEqual(a, b) {
		t.Errorf("exported group sets %v, PoB-PoE2 %v", a, b)
	}
	gotSpec, savedSpec := got.Tree.Specs[0], saved.Tree.Specs[0]
	if gotSpec.WeaponSet3 == nil || gotSpec.WeaponSet3.Nodes != savedSpec.WeaponSet3.Nodes || gotSpec.WeaponSet2 != nil {
		t.Errorf("exported WeaponSet3 %+v WeaponSet2 %+v, PoB-PoE2 %+v", gotSpec.WeaponSet3, gotSpec.WeaponSet2, savedSpec.WeaponSet3)
	}
}

// The committed references are what testdata/three_weapon_sets_oracle.lua writes from the pinned PoB-PoE2; CORPUS=true
// runs it.
func TestThreeWeaponSetsOracleIsCurrent(t *testing.T) {
	if os.Getenv("CORPUS") != "true" {
		t.Skip("CORPUS=true runs PoB-PoE2")
	}
	pob, luajit := pobPoE2Probe(t)
	abs := func(name string) string {
		p, err := filepath.Abs(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	dir := t.TempDir()
	out, saved := filepath.Join(dir, "out.json"), filepath.Join(dir, "saved.xml")
	cmd := exec.CommandContext(context.Background(), "setarch", "-R", luajit, abs("three_weapon_sets_oracle.lua"), out, saved, abs("three_weapon_sets.xml"))
	cmd.Dir = filepath.Join(pob, "src")
	rocks := os.Getenv("POB2_LUAROCKS")
	if rocks == "" {
		rocks = pob + "/.luarocks"
	}
	cmd.Env = append(os.Environ(),
		"LUA_PATH="+pob+"/runtime/lua/?.lua;"+pob+"/runtime/lua/?/init.lua;"+rocks+"/share/lua/5.1/?.lua;"+rocks+"/share/lua/5.1/?/init.lua;;",
		"LUA_CPATH="+rocks+"/lib/lua/5.1/?.so;;")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("the three weapon sets oracle failed: %v\n%s", err, stderr.String())
	}
	for _, pair := range [][2]string{{out, "three_weapon_sets_pob.json"}, {saved, "three_weapon_sets_pob_saved.xml"}} {
		got, err := os.ReadFile(pair[0])
		if err != nil {
			t.Fatal(err)
		}
		if recordPoE2Oracle(t, abs(pair[1]), got) {
			continue
		}
		want, err := os.ReadFile(abs(pair[1]))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("testdata/%s is stale; PoB-PoE2 now writes:\n%s", pair[1], got)
		}
	}
}
