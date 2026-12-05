// Package result is the one result type of the time-to-kill page: what a run
// reports, as flat data the worker hands to the page. Nothing here calculates.
//
// Field names are the JSON keys and the JavaScript names (crystalline keys plain
// data by Go field name and ignores json tags), so no field carries a tag.
// Every number names its unit: Seconds, Fraction (0..1), Damage, DPS,
// PerSecond, Ratio, Value (unit stated beside it), Count.
package result

// Schema is bumped on any change a consumer has to notice.
const Schema = 1

type Outcome string

const (
	OutcomeKilled    Outcome = "killed"
	OutcomeNotKilled Outcome = "not-killed"
	OutcomeFailed    Outcome = "failed"
	OutcomeCancelled Outcome = "cancelled"
)

// Phase is one step of a run, in the order the page receives them.
type Phase string

const (
	PhaseAveraged Phase = "averaged"
	PhaseSampled  Phase = "sampled"
	PhaseSplit    Phase = "split"
	PhaseRanged   Phase = "ranged"
	PhaseHolds    Phase = "holds"
)

type FightKind string

const (
	FightAveraged FightKind = "averaged"
	FightSampled  FightKind = "sampled"
)

// Pick says which sampled fight is shown.
type Pick string

const (
	PickNone   Pick = ""
	PickMedian Pick = "median"
	PickFast   Pick = "fast"
	PickSlow   Pick = "slow"
	PickBin    Pick = "bin"
)

// SpreadForm is chosen by the engine; the page invents no threshold.
type SpreadForm string

const (
	SpreadHits      SpreadForm = "hits"
	SpreadHistogram SpreadForm = "histogram"
	SpreadFigure    SpreadForm = "figure"
)

type HitKind string

const (
	HitNormal HitKind = "hit"
	HitCrit   HitKind = "crit"
	HitMiss   HitKind = "miss"
)

type Result struct {
	Schema      int
	Fingerprint Fingerprint
	Encounter   EncounterSummary
	Status      Status
	Spread      SpreadForm

	Reference ReferenceRates
	// Rotation in priority order; HitMark.Skill and SkillColumns index it.
	Rotation []RotationEntry
	// States visited by any fight of this result; StateUse.State indexes it.
	States  []VisitedState
	Owned   []OwnedState
	Assumed []AssumedState

	// Averaged is nil only for a map index.
	Averaged *Fight
	Median   *Fight
	Sampled  *Sampled
	Hits     HitsToKill
	Levers   *Levers
	Ranged   *Ranged
	Holds    []Hold
	Pack     *Pack
	Map      *MapIndex
}

type Status struct {
	Outcome Outcome
	Reason  string
	// Phases filled so far, in order.
	Phases     []Phase
	CapSeconds float64
}

type ReferenceRates struct {
	SidebarDPS   float64
	SidebarLabel string
	// ConfigDPS is the calc against this enemy in the state Config asserts,
	// summing skills the way PoB does.
	ConfigDPS float64
	// RotationDPS is the scheduled rotation's rate; R in the account.
	RotationDPS      float64
	SharedActionTime bool
}

type RotationEntry struct {
	Skill           string
	SkillGroup      int
	CooldownSeconds float64
	// Role is how the priority list uses the skill; empty for a result without a scheduled rotation.
	Role          SkillRole
	ActionSeconds float64
	StoredUses    int
	// CalcDPS is the skill's DPS as PoB counts it; ScheduledDPS its rate in the scheduled rotation in the
	// Config state, which the entries sum to RotationDPS.
	CalcDPS      float64
	ScheduledDPS float64
	// ActionShareFraction is the share of the scheduled rotation's time a brand's casts take; 0 for other roles.
	ActionShareFraction float64
	// AttachedSeconds is how long a brand stays attached after its cast lands; 0 when it stays until it is replaced.
	AttachedSeconds float64
}

type SkillRole string

const (
	RoleMain SkillRole = "main"
	// RoleCooldown is used whenever ready, before the main skill, and takes action time.
	RoleCooldown SkillRole = "cooldown"
	// RoleIndependent acts on its own clock: triggered, a totem, a minion, a mirage.
	RoleIndependent SkillRole = "independent"
	// RoleSpam competes with the main skill for action time without a cooldown, so the list never reaches it.
	RoleSpam SkillRole = "spam"
	// RoleBrand takes action time to cast and refresh, and activates on its own clock while attached.
	RoleBrand SkillRole = "brand"
)

type VisitedState struct {
	Signature []OwnedValue
	Calc      CalcSummary
}

type OwnedValue struct {
	Owned string
	// Value is 0/1 for on-or-off states, a count otherwise.
	Value float64
}

