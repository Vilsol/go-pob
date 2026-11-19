package api

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Vilsol/go-pob-data/poe"

	"github.com/Vilsol/go-pob/builds"
	"github.com/Vilsol/go-pob/config"
	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/storage"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/result"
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
	if err := r.Rank(b, result.RankRequest{Run: "Tier 16 rare"}); !errors.Is(err, ErrNotYet) {
		t.Fatalf("ranking says it is not in this version yet: %v", err)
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

func TestSimMonsterModsChangeThePool(t *testing.T) {
	b := committedBuild(t, "10.xml")
	plain, err := ResolveEnemy(b, tierSixteenRare(), simTables)
	if err != nil {
		t.Fatal(err)
	}
	withMod := tierSixteenRare()
	withMod.Mods = []string{"MonsterIncreasedLife1"}
	more, err := ResolveEnemy(b, withMod, simTables)
	if err != nil {
		t.Fatal(err)
	}
	mods, err := simTables.Mods()
	if err != nil {
		t.Fatal(err)
	}
	n, err := mods.Numeric(withMod.Mods)
	if err != nil || n.Pool.LifeIncreasePercent <= 0 {
		t.Fatalf("the mod increases life: %+v %v", n.Pool, err)
	}
	if got, want := more.Enemy.LifeDamage, plain.Enemy.LifeDamage*(1+n.Pool.LifeIncreasePercent/100); math.Abs(got-want) > 1e-9*want {
		t.Fatalf("increased life: %v, want %v", got, want)
	}
}

func TestSimRefusesWhatItCannotRun(t *testing.T) {
	b := committedBuild(t, "10.xml")
	r := NewRunner(NewSim(simTables), raw.LatestVersion)
	pack := tierSixteenRare()
	pack.Name, pack.Settings.Count = "pack", 6
	uber := uberElder()
	for _, c := range []struct {
		saved enemy.Encounter
		why   string
	}{{pack, "packs"}, {uber, enemy.WaitsRecipes}} {
		res, _ := simRunToEnd(t, r, b, c.saved, result.ModeFull)
		if res.Status.Outcome != result.OutcomeFailed || !strings.Contains(res.Status.Reason, c.why) {
			t.Errorf("%s fails saying %q: %+v", c.saved.Name, c.why, res.Status)
		}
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
