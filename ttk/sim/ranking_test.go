package sim

import (
	"errors"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/utils"
)

// A what-if is made in every state's calc: 50% more damage, as a config input, takes every hit and rate to 1.5
// times, so the timeline's long run saves a third of the time; the ranking puts it above a change that costs
// damage, its rows validate, and a second ranking pays for no calc the first one did.
func TestRankingByTimeSaved(t *testing.T) {
	b := loadBuild(t, committedBuild(fixtureBuild))
	cache := NewCache()

	req, err := Prepare(b, Setup{Encounter: result.Encounter{Name: "Long"}, Enemy: fixtureEnemy(4e7), Cache: cache})
	if err != nil {
		t.Fatal(err)
	}

	// Every owned state held at Config's, so the fight runs at one state's rate and only whole hits round it.
	req.Scenario.HoldMask, req.Scenario.HoldValue = req.Scenario.HoldEverything(), req.Scenario.ConfigState()

	whatIfs := []WhatIf{
		{ID: "more", Label: "Enemy takes 50% more", Category: "test", Override: calculator.CalcOverride{ConfigInputs: []pob.Input{{Name: "conditionEnemyShocked", Boolean: utils.Ptr(true)}, {Name: "conditionShockEffect", Number: utils.Ptr(50.0)}}}},
		{ID: "none", Label: "Nothing", Category: "test"},
		{ID: "nothing-dealt", Label: "Deal no damage", Category: "test", Override: calculator.CalcOverride{AddMods: []mod.Mod{mod.NewFlag("DealNoDamage", true)}}},
	}

	start := time.Now()

	rk, err := Rank(req, whatIfs, RankOptions{})
	if err != nil {
		t.Fatal(err)
	}

	if err := result.ValidateRanking(rk); err != nil {
		t.Fatalf("ranking fails the validator:\n%v", err)
	}

	for _, r := range rk.Rows {
		t.Logf("%-24s saves %+.3f s, %+.2f expected hits, breakpoint %q, shrinks %q", r.WhatIf, r.SavedSeconds, r.DeltaExpectedHits, r.Breakpoint.Label, r.Shrinks)
	}

	t.Logf("%d calcs, %v", rk.Calcs, time.Since(start))

	// A what-if that deals no damage never kills: it costs the whole cap and ranks last.
	if last := rk.Rows[2]; last.WhatIf != whatIfs[2].Label || last.DeadSeconds != req.Scenario.CapSeconds {
		t.Fatalf("no damage ranked %+v", last)
	}

	if rk.Rows[0].WhatIf != whatIfs[0].Label || rk.Rows[1].SavedSeconds != 0 || rk.Rows[1].DeltaExpectedHits != 0 {
		t.Fatalf("rows %+v", rk.Rows)
	}

	// The time saved follows the Config state's rate, within the whole hits that round each fight.
	base, err := req.Lookup.Outputs(req.Scenario.ConfigState())
	if err != nil {
		t.Fatal(err)
	}

	shocked, err := req.Lookup.(*CalcLookup).With(whatIfs[0]).Outputs(req.Scenario.ConfigState())
	if err != nil {
		t.Fatal(err)
	}

	want := rk.BaseDeadSeconds * base.DPS() / shocked.DPS()
	t.Logf("base %.3f s, rate ratio %.4f: %.3f s by rate, %.3f s on the timeline", rk.BaseDeadSeconds, shocked.DPS()/base.DPS(), want, rk.Rows[0].DeadSeconds)

	if shocked.DPS() <= base.DPS() || math.Abs(rk.Rows[0].DeadSeconds-want) > 2*turnsSeconds(base, 0) {
		t.Fatalf("the what-if's fight %v s, %v s by the rates", rk.Rows[0].DeadSeconds, want)
	}

	again, err := Rank(req, whatIfs, RankOptions{})
	if err != nil {
		t.Fatal(err)
	}

	if again.Calcs != 0 {
		t.Fatalf("a second ranking paid %d calcs", again.Calcs)
	}
}

