package sim

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/data"
	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/pob"
)

// rotationLoss is one Full DPS entry, or the roll-up rows of other skills, that the rotation delivers less of than
// the calc's figure, as a share of the build's Full DPS before cull.
type rotationLoss struct {
	class, entry string
	share        float64
}

// skillClass names what a Full DPS entry the rotation schedules as spam is, from its skill types.
func skillClass(env *calculator.Environment, name string) string {
	for _, as := range env.Player.ActiveSkillList {
		if as.ActiveEffect == nil || as.ActiveEffect.GrantedEffect == nil || as.ActiveEffect.GrantedEffect.Name() != name {
			continue
		}

		ty := as.SkillTypes

		switch {
		case ty[data.SkillTypeBrand]:
			return "brand"
		case ty[data.SkillTypeChannel]:
			return "channelled"
		case ty[data.SkillTypeOrb]:
			return "orb"
		case ty[data.SkillTypeSpell] && ty[data.SkillTypeDuration]:
			return "duration spell"
		case ty[data.SkillTypeAttack]:
			return "attack"
		case ty[data.SkillTypeSpell]:
			return "spell"
		}

		return "other"
	}

	return "unknown"
}

// rotationLosses measures what the rotation of a build's Full DPS skills delivers against the calc's entries, in
// the Config state against the test boss.
func rotationLosses(t *testing.T, path string) ([]rotationLoss, float64, error) {
	t.Helper()

	b := loadBuild(t, path)

	req, err := Prepare(b, testSetup())
	if err != nil {
		return nil, 0, err
	}

	if len(req.Rotation) == 0 {
		return nil, 0, nil
	}

	lk, ok := req.Lookup.(*CalcLookup)
	if !ok {
		return nil, 0, fmt.Errorf("not a calc lookup")
	}

	ov := lk.override(req.Scenario.ConfigState())
	env := lk.misc.Calc(&ov)

	cfg, err := req.Lookup.Outputs(req.Scenario.ConfigState())
	if err != nil {
		return nil, 0, err
	}

	full := 0.0

	// The main skill counts in Full DPS when its socket group is included, whether or not it hits.
	mainIn := false
	if g, ok := env.Player.MainSkill.SocketGroup.(*pob.Skill); ok && g != nil && g.IncludeInFullDPS != nil {
		mainIn = *g.IncludeInFullDPS
	}

	for i, s := range env.Player.SkillDPS {
		kind := env.Player.OutputStrings["FullDPS"+strconv.Itoa(i)+"Kind"]

		switch {
		case s.Name == "Full Culling DPS":
		case kind == KindRollup:
			full += s.DPS
		default:
			full += s.DPS * or1(s.Count)
		}
	}

	if full <= 0 {
		return nil, 0, nil
	}

	var out []rotationLoss

	for k, e := range req.Rotation[1:] {
		lost := e.CalcDPS - e.ScheduledDPS
		if lost <= e.CalcDPS*1e-9 {
			continue
		}

		class := string(e.Role)
		if e.Role == RoleSpam {
			class = "spam: " + skillClass(env, strings.SplitN(req.Skills[k].Name, " (", 2)[0])
		}

		out = append(out, rotationLoss{class: class, entry: e.Skill, share: lost / full})
	}

	// Roll-up rows are the ailments and damage over time of every Full DPS skill; the timeline deals only the
	// main skill's. A best-of row from another skill is lost whole; a summed row loses all but the main skill's part.
	roles := map[string]string{}
	for k, s := range req.Skills {
		roles[strings.SplitN(s.Name, " (", 2)[0]] = string(s.Role)
		if s.Role == RoleSpam {
			roles[strings.SplitN(s.Name, " (", 2)[0]] = "spam: " + skillClass(env, strings.SplitN(req.Skills[k].Name, " (", 2)[0])
		}
	}

	own := map[string]string{"Full Poison DPS": "TotalPoisonDPS", "Full Impale DPS": "ImpaleDPS", "Full DoT DPS": "TotalDot", "Full Decay DPS": "DecayDPS"}
	mainOut := env.Player.Output

	for i, s := range env.Player.SkillDPS {
		if env.Player.OutputStrings["FullDPS"+strconv.Itoa(i)+"Kind"] != KindRollup || s.Name == "Full Culling DPS" {
			continue
		}

		lost, class := s.DPS, ""

		switch {
		case own[s.Name] != "":
			if mainIn {
				lost -= mainOut[own[s.Name]]
			}

			class = "roll-up " + s.Name + " of other skills"
		case s.Source == cfg.Skill && mainIn:
			lost = 0
		default:
			class = "roll-up " + s.Name + " of " + roles[s.Source]
		}

		if lost > full*1e-9 {
			out = append(out, rotationLoss{class: class, entry: s.Name + " from " + s.Source, share: lost / full})
		}
	}

	main := req.Rotation[0]
	if !mainIn {
		out = append(out, rotationLoss{class: "main skill outside Full DPS", entry: main.Skill, share: -main.ScheduledDPS / full})
	}

	return out, 1 - req.Reference.RotationDPS/full, nil
}

