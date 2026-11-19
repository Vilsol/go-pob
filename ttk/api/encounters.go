package api

import (
	"fmt"
	"math"
	"strconv"

	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/enemy"
	"github.com/Vilsol/go-pob/ttk/result"
	"github.com/Vilsol/go-pob/ttk/sim"
)

// Edit is a config set's encounter list after one operation: the line to store with
// PathOfBuilding.SetEncounterList, and the undo history's label for it.
type Edit struct {
	Line   string
	Action string
	// Names are the names the operation wrote, after any numbered suffix.
	Names []string
}

// Encounters decodes a stored list.
func Encounters(line string) ([]enemy.Encounter, error) {
	list, err := enemy.Decode(line)
	if err != nil {
		return nil, err //nolint:wrapcheck
	}
	return list, nil
}

func edited(list []enemy.Encounter, action string, names ...string) (Edit, error) {
	line, err := enemy.Encode(list)
	if err != nil {
		return Edit{}, err //nolint:wrapcheck
	}
	if len(list) == 0 {
		line = ""
	}
	return Edit{Line: line, Action: action, Names: names}, nil
}

// freeName is name, or name with the first numbered suffix no other encounter uses, as a copy
// between config sets names it.
func freeName(list []enemy.Encounter, skip int, name string) string {
	used := map[string]bool{}
	for i, e := range list {
		if i != skip {
			used[e.Name] = true
		}
	}
	free := name
	for n := 2; used[free]; n++ {
		free = name + " (" + strconv.Itoa(n) + ")"
	}
	return free
}

// CreateEncounter appends e to the list.
func CreateEncounter(line string, e enemy.Encounter) (Edit, error) {
	list, err := Encounters(line)
	if err != nil {
		return Edit{}, err
	}
	e.Name = freeName(list, -1, e.Name)
	return edited(append(list, e), "Added encounter "+e.Name, e.Name)
}

// UpdateEncounter replaces the encounter at index.
func UpdateEncounter(line string, index int, e enemy.Encounter) (Edit, error) {
	list, err := Encounters(line)
	if err != nil {
		return Edit{}, err
	}
	if index < 0 || index >= len(list) {
		return Edit{}, fmt.Errorf("no encounter %d of %d", index, len(list))
	}
	e.Name = freeName(list, index, e.Name)
	action := "Edited encounter " + e.Name
	if old := list[index].Name; old != e.Name {
		action = "Renamed encounter " + old + " to " + e.Name
	}
	list[index] = e
	return edited(list, action, e.Name)
}

// DeleteEncounter removes the encounter at index.
func DeleteEncounter(line string, index int) (Edit, error) {
	list, err := Encounters(line)
	if err != nil {
		return Edit{}, err
	}
	if index < 0 || index >= len(list) {
		return Edit{}, fmt.Errorf("no encounter %d of %d", index, len(list))
	}
	name := list[index].Name
	return edited(append(list[:index], list[index+1:]...), "Deleted encounter "+name)
}

// MoveEncounter moves the encounter at from to position to; the order is also the run order.
func MoveEncounter(line string, from, to int) (Edit, error) {
	list, err := Encounters(line)
	if err != nil {
		return Edit{}, err
	}
	if from < 0 || from >= len(list) || to < 0 || to >= len(list) {
		return Edit{}, fmt.Errorf("cannot move encounter %d to %d of %d", from, to, len(list))
	}
	e := list[from]
	list = append(list[:from], list[from+1:]...)
	list = append(list[:to], append([]enemy.Encounter{e}, list[to:]...)...)
	return edited(list, "Moved encounter "+e.Name, e.Name)
}

