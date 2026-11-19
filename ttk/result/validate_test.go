package result

import (
	"errors"
	"math"
	"strings"
	"testing"
)

// Each case breaks one identity on a fixture that passes, and the validator must name that rule.
func TestValidatorNamesEachBrokenRule(t *testing.T) {
	cases := []struct {
		rule    Rule
		fixture string
		mutate  func(v any)
	}{
		{RuleFinite, "boss", func(v any) { v.(*Result).Median.Overview.PaceFraction[3] = math.NaN() }},
		{RuleOutcome, "boss", func(v any) { v.(*Result).Status.Outcome = OutcomeNotKilled }},
		{RuleLedger, "boss", func(v any) { v.(*Result).Averaged.Ledgers[0].OverkillDamage += 1000 }},
		{RuleLedger, "pack", func(v any) {
			l := &v.(*Result).Averaged.Ledgers[0]
			l.Sources[0].Damage += 500
			l.Sources[0].BucketDamage[0] += 500
			l.OverkillDamage += 500
		}},
		{RuleIdentity, "boss", func(v any) {
			row := &v.(*Result).Averaged.Dead.Rows[2]
			row.Parts[0].Seconds += 0.1
			row.Seconds += 0.1
			row.BucketSeconds[0] += 0.1
		}},
		{RuleIdentity, "boss", func(v any) {
			rows := v.(*Result).Median.Dead.Rows
			v.(*Result).Median.Dead.Rows = rows[:len(rows)-1]
		}},
		{RuleIdentity, "four-minute", func(v any) { v.(*Result).Averaged.Dead.States[0].ExpectedDamage *= 1.01 }},
		{RuleIdentity, "not-killed", func(v any) { v.(*Result).Averaged.Dead.States[0].Seconds *= 0.99 }},
		{RuleSplit, "boss", func(v any) { v.(*Result).Averaged.Dead.Splits[0].Shares[0].ShareFraction += 0.1 }},
		{RuleBuckets, "boss", func(v any) { v.(*Result).Averaged.Buckets[1].StartSeconds += 0.5 }},
		{RulePercentiles, "boss", func(v any) {
			p := &v.(*Result).Sampled.Percentiles
			p.P25Seconds = p.P75Seconds + 1
		}},
		{RulePercentiles, "four-minute", func(v any) {
			b := &v.(*Result).Sampled.Band
			b.P5Damage[10], b.P95Damage[10] = b.P95Damage[10]+1, b.P5Damage[10]
		}},
		{RuleColumns, "four-minute", func(v any) {
			w := &v.(*Result).Averaged.Overview
			w.PaceFraction = w.PaceFraction[:w.Columns-1]
		}},
		{RuleColumns, "two-hit", func(v any) { v.(*Result).Median.Overview.HitMarks = nil }},
		{RuleLethal, "boss", func(v any) {
			f := v.(*Result).Averaged
			f.LethalSeconds = f.DeadSeconds + 0.5
			f.Lethal.EndSeconds = f.LethalSeconds
		}},
		{RuleLethal, "pack", func(v any) { v.(*Result).Pack.Enemies[0].LethalSeconds += 0.1 }},
		{RuleIntervals, "boss", func(v any) { v.(*Result).Averaged.Annotations[1].EndSeconds += 20 }},
		{RuleIntervals, "boss", func(v any) { v.(*Result).Averaged.Dead.Rows[2].Spans[0].StartSeconds = -1 }},
		{RuleRefs, "boss", func(v any) { v.(*Result).Averaged.Overview.DominantState[0] = 999 }},
		{RuleRefs, "boss", func(v any) { v.(*Result).Averaged.Overview.Tracks[0].Track = "nothing" }},
		{RuleExact, "two-hit", func(v any) { v.(*Result).Hits.Outcomes[0].ProbabilityFraction += 0.01 }},
		{RuleExact, "pack", func(v any) { v.(*Result).Pack.Kinds[1].Hits.ExpectedHits += 0.5 }},
		{RuleRanged, "ranged", func(v any) {
			in := v.(*Result).Ranged.Inputs
			in[0], in[1] = in[1], in[0]
		}},
		{RulePack, "pack", func(v any) { v.(*Result).Pack.KillsPerSecond *= 2 }},
		{RuleMap, "map", func(v any) { v.(*Result).Map.Lines[0].TotalSeconds += 1 }},
		{RuleRanking, "ranking", func(v any) { v.(*Ranking).Rows[0].SavedSeconds += 1 }},
		{RuleRanking, "boss", func(v any) { v.(*Result).Holds[0].SavedSeconds += 1 }},
		{RuleRotation, "four-minute", func(v any) {
			r := v.(*Result)
			r.Rotation[0].Role, r.Rotation[0].ScheduledDPS = RoleMain, r.Reference.RotationDPS*0.7
			r.Rotation = append(r.Rotation, RotationEntry{Skill: "Other", Role: RoleIndependent, ScheduledDPS: r.Reference.RotationDPS * 0.2})
		}},
		{RuleRefs, "four-minute", func(v any) { v.(*Result).Averaged.Tracks[0].Skill = 1 }},
		{RuleRefs, "four-minute", func(v any) { v.(*Result).Averaged.Dead.Rows[0].Kind = "nothing" }},
		{RuleIdentity, "boss", func(v any) {
			row := &v.(*Result).Averaged.Dead.Rows[2]
			row.Repeats, row.EachSeconds = 2, row.Seconds/3
		}},
		{RuleColumns, "four-minute", func(v any) {
			r := v.(*Result)
			band := r.Sampled.Band
			band.StartSeconds, band.EndSeconds = r.Averaged.Overview.StartSeconds, r.Averaged.Overview.EndSeconds
			band.ColumnSeconds = (band.EndSeconds - band.StartSeconds) / float64(band.Columns)
			r.Averaged.Overview.Band = &band
		}},
		{RuleColumns, "four-minute", func(v any) {
			w := &v.(*Result).Averaged.Overview
			w.GhostPoolDamage, w.GhostCommittedDamage = make([]float64, w.Columns-1), make([]float64, w.Columns)
		}},
	}

	for _, c := range cases {
		t.Run(string(c.rule)+"/"+c.fixture, func(t *testing.T) {
			v := loadFixtures(t)[c.fixture]
			if err := validateAny(v); err != nil {
				t.Fatalf("fixture fails before the mutation:\n%v", err)
			}

			c.mutate(v)

			err := validateAny(v)
			if err == nil {
				t.Fatalf("mutation passed the validator")
			}

			var got RuleErrors
			if !errors.As(err, &got) || !got.Has(c.rule) || !strings.Contains(err.Error(), string(c.rule)+":") {
				t.Fatalf("want rule %s, got:\n%v", c.rule, err)
			}
		})
	}
}