// TTK_ROTATION_CENSUS=<n> measures, over the first n builds of the local corpus, which Full DPS entries the rotation
// delivers less of than the calc, by what the skill is, and the share of each build's Full DPS that is lost.
func TestRotationCorpusCensus(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("TTK_ROTATION_CENSUS"))
	if n <= 0 {
		t.Skip("set TTK_ROTATION_CENSUS=<builds> to run the rotation census")
	}

	dir := filepath.Join("..", "..", "testdata", "corpus-"+raw.LatestVersion)

	files, err := filepath.Glob(filepath.Join(dir, "*.xml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("REFUSING: no corpus at %s: %v", dir, err)
	}

	if only := os.Getenv("TTK_ROTATION_CENSUS_FILES"); only != "" {
		files, _ = filepath.Glob(filepath.Join(dir, only))
	}

	// TTK_ROTATION_CENSUS_LIST names a file of build names, one a line.
	if list := os.Getenv("TTK_ROTATION_CENSUS_LIST"); list != "" {
		raw, err := os.ReadFile(list)
		if err != nil {
			t.Fatalf("REFUSING: %v", err)
		}

		files = nil
		for _, name := range strings.Fields(string(raw)) {
			files = append(files, filepath.Join(dir, name))
		}
	}

	sort.Strings(files)

	type tally struct {
		builds int
		shares []float64
	}

	classes := map[string]*tally{}
	seen, rotating, refused := 0, 0, 0

	var overall []float64

	for i, f := range files {
		if i >= n {
			break
		}

		seen++

		losses, lost, err := rotationLosses(t, f)
		if err != nil {
			refused++

			continue
		}

		if losses == nil && lost == 0 {
			continue
		}

		rotating++
		overall = append(overall, lost)
		fmt.Printf("BUILD %s lost %+.4f\n", filepath.Base(f), lost)

		per := map[string]float64{}
		for _, l := range losses {
			per[l.class] += l.share
			fmt.Printf("LOST %s %q %q %+.4f\n", filepath.Base(f), l.class, l.entry, l.share)
		}

		for c, s := range per {
			if classes[c] == nil {
				classes[c] = &tally{}
			}

			classes[c].builds++
			classes[c].shares = append(classes[c].shares, s)
		}
	}

	names := make([]string, 0, len(classes))
	for c := range classes {
		names = append(names, c)
	}

	sort.Slice(names, func(a, b int) bool { return sum(classes[names[a]].shares) > sum(classes[names[b]].shares) })

	fmt.Printf("rotation census: %d builds read, %d refused, %d with a rotation; Full DPS lost %s\n", seen, refused, rotating, quantiles(overall))

	for _, c := range names {
		tl := classes[c]
		fmt.Printf("class %-30q %5d builds, share of Full DPS lost %s\n", c, tl.builds, quantiles(tl.shares))
	}
}

func sum(v []float64) float64 {
	s := 0.0
	for _, x := range v {
		s += x
	}

	return s
}

// quantiles prints the mean, median, 90th percentile and maximum of v, and how many are above half.
func quantiles(v []float64) string {
	if len(v) == 0 {
		return "none"
	}

	s := append([]float64(nil), v...)
	sort.Float64s(s)

	half := 0
	for _, x := range s {
		if x > 0.5 {
			half++
		}
	}

	q := func(p float64) float64 { return s[int(math.Min(float64(len(s)-1), p*float64(len(s))))] }

	return fmt.Sprintf("mean %.3f median %.3f p90 %.3f max %.3f, above half on %d", sum(s)/float64(len(s)), q(0.5), q(0.9), s[len(s)-1], half)
}