// CopyEncounters appends the encounters of from named in names (all when names is nil) to the list to,
// as enemy.CopyEncounters copies between two config sets of one build.
func CopyEncounters(from, to string, names []string) (Edit, error) {
	scratch := &pob.PathOfBuilding{Config: pob.Config{ActiveConfigSet: 1, ConfigSets: []pob.ConfigSet{{ID: 1}, {ID: 2}}}}
	if to != "" {
		scratch.Config.Inputs = []pob.Input{{Name: pob.EncountersInput, String: &to}}
	}
	if from != "" {
		scratch.Config.ConfigSets[1].Inputs = []pob.Input{{Name: pob.EncountersInput, String: &from}}
	}
	added, err := enemy.CopyEncounters(scratch, 2, 1, names)
	if err != nil {
		return Edit{}, err //nolint:wrapcheck
	}
	list, err := enemy.LoadEncounters(scratch, 1)
	if err != nil {
		return Edit{}, err //nolint:wrapcheck
	}
	action := "Copied " + strconv.Itoa(len(added)) + " encounters"
	if len(added) == 1 {
		action = "Copied encounter " + added[0]
	}
	return edited(list, action, added...)
}

func tierSixteen(name, rarity string, e enemy.Encounter) enemy.Encounter {
	e.Name, e.Enemy = name, enemy.Enemy{Stock: enemy.StockMonster.ID, Level: 83, Rarity: rarity}
	return e
}

// AddStandardMap appends a map index over the list's first pack, rare and unique monster, the standard map's
// counts and travel; a tier 16 one of each the list lacks is added first.
func AddStandardMap(line string) (Edit, error) {
	list, err := Encounters(line)
	if err != nil {
		return Edit{}, err
	}
	var added []string
	pick := func(match func(enemy.Encounter) bool, fallback enemy.Encounter) string {
		for _, e := range list {
			if match(e) {
				return e.Name
			}
		}
		fallback.Name = freeName(list, -1, fallback.Name)
		list = append(list, fallback)
		added = append(added, fallback.Name)
		return fallback.Name
	}
	single := func(rarity string) func(enemy.Encounter) bool {
		return func(e enemy.Encounter) bool {
			return kindOf(e) == result.KindBoss && e.Enemy.Stock == enemy.StockMonster.ID && e.Enemy.Rarity == rarity
		}
	}
	pack := pick(func(e enemy.Encounter) bool { return kindOf(e) == result.KindPack },
		tierSixteen("Tier 16 pack", "normal", enemy.Encounter{Settings: enemy.Settings{Count: 8, TargetsPerAction: 3}}))
	rare := pick(single("rare"), tierSixteen("Tier 16 rare", "rare", enemy.Encounter{}))
	mapBoss := tierSixteen("Tier 16 map boss", "unique", enemy.Encounter{})
	mapBoss.Enemy.MapBoss = new(bool)
	*mapBoss.Enemy.MapBoss = true
	boss := pick(single("unique"), mapBoss)

	m := enemy.Encounter{Name: freeName(list, -1, "Standard map")}
	for _, l := range sim.StandardMap(pack, rare, boss) {
		m.Map = append(m.Map, enemy.MapLine{Kind: string(l.Kind), Encounter: l.Encounter, Count: l.Count, Travel: l.BaseTravelSeconds})
	}
	return edited(append(list, m), "Added map index "+m.Name, append(added, m.Name)...)
}

// ConfigEnemy is the board's unsaved row while a config set has no encounters: the Config page's enemy.
func ConfigEnemy() enemy.Encounter {
	return enemy.Encounter{Name: "Config's enemy", Enemy: enemy.Enemy{Stock: result.EnemyFromConfig}}
}

func kindOf(e enemy.Encounter) result.EncounterKind {
	if len(e.Map) > 0 {
		return result.KindMap
	}
	if e.Settings.Count > 1 {
		return result.KindPack
	}
	return result.KindBoss
}

// defaultStart is warm for packs and cold for bosses.
func defaultStart(e enemy.Encounter) result.StartState {
	if kindOf(e) == result.KindPack {
		return result.StartWarm
	}
	return result.StartCold
}

func startOf(e enemy.Encounter) result.StartState {
	if s := result.StartState(e.Settings.Start); s == result.StartWarm || s == result.StartCold {
		return s
	}
	return defaultStart(e)
}

