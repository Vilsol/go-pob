package api

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Vilsol/go-pob-data/poe"

	"github.com/Vilsol/go-pob/builds"
	"github.com/Vilsol/go-pob/config"
	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/storage"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/enemy/bosssheet"
	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/ttk/sim"
	"github.com/Vilsol/go-pob/utils"
)

var gameData = sync.OnceValue(func() error {
	config.InitLogging(false)
	return poe.InitializeAll(raw.DataContext(context.Background()), raw.LatestVersion, assetcache.AssetLoaderWrapper{Storage: storage.Get()}, nil)
})

var simTables = GameTables(func() string { return raw.LatestVersion })

func committedBuild(t *testing.T, name string) *pob.PathOfBuilding {
	t.Helper()
	if err := gameData(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "many-builds", name))
	if err != nil {
		t.Fatal(err)
	}
	b, err := builds.ParseBuild(data)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// the board's "Tier 16 rare" quick pick: a stock monster at a map's level
func tierSixteenRare() enemy.Encounter {
	return enemy.Encounter{Name: "Tier 16 rare", Enemy: enemy.Enemy{Stock: "monster", Level: 83, Rarity: "rare"}}
}

func simRunToEnd(t *testing.T, r *Runner, b *pob.PathOfBuilding, saved enemy.Encounter, mode result.RunMode) (*result.Result, []Step) {
	t.Helper()
	req := result.RunRequest{Run: saved.Name, Mode: mode, Seed: 7, Samples: 40, Columns: 120}
	if err := r.Start(b, saved, req); err != nil {
		t.Fatal(err)
	}
	var steps []Step
	for range 10 {
		s, err := r.Step(saved.Name, 25)
		if err != nil {
			t.Fatal(err)
		}
		steps = append(steps, s)
		if s.Done {
			res, err := r.Result(saved.Name)
			if err != nil {
				t.Fatal(err)
			}
			return res, steps
		}
	}
	t.Fatal("the run did not finish in ten steps")
	return nil, nil
}

func TestSimRunsAStockEnemyThroughTheEngine(t *testing.T) {
	b := committedBuild(t, "10.xml")
	r := NewRunner(NewSim(simTables), raw.LatestVersion)

	full, steps := simRunToEnd(t, r, b, tierSixteenRare(), result.ModeFull)
	if full.Status.Outcome != result.OutcomeKilled {
		t.Fatalf("the rare is killed: %+v", full.Status)
	}
	if len(steps) != 2 || steps[0].Done || steps[0].Phases != 1 || steps[1].Phases < 3 {
		t.Fatalf("the averaged fight arrives on its own before the rest: %+v", steps)
	}
	if err := result.Validate(full); err != nil {
		t.Fatalf("the engine's result through the boundary fails the validator:\n%v", err)
	}
	if full.Fingerprint.Engine != r.Engine.Version() || full.Encounter.Name != "Tier 16 rare" || full.Median == nil || full.Sampled == nil {
		t.Fatalf("a full run carries its fingerprint, encounter and sampled fights: %+v %+v", full.Fingerprint, full.Encounter)
	}

	tables, err := simTables.Enemy()
	if err != nil {
		t.Fatal(err)
	}
	want := tables.ResolveEncounter(tierSixteenRare(), enemy.Sources{}).Monsters[0].Life.Low
	if got := full.Averaged.PoolDamage; math.Abs(got-want) > 1e-6*want {
		t.Fatalf("the pool is the enemy model's life for a tier 16 rare: %v, want %v", got, want)
	}

	w, err := r.Trace(result.TraceQuery{Fight: result.FightRef{Run: "Tier 16 rare", Kind: result.FightAveraged}, StartSeconds: 0, EndSeconds: full.Averaged.DeadSeconds / 2, Columns: 30})
	if err != nil || w.Columns == 0 || w.EndSeconds > full.Averaged.DeadSeconds/2+1e-9 {
		t.Fatalf("a window of the averaged fight: %+v %v", w, err)
	}
	f, err := r.Seed(result.SeedRequest{Run: "Tier 16 rare", Seed: full.Sampled.Bins[0].Seed})
	if err != nil || f.Kind != result.FightSampled {
		t.Fatalf("a fight from a seed: %v", err)
	}

	r.Cancel(result.CancelRequest{Run: "Tier 16 rare"})
	if _, err := r.Trace(result.TraceQuery{Fight: result.FightRef{Run: "Tier 16 rare"}, EndSeconds: 1, Columns: 10}); err == nil {
		t.Fatal("a cancelled run's traces go with it")
	}
}

