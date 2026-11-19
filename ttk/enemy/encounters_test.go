package enemy

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/builds"
	"github.com/Vilsol/go-pob/pob"
)

func ptr[T any](v T) *T { return &v }

// hostileName exercises every character the build file or Path of Building's XML reader treats specially.
const hostileName = "\"Uber\" Elder's <pack> & ^1red\tline\nbreak"

func sampleEncounters() []Encounter {
	return []Encounter{
		{
			Name:     "Uber Elder",
			Enemy:    Enemy{Stock: "uber-elder-uber"},
			Settings: Settings{Start: "cold"},
		},
		{
			Name: hostileName,
			Enemy: Enemy{
				Stock: "monster", Level: 83, Rarity: Rare.String(), MapBoss: ptr(false),
				Custom: &Custom{Name: "Tanky rare", Life: ptr(412_345.5), Resistances: &Resistances{Fire: 75, Cold: 40, Lightning: 40, Chaos: 20}},
			},
			Mods:     []string{"MonsterIncreasedLife1", "MonsterModMagmaBarrier"},
			Settings: Settings{Start: "warm", ActionDelay: 0.05, ReactionTime: 0.2, Count: 7, TargetsPerAction: 2.5},
		},
		{
			Name:  "Custom dummy",
			Enemy: Enemy{Level: 85, Rarity: Unique.String(), Custom: &Custom{Name: "Dummy", Life: ptr(1e9), EnergyShield: ptr(0.0), Armour: ptr(0.0), Evasion: ptr(0.0), AilmentThreshold: ptr(5e6)}},
		},
	}
}

func TestEncodeIsOneNonEmptyLine(t *testing.T) {
	s, err := Encode(sampleEncounters())
	if err != nil {
		t.Fatal(err)
	}
	if s == "" || strings.ContainsAny(s, "\r\n\t") {
		t.Fatalf("encoded list is empty or spans lines: %q", s)
	}
	got, err := Decode(s)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, sampleEncounters()) {
		t.Errorf("decode(encode) changed the list:\n%+v\n%+v", got, sampleEncounters())
	}
}

func TestDecodeRefusesANewerFormat(t *testing.T) {
	if _, err := Decode(`{"v":2,"encounters":[]}`); err == nil {
		t.Error("a list in a newer format decoded")
	}
}

// twoSetBuild is an empty build with a second config set active and a different list in each.
func twoSetBuild(t *testing.T) *pob.PathOfBuilding {
	t.Helper()
	b := builds.EmptyBuild()
	b.SetConfigOption(pob.Input{Name: "enemyIsBoss", String: ptr("Pinnacle")})
	second := b.NewConfigSet("Mapping")
	all := sampleEncounters()
	if err := SaveEncounters(b, 1, all[:1]); err != nil {
		t.Fatal(err)
	}
	if err := SaveEncounters(b, second, all[1:]); err != nil {
		t.Fatal(err)
	}
	b.SetActiveConfigSet(second)
	return b
}

func assertLists(t *testing.T, b *pob.PathOfBuilding) {
	t.Helper()
	all := sampleEncounters()
	for id, want := range map[int][]Encounter{1: all[:1], 2: all[1:]} {
		got, err := LoadEncounters(b, id)
		if err != nil {
			t.Fatalf("config set %d: %v", id, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("config set %d:\n got %+v\nwant %+v", id, got, want)
		}
	}
}

func TestEncountersSurviveSaveAndLoad(t *testing.T) {
	b := twoSetBuild(t)
	raw, err := builds.SerializeBuild(b)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(raw), `name="`+pob.EncountersInput+`"`); n != 2 {
		t.Errorf("%d encounter inputs written, want one per config set", n)
	}
	loaded, err := builds.ParseBuild(raw)
	if err != nil {
		t.Fatal(err)
	}
	assertLists(t, loaded)

	loaded.SetActiveConfigSet(1)
	assertLists(t, loaded)
}

