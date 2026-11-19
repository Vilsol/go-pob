package api

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/builds"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/result"
)

func ptr[T any](v T) *T { return &v }

func uberElder() enemy.Encounter {
	return enemy.Encounter{Name: "Uber Elder", Enemy: enemy.Enemy{Stock: "uber-elder-uber"}}
}

func rarePack() enemy.Encounter {
	return enemy.Encounter{
		Name:     "T16 rares",
		Enemy:    enemy.Enemy{Stock: "monster", Level: 83, Rarity: "rare", Custom: &enemy.Custom{Life: ptr(4e5)}},
		Mods:     []string{"MonsterIncreasedLife1"},
		Settings: enemy.Settings{Count: 6, TargetsPerAction: 2.6, ActionDelay: 0.05},
	}
}

func names(t *testing.T, line string) []string {
	t.Helper()
	list, err := Encounters(line)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(list))
	for _, e := range list {
		out = append(out, e.Name)
	}
	return out
}

func musts(t *testing.T) func(Edit, error) Edit {
	t.Helper()
	return func(e Edit, err error) Edit {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
}

func TestEncounterOperations(t *testing.T) {
	must := musts(t)
	line := must(CreateEncounter("", uberElder())).Line
	line = must(CreateEncounter(line, rarePack())).Line
	added := must(CreateEncounter(line, uberElder()))
	if added.Names[0] != "Uber Elder (2)" || added.Action != "Added encounter Uber Elder (2)" {
		t.Fatalf("a used name gets the copy's suffix: %+v", added)
	}
	line = added.Line
	if got := names(t, line); !reflect.DeepEqual(got, []string{"Uber Elder", "T16 rares", "Uber Elder (2)"}) {
		t.Fatalf("create appends: %v", got)
	}

	moved := must(MoveEncounter(line, 2, 0))
	if got := names(t, moved.Line); !reflect.DeepEqual(got, []string{"Uber Elder (2)", "Uber Elder", "T16 rares"}) {
		t.Fatalf("move: %v", got)
	}
	line = moved.Line

	renamed := rarePack()
	renamed.Name = "Uber Elder"
	upd := must(UpdateEncounter(line, 2, renamed))
	if upd.Names[0] != "Uber Elder (3)" || !strings.HasPrefix(upd.Action, "Renamed encounter T16 rares") {
		t.Fatalf("update to a used name: %+v", upd)
	}
	same := must(UpdateEncounter(line, 1, uberElder()))
	if same.Names[0] != "Uber Elder" || same.Action != "Edited encounter Uber Elder" {
		t.Fatalf("an update keeps its own name: %+v", same)
	}

	del := must(DeleteEncounter(line, 0))
	if got := names(t, del.Line); !reflect.DeepEqual(got, []string{"Uber Elder", "T16 rares"}) {
		t.Fatalf("delete: %v", got)
	}
	empty := must(DeleteEncounter(must(DeleteEncounter(del.Line, 0)).Line, 0))
	if empty.Line != "" {
		t.Fatalf("an empty list is stored as no input: %q", empty.Line)
	}

	for _, bad := range []func() (Edit, error){
		func() (Edit, error) { return UpdateEncounter(line, 3, uberElder()) },
		func() (Edit, error) { return DeleteEncounter(line, -1) },
		func() (Edit, error) { return MoveEncounter(line, 0, 3) },
		func() (Edit, error) { return CreateEncounter("{", uberElder()) },
	} {
		if _, err := bad(); err == nil {
			t.Fatal("an out-of-range index or a broken list must refuse")
		}
	}
}

func TestCopyEncountersMatchesCopyBetweenSets(t *testing.T) {
	must := musts(t)
	from := must(CreateEncounter(must(CreateEncounter("", uberElder())).Line, rarePack())).Line
	to := must(CreateEncounter("", uberElder())).Line

	some := must(CopyEncounters(from, to, []string{"Uber Elder"}))
	if got := names(t, some.Line); !reflect.DeepEqual(got, []string{"Uber Elder", "Uber Elder (2)"}) || some.Action != "Copied encounter Uber Elder (2)" {
		t.Fatalf("copy some: %v %+v", got, some)
	}
	all := must(CopyEncounters(from, "", nil))
	if got := names(t, all.Line); !reflect.DeepEqual(got, []string{"Uber Elder", "T16 rares"}) || all.Action != "Copied 2 encounters" {
		t.Fatalf("copy all into an empty set: %v %+v", got, all)
	}

	// the same copy through the build, as enemy.CopyEncounters does it
	b := builds.EmptyBuild()
	b.NewConfigSet("Second")
	b.SetEncounterList(1, to)
	b.SetEncounterList(2, from)
	if _, err := enemy.CopyEncounters(b, 2, 1, []string{"Uber Elder"}); err != nil {
		t.Fatal(err)
	}
	if b.EncounterList(1) != some.Line {
		t.Fatalf("line copy and build copy differ:\n%s\n%s", b.EncounterList(1), some.Line)
	}
}

func TestRequestAndSummary(t *testing.T) {
	boss := Request(uberElder())
	if boss.Kind != result.KindBoss || boss.Start != result.StartCold || boss.Enemy.ID != "uber-elder-uber" || boss.Pack != nil {
		t.Fatalf("boss request: %+v", boss)
	}
	pack := Request(rarePack())
	if pack.Kind != result.KindPack || pack.Start != result.StartWarm || pack.Pack == nil || pack.Pack.TargetsPerAction != 3 || pack.Pack.Members[0].Count != 6 {
		t.Fatalf("pack request: %+v %+v", pack, pack.Pack)
	}
	if !reflect.DeepEqual(pack.Enemy.Overrides, []result.Override{{Key: "life", Value: 4e5}}) {
		t.Fatalf("custom values become overrides: %+v", pack.Enemy.Overrides)
	}

	s := Summarize(uberElder())
	if !reflect.DeepEqual(s.Tags, []string{"70% less taken"}) || len(s.Settings) != 0 {
		t.Fatalf("an uber fight with default settings: %+v", s)
	}
	warm := uberElder()
	warm.Settings.Start = "warm"
	if got := Summarize(warm).Settings; !reflect.DeepEqual(got, []string{"warm start"}) {
		t.Fatalf("a start that is not the kind's default is a setting: %v", got)
	}
	cold := uberElder()
	cold.Settings.Start = "cold"
	if got := Summarize(cold).Settings; len(got) != 0 {
		t.Fatalf("the default start is no setting: %v", got)
	}
	if got := Summarize(rarePack()).Settings; !reflect.DeepEqual(got, []string{"action delay 0.05 s", "6 enemies", "3 targets per action"}) {
		t.Fatalf("pack settings: %v", got)
	}
}

func boardOf(t *testing.T, b *pob.PathOfBuilding) Board {
	t.Helper()
	board, err := ReadBoard(b, "data", "engine")
	if err != nil {
		t.Fatal(err)
	}
	return board
}

func TestFingerprints(t *testing.T) {
	must := musts(t)
	b := builds.EmptyBuild()
	b.NewConfigSet("Second")
	b.SetEncounterList(0, must(CreateEncounter(must(CreateEncounter("", uberElder())).Line, rarePack())).Line)
	base := boardOf(t, b)
	if len(base.Rows) != 2 || !base.Rows[0].Saved || base.Rows[0].Fingerprint.Data != "data" || base.Rows[0].Fingerprint.Engine != "engine" {
		t.Fatalf("board rows: %+v", base.Rows)
	}

	b.SetEncounterList(2, must(CreateEncounter("", rarePack())).Line)
	b.SetNotes("notes do not change a result")
	b.SetEncounterList(0, must(UpdateEncounter(b.EncounterList(0), 1, rarePack())).Line)
	if got := boardOf(t, b).Build; got != base.Build {
		t.Fatal("encounter lists and notes must not move the build fingerprint")
	}

	renamed := uberElder()
	renamed.Name = "Renamed"
	b.SetEncounterList(0, must(UpdateEncounter(b.EncounterList(0), 0, renamed)).Line)
	after := boardOf(t, b)
	if after.Rows[0].Fingerprint != base.Rows[0].Fingerprint || after.Rows[0].Seed != base.Rows[0].Seed {
		t.Fatal("a rename keeps the fingerprint and the seed")
	}

	edited := renamed
	edited.Settings.Start = "warm"
	b.SetEncounterList(0, must(UpdateEncounter(b.EncounterList(0), 0, edited)).Line)
	warm := boardOf(t, b).Rows[0].Fingerprint
	if warm.Encounter == base.Rows[0].Fingerprint.Encounter || warm.Enemy != base.Rows[0].Fingerprint.Enemy {
		t.Fatal("a setting moves the encounter key and keeps the enemy key")
	}

	b.SetConfigOption(pob.Input{Name: "conditionOnslaught", Boolean: ptr(true)})
	if got := boardOf(t, b); got.Build == base.Build {
		t.Fatal("a config edit moves the build fingerprint")
	}
	if base.Rows[0].Seed == base.Rows[1].Seed {
		t.Fatal("two encounters get two seeds")
	}
}

func TestBoardOfAnEmptySetIsTheConfigEnemy(t *testing.T) {
	must := musts(t)
	b := builds.EmptyBuild()
	b.NewConfigSet("Second")
	b.SetEncounterList(2, must(CreateEncounter("", rarePack())).Line)
	board := boardOf(t, b)
	if len(board.Rows) != 1 || board.Rows[0].Saved || board.Rows[0].Request.Enemy.ID != result.EnemyFromConfig {
		t.Fatalf("an empty set's board is one unsaved row of Config's enemy: %+v", board.Rows)
	}
	if len(board.Sets) != 2 || !reflect.DeepEqual(board.Sets[1].Names, []string{"T16 rares"}) || board.Sets[1].Title != "Second" {
		t.Fatalf("every set's names, for copy: %+v", board.Sets)
	}
	if b.EncounterList(0) != "" {
		t.Fatal("reading the board writes nothing")
	}
}

func fixtureFiles(t *testing.T) []FixtureFile {
	t.Helper()
	paths, err := filepath.Glob("../result/testdata/*.json")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	out := make([]FixtureFile, 0, len(paths))
	for _, p := range paths {
		text, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, FixtureFile{Name: strings.TrimSuffix(filepath.Base(p), ".json"), JSON: string(text)})
	}
	return out
}