func TestSimAveragedModeStopsAfterPhaseOne(t *testing.T) {
	b := committedBuild(t, "10.xml")
	r := NewRunner(NewSim(simTables), raw.LatestVersion)
	res, steps := simRunToEnd(t, r, b, tierSixteenRare(), result.ModeAveraged)
	if len(steps) != 1 || len(res.Status.Phases) != 1 || res.Median != nil {
		t.Fatalf("an averaged run is phase 1 alone: %+v %+v", steps, res.Status)
	}
}

// The engine applies the encounter's monster mods: a life mod scales the pool it fights.
func TestSimMonsterModsChangeThePool(t *testing.T) {
	b := committedBuild(t, "10.xml")
	r := NewRunner(NewSim(simTables), raw.LatestVersion)
	plain, _ := simRunToEnd(t, r, b, tierSixteenRare(), result.ModeAveraged)
	withMod := tierSixteenRare()
	withMod.Name, withMod.Mods = "with mod", []string{"MonsterIncreasedLife1"}
	more, _ := simRunToEnd(t, r, b, withMod, result.ModeAveraged)
	mods, err := simTables.Mods()
	if err != nil {
		t.Fatal(err)
	}
	n, err := mods.Numeric(withMod.Mods)
	if err != nil || n.Pool.LifeIncreasePercent <= 0 {
		t.Fatalf("the mod increases life: %+v %v", n.Pool, err)
	}
	if got, want := more.Averaged.PoolDamage, plain.Averaged.PoolDamage*(1+n.Pool.LifeIncreasePercent/100); math.Abs(got-want) > 1e-9*want {
		t.Fatalf("increased life: %v, want %v", got, want)
	}
}

func TestSimRefusesWhatItCannotRun(t *testing.T) {
	b := committedBuild(t, "10.xml")
	r := NewRunner(NewSim(simTables), raw.LatestVersion)
	breach := breachBoss()
	res, _ := simRunToEnd(t, r, b, breach, result.ModeFull)
	if res.Status.Outcome != result.OutcomeFailed || !strings.Contains(res.Status.Reason, enemy.WaitsLifeScaling) {
		t.Errorf("%s fails saying %q: %+v", breach.Name, enemy.WaitsLifeScaling, res.Status)
	}
}

// a Breach boss's life table, BreachBossLifeScalingPerLevel, is one go-pob-data does not publish
func breachBoss() enemy.Encounter {
	return enemy.Encounter{Name: "Breach boss", Enemy: enemy.Enemy{Stock: "monster", Variety: "BreachBossChaosMap", Level: 83, Rarity: "unique"}}
}

// The picker knows before a run which stock fights wait for unpublished tables.
func TestStockCatalogueNamesTheFightsThatWait(t *testing.T) {
	waitsOf := func(c StockCatalogue) map[string][]string {
		waits := map[string][]string{}
		for _, w := range c.EnemyWaits {
			waits[w.ID] = w.Waits
		}
		return waits
	}
	none := waitsOf(Unavailable{}.StockEnemies())
	if w := none[uberElder().Enemy.Stock]; !slices.Contains(w, enemy.WaitsRecipes) {
		t.Fatalf("without game tables Uber Elder waits for the recipes: %v", w)
	}
	if w := none["shaper"]; !slices.Contains(w, enemy.WaitsAreas) {
		t.Fatalf("without game tables the Shaper waits for the arena's level: %v", w)
	}
	if _, ok := none[enemy.StockMonster.ID]; ok {
		t.Fatal("an ordinary monster does not wait")
	}
	published := waitsOf(NewSim(simTables).StockEnemies())
	for _, id := range []string{uberElder().Enemy.Stock, "shaper-uber", "shaper", "exarch"} {
		if w, ok := published[id]; ok {
			t.Fatalf("%s waits on the published tables: %v", id, w)
		}
	}
}

func tierSixteenPack() enemy.Encounter {
	e := tierSixteenRare()
	e.Name, e.Enemy.Rarity, e.Settings.Count, e.Settings.TargetsPerAction = "Tier 16 pack", "normal", 6, 3
	return e
}

