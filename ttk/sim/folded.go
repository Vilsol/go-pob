package sim

import (
	"fmt"
	"math"
	"sort"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/ttk/result"
)

const (
	foldedShift = recentShift + MaxRecent
	foldedBits  = 2
	// MaxFolded is how many folded effects one state can carry.
	MaxFolded = 2
	// FoldedAveraged is a folded effect's value in Config's state: the calc's own average over its uptime.
	FoldedAveraged = 2
)

// Folded is an effect the calc folds into the skill's mod list as an average over its uptime (exerted attacks,
// Fist of War, pacts). The fight schedules it instead: a use at each multiple of its cycle empowers the main skill's
// next Count × Uses actions, replacing what the last use left, and an empowered action is calculated with the
// effect fully on, any other with it off. The calc's uptime, Count over (actions a second × cycle) times the stored
// uses, is that schedule's long-run share; like the calc, stored uses multiply it.
type Folded struct {
	ID, Label string
	// Key is the uptime output the calc averages over; an override asserts it at 0 or 100.
	Key                       string
	Count, CycleSeconds, Uses float64
	// UptimeFraction is the calc's uptime, which Config's state averages over.
	UptimeFraction float64
}

// Folded is folded effect k's value: 0 off, 1 on, FoldedAveraged the calc's average.
func (s State) Folded(k int) int { return int(s >> (foldedShift + k*foldedBits) & (1<<foldedBits - 1)) }

func (s State) WithFolded(k, v int) State {
	shift := foldedShift + k*foldedBits

	return s&^(State(1<<foldedBits-1)<<shift) | State(v&(1<<foldedBits-1))<<shift //nolint:gosec // a 2-bit value
}

// foldedSources are the effects the calc folds, by the outputs that hold their uptime and schedule.
type foldedSource struct{ id, label, key, count, cooldown, cast, uses string }

var foldedSources = func() []foldedSource {
	out := make([]foldedSource, 0, 11)
	out = append(out,
		foldedSource{"fist-of-war", "Fist of War", "FistOfWarUptimeRatio", "", "FistOfWarCooldown", "", ""},
		foldedSource{"battlemage", "Battlemage's Cry exerts", "BattlemageUpTimeRatio", "BattleCryExertsCount", "BattleMageCryCooldown", "BattleMageCryCastTime", "BattlemageStoredUses"})

	for _, c := range []string{"Ancestral", "Infernal", "Intimidating", "Rallying", "Seismic"} {
		out = append(out, foldedSource{
			"exert:" + c, c + " Cry exerts", c + "UpTimeRatio", c + "ExertsCount", c + "CryCooldown", c + "CryCastTime", c + "StoredUses",
		})
	}

	for _, p := range []string{"Beidat", "Ghorr", "Lycia", "Ktash"} {
		out = append(out, foldedSource{
			"pact:" + p, "Pact of " + p, p + "UpTimeRatio", p + "EmpoweredCount", "PactOf" + p + "Cooldown", "PactOf" + p + "CastTime", p + "StoredUses",
		})
	}

	return out
}()

// FoldedTrack is a folded effect's track and cause.
func FoldedTrack(id string) string { return "folded:" + id }

// readFolded reads the folded effects the Config calc (with per-hit outputs) averages and that change its damage,
// the MaxFolded with the largest swing first; the rest stay averaged and are returned as skipped.
func readFolded(misc *calculator.MiscCalculator, out map[string]float64) ([]Folded, []string) {
	type cand struct {
		f     Folded
		swing float64
	}

	var cands []cand

	repeats := math.Max(1, out["Repeats"])

	// The calc counts empowered uses at the cast rate; the fight's actions are hits. Where the two differ the schedule
	// would count something else than the calc does.
	casts, hits := out["Speed"], out["HitSpeed"]
	apart := hits > 0 && math.Abs(hits-casts) > 1e-9*casts

	var skipped []string

	for _, src := range foldedSources {
		u := out[src.key] / 100
		cd := out[src.cooldown] + out[src.cast]

		if u <= 0 || u >= 1 || cd <= 0 {
			continue
		}

		if apart {
			skipped = append(skipped, fmt.Sprintf("%s: averaged, the calc counts its empowered uses at the cast rate (%.3g a second) and the fight's actions are hits (%.3g a second)", src.label, casts, hits))

			continue
		}

		count, uses := 1.0, 1.0
		if src.count != "" {
			count = out[src.count]
		}

		if src.uses != "" && out[src.uses] > 0 {
			uses = out[src.uses]
		}

		// A pact's empowered casts keep their empowerment through their repeats.
		if src.id[:min(5, len(src.id))] == "pact:" {
			count *= repeats
		}

		off := Extract(misc.Calc(&calculator.CalcOverride{Uptimes: map[string]float64{src.key: 0}}))
		on := Extract(misc.Calc(&calculator.CalcOverride{Uptimes: map[string]float64{src.key: 100}}))

		if count <= 0 || on.DPS() == off.DPS() {
			continue
		}

		cands = append(cands, cand{Folded{ID: FoldedTrack(src.id), Label: src.label, Key: src.key, Count: count, CycleSeconds: cd, Uses: uses, UptimeFraction: u}, math.Abs(on.DPS() - off.DPS())})
	}

	sort.SliceStable(cands, func(i, j int) bool { return cands[i].swing > cands[j].swing })

	var fs []Folded

	for i, c := range cands {
		if i < MaxFolded {
			fs = append(fs, c.f)
		} else {
			skipped = append(skipped, c.f.Label+": averaged, beyond the effects one state carries")
		}
	}

	return fs, skipped
}

