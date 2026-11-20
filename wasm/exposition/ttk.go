package exposition

import (
	"github.com/Vilsol/crystalline/bind"

	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/api"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/result"
)

// ttk is the time-to-kill worker's runner; NewRunner's engine is the one the page runs.
var ttk = api.NewRunner(api.NewSim(api.GameTables(raw.GameDataVersion)), "")

// The calls that calculate are promises: a calculation may read game data from storage, which a
// synchronous call cannot wait for.
//
//crystalline:exports
func TtkExports(r bind.Registry) {
	r.Type(result.Encounter{}, bind.Plain())
	r.Type(result.EnemyRef{}, bind.Plain())
	r.Type(result.Override{}, bind.Plain())
	r.Type(result.PackSetup{}, bind.Plain())
	r.Type(result.PackMember{}, bind.Plain())
	r.Type(result.MapSetup{}, bind.Plain())
	r.Type(result.MapLineSetup{}, bind.Plain())
	r.Type(result.RunRequest{}, bind.Plain())
	r.Type(result.CancelRequest{}, bind.Plain())
	r.Type(result.FightRef{}, bind.Plain())
	r.Type(result.TraceQuery{}, bind.Plain())
	r.Type(result.SeedRequest{}, bind.Plain())
	r.Type(result.HoldRequest{}, bind.Plain())
	r.Type(result.RankRequest{}, bind.Plain())
	r.Type(result.PreviewRequest{}, bind.Plain())
	r.Type(api.FixtureFile{}, bind.Plain())
	r.Type(api.RankSimulate{}, bind.Plain())

	r.Type(enemy.Encounter{}, bind.Plain())
	r.Type(enemy.Enemy{}, bind.Plain())
	r.Type(enemy.Custom{}, bind.Plain())
	r.Type(enemy.Resistances{}, bind.Plain())
	r.Type(enemy.Settings{}, bind.Plain())
	r.Type(enemy.MapLine{}, bind.Plain())

	r.Func(TtkEngine)
	r.Func(TtkUseFixtures)
	r.Func(TtkBoard, bind.PlainResult())
	r.Func(TtkStart)
	r.Func(TtkStep, bind.PlainResult(), bind.AsPromise())
	r.Func(TtkResult, bind.PlainResult())
	r.Func(TtkCancel)
	r.Func(TtkTrace, bind.PlainResult(), bind.AsPromise())
	r.Func(TtkTraceAgainst, bind.PlainResult(), bind.AsPromise())
	r.Func(TtkSeed, bind.PlainResult(), bind.AsPromise())
	r.Func(TtkHold, bind.PlainResult(), bind.AsPromise())
	r.Func(TtkRank)
	r.Func(TtkRankStep, bind.PlainResult(), bind.AsPromise())
	r.Func(TtkCancelRank)
	r.Func(TtkRankSimulate)
	r.Func(TtkPreview, bind.PlainResult(), bind.AsPromise())
	r.Func(TtkStockEnemies, bind.PlainResult(), bind.AsPromise())
	r.Func(TtkMonsterMods, bind.PlainResult(), bind.AsPromise())
	r.Func(TtkSummary, bind.PlainResult())

	r.Func(TtkEncounters, bind.PlainResult())
	r.Func(TtkCreateEncounter, bind.PlainResult())
	r.Func(TtkUpdateEncounter, bind.PlainResult())
	r.Func(TtkDeleteEncounter, bind.PlainResult())
	r.Func(TtkMoveEncounter, bind.PlainResult())
	r.Func(TtkCopyEncounters, bind.PlainResult())
	r.Func(TtkAddStandardMap, bind.PlainResult())
}

func runner() *api.Runner {
	ttk.Data = raw.GameDataVersion()
	return ttk
}

// TtkEngine is the engine version every fingerprint carries.
func TtkEngine() string {
	return ttk.Engine.Version()
}