func TestSimRunsAPack(t *testing.T) {
	b := committedBuild(t, "10.xml")
	r := NewRunner(NewSim(simTables), raw.LatestVersion)
	res, steps := simRunToEnd(t, r, b, tierSixteenPack(), result.ModeFull)
	if res.Status.Outcome != result.OutcomeKilled || len(steps) != 2 || steps[0].Phases != 1 {
		t.Fatalf("the pack is killed, its averaged fight first: %+v %+v", res.Status, steps)
	}
	if err := result.Validate(res); err != nil {
		t.Fatalf("the pack's result fails the validator:\n%v", err)
	}
	if res.Pack == nil || res.Pack.Count != 6 || res.Pack.TargetsPerAction != 3 || res.Pack.KillsPerSecond <= 0 || len(res.Pack.Enemies) != 6 {
		t.Fatalf("the pack carries its count, targets and kills per second: %+v", res.Pack)
	}
	if got, want := res.Pack.KillsPerSecond, 6/res.Averaged.LethalSeconds; math.Abs(got-want) > 1e-9*want {
		t.Fatalf("kills per second is the count over the pack's lethal time: %v, want %v", got, want)
	}
	if s := result.Summarize(res); s.KillsPerSecond != res.Pack.KillsPerSecond {
		t.Fatalf("the board row carries the pack's kills per second: %v", s.KillsPerSecond)
	}
	if _, err := r.Trace(result.TraceQuery{Fight: result.FightRef{Run: "Tier 16 pack", Kind: result.FightAveraged}, EndSeconds: res.Averaged.EndSeconds, Columns: 20}); err != nil {
		t.Fatalf("a window of the pack's fight: %v", err)
	}
	if _, err := r.Seed(result.SeedRequest{Run: "Tier 16 pack", Seed: res.Sampled.MedianSeed}); err != nil {
		t.Fatalf("a pack fight from a seed: %v", err)
	}
	if _, err := r.Hold(result.HoldRequest{Run: "Tier 16 pack", Cause: "whole-hits"}); !errors.Is(err, ErrNotYet) {
		t.Fatalf("a pack's hold says it is not in this version yet: %v", err)
	}
}

// buildWith saves list in b's active config set.
func buildWith(t *testing.T, b *pob.PathOfBuilding, list []enemy.Encounter) {
	t.Helper()
	if err := enemy.SaveEncounters(b, activeConfigSetID(b), list); err != nil {
		t.Fatal(err)
	}
}

func TestSimRunsAMapIndex(t *testing.T) {
	b := committedBuild(t, "10.xml")
	edit, err := AddStandardMap("")
	if err != nil {
		t.Fatal(err)
	}
	list, err := Encounters(edit.Line)
	if err != nil || len(list) != 4 || len(list[3].Map) != 4 {
		t.Fatalf("the standard map adds a pack, a rare, a boss and the map over them: %+v %v", list, err)
	}
	buildWith(t, b, list)
	r := NewRunner(NewSim(simTables), raw.LatestVersion)
	res, steps := simRunToEnd(t, r, b, list[3], result.ModeFull)
	if res.Status.Outcome != result.OutcomeKilled || len(steps) != 1 || res.Map == nil {
		t.Fatalf("the map index is one step: %+v %+v", res.Status, steps)
	}
	if err := result.Validate(res); err != nil {
		t.Fatalf("the map's result fails the validator:\n%v", err)
	}
	sum := 0.0
	for _, l := range res.Map.Lines {
		sum += l.TotalSeconds
		if l.Kind != result.MapTravel && l.EachSeconds <= 0 {
			t.Fatalf("each fight line has its time: %+v", l)
		}
	}
	if len(res.Map.Lines) != 4 || math.Abs(sum-res.Map.TotalSeconds) > 1e-9*sum {
		t.Fatalf("the lines sum to the map's total: %v, want %v", sum, res.Map.TotalSeconds)
	}

	if err := r.Rank(b, result.RankRequest{Run: list[3].Name}); err == nil || !strings.Contains(err.Error(), "rank one of its lines") {
		t.Fatalf("a map index says to rank one of its lines: %v", err)
	}

	before := ReadBoardOrFail(t, b)
	list[0].Settings.Count = 12
	buildWith(t, b, list)
	after := ReadBoardOrFail(t, b)
	if before.Rows[3].Fingerprint == after.Rows[3].Fingerprint || before.Rows[1].Fingerprint != after.Rows[1].Fingerprint {
		t.Fatal("an edit to a pack the map names makes the map stale, and only the map")
	}
}

