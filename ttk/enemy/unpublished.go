package enemy

// The interfaces below stand in for game tables go-pob-data does not publish yet. Each lookup
// reports ok == false until a source is wired; a nil interface reads the same way.

// AilmentThresholds is the MonsterVarieties.AilmentThreshold column (percent).
type AilmentThresholds interface {
	AilmentThreshold(varietyID string) (percent int, ok bool)
}

// LifeScaling is AdditionalLifeScaling and the per-level tables it names. Index is the variety's
// additional_life_scaling_index, which only the monster template scripts set (a derived table);
// Percent is the MoreLife column of the table that index names, at level.
type LifeScaling interface {
	Index(varietyID string) (index int, ok bool)
	Percent(index, level int) (percent int, ok bool)
}

// Areas is WorldAreas.AreaLevel by WorldAreas.Id, MapTiers.Level by tier, and the map areas with
// their boss varieties (WorldAreas.Bosses_MonsterVarietiesKeys, through Maps for the tier).
type Areas interface {
	AreaLevel(worldAreaID string) (level int, ok bool)
	MapTierLevel(tier int) (level int, ok bool)
	Maps() []MapArea
}

// MapArea is one map with its bosses.
type MapArea struct {
	WorldAreaID string
	Name        string
	Tier        int
	Bosses      []string // MonsterVarieties.Id
}

// Recipe is one MapDeviceRecipes row.
type Recipe struct {
	AreaLevel int
	ModIDs    []string // Mods.Id of each recipe mod
}

// Recipes finds the MapDeviceRecipes row that opens worldAreaID; uber selects the row whose mods
// carry UberBossKeyImplicit.
type Recipes interface {
	Recipe(worldAreaID string, uber bool) (Recipe, bool)
}

// Sources bundles every unpublished table; any field may be nil.
type Sources struct {
	AilmentThresholds AilmentThresholds
	LifeScaling       LifeScaling
	Areas             Areas
	Recipes           Recipes
}

// Table names each interface waits for, as a report and the page show them.
const (
	WaitsAilmentThreshold = "MonsterVarieties.AilmentThreshold"
	WaitsLifeScaling      = "AdditionalLifeScaling, its per-level tables and the per-variety life-scaling index"
	WaitsAreas            = "WorldAreas.AreaLevel"
	WaitsMaps             = "WorldAreas, Maps and MapTiers (the map boss list)"
	WaitsMapTiers         = "MapTiers.Level"
	WaitsRecipes          = "MapDeviceRecipes"
)

func (s Sources) ailmentThreshold(varietyID string) (int, bool) {
	if s.AilmentThresholds == nil {
		return 0, false
	}
	return s.AilmentThresholds.AilmentThreshold(varietyID)
}

// lifeScaling returns the table percent, whether the variety carries a table, and whether the source could answer.
func (s Sources) lifeScaling(varietyID string, level int) (int, bool, bool) {
	if s.LifeScaling == nil {
		return 0, false, false
	}
	index, ok := s.LifeScaling.Index(varietyID)
	if !ok {
		return 0, false, true
	}
	pct, ok := s.LifeScaling.Percent(index, level)
	return pct, true, ok
}

func (s Sources) areaLevel(worldAreaID string) (int, bool) {
	if s.Areas == nil {
		return 0, false
	}
	return s.Areas.AreaLevel(worldAreaID)
}

func (s Sources) recipe(worldAreaID string, uber bool) (Recipe, bool) {
	if s.Recipes == nil {
		return Recipe{}, false
	}
	return s.Recipes.Recipe(worldAreaID, uber)
}
