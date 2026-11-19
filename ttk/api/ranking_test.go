package api

import (
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Vilsol/go-pob/builds"
	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/ttk/sim"
)

// rankToEnd steps a ranking at budgetMs until it finishes.
func rankToEnd(t *testing.T, r *Runner, run string, budgetMs int) RankStep {
	t.Helper()
	for range 2000 {
		s, err := r.RankStep(run, budgetMs)
		if err != nil {
			t.Fatal(err)
		}
		if s.Done {
			return s
		}
	}
	t.Fatal("the ranking did not finish in 2000 steps")
	return RankStep{}
}

func rowByID(k *result.Ranking, id string) (result.RankRow, bool) {
	for _, row := range k.Rows {
		if row.ID == id {
			return row, true
		}
	}
	return result.RankRow{}, false
}

// A ranking stepped a what-if at a time gives the rows the engine's Rank gives in one call with the same top: which
// rows are estimates, every row's time and the stated error. Then rows asked for run on the timeline: one by its id,
// and every other one.
func TestSteppedRankingIsTheEnginesRanking(t *testing.T) {
	const top, n = 6, 60
	b := committedBuild(t, "1.xml")
	engine := NewSim(simTables)
	engine.whatIfs, engine.rankTop = firstWhatIfs(n), top
	r := NewRunner(engine, raw.LatestVersion)
	saved := tierSixteenRare()
	buildWith(t, b, []enemy.Encounter{saved})
	simRunToEnd(t, r, b, saved, result.ModeAveraged)

	if err := r.Rank(b, result.RankRequest{Run: saved.Name}); err != nil {
		t.Fatal(err)
	}
	last := rankToEnd(t, r, saved.Name, 0)
	got := last.Ranking

	want, err := sim.Rank(engine.runs[saved.Name].req, firstWhatIfs(n)(b, nil), sim.RankOptions{Top: top})
	if err != nil {
		t.Fatal(err)
	}
	if err := result.ValidateRanking(got); err != nil {
		t.Fatalf("the stepped ranking fails the validator:\n%v", err)
	}

	estimates := 0
	for _, w := range want.Rows {
		g, ok := rowByID(got, w.ID)
		if !ok || g.Estimate != w.Estimate || g.DeadSeconds != w.DeadSeconds || g.ExpectedHits != w.ExpectedHits {
			t.Errorf("%s: stepped %+v, one call %+v", w.ID, g, w)
		}
		if w.Estimate {
			estimates++
		}
	}
	t.Logf("%d of %d rows estimated, error %.4f s; %d run", estimates, n, want.EstimateErrorSeconds, last.Simulated)
	if len(got.Rows) != len(want.Rows) || got.EstimateErrorSeconds != want.EstimateErrorSeconds || got.Done != n || got.Total != n {
		t.Fatalf("stepped %d rows, error %v, %d of %d; one call %d rows, error %v", len(got.Rows), got.EstimateErrorSeconds, got.Done, got.Total, len(want.Rows), want.EstimateErrorSeconds)
	}
	if estimates == 0 || estimates >= n-top || last.Simulated != n-estimates {
		t.Fatalf("the case needs run and estimated rows: %d estimated, %d run", estimates, last.Simulated)
	}

	// the last estimated row is run on the timeline once asked for by its id, and nothing else is
	var one result.RankRow
	for _, row := range got.Rows {
		if row.Estimate {
			one = row
		}
	}
	if err := r.RankSimulate(RankSimulate{Run: saved.Name, IDs: []string{one.ID}}); err != nil {
		t.Fatal(err)
	}
	after := rankToEnd(t, r, saved.Name, 0)
	ran, _ := rowByID(after.Ranking, one.ID)
	if ran.Estimate || after.Simulated != last.Simulated+1 {
		t.Fatalf("%s asked for: estimate %v, %d run", one.ID, ran.Estimate, after.Simulated)
	}
	p, err := r.Preview(b, result.PreviewRequest{WhatIf: one.ID, Encounters: []string{saved.Name}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Rows[0].ChangeSeconds != -ran.SavedSeconds {
		t.Fatalf("the row run equals its preview: %v against %v", p.Rows[0].ChangeSeconds, ran.SavedSeconds)
	}
	t.Logf("%s: estimate saved %.4f s, run %.4f s, stated error %.4f s", one.ID, one.SavedSeconds, ran.SavedSeconds, got.EstimateErrorSeconds)

	if err := r.RankSimulate(RankSimulate{Run: saved.Name, Everything: true}); err != nil {
		t.Fatal(err)
	}
	all := rankToEnd(t, r, saved.Name, 1000)
	for _, row := range all.Ranking.Rows {
		if row.Estimate {
			t.Fatalf("%s is still an estimate after everything was asked for", row.ID)
		}
	}
	if all.Ranking.EstimateErrorSeconds != 0 || all.Simulated != n || math.IsNaN(all.Ranking.BaseDeadSeconds) {
		t.Fatalf("every row run: error %v, %d run", all.Ranking.EstimateErrorSeconds, all.Simulated)
	}
	if err := r.RankSimulate(RankSimulate{Run: saved.Name, IDs: []string{"node:no-such"}}); err == nil {
		t.Fatal("a row the ranking does not hold is refused")
	}
}

// What a stepped ranking of the whole tree costs natively, by phase: TTK_RANK_STEPS=<build path>:<step ms>.
// Opt-in: it is a timing.
func TestRankingStepCost(t *testing.T) {
	spec := os.Getenv("TTK_RANK_STEPS")
	if spec == "" {
		t.Skip("a timing: TTK_RANK_STEPS=<build path>:<step ms>")
	}
	path, ms, _ := strings.Cut(spec, ":")
	budget, err := strconv.Atoi(ms)
	if err != nil {
		t.Fatal(err)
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
	r := NewRunner(NewSim(simTables), raw.LatestVersion)
	saved := tierSixteenRare()
	buildWith(t, b, []enemy.Encounter{saved})
	simRunToEnd(t, r, b, saved, result.ModeAveraged)
	if err := r.Rank(b, result.RankRequest{Run: saved.Name}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	var estimating, running time.Duration
	var estSteps, runSteps int
	for {
		t0 := time.Now()
		s, err := r.RankStep(saved.Name, budget)
		if err != nil {
			t.Fatal(err)
		}
		if s.Simulated == 0 && s.Queued == 0 && !s.Done {
			estimating += time.Since(t0)
			estSteps++
		} else {
			running += time.Since(t0)
			runSteps++
		}
		if s.Done {
			t.Logf("%d what-ifs in %v: estimates %v over %d steps (%v a step), timeline runs %v over %d steps for %d rows; %d calcs",
				s.Ranking.Total, time.Since(start), estimating, estSteps, estimating/time.Duration(max(1, estSteps)), running, runSteps, s.Simulated, s.Ranking.Calcs)
			return
		}
	}
}