func ReadBoardOrFail(t *testing.T, b *pob.PathOfBuilding) Board {
	t.Helper()
	board, err := ReadBoard(b, "data", "engine")
	if err != nil {
		t.Fatal(err)
	}
	return board
}

func firstWhatIfs(n int) func(*pob.PathOfBuilding, []string) []sim.WhatIf {
	return func(b *pob.PathOfBuilding, cats []string) []sim.WhatIf {
		return whatIfs(b, cats)[:n]
	}
}

func TestSimRanksAndPreviews(t *testing.T) {
	b := committedBuild(t, "10.xml")
	engine := NewSim(simTables)
	engine.whatIfs = firstWhatIfs(4)
	r := NewRunner(engine, raw.LatestVersion)
	list := []enemy.Encounter{tierSixteenRare(), tierSixteenPack(), breachBoss()}
	buildWith(t, b, list)
	base, _ := simRunToEnd(t, r, b, list[0], result.ModeAveraged)

	if err := r.Rank(b, result.RankRequest{Run: list[0].Name}); err != nil {
		t.Fatal(err)
	}
	var done []int
	var last RankStep
	for range 20 {
		s, err := r.RankStep(list[0].Name, 0)
		if err != nil {
			t.Fatal(err)
		}
		done, last = append(done, s.Ranking.Done), s
		if s.Done {
			break
		}
	}
	// four what-ifs are all within the default top: each is estimated, a step apiece, then run on the timeline
	if !last.Done || !slices.Equal(done[:5], []int{0, 1, 2, 3, 4}) || last.Simulated != 4 || last.Queued != 0 {
		t.Fatalf("a zero budget lists the what-ifs, estimates one per step, then runs each on the timeline: %v, %+v", done, last)
	}
	k := last.Ranking
	if k.Total != 4 || k.Done != 4 || len(k.Rows) != 4 || k.BaseDeadSeconds != base.Averaged.DeadSeconds || k.EstimateErrorSeconds != 0 {
		t.Fatalf("the ranking covers every what-if from the run's averaged fight: %+v", k)
	}
	if err := result.ValidateRanking(k); err != nil {
		t.Fatalf("the ranking fails the validator:\n%v", err)
	}

	if err := r.Rank(b, result.RankRequest{Run: list[0].Name}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RankStep(list[0].Name, 0); err != nil {
		t.Fatal(err)
	}
	r.CancelRank(result.CancelRequest{Run: list[0].Name})
	if _, err := r.RankStep(list[0].Name, 0); err == nil {
		t.Fatal("a stopped ranking is gone")
	}

	// a row run on the timeline is the averaged fight its preview runs: they agree exactly, row by row, by id
	for _, row := range k.Rows {
		if row.Estimate || row.ID == "" {
			t.Fatalf("every row of four is run and carries its id: %+v", row)
		}
		p, err := r.Preview(b, result.PreviewRequest{WhatIf: row.ID, Encounters: []string{list[0].Name, list[1].Name, list[2].Name}})
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Rows) != 2 || p.Rows[0].Encounter != list[0].Name || p.Rows[1].Encounter != list[1].Name {
			t.Fatalf("the preview runs the encounters that can run: %+v", p.Rows)
		}
		if p.Rows[0].ChangeSeconds != -row.SavedSeconds {
			t.Fatalf("%s: the preview's change on the ranked encounter is minus the time saved: %v against %v", row.ID, p.Rows[0].ChangeSeconds, row.SavedSeconds)
		}
	}
}

