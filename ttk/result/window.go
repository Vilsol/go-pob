package result

// Window is a fight reduced to Columns columns over [StartSeconds, EndSeconds]:
// the answer to a TraceQuery, and a fight's overview. Raw elements are listed
// only when the window holds at most RawLimit of them; their counts always are.
type Window struct {
	StartSeconds  float64
	EndSeconds    float64
	Columns       int
	ColumnSeconds float64
	RawLimit      int

	PoolMinDamage []float64
	PoolMaxDamage []float64
	// The dashed line: the pool once committed damage has landed.
	CommittedMinDamage []float64
	CommittedMaxDamage []float64
	// PaceFraction is damage dealt in the column over RotationDPS times its length.
	PaceFraction  []float64
	DominantState []int
	Skills        []SkillColumns
	Tracks        []TrackWindow

	HitCount   int
	HitMarks   []HitMark
	PointCount int
	Points     []PoolPoint
	SpanCount  int
	StateSpans []StateSpan

	// Account and Ledgers of the window, for a brushed window; nil in an overview. Buckets are the fight's
	// buckets cut to the window, the columns of the account's BucketSeconds and the ledgers' BucketDamage.
	Account *Account
	Ledgers []Ledger
	Buckets []Bucket
	// Band is the sampled fights' pool over this window at its columns, so the band follows zoom; nil in an overview.
	Band *Band
	// GhostPoolDamage and GhostCommittedDamage are a baseline run's averaged fight over this window at its columns,
	// the least of each column, so the ghosts follow zoom; nil without a baseline.
	GhostPoolDamage      []float64
	GhostCommittedDamage []float64
}

type SkillColumns struct {
	Skill  int
	Hits   []int
	Crits  []int
	Misses []int
}

type TrackWindow struct {
	Track string
	// CoverageFraction is the share of each column an interval track is on, weighted by probability.
	CoverageFraction []float64
	// MinValue and MaxValue are a step track's range in each column.
	MinValue     []float64
	MaxValue     []float64
	ElementCount int
	Intervals    []Interval
	Steps        []Step
}

type Interval struct {
	StartSeconds float64
	EndSeconds   float64
	// ProbabilityFraction is 1 in a sampled fight; in the averaged fight, the chance the state is on.
	ProbabilityFraction float64
	Label               string
	Reason              Reason
}

type Step struct {
	TimeSeconds float64
	Value       float64
}

type HitMark struct {
	TimeSeconds float64
	Ordinal     int
	Skill       int
	Enemy       int
	Kind        HitKind
	Damage      float64
	// PoolDamage is the pool left after the hit.
	PoolDamage float64
}

// PoolPoint is a corner of the pool line: straight between points, two points at one time where a hit steps it.
type PoolPoint struct {
	TimeSeconds   float64
	PoolDamage    float64
	PendingDamage float64
}

type StateSpan struct {
	StartSeconds float64
	EndSeconds   float64
	State        int
}