func TestMapIndexSurvivesSaveAndLoad(t *testing.T) {
	b := twoSetBuild(t)
	list := append(sampleEncounters(), Encounter{
		Name: "Map run",
		Map:  []MapLine{{Kind: "pack", Encounter: hostileName, Count: 12, Travel: 4.5}, {Kind: "boss", Encounter: "Uber Elder", Count: 1}, {Kind: "travel", Travel: 30}},
	})
	if err := SaveEncounters(b, 2, list); err != nil {
		t.Fatal(err)
	}
	raw, err := builds.SerializeBuild(b)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := builds.ParseBuild(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := LoadEncounters(loaded, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, list) {
		t.Errorf("a map index changed through save and load:\n got %+v\nwant %+v", got, list)
	}
}

func TestEmptyListRemovesTheInput(t *testing.T) {
	b := twoSetBuild(t)
	if err := SaveEncounters(b, 2, nil); err != nil {
		t.Fatal(err)
	}
	for _, in := range b.Config.Inputs {
		if in.Name == pob.EncountersInput {
			t.Fatalf("an empty list left %q", *in.String)
		}
	}
}

func TestResetConfigOptionsKeepsEncounters(t *testing.T) {
	b := twoSetBuild(t)
	b.ResetConfigOptions()
	got, err := LoadEncounters(b, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Errorf("reset left %d encounters, want 2", len(got))
	}
}

func TestDuplicatingAConfigSetCarriesItsList(t *testing.T) {
	b := twoSetBuild(t)
	copied := b.CopyConfigSet(2, "Mapping copy")
	got, err := LoadEncounters(b, copied)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, sampleEncounters()[1:]) {
		t.Errorf("the duplicated set holds %+v", got)
	}
}

func TestCopyEncountersFromAnotherSet(t *testing.T) {
	b := twoSetBuild(t)
	added, err := CopyEncounters(b, 2, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{hostileName, "Custom dummy"}; !reflect.DeepEqual(added, want) {
		t.Errorf("copied %q, want %q", added, want)
	}
	added, err = CopyEncounters(b, 2, 1, []string{"Custom dummy"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Custom dummy (2)"}; !reflect.DeepEqual(added, want) {
		t.Errorf("copied %q, want %q", added, want)
	}
	added, err = CopyEncounters(b, 2, 1, []string{"Custom dummy"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Custom dummy (3)"}; !reflect.DeepEqual(added, want) {
		t.Errorf("copied %q, want %q", added, want)
	}

	dst, err := LoadEncounters(b, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(dst) != 5 {
		t.Fatalf("set 1 holds %d encounters, want 5", len(dst))
	}
	*dst[1].Enemy.Custom.Life = 1
	dst[1].Mods[0] = "changed"
	if err := SaveEncounters(b, 1, dst); err != nil {
		t.Fatal(err)
	}
	src, err := LoadEncounters(b, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(src, sampleEncounters()[1:]) {
		t.Errorf("editing a copy changed the source set: %+v", src)
	}
}

// The input name must not be one of Path of Building's config variables; the MCP server's option
// list is ConfigOptions.lua's, written from the pinned PoB.
func TestEncountersInputIsNoConfigOption(t *testing.T) {
	raw, err := os.ReadFile("../../mcp/config_options.json")
	if err != nil {
		t.Fatal(err)
	}
	var options []struct {
		Var string `json:"var"`
	}
	if err := json.Unmarshal(raw, &options); err != nil {
		t.Fatal(err)
	}
	vars := 0
	for _, o := range options {
		if o.Var == "" {
			continue
		}
		vars++
		if strings.EqualFold(o.Var, pob.EncountersInput) {
			t.Errorf("%q is a Path of Building config variable", o.Var)
		}
	}
	if vars < 100 {
		t.Fatalf("read only %d config variables; the option list did not load", vars)
	}
}

const (
	pobLoadFixture = "testdata/encounters-go-pob.xml"
	pobSaveFixture = "testdata/encounters-pob-saved.xml"
)

// TestPoBLoadFixtureIsCurrent: the build testdata/pob_load_save.lua feeds the pinned Path of
// Building; ENCOUNTERS_WRITE_FIXTURE=1 rewrites it.
func TestPoBLoadFixtureIsCurrent(t *testing.T) {
	raw, err := builds.SerializeBuild(twoSetBuild(t))
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("ENCOUNTERS_WRITE_FIXTURE") == "1" {
		if err := os.WriteFile(pobLoadFixture, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	committed, err := os.ReadFile(pobLoadFixture)
	if err != nil {
		t.Fatal(err)
	}
	if string(committed) != string(raw) {
		t.Errorf("%s is stale; rewrite it with ENCOUNTERS_WRITE_FIXTURE=1 and re-run the PoB load and save", pobLoadFixture)
	}
}

// TestEncountersSurvivePoBLoadAndSave reads what the pinned Path of Building's SaveDB wrote after
// loading the go-pob fixture.
func TestEncountersSurvivePoBLoadAndSave(t *testing.T) {
	saved, err := os.ReadFile(pobSaveFixture)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(saved), `name="`+pob.EncountersInput+`"`); n != 2 {
		t.Errorf("PoB wrote %d encounter inputs, want one per config set", n)
	}
	b, err := builds.ParseBuild(saved)
	if err != nil {
		t.Fatal(err)
	}
	assertLists(t, b)
}
