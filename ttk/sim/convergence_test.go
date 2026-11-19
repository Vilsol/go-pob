package sim

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"testing"

	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/ttk/result"
)

// unlimitedPool stands for a target that never dies inside the cap.
const unlimitedPool = 1e300

// longRun holds state s for the whole fight against an unlimited pool and measures the timeline's
// damage rate between its first hit and the last hit that completes a full cycle of hands.
type rates struct {
	hits, total float64
	o           *Outputs
}

func longRun(sc Scenario, lookup Lookup, s State, seconds float64) (rates, error) {
	sc.PoolDamage, sc.LifeDamage, sc.CapSeconds = unlimitedPool, unlimitedPool, seconds
	sc.HoldMask, sc.HoldValue = sc.ConfigState(), s

	tr, err := Run(&sc, lookup, Expected, 0)
	if err != nil {
		return rates{}, err
	}

	o, err := lookup.Outputs(s)
	if err != nil {
		return rates{}, err
	}

	if len(tr.hits) == 0 {
		dot := 0.0
		for _, sg := range tr.segments {
			dot += sg.dotDamage
		}

		return rates{total: dot / tr.EndSeconds, o: o}, nil
	}

	cycle := len(o.Hands)
	if o.SimultaneousHands {
		cycle = 1
	}

	// Actions, not hit records: an action of simultaneous hands writes one record per hit.
	var firsts []int

	for i, h := range tr.hits {
		if i == 0 || h.action != tr.hits[i-1].action {
			firsts = append(firsts, i)
		}
	}

	lastAction := (len(firsts) - 1) / cycle * cycle
	last := len(tr.hits) - 1

	if lastAction+1 < len(firsts) {
		last = firsts[lastAction+1] - 1
	}
	t0, t1 := tr.hits[0].t, tr.hits[last].t

	hits := 0.0
	for _, h := range tr.hits[firsts[min(1, len(firsts)-1)] : last+1] {
		hits += h.damage
	}

	dot := 0.0

	for _, sg := range tr.segments {
		lo, hi := math.Max(sg.t0, t0), math.Min(sg.t1, t1)
		if hi > lo {
			dot += sg.dotDamage * (hi - lo) / (sg.t1 - sg.t0)
		}
	}

	return rates{hits: hits / (t1 - t0), total: (hits + dot) / (t1 - t0), o: o}, nil
}

type convergence struct {
	build, skill, state string
	calcHit, simHit     float64
	calcAll, simAll     float64
	err                 error
}

func (c convergence) hitError() float64 {
	if c.calcHit == 0 && c.simHit == 0 {
		return 0
	}

	return c.simHit/c.calcHit - 1
}

func (c convergence) allError() float64 { return c.simAll/c.calcAll - 1 }

func convergeBuild(t *testing.T, path string) []convergence {
	t.Helper()

	b := loadBuild(t, path)

	req, err := Prepare(b, Setup{Encounter: result.Encounter{Name: "unlimited"}, Enemy: testBoss(1e9)})
	if err != nil {
		return []convergence{{build: filepath.Base(path), err: err}}
	}

	sc := req.Scenario
	states := []State{sc.ConfigState(), 0}

	if len(sc.Toggles) == 0 {
		states = states[:1]
	}

	var out []convergence

	for _, s := range states {
		r, err := longRun(sc, req.Lookup, s, 120)
		c := convergence{build: filepath.Base(path), skill: req.Skill, state: fmt.Sprintf("%0*b", max(len(sc.Toggles), 1), s), err: err}

		if err == nil {
			c.calcHit, c.simHit, c.calcAll, c.simAll = r.o.HitDPS, r.hits, r.o.DPS(), r.total
		}

		out = append(out, c)
	}

	return out
}

// convergenceTolerance is float summation over a few thousand hits, not modelling error.
const convergenceTolerance = 1e-9

// Gate 1 on the committed builds: against unlimited life the timeline's long-run rate equals the
// calc's DPS for the same state, for the hits alone and in total.
func TestConvergenceOnCommittedBuilds(t *testing.T) {
	archetypes := map[string]string{
		"1.xml":  "attack projectile with poison",
		"3.xml":  "dual-wield attack, two strikes per action",
		"7.xml":  "heavy Full DPS attack with cull",
		"12.xml": "dual-wield attack, hands at different speeds",
		"14.xml": "damage over time with no hits",
		"16.xml": "spell, eight projectiles per cast",
	}

	names := make([]string, 0, len(archetypes))
	for n := range archetypes {
		names = append(names, n)
	}

	sort.Strings(names)

	for _, n := range names {
		for _, c := range convergeBuild(t, committedBuild(n)) {
			if c.err != nil {
				t.Errorf("%s (%s): %v", n, archetypes[n], c.err)

				continue
			}

			t.Logf("%-7s %-24s state %s  hits %.6g vs %.6g (%+.2e)  all %.6g vs %.6g (%+.2e)", n, c.skill, c.state,
				c.simHit, c.calcHit, c.hitError(), c.simAll, c.calcAll, c.allError())

			if math.Abs(c.hitError()) > convergenceTolerance || math.Abs(c.allError()) > convergenceTolerance {
				t.Errorf("%s (%s) state %s does not converge: hits %+.3e, all %+.3e", n, archetypes[n], c.state, c.hitError(), c.allError())
			}
		}
	}
}

// TTK_CONVERGENCE=<n> runs gate 1 over the first n builds of the local corpus and prints a census.
func TestConvergenceCorpusCensus(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("TTK_CONVERGENCE"))
	if n <= 0 {
		t.Skip("set TTK_CONVERGENCE=<builds> to run the corpus census")
	}

	dir := filepath.Join("..", "..", "testdata", "corpus-"+raw.LatestVersion)

	files, err := filepath.Glob(filepath.Join(dir, "*.xml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("REFUSING: no corpus at %s: %v", dir, err)
	}

	if only := os.Getenv("TTK_CONVERGENCE_FILES"); only != "" {
		files, _ = filepath.Glob(filepath.Join(dir, only))
	}

	sort.Strings(files)

	ok, bad, refused := 0, 0, 0

	for i, f := range files {
		if i >= n {
			break
		}

		for _, c := range convergeBuild(t, f) {
			switch {
			case c.err != nil:
				refused++

				fmt.Printf("REFUSED %s: %v\n", c.build, c.err)
			case math.Abs(c.hitError()) > convergenceTolerance || math.Abs(c.allError()) > convergenceTolerance:
				bad++

				fmt.Printf("DIVERGES %s %q state %s hits %+.3e all %+.3e\n", c.build, c.skill, c.state, c.hitError(), c.allError())
			default:
				ok++
			}
		}
	}

	fmt.Printf("convergence census: %d converge, %d diverge, %d refused\n", ok, bad, refused)
}