// A ranking that estimates the rows below its top keeps the top a timeline run of every row gives: the same rows in
// the same order with the same times, each a timeline run; and no row left as an estimate saves more, run, than the
// last of them.
func TestEstimatedRankingKeepsTheTop(t *testing.T) {
	b := loadBuild(t, committedBuild("1.xml"))
	cache := NewCache()

	req, err := Prepare(b, Setup{Encounter: result.Encounter{Name: "Boss"}, Enemy: testBoss(2e7), Cache: cache})
	if err != nil {
		t.Fatal(err)
	}

	whatIfs := TreeWhatIfs(b, 0)
	whatIfs = whatIfs[:min(60, len(whatIfs))]

	const top = 6

	all, err := Rank(req, whatIfs, RankOptions{Everything: true})
	if err != nil {
		t.Fatal(err)
	}

	est, err := Rank(req, whatIfs, RankOptions{Top: top})
	if err != nil {
		t.Fatal(err)
	}

	if err := result.ValidateRanking(est); err != nil {
		t.Fatalf("ranking fails the validator:\n%v", err)
	}

	run := map[string]float64{}
	for _, row := range all.Rows {
		run[row.WhatIf] = math.Max(run[row.WhatIf], row.SavedSeconds)
	}

	estimated := 0

	for i, row := range est.Rows {
		if row.Estimate {
			estimated++

			if i < top || run[row.WhatIf] > est.Rows[top-1].SavedSeconds {
				t.Errorf("row %d %q is an estimate (saves %v) that saves %v run, the top's last %v", i, row.WhatIf, row.SavedSeconds, run[row.WhatIf], est.Rows[top-1].SavedSeconds)
			}

			continue
		}

		if i < top && (row.WhatIf != all.Rows[i].WhatIf || row.DeadSeconds != all.Rows[i].DeadSeconds) {
			t.Errorf("row %d: %q %v s, the full ranking's %q %v s", i, row.WhatIf, row.DeadSeconds, all.Rows[i].WhatIf, all.Rows[i].DeadSeconds)
		}
	}

	// Every row, run or estimated, carries its what-if's own id, once.
	label := map[string]string{}
	for _, w := range whatIfs {
		label[w.ID] = w.Label
	}

	for _, row := range est.Rows {
		if l, ok := label[row.ID]; !ok || l != row.WhatIf {
			t.Errorf("row %q (estimate %v) has id %q", row.WhatIf, row.Estimate, row.ID)
		}

		delete(label, row.ID)
	}

	t.Logf("%d what-ifs: %d estimated, error %.4f s; top %q saves %.3f s", len(whatIfs), estimated, est.EstimateErrorSeconds, est.Rows[0].WhatIf, est.Rows[0].SavedSeconds)

	if estimated == 0 || estimated >= len(whatIfs)-top {
		t.Fatalf("%d of %d rows estimated: the case needs both kinds", estimated, len(whatIfs))
	}
}