// TtkUseFixtures replaces the engine with recorded results, by fixture name; tests use it.
func TtkUseFixtures(files []api.FixtureFile) error {
	f, err := api.NewFixtures(files)
	if err != nil {
		return err //nolint:wrapcheck
	}
	ttk.Engine = f
	return nil
}

func TtkBoard(build *pob.PathOfBuilding) (api.Board, error) {
	return runner().Board(build) //nolint:wrapcheck
}

func TtkStart(build *pob.PathOfBuilding, saved enemy.Encounter, req result.RunRequest) error {
	return runner().Start(build, saved, req) //nolint:wrapcheck
}

func TtkStep(run string, budgetMs int) (api.Step, error) {
	return ttk.Step(run, budgetMs) //nolint:wrapcheck
}

func TtkResult(run string) (*result.Result, error) {
	return ttk.Result(run) //nolint:wrapcheck
}

func TtkCancel(req result.CancelRequest) {
	ttk.Cancel(req)
}

func TtkTrace(q result.TraceQuery) (*result.Window, error) {
	return ttk.Trace(q) //nolint:wrapcheck
}

// TtkTraceAgainst is TtkTrace with the ghosts of run baseline's averaged fight over the window's columns.
func TtkTraceAgainst(q result.TraceQuery, baseline string) (*result.Window, error) {
	return ttk.TraceAgainst(q, baseline) //nolint:wrapcheck
}

func TtkSeed(req result.SeedRequest) (*result.Fight, error) {
	return ttk.Seed(req) //nolint:wrapcheck
}

func TtkHold(req result.HoldRequest) (*result.Hold, error) {
	return ttk.Hold(req) //nolint:wrapcheck
}

func TtkRank(build *pob.PathOfBuilding, req result.RankRequest) error {
	return ttk.Rank(build, req) //nolint:wrapcheck
}

func TtkRankStep(run string, budgetMs int) (api.RankStep, error) {
	return ttk.RankStep(run, budgetMs) //nolint:wrapcheck
}

func TtkCancelRank(req result.CancelRequest) {
	ttk.CancelRank(req)
}

// TtkRankSimulate asks a ranking to run estimated rows on the timeline; TtkRankStep runs them.
func TtkRankSimulate(req api.RankSimulate) error {
	return ttk.RankSimulate(req) //nolint:wrapcheck
}

func TtkPreview(build *pob.PathOfBuilding, req result.PreviewRequest) (*result.BoardPreview, error) {
	return ttk.Preview(build, req) //nolint:wrapcheck
}

func TtkStockEnemies() api.StockCatalogue {
	return ttk.Engine.StockEnemies()
}

func TtkMonsterMods() api.ModCatalogue {
	return ttk.Engine.MonsterMods()
}

// TtkSummary is a run's board row so far, the form a baseline keeps.
func TtkSummary(run string) (result.Summary, error) {
	r, err := ttk.Result(run)
	if err != nil {
		return result.Summary{}, err //nolint:wrapcheck
	}
	return result.Summarize(r), nil
}

func TtkEncounters(line string) ([]enemy.Encounter, error) {
	return api.Encounters(line) //nolint:wrapcheck
}

func TtkCreateEncounter(line string, e enemy.Encounter) (api.Edit, error) {
	return api.CreateEncounter(line, e) //nolint:wrapcheck
}

func TtkUpdateEncounter(line string, index int, e enemy.Encounter) (api.Edit, error) {
	return api.UpdateEncounter(line, index, e) //nolint:wrapcheck
}

func TtkDeleteEncounter(line string, index int) (api.Edit, error) {
	return api.DeleteEncounter(line, index) //nolint:wrapcheck
}

func TtkMoveEncounter(line string, from, to int) (api.Edit, error) {
	return api.MoveEncounter(line, from, to) //nolint:wrapcheck
}

func TtkCopyEncounters(from, to string, names []string) (api.Edit, error) {
	return api.CopyEncounters(from, to, names) //nolint:wrapcheck
}

func TtkAddStandardMap(line string) (api.Edit, error) {
	return api.AddStandardMap(line) //nolint:wrapcheck
}
