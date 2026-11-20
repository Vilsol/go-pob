package enemy

import (
	"strconv"

	"github.com/Vilsol/go-pob/ttk/enemy/bosssheet"
)

// Kind groups stock enemies the way the picker does.
type Kind string

const (
	KindMonster  Kind = "monster"
	KindMapBoss  Kind = "map-boss"
	KindPinnacle Kind = "pinnacle"
	KindUber     Kind = "uber"
)

// StockEntry is one enemy the page offers without editing.
type StockEntry struct {
	ID   string
	Name string
	Kind Kind
	// Varieties are the fight's monsters by MonsterVarieties.Id; the first is the one whose pool
	// the page shows.
	Varieties []string
	// Arena is the WorldAreas.Id whose level the fight takes; with Uber, the map device recipe that
	// opens it sets the level and adds its mods instead.
	Arena string
	Uber  bool
	// MapBoss: MonsterMapBossDifficulty applies. poedb's figures for every pinnacle boss need it.
	MapBoss bool
	// LifeTable: the variety's template scripts set an additional_life_scaling_index.
	LifeTable bool
	// Level is the fight's level when it is known without a table: a map boss's tier level.
	Level int
}

// StockMonster is the ordinary monster at a chosen area level and rarity.
var StockMonster = StockEntry{ID: "monster", Name: "Monster", Kind: KindMonster}

func fight(id, name string, kind Kind, arena string, varieties ...string) StockEntry {
	return StockEntry{ID: id, Name: name, Kind: kind, Arena: arena, Varieties: varieties, MapBoss: true}
}

func withUber(e StockEntry) []StockEntry {
	u := e
	u.ID, u.Name, u.Kind, u.Uber = e.ID+"-uber", "Uber "+e.Name, KindUber, true
	return []StockEntry{e, u}
}

func primordial(e StockEntry) StockEntry {
	e.LifeTable = true
	return e
}

// pinnacleFights are the fights behind the ten uber map device recipes and their normal versions:
// which varieties each fight uses and which arena it is in, as the 3.30 MapDeviceRecipes and
// WorldAreas rows give them, and which carry the Primordial life table, as their template scripts set it.
var pinnacleFights = concat(
	withUber(fight("shaper", "The Shaper", KindPinnacle, "MapWorldsShapersRealm", "TheShaperBoss")),
	withUber(fight("uber-elder", "Uber Elder", KindPinnacle, "MapWorldsElderArenaUber", "TheElderUber", "TheShaperBossUberElder")),
	withUber(fight("sirus", "Sirus, Awakener of Worlds", KindPinnacle, "AtlasExilesBoss5", "AtlasExile5", "AtlasExile5Throne")),
	withUber(fight("cortex", "Venarius", KindPinnacle, "Synthesis_MapBoss", "SynthesisVenariusBoss")),
	withUber(fight("maven", "The Maven", KindPinnacle, "MavenBoss", "TheMaven", "MavenBrainBoss")),
	withUber(primordial(fight("exarch", "The Searing Exarch", KindPinnacle, "MapWorldsPrimordialBoss3", "CleansingBoss"))),
	withUber(primordial(fight("eater", "The Eater of Worlds", KindPinnacle, "MapWorldsPrimordialBoss4", "ConsumeBoss"))),
	[]StockEntry{
		primordial(fight("fear", "Incarnation of Fear", KindPinnacle, "MapWorldsMemoryBoss1", "AngerBoss")),
		primordial(fight("dread", "Incarnation of Dread", KindPinnacle, "MapWorldsMemoryBoss3", "BenevolenceBoss")),
		primordial(fight("neglect", "Incarnation of Neglect", KindPinnacle, "MapWorldsMemoryBoss2", "IgnoranceBoss")),
		uber(primordial(fight("fear", "Incarnation of Fear", KindPinnacle, "MapWorldsMemoryBoss1_Uber", "AngerBossUBER"))),
		uber(primordial(fight("dread", "Incarnation of Dread", KindPinnacle, "MapWorldsMemoryBoss3_Uber", "BenevolenceBossUBER"))),
		uber(primordial(fight("neglect", "Incarnation of Neglect", KindPinnacle, "MapWorldsMemoryBoss2_Uber", "IgnoranceBossUBER"))),
	},
)

func uber(e StockEntry) StockEntry { return withUber(e)[1] }

func concat(groups ...[]StockEntry) []StockEntry {
	var out []StockEntry
	for _, g := range groups {
		out = append(out, g...)
	}
	return out
}