// What a ranking of the whole tree costs on a committed build: TTK_RANK_COST=<build>:<what-ifs>:<life>[:constant|:everything]
// runs that many of the tree's what-ifs (0 for all) against a boss of that life and reports calcs and time per
// what-if. Opt-in: it is a timing.
func TestRankingCost(t *testing.T) {
	spec := os.Getenv("TTK_RANK_COST")
	if spec == "" {
		t.Skip("TTK_RANK_COST unset")
	}

	parts := strings.Split(spec, ":")
	n, _ := strconv.Atoi(parts[1])
	life, _ := strconv.ParseFloat(parts[2], 64)
	b := loadBuild(t, committedBuild(parts[0]))

	start := time.Now()
	whatIfs := TreeWhatIfs(b, 0)
	listed := time.Since(start)

	req, err := Prepare(b, Setup{Encounter: result.Encounter{Name: "Test boss"}, Enemy: testBoss(life)})
	if err != nil {
		t.Fatal(err)
	}

	all := len(whatIfs)
	if n > 0 && n < len(whatIfs) {
		whatIfs = whatIfs[:n]
	}

	start = time.Now()

	mode := ""
	if len(parts) > 3 {
		mode = parts[3]
	}

	rk, err := Rank(req, whatIfs, RankOptions{ConstantRate: mode == "constant", Everything: mode == "everything"})
	if err != nil {
		t.Fatal(err)
	}

	took := time.Since(start)
	estimated := 0

	for _, row := range rk.Rows {
		if row.Estimate {
			estimated++
		}
	}

	// One calc of the Config state alone, for the share of the time calcs take.
	one := time.Now()
	calculator.GetMiscCalculator(b).Calc(&calculator.CalcOverride{PerHitOutputs: true})
	perCalc := time.Since(one)

	t.Logf("%s: %d tree what-ifs listed in %v; ranked %d with the %s in %v: %d calcs, %.1f calcs and %v a what-if; one calc %v (%.0f%% of the time); %d rows estimated, error %.4f s; base %.2f s; top %q saves %.3f s",
		parts[0], all, listed, len(whatIfs), rk.Solver, took, rk.Calcs, float64(rk.Calcs)/float64(len(whatIfs)), took/time.Duration(len(whatIfs)),
		perCalc, 100*float64(rk.Calcs)*perCalc.Seconds()/took.Seconds(), estimated, rk.EstimateErrorSeconds, rk.BaseDeadSeconds, rk.Rows[0].WhatIf, rk.Rows[0].SavedSeconds)
}

// "Preview on board": one what-if against a boss and a pack, each change against its own base; and a pack ranks by
// its own time, and a cancelled ranking hands back what it did.
func TestPreviewAndPackRanking(t *testing.T) {
	b := loadBuild(t, committedBuild(fixtureBuild))
	cache := NewCache()

	boss, err := Prepare(b, Setup{Encounter: result.Encounter{Name: "Boss"}, Enemy: fixtureEnemy(2e7), Cache: cache})
	if err != nil {
		t.Fatal(err)
	}

	pack, err := PreparePack(b, Setup{Encounter: result.Encounter{Name: "Pack"}, Cache: cache},
		[]PackMember{{Label: "Brute", Enemy: packMonster("Brute", 3e6, 30), Count: 5}}, 2)
	if err != nil {
		t.Fatal(err)
	}

	shock := WhatIf{ID: "shock", Label: "Shocked for 50%", Category: "test", Override: calculator.CalcOverride{ConfigInputs: []pob.Input{{Name: "conditionEnemyShocked", Boolean: utils.Ptr(true)}, {Name: "conditionShockEffect", Number: utils.Ptr(50.0)}}}}

	pv, err := Preview(shock, []Encounter{{Name: "Boss", Request: boss}, {Name: "Pack", Pack: pack}})
	if err != nil {
		t.Fatal(err)
	}

	rk, err := RankPack(pack, []WhatIf{shock, {ID: "none", Label: "Nothing"}}, RankOptions{})
	if err != nil {
		t.Fatal(err)
	}

	rk.Previews = []result.BoardPreview{pv}
	if err := result.ValidateRanking(rk); err != nil {
		t.Fatalf("ranking fails the validator:\n%v", err)
	}

	for _, r := range pv.Rows {
		t.Logf("%s: %.3f s → %.3f s", r.Encounter, r.BaseDeadSeconds, r.DeadSeconds)

		if r.ChangeSeconds >= 0 {
			t.Errorf("%s: shock changes the kill by %+v s", r.Encounter, r.ChangeSeconds)
		}
	}

	if rk.Rows[0].WhatIf != shock.Label || rk.Rows[0].SavedSeconds <= 0 || rk.Rows[1].SavedSeconds != 0 {
		t.Fatalf("pack rows %+v", rk.Rows)
	}

	stop := make(chan struct{})
	close(stop)

	part, err := Rank(boss, []WhatIf{shock}, RankOptions{Cancel: stop})
	if !errors.Is(err, ErrCancelled) || part == nil || part.Done != 0 || part.Total != 1 {
		t.Fatalf("cancelled ranking %+v, %v", part, err)
	}
}
