package api

import (
	"encoding/json"
	"hash/fnv"
	"slices"
	"strconv"

	"github.com/Vilsol/go-pob/builds"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/result"
)

// Board is what the page shows before any run: the active config set's encounters with their
// fingerprints, and every set's list for "Copy from config set".
type Board struct {
	// Build fingerprints the build without its encounters, notes, view state or saved stats.
	Build          string
	ConfigSet      int
	ConfigSetTitle string
	Sets           []ConfigSetEncounters
	// Rows are the active set's saved encounters in their order; with none, one unsaved row of
	// the Config page's enemy.
	Rows []BoardEncounter
	// Error is why the active set's list could not be read; Rows then holds the unsaved row.
	Error string
}

type ConfigSetEncounters struct {
	ID    int
	Title string
	Names []string
}

type BoardEncounter struct {
	// Saved is false for the unsaved row: nothing is written until the user adds or edits it.
	Saved       bool
	Encounter   enemy.Encounter
	Request     result.Encounter
	Summary     result.EncounterSummary
	Fingerprint result.Fingerprint
	// Seed is derived from the encounter, so two runs of one build agree.
	Seed uint32
}

func hash(parts ...[]byte) string {
	h := fnv.New64a()
	for _, p := range parts {
		_, _ = h.Write(p)
		_, _ = h.Write([]byte{0})
	}
	return strconv.FormatUint(h.Sum64(), 36)
}

func withoutEncounters(inputs []pob.Input) []pob.Input {
	return slices.DeleteFunc(slices.Clone(inputs), func(in pob.Input) bool { return in.Name == pob.EncountersInput })
}

// BuildFingerprint hashes the saved build without what cannot change a result: the encounter lists,
// the notes, the tree view and the stats saved with it.
func BuildFingerprint(b *pob.PathOfBuilding) (string, error) {
	c := *b
	c.Notes, c.RichNotes, c.TreeView = "", nil, pob.TreeView{}
	c.Build.PlayerStats, c.Build.FullDPSSkills, c.Build.MinionStats = nil, nil, nil
	c.Config.Inputs = withoutEncounters(b.Config.Inputs)
	c.Config.ConfigSets = slices.Clone(b.Config.ConfigSets)
	for i := range c.Config.ConfigSets {
		c.Config.ConfigSets[i].Inputs = withoutEncounters(c.Config.ConfigSets[i].Inputs)
	}
	xml, err := builds.SerializeBuild(&c)
	if err != nil {
		return "", err //nolint:wrapcheck
	}
	return hash(xml), nil
}

func encounterKeys(e enemy.Encounter) (string, string) {
	e.Name = ""
	whole, _ := json.Marshal(e)
	part, _ := json.Marshal(struct {
		Enemy enemy.Enemy
		Mods  []string
	}{e.Enemy, e.Mods})
	return hash(whole), hash(part)
}

// Fingerprint keys one encounter's result; a rename keeps it.
func Fingerprint(build string, e enemy.Encounter, data, engine string) result.Fingerprint {
	enc, en := encounterKeys(e)
	return result.Fingerprint{Build: build, Encounter: enc, Enemy: en, Data: data, Engine: engine}
}

// fingerprintIn is e's fingerprint in its list: a map index also keys on the encounters its lines name,
// so an edit to one of them makes the map stale.
func fingerprintIn(build string, e enemy.Encounter, list []enemy.Encounter, data, engine string) result.Fingerprint {
	f := Fingerprint(build, e, data, engine)
	if len(e.Map) == 0 {
		return f
	}
	parts := [][]byte{[]byte(f.Encounter)}
	for _, l := range e.Map {
		if i := slices.IndexFunc(list, func(x enemy.Encounter) bool { return x.Name == l.Encounter }); i >= 0 {
			enc, _ := encounterKeys(list[i])
			parts = append(parts, []byte(l.Encounter), []byte(enc))
		}
	}
	f.Encounter = hash(parts...)
	return f
}

func seedOf(e enemy.Encounter) uint32 {
	enc, _ := encounterKeys(e)
	h := fnv.New32a()
	_, _ = h.Write([]byte(enc))
	return h.Sum32()
}

func row(build string, e enemy.Encounter, list []enemy.Encounter, saved bool, data, engine string) BoardEncounter {
	return BoardEncounter{
		Saved:       saved,
		Encounter:   e,
		Request:     Request(e),
		Summary:     Summarize(e),
		Fingerprint: fingerprintIn(build, e, list, data, engine),
		Seed:        seedOf(e),
	}
}

func setTitle(s pob.ConfigSet) string {
	if s.Title == nil || *s.Title == "" {
		return "Default"
	}
	return *s.Title
}

// ReadBoard reads b's board for data and engine versions.
func ReadBoard(b *pob.PathOfBuilding, data, engine string) (Board, error) {
	build, err := BuildFingerprint(b)
	if err != nil {
		return Board{}, err
	}
	out := Board{Build: build, ConfigSet: activeConfigSetID(b)}
	sets := b.Config.ConfigSets
	if len(sets) == 0 {
		sets = []pob.ConfigSet{{ID: 1}}
	}
	for _, s := range sets {
		if s.ID == out.ConfigSet {
			out.ConfigSetTitle = setTitle(s)
		}
		list, _ := enemy.LoadEncounters(b, s.ID)
		names := make([]string, 0, len(list))
		for _, e := range list {
			names = append(names, e.Name)
		}
		out.Sets = append(out.Sets, ConfigSetEncounters{ID: s.ID, Title: setTitle(s), Names: names})
	}
	list, err := enemy.LoadEncounters(b, out.ConfigSet)
	if err != nil {
		out.Error = err.Error()
	}
	for _, e := range list {
		out.Rows = append(out.Rows, row(build, e, list, true, data, engine))
	}
	if len(out.Rows) == 0 {
		out.Rows = []BoardEncounter{row(build, ConfigEnemy(), nil, false, data, engine)}
	}
	return out, nil
}