// foldedTolerance is how far the scheduled effects' long-run hit rate may sit from the calc's average before the
// fight keeps the average instead: the ailments' tolerance.
const foldedTolerance = 1e-3

// checkFolded keeps the folded effects whose schedule reproduces the calc's average: the long-run hit rate with them
// scheduled and every other owned state at Config's, within foldedTolerance plus one cycle's empowered actions over
// the run. Two effects that do not converge together are tried one at a time, the larger first. It returns the
// effects kept, the lookup that owns them, and a note on each one left averaged.
func checkFolded(sc *Scenario, mk func([]Folded) *CalcLookup) ([]Folded, *CalcLookup, []string, error) {
	try := func(fs []Folded) (bool, float64, *CalcLookup, error) {
		lk := mk(fs)
		s := *sc
		s.Folded = fs

		cfg, err := lk.Outputs(s.ConfigState())
		if err != nil || len(cfg.Hands) == 0 || cfg.HitDPS <= 0 {
			return false, 0, lk, err
		}

		longest := 0.0
		for _, f := range fs {
			longest = math.Max(longest, f.CycleSeconds)
		}

		seconds := 400 * longest
		s.PoolDamage, s.LifeDamage, s.CapSeconds, s.Rotation = unlimitedPool, unlimitedPool, seconds, false
		s.HoldValue, s.HoldMask = s.ConfigState(), s.HoldEverything()

		bound := 0.0

		for k, f := range fs {
			s.HoldMask = s.HoldMask.WithFolded(k, 0)

			off, err := lk.Outputs(s.HoldValue.WithFolded(k, 0))
			if err != nil {
				return false, 0, lk, err
			}

			on, err := lk.Outputs(s.HoldValue.WithFolded(k, 1))
			if err != nil {
				return false, 0, lk, err
			}

			bound += (f.Count*f.Uses + 1) * math.Abs(on.HitDPS-off.HitDPS) * turnsSeconds(cfg, 0) / seconds
		}

		tr, err := Run(&s, lk, Expected, 0)
		if err != nil {
			return false, 0, lk, err
		}

		hits := 0.0
		for _, h := range tr.hits {
			hits += h.damage
		}

		gap := hits/tr.EndSeconds/cfg.HitDPS - 1

		return math.Abs(gap) <= foldedTolerance+bound/cfg.HitDPS, gap, lk, nil
	}

	var notes []string

	for len(sc.Folded) > 0 {
		ok, gap, lk, err := try(sc.Folded)
		if err != nil {
			return nil, nil, nil, err
		}

		if ok {
			return sc.Folded, lk, notes, nil
		}

		last := sc.Folded[len(sc.Folded)-1]
		notes = append(notes, fmt.Sprintf("%s: averaged, its schedule with %d effect(s) runs %+.2f%% from the calc's average", last.Label, len(sc.Folded), gap*100))
		sc.Folded = sc.Folded[:len(sc.Folded)-1]
	}

	return nil, mk(nil), notes, nil
}

// foldedOwned lists the folded effects the fight schedules, and those it leaves averaged.
func foldedOwned(fs []Folded, skipped []string) []result.OwnedState {
	out := make([]result.OwnedState, 0, len(fs)+len(skipped))

	for _, f := range fs {
		out = append(out, result.OwnedState{
			ID: f.ID, Label: fmt.Sprintf("%s: %g empowered actions every %.2f s", f.Label, f.Count*f.Uses, f.CycleSeconds), Simulated: true,
			ConfigValue: fmt.Sprintf("averaged over its uptime of %.1f%%", f.UptimeFraction*100), Track: f.ID,
		})
	}

	for _, s := range skipped {
		label, why := splitWhy(s)
		out = append(out, result.OwnedState{ID: "folded-averaged:" + s, Label: label, ConfigValue: "averaged over its uptime", Why: why})
	}

	return out
}

// foldRun is a folded effect during a fight.
type foldRun struct {
	next, left float64
	on         bool
	since      float64
}

func (e *engine) startFolded() {
	e.folded = make([]foldRun, len(e.sc.Folded))
	e.tr.Folded = make([][]Interval, len(e.sc.Folded))

	for k := range e.folded {
		e.folded[k].on = e.sc.HoldMask.Folded(k) != 0 && e.sc.HoldValue.Folded(k) == 1
	}
}

// foldedValue is effect k's value in the state now.
func (e *engine) foldedValue(k int) int {
	if e.sc.HoldMask.Folded(k) != 0 {
		return e.sc.HoldValue.Folded(k)
	}

	return boolInt(e.folded[k].on)
}

// empower readies the main skill's action starting now: each folded effect's uses due by now, and whether the
// action is one a use empowers.
func (e *engine) empower() {
	for k, f := range e.sc.Folded {
		r := &e.folded[k]
		if e.sc.HoldMask.Folded(k) != 0 {
			continue
		}

		for r.next <= e.t+eps {
			r.left = f.Count * f.Uses
			r.next += f.CycleSeconds
		}

		on := r.left >= 1-1e-9
		if on {
			r.left--
		}

		if on != r.on {
			e.closeFolded(k)
			r.on = on
		}
	}
}

func (e *engine) closeFolded(k int) {
	r := &e.folded[k]
	if !e.light && e.t > r.since+eps {
		e.tr.Folded[k] = append(e.tr.Folded[k], Interval{StartSeconds: r.since, EndSeconds: e.t, OnFraction: boolFrac(r.on)})
	}

	r.since = e.t
}