// Pinnacle fights resolve through the game data's recipes and life tables; the Exarch's life is ranged.
func TestSimRunsPinnacleFights(t *testing.T) {
	b := committedBuild(t, "10.xml")
	r := NewRunner(NewSim(simTables), raw.LatestVersion)
	exarch := enemy.Encounter{Name: "Searing Exarch", Enemy: enemy.Enemy{Stock: "exarch"}}
	// the page's quick picks run the two uber fights by these stock ids
	uberShaper := enemy.Encounter{Name: "Uber Shaper", Enemy: enemy.Enemy{Stock: "shaper-uber"}}
	for _, saved := range []enemy.Encounter{uberElder(), uberShaper, exarch} {
		res, _ := simRunToEnd(t, r, b, saved, result.ModeFull)
		if res.Status.Outcome == result.OutcomeFailed {
			t.Fatalf("%s fails: %+v", saved.Name, res.Status)
		}
		if err := result.Validate(res); err != nil {
			t.Fatalf("%s: the result fails the validator:\n%v", saved.Name, err)
		}
		var life *result.RangedInput
		if res.Ranged != nil {
			for i := range res.Ranged.Inputs {
				if res.Ranged.Inputs[i].ID == "life" {
					life = &res.Ranged.Inputs[i]
				}
			}
		}
		switch saved.Name {
		case "Uber Elder", "Uber Shaper":
			if life != nil {
				t.Errorf("%s's life is exact, yet ranged: %+v", saved.Name, life)
			}
		case "Searing Exarch":
			// the data trace's three readings at level 84: the life table ignored, and added to the map boss row
			if life == nil || life.LowValue != 42_002_733 || life.NominalValue != 42_002_733 || life.HighValue != 125_525_623 {
				t.Errorf("the Exarch's ranged life: %+v", life)
			}
		}
	}
}

func TestSimStockListsMapBosses(t *testing.T) {
	c := NewSim(simTables).StockEnemies()
	maps := 0
	for _, e := range c.Enemies {
		if e.Kind == enemy.KindMapBoss {
			maps++
		}
	}
	if len(c.Waits) != 0 || maps == 0 {
		t.Fatalf("the picker lists map bosses: %d, waits %v", maps, c.Waits)
	}
}

func TestSimRunsTheConfigEnemy(t *testing.T) {
	b := committedBuild(t, "10.xml")
	r := NewRunner(NewSim(simTables), raw.LatestVersion)
	res, _ := simRunToEnd(t, r, b, ConfigEnemy(), result.ModeAveraged)
	if res.Status.Outcome == result.OutcomeFailed || res.Averaged.PoolDamage <= 0 {
		t.Fatalf("the Config page's enemy runs: %+v", res.Status)
	}
}

func TestSimMonsterModCatalogue(t *testing.T) {
	c := NewSim(simTables).MonsterMods()
	if len(c.Waits) != 0 || len(c.Mods) < 1000 {
		t.Fatalf("the catalogue lists the monster-domain mods: %d mods, waits %v", len(c.Mods), c.Waits)
	}
}

// The saved encounter is the source of truth: a request that disagrees with it is replaced.
func TestSimRunsTheSavedEncounterNotTheRequest(t *testing.T) {
	b := committedBuild(t, "10.xml")
	r := NewRunner(NewSim(simTables), raw.LatestVersion)
	tanky := tierSixteenRare()
	tanky.Enemy.Custom = &enemy.Custom{Life: ptr(5e7)}
	slow := tanky
	slow.Name, slow.Settings.ActionDelay = "slow", 0.5
	want, _ := simRunToEnd(t, r, b, slow, result.ModeAveraged)
	fast, _ := simRunToEnd(t, r, b, tanky, result.ModeAveraged)
	if want.Averaged.DeadSeconds <= fast.Averaged.DeadSeconds {
		t.Fatalf("the saved action delay slows the kill: %v s against %v s", want.Averaged.DeadSeconds, fast.Averaged.DeadSeconds)
	}

	req := result.RunRequest{Run: "stale", Encounter: Request(tanky), Mode: result.ModeAveraged}
	if err := r.Start(b, slow, req); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Step("stale", 25); err != nil {
		t.Fatal(err)
	}
	got, err := r.Result("stale")
	if err != nil {
		t.Fatal(err)
	}
	if got.Averaged.DeadSeconds != want.Averaged.DeadSeconds || want.Averaged.DeadSeconds <= 0 {
		t.Fatalf("a stale request ran instead of the saved encounter: %v s, want %v s", got.Averaged.DeadSeconds, want.Averaged.DeadSeconds)
	}
}