func targetsOf(e enemy.Encounter) int {
	return max(1, int(math.Round(e.Settings.TargetsPerAction)))
}

func enemyRef(e enemy.Enemy) result.EnemyRef {
	ref := result.EnemyRef{ID: e.Stock, AreaLevel: e.Level}
	if ref.ID == "" {
		ref.ID = enemy.StockMonster.ID
	}
	c := e.Custom
	if c == nil {
		return ref
	}
	add := func(key string, v *float64) {
		if v != nil {
			ref.Overrides = append(ref.Overrides, result.Override{Key: key, Value: *v})
		}
	}
	add("life", c.Life)
	add("energyShield", c.EnergyShield)
	add("ailmentThreshold", c.AilmentThreshold)
	add("armour", c.Armour)
	add("evasion", c.Evasion)
	if r := c.Resistances; r != nil {
		ref.Overrides = append(ref.Overrides,
			result.Override{Key: "fireResist", Value: float64(r.Fire)},
			result.Override{Key: "coldResist", Value: float64(r.Cold)},
			result.Override{Key: "lightningResist", Value: float64(r.Lightning)},
			result.Override{Key: "chaosResist", Value: float64(r.Chaos)})
	}
	return ref
}

// Request is a saved encounter as a run request names it. The saved encounter is the source of truth: a
// request is always derived from it, and the engine resolves the enemy from the saved form, which carries
// what an EnemyRef cannot (variety, rarity, map boss, a fractional target count).
func Request(e enemy.Encounter) result.Encounter {
	out := result.Encounter{
		Name:               e.Name,
		Kind:               kindOf(e),
		Enemy:              enemyRef(e.Enemy),
		MonsterMods:        e.Mods,
		Start:              startOf(e),
		ActionDelaySeconds: e.Settings.ActionDelay,
		ReactionSeconds:    e.Settings.ReactionTime,
	}
	if out.Kind == result.KindPack {
		out.Pack = &result.PackSetup{
			Members:          []result.PackMember{{Enemy: out.Enemy, Count: e.Settings.Count}},
			TargetsPerAction: targetsOf(e),
		}
	}
	if out.Kind == result.KindMap {
		out.Map = &result.MapSetup{}
		for _, l := range e.Map {
			out.Map.Lines = append(out.Map.Lines, result.MapLineSetup{
				Kind: result.MapLineKind(l.Kind), Encounter: l.Encounter, Count: l.Count, BaseTravelSeconds: l.Travel,
			})
		}
	}
	return out
}

func seconds(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64) + " s"
}

// Summarize is the board row's second line before any run: kind, level, start state, mod count and
// every setting that is not the default.
func Summarize(e enemy.Encounter) result.EncounterSummary {
	s := result.EncounterSummary{
		Name:        e.Name,
		Kind:        kindOf(e),
		AreaLevel:   e.Enemy.Level,
		Start:       startOf(e),
		MonsterMods: len(e.Mods),
	}
	if stock, ok := enemy.FindStock(e.Enemy.Stock, enemy.Sources{}); ok {
		if s.AreaLevel == 0 {
			s.AreaLevel = stock.Level
		}
		if stock.Uber {
			s.Tags = append(s.Tags, "70% less taken")
		}
	}
	if e.Enemy.Custom != nil {
		s.Tags = append(s.Tags, "custom")
	}
	if s.Start != defaultStart(e) {
		s.Settings = append(s.Settings, string(s.Start)+" start")
	}
	if e.Settings.ActionDelay != 0 {
		s.Settings = append(s.Settings, "action delay "+seconds(e.Settings.ActionDelay))
	}
	if e.Settings.ReactionTime != 0 {
		s.Settings = append(s.Settings, "reaction "+seconds(e.Settings.ReactionTime))
	}
	if s.Kind == result.KindPack {
		s.Settings = append(s.Settings, strconv.Itoa(e.Settings.Count)+" enemies", strconv.Itoa(targetsOf(e))+" targets per action")
	}
	return s
}
