package sim

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/utils"
)

// gainFamily is one counted state Config asserts: its count in the Config state and the calc with it taken away.
type gainFamily struct {
	name   string
	count  float64
	strip  func(ov *calculator.CalcOverride)
	lines  *regexp.Regexp
	stats  *regexp.Regexp
	output string
}

var (
	numberRe      = regexp.MustCompile(`[0-9]+(\.[0-9]+)?`)
	chargeLineRe  = regexp.MustCompile(`(?i)(gain|grant|generat).*\b(power|frenzy|endurance) charges?\b|\b(power|frenzy|endurance) charges?\b.*\b(on|when|every|per)\b`)
	chargeStatRe  = regexp.MustCompile(`(power|frenzy|endurance)_charge`)
	rageLineRe    = regexp.MustCompile(`(?i)\brage\b`)
	rageStatRe    = regexp.MustCompile(`(^|_)rage(_|$)`)
	witherLineRe  = regexp.MustCompile(`(?i)wither`)
	witherStatRe  = regexp.MustCompile(`wither`)
	stageStatRe   = regexp.MustCompile(`stage`)
	nothingLineRe = regexp.MustCompile(`^\b$`)
)

func boolInput(name string, v bool) pob.Input { return pob.Input{Name: name, Boolean: utils.Ptr(v)} }

// gainSources are the build's mod lines (equipped items and jewels, allocated passives) and gem stat ids, by
// family, numbers folded to #.
func gainSources(b *pob.PathOfBuilding, env *calculator.Environment, f *gainFamily) []string {
	seen := map[string]bool{}

	add := func(s string) {
		seen[numberRe.ReplaceAllString(strings.TrimSpace(s), "#")] = true
	}

	ids := map[int]bool{}

	if len(b.Items.ItemSets) > 0 {
		for _, s := range b.Items.ItemSets[min(max(b.Items.ActiveItemSet-1, 0), len(b.Items.ItemSets)-1)].Slots {
			ids[s.ItemID] = true
		}
	}

	if spec := b.Tree.Specs; len(spec) > 0 {
		for _, s := range spec[b.ActiveSpecIndex()].Sockets {
			ids[s.ItemID] = true
		}
	}

	for _, it := range b.Items.Items {
		if !ids[it.ID] {
			continue
		}

		for _, l := range strings.Split(it.Text, "\n") {
			if f.lines.MatchString(l) {
				add("item: " + l)
			}
		}
	}

	for _, n := range env.AllocatedNodes {
		for _, l := range n.Stats {
			if f.lines.MatchString(l) {
				add("tree: " + l)
			}
		}
	}

	for _, as := range env.Player.ActiveSkillList {
		for _, ge := range as.EffectList {
			if ge == nil || ge.GrantedEffect == nil || ge.GrantedEffect.Raw == nil {
				continue
			}

			cge := raw.GetCalculatedGrantedEffect(ge.GrantedEffect.Raw)
			stats := append([]string(nil), cge.GetCalculatedStats()...)

			for k := range cge.GetCalculatedConstantStats() {
				stats = append(stats, k)
			}

			for _, s := range stats {
				if f.stats.MatchString(s) {
					add("gem: " + ge.GrantedEffect.Raw.ID + " " + s)
				}
			}
		}
	}

	out := make([]string, 0, len(seen))
	for s := range seen {
		out = append(out, s)
	}

	sort.Strings(out)

	return out
}

