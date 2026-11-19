package result

// Summary is a board row, and what a baseline keeps once its full result is gone.
type Summary struct {
	Fingerprint Fingerprint
	Encounter   EncounterSummary
	Outcome     Outcome

	DeadSeconds   float64
	LethalSeconds float64
	// FlatSeconds is pool over sidebar DPS (times targets for a pack); "vs flat" is DeadSeconds over it.
	FlatSeconds      float64
	RangeLowSeconds  float64
	RangeHighSeconds float64
	RangedInputs     int
	KillsPerSecond   float64

	Exact           bool
	ExpectedHits    float64
	OneShotFraction float64
	Outcomes        []HitOutcome

	Spread               SpreadForm
	StdDevSeconds        float64
	SamplingErrorSeconds float64
	Bins                 []Bin

	// Causes and GhostPoolDamage outlive the trace, for the ghosts on the bars and the plot.
	Causes          []CauseSeconds
	GhostEndSeconds float64
	GhostPoolDamage []float64
	// LethalCauses and GhostCommittedDamage are the lethal view's ghosts, BucketCauses the by-phase view's: the
	// averaged fight's rows per bucket, Bucket naming the bucket's label.
	LethalCauses         []CauseSeconds
	GhostCommittedDamage []float64
	BucketCauses         []CauseSeconds
}

type CauseSeconds struct {
	Cause   string
	Seconds float64
	// Bucket is the bucket's label in BucketCauses; empty elsewhere.
	Bucket string
}

// Summarize reduces a result to its board row.
func Summarize(r *Result) Summary {
	s := Summary{
		Fingerprint: r.Fingerprint,
		Encounter:   r.Encounter,
		Outcome:     r.Status.Outcome,
		Spread:      r.Spread,

		Exact:           r.Hits.Exact,
		ExpectedHits:    r.Hits.ExpectedHits,
		OneShotFraction: r.Hits.OneShotFraction,
	}
	if r.Hits.Exact {
		s.Outcomes = r.Hits.Outcomes
	}

	if r.Map != nil {
		s.DeadSeconds = r.Map.TotalSeconds
		s.LethalSeconds = r.Map.TotalSeconds
	}

	if f := r.Averaged; f != nil {
		s.DeadSeconds = f.DeadSeconds
		s.LethalSeconds = f.LethalSeconds
		s.GhostEndSeconds = f.EndSeconds
		s.GhostPoolDamage = f.Overview.PoolMinDamage

		s.GhostCommittedDamage = f.Overview.CommittedMinDamage

		if f.Lethal != nil {
			for _, row := range f.Lethal.Rows {
				s.LethalCauses = append(s.LethalCauses, CauseSeconds{Cause: row.Cause, Seconds: row.Seconds})
			}
		}

		for _, row := range f.Dead.Rows {
			for i, v := range row.BucketSeconds {
				if i < len(f.Buckets) {
					s.BucketCauses = append(s.BucketCauses, CauseSeconds{Cause: row.Cause, Seconds: v, Bucket: f.Buckets[i].Label})
				}
			}
		}

		for _, row := range f.Dead.Rows {
			s.Causes = append(s.Causes, CauseSeconds{Cause: row.Cause, Seconds: row.Seconds})

			for _, p := range row.Parts {
				if p.Term == TermSidebar {
					s.FlatSeconds += p.Seconds
				}
			}
		}
	}

	s.RangeLowSeconds, s.RangeHighSeconds = s.DeadSeconds, s.DeadSeconds
	if r.Ranged != nil {
		s.RangeLowSeconds = r.Ranged.AllLow.DeadSeconds
		s.RangeHighSeconds = r.Ranged.AllHigh.DeadSeconds
		s.RangedInputs = len(r.Ranged.Inputs)
	}

	if r.Pack != nil {
		s.KillsPerSecond = r.Pack.KillsPerSecond
	}

	if r.Sampled != nil {
		s.StdDevSeconds = r.Sampled.StdDevSeconds
		s.SamplingErrorSeconds = r.Sampled.SamplingErrorSeconds
		s.Bins = r.Sampled.Bins
	}

	return s
}

// Ranking ranks what-ifs by time saved on one encounter's averaged fight.
type Ranking struct {
	Encounter        string
	BaseDeadSeconds  float64
	BaseExpectedHits float64
	Done             int
	Total            int
	// Rows sorted by SavedSeconds, largest first.
	Rows     []RankRow
	Previews []BoardPreview
	// Solver is what ran each what-if: the timeline, or the constant-rate solver when the timeline was too slow;
	// empty in older results. Calcs is how many calcs the ranking paid for.
	Solver RankSolver
	Calcs  int
}

type RankSolver string

const (
	SolverTimeline     RankSolver = "timeline"
	SolverConstantRate RankSolver = "constant-rate"
)

type RankRow struct {
	WhatIf            string
	Category          string
	DeadSeconds       float64
	SavedSeconds      float64
	ExpectedHits      float64
	DeltaExpectedHits float64
	// Breakpoint is the next one after this what-if; zero when none is near.
	Breakpoint Breakpoint
	// Shrinks is the account row this what-if shrinks most.
	Shrinks string
}

// BoardPreview runs one what-if against every encounter: the board's second change column.
type BoardPreview struct {
	WhatIf string
	Rows   []PreviewRow
}

type PreviewRow struct {
	Encounter       string
	BaseDeadSeconds float64
	DeadSeconds     float64
	ChangeSeconds   float64
}