func runToEnd(t *testing.T, r *Runner, id string) []Step {
	t.Helper()
	var steps []Step
	for range 20 {
		s, err := r.Step(id, 10)
		if err != nil {
			t.Fatal(err)
		}
		steps = append(steps, s)
		if s.Done {
			return steps
		}
	}
	t.Fatal("the run never finished")
	return nil
}

func TestFixtureRunsArriveInPhases(t *testing.T) {
	f, err := NewFixtures(fixtureFiles(t))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRunner(f, "data")
	b := builds.EmptyBuild()
	board := boardOf(t, b)

	saved := uberElder()
	req := result.RunRequest{Run: "a", Encounter: Request(saved), Mode: result.ModeFull}
	if err := r.Start(b, saved, req); err != nil {
		t.Fatal(err)
	}
	first, err := r.Step("a", 10)
	if err != nil {
		t.Fatal(err)
	}
	partial, err := r.Result("a")
	if err != nil {
		t.Fatal(err)
	}
	if first.Done || first.Phases != 1 || partial.Median != nil || partial.Sampled != nil || partial.Averaged == nil {
		t.Fatalf("phase 1 alone carries the averaged fight only: %+v", first)
	}
	steps := runToEnd(t, r, "a")
	full, _ := r.Result("a")
	if want := len(full.Status.Phases); steps[len(steps)-1].Phases != want || want != 5 || full.Median == nil {
		t.Fatalf("the boss fixture fills five phases: %+v", steps)
	}
	if full.Fingerprint.Build != board.Build || full.Fingerprint.Engine != "fixtures" || full.Encounter.Name != "Uber Elder" || full.Schema != result.Schema {
		t.Fatalf("a result carries the fingerprint and the encounter it ran: %+v %+v", full.Fingerprint, full.Encounter)
	}
	if err := result.Validate(full); err != nil {
		t.Fatalf("a replayed fixture still validates: %v", err)
	}

	avg := result.RunRequest{Run: "b", Encounter: Request(rarePack()), Mode: result.ModeAveraged}
	if err := r.Start(b, rarePack(), avg); err != nil {
		t.Fatal(err)
	}
	if steps := runToEnd(t, r, "b"); len(steps) != 1 || steps[0].Phases != 1 {
		t.Fatalf("an averaged run stops after phase 1: %+v", steps)
	}
	pack, _ := r.Result("b")
	if pack.Pack == nil {
		t.Fatal("a pack encounter gets the pack fixture")
	}

	named := enemy.Encounter{Name: "two", Enemy: enemy.Enemy{Stock: FixtureStock + "two-hit"}}
	if err := r.Start(b, named, result.RunRequest{Run: "c", Encounter: Request(named)}); err != nil {
		t.Fatal(err)
	}
	runToEnd(t, r, "c")
	two, _ := r.Result("c")
	if !two.Hits.Exact {
		t.Fatal("a fixture stock id picks that fixture")
	}

	if _, err := r.Trace(result.TraceQuery{Fight: result.FightRef{Run: "a", Kind: result.FightSampled}, Columns: 10}); err != nil {
		t.Fatal(err)
	}
	if fight, err := r.Seed(result.SeedRequest{Run: "a", Seed: 7}); err != nil || fight.Seed != 7 {
		t.Fatalf("seed: %v %+v", err, fight)
	}
	if len(full.Holds) > 0 {
		if h, err := r.Hold(result.HoldRequest{Run: "a", Cause: full.Holds[0].Cause}); err != nil || h.Cause != full.Holds[0].Cause {
			t.Fatalf("hold: %v", err)
		}
	}

	r.Cancel(result.CancelRequest{Run: "a"})
	if _, err := r.Step("a", 10); err == nil {
		t.Fatal("a cancelled run is gone")
	}
	if _, err := r.Trace(result.TraceQuery{Fight: result.FightRef{Run: "a"}}); err == nil {
		t.Fatal("a cancelled run's traces go with it")
	}

	if err := r.Rank(b, result.RankRequest{Run: "c"}); err != nil {
		t.Fatal(err)
	}
	if k, err := r.RankStep("c", 10); err != nil || !k.Done || k.Ranking == nil || len(k.Ranking.Rows) == 0 {
		t.Fatalf("ranking: %v %+v", err, k)
	}
}

func TestUnavailableFailsEveryRun(t *testing.T) {
	r := NewRunner(Unavailable{}, "data")
	b := builds.EmptyBuild()
	if err := r.Start(b, uberElder(), result.RunRequest{Run: "a"}); err != nil {
		t.Fatal(err)
	}
	s := runToEnd(t, r, "a")
	res, _ := r.Result("a")
	if len(s) != 1 || res.Status.Outcome != result.OutcomeFailed || res.Status.Reason != UnavailableReason {
		t.Fatalf("an engine-less build fails at once with its reason: %+v %+v", s, res.Status)
	}
	if len(r.Engine.StockEnemies().Enemies) == 0 {
		t.Fatal("the stock catalogue does not need an engine")
	}
}