// A boss sheet entry's phases reach the engine; an entry without them leaves one pool.
func TestPhasesComeFromTheBossSheet(t *testing.T) {
	sheet := bosssheet.Boss{Phases: []bosssheet.Phase{
		{Name: "one", LifeFraction: bosssheet.Value{Value: 0.5, Source: "s"}, ImmuneSeconds: bosssheet.Value{Value: 3, Source: "s"}},
		{Name: "two", LifeFraction: bosssheet.Value{Value: 0.5, Source: "s"}},
	}}
	got := phasesOf(enemy.Resolved{Sheet: sheet})
	if len(got) != 2 || got[0].PoolFraction != 0.5 || got[0].ImmuneSeconds != 3 || got[1].Name != "two" {
		t.Fatalf("the sheet's phases: %+v", got)
	}
	if got := phasesOf(enemy.Resolved{Sheet: bosssheet.Boss{Missing: "x"}}); got != nil {
		t.Fatalf("no phases on the sheet is one pool: %+v", got)
	}
}

// A window traced against a baseline run carries that run's averaged fight as ghosts at the window's own columns: a
// run against itself ghosts its own averaged line; a baseline gone, or of another kind of fight, gives no ghosts.
func TestTraceAgainstABaselineRun(t *testing.T) {
	b := committedBuild(t, "10.xml")
	r := NewRunner(NewSim(simTables), raw.LatestVersion)
	rare := tierSixteenRare()
	res, _ := simRunToEnd(t, r, b, rare, result.ModeAveraged)
	before := rare
	before.Name = "Tier 16 rare, before"
	before.Enemy.Level = 70
	simRunToEnd(t, r, b, before, result.ModeAveraged)
	simRunToEnd(t, r, b, tierSixteenPack(), result.ModeAveraged)

	q := result.TraceQuery{Fight: result.FightRef{Run: rare.Name, Kind: result.FightAveraged}, StartSeconds: res.Averaged.DeadSeconds / 4, EndSeconds: res.Averaged.DeadSeconds / 2, Columns: 24}
	self, err := r.TraceAgainst(q, rare.Name)
	if err != nil {
		t.Fatal(err)
	}
	if len(self.GhostPoolDamage) != self.Columns || !slices.Equal(self.GhostPoolDamage, self.PoolMinDamage) {
		t.Fatalf("a run against itself ghosts its own line:\n%v\n%v", self.GhostPoolDamage, self.PoolMinDamage)
	}
	other, err := r.TraceAgainst(q, before.Name)
	if err != nil {
		t.Fatal(err)
	}
	if len(other.GhostPoolDamage) != other.Columns || slices.Equal(other.GhostPoolDamage, other.PoolMinDamage) {
		t.Fatalf("a lower-level rare's fight is its own ghost: %v", other.GhostPoolDamage)
	}
	for _, baseline := range []string{"Tier 16 pack", "gone"} {
		w, err := r.TraceAgainst(q, baseline)
		if err != nil || w.GhostPoolDamage != nil || !slices.Equal(w.PoolMinDamage, self.PoolMinDamage) {
			t.Fatalf("against %s: the window without ghosts, %v %v", baseline, w.GhostPoolDamage, err)
		}
	}
}

// How long each step of a run takes natively, per stock encounter: TTK_STEP_COST=<build path>. Opt-in: a timing.
func TestRunStepCost(t *testing.T) {
	path := os.Getenv("TTK_STEP_COST")
	if path == "" {
		t.Skip("a timing: TTK_STEP_COST=<build path>")
	}
	if err := gameData(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := builds.ParseBuild(data)
	if err != nil {
		t.Fatal(err)
	}
	boss := enemy.Encounter{Name: "Tier 16 map boss", Enemy: enemy.Enemy{Stock: "monster", Level: 83, Rarity: "unique", MapBoss: utils.Ptr(true)}}
	for _, e := range []enemy.Encounter{tierSixteenRare(), tierSixteenPack(), boss} {
		r := NewRunner(NewSim(simTables), raw.LatestVersion)
		buildWith(t, b, []enemy.Encounter{e})
		if err := r.Start(b, e, result.RunRequest{Run: e.Name, Mode: result.ModeFull, Seed: 7, Samples: 200, Columns: 512, CapSeconds: 600}); err != nil {
			t.Fatal(err)
		}
		var steps []time.Duration
		for {
			t0 := time.Now()
			s, err := r.Step(e.Name, 25)
			if err != nil {
				t.Fatal(err)
			}
			steps = append(steps, time.Since(t0))
			if s.Done {
				break
			}
		}
		t.Logf("%s: steps %v", e.Name, steps)
	}
}
