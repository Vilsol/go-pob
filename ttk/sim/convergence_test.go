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

type convergence struct {
	build, skill, state string
	calcHit, simHit     float64
	calcAll, simAll     float64
	err                 error
	ailments            []AilmentCheck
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

	checks := req.Ailments

	sc := req.Scenario
	states := []State{sc.ConfigState(), 0}

	if len(sc.Toggles) == 0 {
		states = states[:1]
	}

	var out []convergence

	for _, s := range states {
		r, err := longRun(sc, req.Lookup, s, 120)
		c := convergence{build: filepath.Base(path), skill: req.Skill, state: fmt.Sprintf("%0*b", max(len(sc.Toggles), 1), s), err: err, ailments: checks}
		checks = nil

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

	ok, within, explained, bad, refused := 0, 0, 0, 0, 0
	instanced, steady := map[AilmentKind]int{}, map[AilmentKind]int{}

	for i, f := range files {
		if i >= n {
			break
		}

		builds := convergeBuild(t, f)
		bounded, aboveCap := false, true

		for _, a := range builds[0].ailments {
			if a.Instanced && math.Abs(a.GapFraction) > convergenceTolerance {
				bounded = true
				aboveCap = aboveCap && a.Potential() > 1
			}
		}

		for _, c := range builds {
			for _, a := range c.ailments {
				if a.Instanced {
					instanced[a.Kind]++
					fmt.Printf("INSTANCED %s %s %+.3e\n", c.build, a.Kind, a.GapFraction)
				} else {
					steady[a.Kind]++
					fmt.Printf("STEADY %s %s %+.3e\n", c.build, a.Kind, a.GapFraction)
				}
			}

			switch {
			case c.err != nil:
				refused++

				fmt.Printf("REFUSED %s: %v\n", c.build, c.err)
			case math.Abs(c.hitError()) <= convergenceTolerance && bounded && math.Abs(c.allError()) <= ailmentTolerance:
				within++

				if aboveCap {
					explained++
				}

				fmt.Printf("WITHIN %s %q state %s all %+.3e\n", c.build, c.skill, c.state, c.allError())
			case math.Abs(c.hitError()) > convergenceTolerance || math.Abs(c.allError()) > convergenceTolerance:
				bad++

				fmt.Printf("DIVERGES %s %q state %s hits %+.3e all %+.3e\n", c.build, c.skill, c.state, c.hitError(), c.allError())
			default:
				ok++
			}
		}
	}

	fmt.Printf("convergence census: %d converge, %d within the strongest-N ailment bound %g (%d of them only from ailments above their cap), %d diverge, %d refused\n", ok, within, ailmentTolerance, explained, bad, refused)

	for k := range ailmentKinds {
		fmt.Printf("ailment census: %s instanced on %d builds, at the steady rate on %d\n", k, instanced[k], steady[k])
	}
}