// gainFamilies are the counted states Config asserts above nothing in this build.
func gainFamilies(b *pob.PathOfBuilding, env *calculator.Environment) []gainFamily {
	out := env.Player.Output

	var fs []gainFamily

	for _, kind := range []string{"Power", "Frenzy", "Endurance"} {
		if out[kind+"Charges"] > out[kind+"ChargesMin"] {
			fs = append(fs, gainFamily{
				name: strings.ToLower(kind) + " charges", count: out[kind+"Charges"], output: kind + "Charges", lines: chargeLineRe, stats: chargeStatRe,
				strip: func(ov *calculator.CalcOverride) {
					ov.ConfigInputs = append(ov.ConfigInputs, boolInput("use"+kind+"Charges", false))
				},
			})
		}
	}

	if out["Rage"] > 0 {
		fs = append(fs, gainFamily{
			name: "rage", count: out["Rage"], output: "Rage", lines: rageLineRe, stats: rageStatRe,
			strip: func(ov *calculator.CalcOverride) { ov.ZeroCounts = append(ov.ZeroCounts, "multiplierRage") },
		})
	}

	if v, err := strconv.ParseFloat(configInputs(b)["multiplierWitheredStackCount"], 64); err == nil && v > 0 {
		fs = append(fs, gainFamily{
			name: "wither", count: v, output: "WitherEffectStack", lines: witherLineRe, stats: witherStatRe,
			strip: func(ov *calculator.CalcOverride) {
				ov.ZeroCounts = append(ov.ZeroCounts, "multiplierWitheredStackCount")
			},
		})
	}

	if out["StagesMax"] > 0 && out["StageCount"] > 1 {
		if g, i, ok := mainGem(b, env); ok {
			fs = append(fs, gainFamily{
				name: "stages", count: out["StageCount"], output: "StageCount", lines: nothingLineRe, stats: stageStatRe,
				strip: func(ov *calculator.CalcOverride) {
					ov.GemStages = append(ov.GemStages, calculator.GemStage{SocketGroup: g, Gem: i, Stages: 1})
				},
			})
		}
	}

	return fs
}

// TTK_GAINS_CENSUS=<n> lists, over the first n builds of the local corpus that the timeline runs, the counted
// states Config asserts (charges, rage, wither, stages), what each is worth in the calc, and the build's sources
// of gain for it.
func TestGainsCorpusCensus(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("TTK_GAINS_CENSUS"))
	if n <= 0 {
		t.Skip("set TTK_GAINS_CENSUS=<builds> to run the gains census")
	}

	dir := filepath.Join("..", "..", "testdata", "corpus-"+raw.LatestVersion)

	files, err := filepath.Glob(filepath.Join(dir, "*.xml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("REFUSING: no corpus at %s: %v", dir, err)
	}

	if only := os.Getenv("TTK_GAINS_CENSUS_FILES"); only != "" {
		files, _ = filepath.Glob(filepath.Join(dir, only))
	}

	sort.Strings(files)

	seen, refused, carrying := 0, 0, 0

	for i, f := range files {
		if i >= n {
			break
		}

		seen++

		b := loadBuild(t, f)

		req, err := Prepare(b, testSetup())
		if err != nil {
			refused++

			continue
		}

		lk, ok := req.Lookup.(*CalcLookup)
		if !ok {
			t.Fatalf("REFUSING: %s: not a calc lookup", f)
		}

		ov := lk.override(req.Scenario.ConfigState())
		env := lk.misc.Calc(&ov)
		cfg := Extract(env)

		fs := gainFamilies(b, env)
		if len(fs) > 0 {
			carrying++
		}

		for _, o := range req.Owned {
			if strings.HasPrefix(o.ID, "stacks:") && o.ID != TrackImpale && o.ConfigValue != "default" {
				fmt.Printf("OWNED\t%s\t%s\t%v\t%s\t%s\n", filepath.Base(f), o.ID, o.Simulated, o.ConfigValue, o.Why)
			}
		}

		for _, fam := range fs {
			strip := lk.override(req.Scenario.ConfigState())
			fam.strip(&strip)
			bare := Extract(lk.misc.Calc(&strip))

			share := 0.0
			if cfg.DPS() > 0 {
				share = 1 - bare.DPS()/cfg.DPS()
			}

			src := gainSources(b, env, &fam)
			fmt.Printf("FAMILY\t%s\t%s\t%s\t%g\t%.4f\t%d\n", filepath.Base(f), fam.name, cfg.Skill, fam.count, share, len(src))

			for _, s := range src {
				fmt.Printf("SOURCE\t%s\t%s\t%.4f\t%s\n", filepath.Base(f), fam.name, share, s)
			}
		}
	}

	fmt.Printf("gains census: %d builds read, %d refused, %d assert a counted state\n", seen, refused, carrying)
}