// StockList is every stock enemy the sources allow, and the tables whose absence hides a group.
func StockList(src Sources) ([]StockEntry, []string) {
	out := append([]StockEntry{StockMonster}, pinnacleFights...)
	if src.Areas == nil {
		return out, []string{WaitsMaps}
	}
	for _, m := range src.Areas.Maps() {
		level, _ := src.Areas.MapTierLevel(m.Tier)
		for _, boss := range m.Bosses {
			out = append(out, StockEntry{
				ID: "map:" + m.WorldAreaID + ":" + strconv.Itoa(m.Tier) + ":" + boss, Name: m.Name + " (tier " + strconv.Itoa(m.Tier) + ")",
				Kind: KindMapBoss, Varieties: []string{boss}, Arena: m.WorldAreaID, MapBoss: true, Level: level,
			})
		}
	}
	return out, nil
}

// FindStock is the stock entry with id.
func FindStock(id string, src Sources) (StockEntry, bool) {
	list, _ := StockList(src)
	for _, e := range list {
		if e.ID == id {
			return e, true
		}
	}
	return StockEntry{}, false
}

// Resolved is an encounter's enemy ready for a run.
type Resolved struct {
	Entry    StockEntry
	Monsters []Stats // one per variety of the fight; none while the level is unknown
	// Mods are the map device recipe's mods, then the encounter's.
	Mods []string
	// DamageTakenMorePercent is the final damage-taken modifier the mods carry (-70 on an uber fight).
	DamageTakenMorePercent float64
	// Custom reports that values were edited away from the stock ones.
	Custom bool
	// Sheet is the boss's hand-written entry; Phases is empty when it has none.
	Sheet bosssheet.Boss
	// NoPhases says why a boss is fought as one pool; empty for a monster or a phased boss.
	NoPhases string
	Waits    []string
}

// ResolveEncounter resolves the enemy an encounter names. Custom values replace the first monster's.
func (t *Tables) ResolveEncounter(enc Encounter, src Sources) Resolved {
	entry := StockMonster
	var out Resolved
	if enc.Enemy.Stock != "" {
		e, ok := FindStock(enc.Enemy.Stock, src)
		if !ok {
			out.Waits = append(out.Waits, "the stock enemy "+strconv.Quote(enc.Enemy.Stock))
		} else {
			entry = e
		}
	}
	out.Entry = entry
	if entry.Kind != KindMonster {
		sheet, ok := bosssheet.For(entry.ID)
		out.Sheet = sheet
		switch {
		case !ok:
			out.NoPhases = "no boss sheet entry: fought as one pool"
		case len(sheet.Phases) == 0:
			out.NoPhases = "the boss sheet has no phases: " + sheet.Missing
		}
	}

	level := enc.Enemy.Level
	if level == 0 {
		level = entry.Level
	}
	if entry.Uber {
		recipe, ok := src.recipe(entry.Arena, true)
		if ok {
			out.Mods = append(out.Mods, recipe.ModIDs...)
			if level == 0 {
				level = recipe.AreaLevel
			}
		} else {
			out.Waits = append(out.Waits, WaitsRecipes)
		}
	}
	if level == 0 && entry.Arena != "" && !entry.Uber {
		if l, ok := src.areaLevel(entry.Arena); ok {
			level = l
		}
	}
	out.Mods = append(out.Mods, enc.Mods...)
	out.DamageTakenMorePercent = t.DamageTakenMorePercent(out.Mods)
	if level == 0 {
		if !entry.Uber {
			out.Waits = append(out.Waits, WaitsAreas)
		}
		return out
	}

	rarity := ParseRarity(enc.Enemy.Rarity)
	if enc.Enemy.Rarity == "" && entry.Kind != KindMonster {
		rarity = Unique
	}
	mapBoss := entry.MapBoss
	if enc.Enemy.MapBoss != nil {
		mapBoss = *enc.Enemy.MapBoss
	}
	_, inMap := t.Map[level]
	varieties := entry.Varieties
	if entry.Kind == KindMonster {
		varieties = []string{enc.Enemy.Variety}
	}
	for _, id := range varieties {
		s := t.Resolve(Spec{VarietyID: id, Level: level, Rarity: rarity, InMap: inMap, MapBoss: mapBoss, LifeTable: entry.LifeTable}, src)
		for _, w := range s.Waits {
			if !containsString(out.Waits, w) {
				out.Waits = append(out.Waits, w)
			}
		}
		out.Monsters = append(out.Monsters, s)
	}
	if c := enc.Enemy.Custom; c != nil && len(out.Monsters) > 0 {
		out.Custom = true
		applyCustom(&out.Monsters[0], c)
	}
	return out
}

func applyCustom(s *Stats, c *Custom) {
	if c.Name != "" {
		s.Name = c.Name
	}
	set := func(r *Range, v *float64) {
		if v != nil {
			*r = Exact(*v)
		}
	}
	set(&s.Life, c.Life)
	set(&s.AilmentThreshold, c.AilmentThreshold)
	set(&s.Armour, c.Armour)
	set(&s.Evasion, c.Evasion)
	if c.EnergyShield != nil {
		s.EnergyShield = *c.EnergyShield
	}
	if c.Resistances != nil {
		s.Resistances = *c.Resistances
	}
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