type CalcSummary struct {
	HitDamage          float64
	CritChanceFraction float64
	HitChanceFraction  float64
	DPS                float64
}

// OwnedState is one state the page owns instead of Config.
type OwnedState struct {
	ID    string
	Label string
	// Simulated is false for an owned state this engine version does not simulate yet.
	Simulated    bool
	ConfigOption string
	ConfigValue  string
	Track        string
	// Why is why a state that is not simulated is not; empty for a simulated one.
	Why string
	// SimulatedMeanValue is a simulated count's mean over the averaged fight, to set beside ConfigValue; nil for
	// a state that is not a count the fight runs by rule.
	SimulatedMeanValue *float64
}

type AssumedState struct {
	Label        string
	ConfigOption string
	Value        string
}

type Fight struct {
	Kind FightKind
	Seed uint32
	Pick Pick
	// PercentileFraction is where this fight's kill time sits among the sampled fights.
	PercentileFraction float64

	Killed        bool
	DeadSeconds   float64
	LethalSeconds float64
	// EndSeconds is DeadSeconds, or the cap when not killed.
	EndSeconds    float64
	PoolDamage    float64
	EndPoolDamage float64
	Actions       int
	Hits          int

	// Buckets partition [0, EndSeconds]: boss phases when the boss has them, time buckets otherwise.
	Buckets     []Bucket
	Ledgers     []Ledger
	Dead        Account
	Lethal      *Account
	Enemy       EnemySide
	Annotations []Annotation
	Tracks      []Track
	Overview    Window
}

type Bucket struct {
	StartSeconds float64
	EndSeconds   float64
	Label        string
}

type Ledger struct {
	// Enemy indexes Pack.Enemies; 0 for a single enemy.
	Enemy                     int
	PoolDamage                float64
	EndPoolDamage             float64
	AddedDamage               float64
	CulledDamage              float64
	OverkillDamage            float64
	CommittedNeverDealtDamage float64
	Sources                   []LedgerSource
}

type LedgerSource struct {
	Source string
	// Damage includes this source's share of overkill.
	Damage       float64
	BucketDamage []float64
}

type Basis string

const (
	BasisDead   Basis = "dead"
	BasisLethal Basis = "lethal"
	BasisWindow Basis = "window"
)

// Account is section 7.6 over [StartSeconds, EndSeconds]. With R = RotationDPS:
// sum of States.Damage = StartPool - EndPool + Added - Culled + Overkill, and
// the rows sum to EndSeconds - StartSeconds.
type Account struct {
	Basis           Basis
	StartSeconds    float64
	EndSeconds      float64
	StartPoolDamage float64
	EndPoolDamage   float64
	AddedDamage     float64
	CulledDamage    float64
	OverkillDamage  float64
	// Rates as used here: Reference times targets per action for a pack.
	SidebarDPS  float64
	ConfigDPS   float64
	RotationDPS float64

	States               []StateUse
	Rows                 []CauseRow
	Splits               []Split
	SplitCalcs           int
	SplitCoveredFraction float64
}

type StateUse struct {
	State   int
	Seconds float64
	// Damage delivered (dead basis) or committed (lethal basis) in this state.
	Damage float64
	// ExpectedDamage of the same actions; equals Damage in an averaged fight.
	ExpectedDamage float64
}

type CauseGroup string

const (
	GroupStart     CauseGroup = "start"
	GroupYours     CauseGroup = "yours"
	GroupEncounter CauseGroup = "encounter"
	GroupSettings  CauseGroup = "settings"
	GroupNotSplit  CauseGroup = "not-split"
	GroupLuck      CauseGroup = "luck"
)

// Term is which part of the identity a part's seconds come from.
type Term string

const (
	TermSidebar  Term = "sidebar"  // removed / SidebarDPS
	TermEnemy    Term = "enemy"    // removed / ConfigDPS - removed / SidebarDPS
	TermRotation Term = "rotation" // removed / RotationDPS - removed / ConfigDPS
	TermAdded    Term = "added"    // added / R
	TermCulled   Term = "culled"   // -culled / R
	TermOverkill Term = "overkill" // overkill / R
	TermDeficit  Term = "deficit"  // a share of sum(tau - expected / R)
	TermLuck     Term = "luck"     // a share of sum(expected - damage) / R
)

type CauseRow struct {
	// Cause names the row in a hold request.
	Cause         string
	Group         CauseGroup
	Label         string
	Seconds       float64
	Parts         []Part
	BucketSeconds []float64
	Spans         []Span
	Repeats       int
	// Kind says what the row is about, so its levers need no reading of Cause; empty in older results.
	Kind CauseKind
	// EachSeconds is Seconds over Repeats for a cause that recurs ("31 windows, 0.69 s each"); 0 otherwise.
	EachSeconds float64
}

type CauseKind string

