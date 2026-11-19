package result

type EncounterKind string

const (
	KindBoss EncounterKind = "boss"
	KindPack EncounterKind = "pack"
	KindMap  EncounterKind = "map"
)

type StartState string

const (
	StartWarm StartState = "warm"
	StartCold StartState = "cold"
)

// Encounter is one saved encounter, as the build stores it.
type Encounter struct {
	Name  string
	Kind  EncounterKind
	Enemy EnemyRef
	// MonsterMods are monster-domain mod ids.
	MonsterMods        []string
	Start              StartState
	ActionDelaySeconds float64
	ReactionSeconds    float64
	Pack               *PackSetup
	Map                *MapSetup
}

// EnemyRef names an enemy of the enemy model; any override forks it into a custom enemy.
type EnemyRef struct {
	ID        string
	AreaLevel int
	Overrides []Override
}

// EnemyFromConfig as EnemyRef.ID is the Config page's enemy: the empty board's unsaved row.
const EnemyFromConfig = "config"

type Override struct {
	Key   string
	Value float64
}

type PackSetup struct {
	Members          []PackMember
	TargetsPerAction int
}

type PackMember struct {
	Enemy EnemyRef
	Count int
}

type MapSetup struct {
	Lines []MapLineSetup
}

type MapLineSetup struct {
	Kind MapLineKind
	// Encounter names another saved encounter of the same list.
	Encounter         string
	Count             int
	BaseTravelSeconds float64
}

// EncounterSummary is the summary line and the board row's second line.
type EncounterSummary struct {
	Name        string
	Kind        EncounterKind
	AreaLevel   int
	Start       StartState
	MonsterMods int
	// Tags are enemy facts worth a word ("70% less taken").
	Tags []string
	// Settings lists every setting that is not the default.
	Settings []string
}

// Fingerprint keys staleness, the result cache and the change column.
type Fingerprint struct {
	Build     string
	Encounter string
	// Enemy keys the state-lookup cache with Build; warm and cold variants share it.
	Enemy  string
	Data   string
	Engine string
}

type RunMode string

const (
	// ModeAveraged runs phase 1 only: the board's change column and ranking need no more.
	ModeAveraged RunMode = "averaged"
	ModeFull     RunMode = "full"
)

type RunRequest struct {
	Run        string
	Encounter  Encounter
	Mode       RunMode
	Seed       uint32
	Samples    int
	CapSeconds float64
	Columns    int
}

type Progress struct {
	Run           string
	Phase         Phase
	StatesVisited int
	SamplesDone   int
	SamplesTotal  int
}

type CancelRequest struct {
	Run string
}

type Bound string

const (
	BoundNominal Bound = ""
	BoundLow     Bound = "low"
	BoundHigh    Bound = "high"
)

// AllInputs as FightRef.Ranged moves every ranged input to the bound.
const AllInputs = "*"

// FightRef names one fight of a run.
type FightRef struct {
	Run  string
	Kind FightKind
	Seed uint32
	// Ranged is a ranged input's ID, AllInputs, or empty for the nominal fight.
	Ranged string
	Bound  Bound
}

type TraceQuery struct {
	Fight        FightRef
	StartSeconds float64
	EndSeconds   float64
	Columns      int
}

// SeedRequest re-runs one sampled fight from its seed: trace, tracks and account with its luck row.
type SeedRequest struct {
	Run     string
	Seed    uint32
	Columns int
}

type HoldRequest struct {
	Run   string
	Cause string
}

type RankRequest struct {
	Run        string
	Categories []string
}

type PreviewRequest struct {
	WhatIf     string
	Encounters []string
}