const (
	CauseKindSidebar    CauseKind = "sidebar"
	CauseKindEnemy      CauseKind = "enemy"
	CauseKindRotation   CauseKind = "rotation"
	CauseKindFlask      CauseKind = "flask"
	CauseKindStacks     CauseKind = "stacks"
	CauseKindLifeBands  CauseKind = "life-bands"
	CauseKindAilments   CauseKind = "ailments"
	CauseKindWholeHits  CauseKind = "whole-hits"
	CauseKindImmune     CauseKind = "immune"
	CauseKindRecovery   CauseKind = "recovery"
	CauseKindMonsterMod CauseKind = "monster-mod"
	CauseKindRecently   CauseKind = "recently"
	CauseKindDelays     CauseKind = "delays"
	CauseKindSeveral    CauseKind = "several"
	CauseKindLuck       CauseKind = "luck"
	// CauseKindTargets is a pack's target slots left empty when fewer enemies are alive than one action hits.
	CauseKindTargets CauseKind = "targets"
)

type Part struct {
	Label   string
	Term    Term
	Seconds float64
	Track   string
}

type Reason string

const (
	ReasonNone        Reason = ""
	ReasonNotBuilt    Reason = "not-built-yet"
	ReasonExpired     Reason = "expired"
	ReasonPhaseReset  Reason = "reset-by-phase"
	ReasonReaction    Reason = "waiting-on-reaction"
	ReasonImmune      Reason = "immune"
	ReasonGuarded     Reason = "guarded"
	ReasonActionDelay Reason = "action-delay"
)

type Span struct {
	StartSeconds float64
	EndSeconds   float64
	Reason       Reason
}

// Split is one state whose deficit several owned values share by log share.
type Split struct {
	State          int
	DeficitSeconds float64
	Shares         []Share
	Unstable       bool
}

type Share struct {
	Cause string
	// RestoredRatio is damage with only this cause restored over damage as it was.
	RestoredRatio float64
	ShareFraction float64
}

type EnemySide struct {
	Added        []PoolFlow
	CulledDamage float64
}

type PoolFlow struct {
	Source string
	Damage float64
}

type AnnotationKind string

const (
	AnnotationPhase    AnnotationKind = "phase"
	AnnotationImmune   AnnotationKind = "immune"
	AnnotationGuarded  AnnotationKind = "guarded"
	AnnotationModCycle AnnotationKind = "mod-cycle"
	AnnotationLowLife  AnnotationKind = "low-life"
	AnnotationCull     AnnotationKind = "cull"
)

type Annotation struct {
	Kind         AnnotationKind
	Label        string
	StartSeconds float64
	EndSeconds   float64
	// LevelFraction is the pool fraction of a level annotation (low life, cull).
	LevelFraction float64
	Source        string
}

type TrackGroup string

const (
	TrackPace     TrackGroup = "pace"
	TrackActions  TrackGroup = "actions"
	TrackBuffs    TrackGroup = "buffs"
	TrackStacks   TrackGroup = "stacks"
	TrackCharges  TrackGroup = "charges"
	TrackEnemy    TrackGroup = "enemy"
	TrackConstant TrackGroup = "constant"
)

type TrackKind string

const (
	TrackIntervals TrackKind = "intervals"
	TrackSteps     TrackKind = "steps"
	TrackMarks     TrackKind = "marks"
)

// Track describes one track; its series for a window is a TrackWindow with the same ID.
type Track struct {
	ID           string
	Group        TrackGroup
	Kind         TrackKind
	Label        string
	Owned        string
	Constant     bool
	ChanceDriven bool
	// The one number a table would give: whichever the kind uses.
	UptimeFraction float64
	MaxValue       float64
	RatePerSecond  float64
	// Skill is an action track's rotation entry; other groups leave it 0.
	Skill int
}

type Sampled struct {
	Runs                 int
	KilledRuns           int
	MeanSeconds          float64
	StdDevSeconds        float64
	SamplingErrorSeconds float64
	Percentiles          Percentiles
	MedianSeed           uint32
	FastSeed             uint32
	SlowSeed             uint32
	Bins                 []Bin
	Band                 Band
}

// Percentiles of the kill time over the killed runs.
type Percentiles struct {
	P5Seconds  float64
	P25Seconds float64
	P50Seconds float64
	P75Seconds float64
	P95Seconds float64
}

type Bin struct {
	StartSeconds float64
	EndSeconds   float64
	Runs         int
	// Seed of a run in this bin, for "show a fight from this bar".
	Seed uint32
}

// Band is the pool across sampled fights at a fixed column count.
type Band struct {
	StartSeconds  float64
	EndSeconds    float64
	Columns       int
	ColumnSeconds float64
	P5Damage      []float64
	P25Damage     []float64
	P50Damage     []float64
	P75Damage     []float64
	P95Damage     []float64
}

type HitsToKill struct {
	// Exact says the engine used the exact distribution; the ladder and the one-shot cell need it.
	Exact           bool
	ExpectedHits    float64
	OneShotFraction float64
	Outcomes        []HitOutcome
}

type HitOutcome struct {
	Hits                int
	Seconds             float64
	ProbabilityFraction float64
	Condition           string
}

// Levers are read off the averaged fight.
type Levers struct {
	// CumulativeDamage after each of the last few hits, oldest first; FirstHit is the first one's ordinal.
	CumulativeDamage []float64
	FirstHit         int
	// CullSeconds is when the pool crossed CullFraction of its maximum; 0 if never.
	CullSeconds  float64
	CullFraction float64
	StackCaps    []StackCap
	Flasks       []FlaskTimes
	// OnePercentSeconds is the change in dead time for 1% more damage.
	OnePercentSeconds float64
	Breakpoints       []Breakpoint
	// FlippedStart re-runs the whole encounter from the other start; FlippedDeadSeconds is its dead time, 0 if not killed.
	FlippedStart       StartState
	FlippedDeadSeconds float64
	// FlippedSavedSeconds is DeadSeconds less FlippedDeadSeconds when both fights kill: what the other start saves.
	FlippedSavedSeconds float64
	// SlackFraction is the share of its damage the averaged fight can lose before the kill takes another action.
	SlackFraction float64
	// CullingSavedSeconds is what a culling hit (10% of maximum life) would save a build without cull; 0 with cull.
	CullingSavedSeconds float64
	// EnemyDifferences are the enemy's values that differ from Config's: what "This enemy, not Config's" is made of.
	EnemyDifferences []EnemyDifference
}

type EnemyDifference struct {
	Label        string
	ConfigOption string
	// ConfigDefault: Config leaves the option at its default, so ConfigValue is not set.
	ConfigDefault  bool
	ConfigValue    float64
	EncounterValue float64
}

type StackCap struct {
	Track      string
	CapSeconds float64
	MaxValue   float64
}

type FlaskTimes struct {
	Track           string
	DurationSeconds float64
	ExpirySeconds   []float64
	RefillSeconds   []float64
	// CoverSeconds is the duration that would leave no gap before the kill.
	CoverSeconds float64
	// GainPerSecond is the flask's charge gain now; CoverGainPerSecond the gain that would leave no gap before the kill.
	GainPerSecond      float64
	CoverGainPerSecond float64
}

type Breakpoint struct {
	Label string
	// MoreDamageFraction or HitChanceFraction is the change; the other is 0.
	MoreDamageFraction float64
	HitChanceFraction  float64
	FromSeconds        float64
	ToSeconds          float64
	// KillsFraction is the share of kills the change moves.
	KillsFraction float64
}

type Ranged struct {
	// Inputs sorted by swing, largest first.
	Inputs  []RangedInput
	AllLow  RunSummary
	AllHigh RunSummary
}

type RangedInput struct {
	ID           string
	Label        string
	Unit         string
	LowValue     float64
	NominalValue float64
	HighValue    float64
	Why          string
	Settle       string
	// Cause is the account row this input feeds.
	Cause            string
	CauseLowSeconds  float64
	CauseHighSeconds float64
	Low              RunSummary
	High             RunSummary
	SwingSeconds     float64
}

type RunSummary struct {
	Fight         FightRef
	Killed        bool
	DeadSeconds   float64
	LethalSeconds float64
}

// Hold is "if this were gone": a real averaged run with one cause held at its Config value.
type Hold struct {
	Cause         string
	Killed        bool
	DeadSeconds   float64
	LethalSeconds float64
	SavedSeconds  float64
}

type Pack struct {
	Count            int
	TargetsPerAction int
	KillsPerSecond   float64
	Kinds            []PackKind
	Enemies          []PackEnemy
	Alive            []Step
}

type PackKind struct {
	Label      string
	Count      int
	PoolDamage float64
	Hits       HitsToKill
}

type PackEnemy struct {
	Kind          int
	LethalSeconds float64
	DeadSeconds   float64
}

type MapLineKind string

const (
	MapPack   MapLineKind = "pack"
	MapRare   MapLineKind = "rare"
	MapBoss   MapLineKind = "boss"
	MapTravel MapLineKind = "travel"
)

type MapIndex struct {
	Label        string
	Lines        []MapLine
	TotalSeconds float64
}

type MapLine struct {
	Kind  MapLineKind
	Label string
	// Encounter names the saved encounter a line shows when selected.
	Encounter     string
	Count         int
	EachSeconds   float64
	TravelSeconds float64
	TotalSeconds  float64
}
