package enemy

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/Vilsol/go-pob-data/derived"
	"github.com/Vilsol/go-pob-data/loader"
	"github.com/Vilsol/go-pob-data/poe"
	"github.com/Vilsol/go-pob-data/raw"
)

// LoadSources reads the tables behind Sources from version. A table the version's manifest does not
// list leaves its source nil, so each lookup it would answer waits instead of reading zero:
// go-pob-data publishes these tables from 3.30 on, and MonsterVarieties.AilmentThreshold from 3.28.
func (t *Tables) LoadSources(ctx context.Context, version string, cache loader.AssetCache) (Sources, error) {
	var src Sources
	if len(t.ailment) > 0 {
		src.AilmentThresholds = t.ailment
	}
	published := func(names ...string) (bool, error) {
		for _, n := range names {
			ok, err := loader.HasTable(ctx, version, n)
			if err != nil || !ok {
				return false, err //nolint:wrapcheck
			}
		}
		return true, nil
	}

	var areas []*poe.WorldArea
	worldAreas := func() ([]*poe.WorldArea, error) {
		if areas != nil {
			return areas, nil
		}
		var err error
		if areas, err = loader.LoadRaw[*poe.WorldArea](ctx, version, "WorldAreas", nil, cache); err != nil {
			return nil, fmt.Errorf("WorldAreas: %w", err)
		}
		return areas, nil
	}

	if ok, err := published("WorldAreas", "Maps", "MapTiers"); err != nil {
		return Sources{}, fmt.Errorf("the manifest of %s: %w", version, err)
	} else if ok {
		areas, err := worldAreas()
		if err != nil {
			return Sources{}, err
		}
		a, err := t.loadAreas(ctx, version, cache, areas)
		if err != nil {
			return Sources{}, err
		}
		src.Areas = a
	}
	if ok, err := published("WorldAreas", "MapDeviceRecipes"); err != nil {
		return Sources{}, err
	} else if ok {
		areas, err := worldAreas()
		if err != nil {
			return Sources{}, err
		}
		r, err := t.loadRecipes(ctx, version, cache, areas)
		if err != nil {
			return Sources{}, err
		}
		src.Recipes = r
	}
	if ok, err := published("AdditionalLifeScaling"); err != nil {
		return Sources{}, err
	} else if ok {
		l, err := loadLifeTables(ctx, version, cache, published)
		switch {
		case errors.Is(err, loader.ErrAssetNotFound):
		case err != nil:
			return Sources{}, err
		default:
			src.LifeScaling = l
		}
	}
	return src, nil
}

// ailmentThresholds is MonsterVarieties.AilmentThreshold by variety. A version before the column reads 0
// for every variety, so 0 is left out and waits.
type ailmentThresholds map[string]int

func (a ailmentThresholds) AilmentThreshold(varietyID string) (int, bool) {
	p, ok := a[varietyID]
	return p, ok
}

type areaTables struct {
	levels map[string]int // WorldAreas.AreaLevel by Id
	tiers  map[int]int    // MapTiers.Level by Tier
	maps   []MapArea
}

func (a *areaTables) AreaLevel(worldAreaID string) (int, bool) {
	l, ok := a.levels[worldAreaID]
	return l, ok
}

func (a *areaTables) MapTierLevel(tier int) (int, bool) {
	l, ok := a.tiers[tier]
	return l, ok
}

func (a *areaTables) Maps() []MapArea { return a.maps }

// loadAreas lists one MapArea per Maps row whose regular area has bosses; an area listed at two tiers
// appears once per tier.
func (t *Tables) loadAreas(ctx context.Context, version string, cache loader.AssetCache, areas []*poe.WorldArea) (*areaTables, error) {
	tiers, err := loader.LoadRaw[*poe.MapTier](ctx, version, "MapTiers", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("MapTiers: %w", err)
	}
	maps, err := loader.LoadRaw[*poe.Map](ctx, version, "Maps", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("Maps: %w", err)
	}
	out := &areaTables{levels: make(map[string]int, len(areas)), tiers: make(map[int]int, len(tiers))}
	for _, a := range areas {
		if _, dup := out.levels[a.ID]; !dup {
			out.levels[a.ID] = a.AreaLevel
		}
	}
	for _, r := range tiers {
		out.tiers[r.Tier] = r.Level
	}
	seen := map[string]bool{}
	for _, m := range maps {
		if m.RegularWorldAreasKey == nil || *m.RegularWorldAreasKey < 0 || *m.RegularWorldAreasKey >= len(areas) {
			continue
		}
		a := areas[*m.RegularWorldAreasKey]
		key := fmt.Sprint(a.ID, "\x00", m.Tier)
		if len(a.BossesMonsterVarietiesKeys) == 0 || seen[key] {
			continue
		}
		seen[key] = true
		area := MapArea{WorldAreaID: a.ID, Name: a.Name, Tier: m.Tier}
		for _, k := range a.BossesMonsterVarietiesKeys {
			if k >= 0 && k < len(t.varietyRows) {
				area.Bosses = append(area.Bosses, t.varietyRows[k])
			}
		}
		out.maps = append(out.maps, area)
	}
	return out, nil
}

type recipeRow struct {
	Recipe
	uber bool
}

// recipeTable is MapDeviceRecipes by the WorldAreas.Id each row opens.
type recipeTable map[string][]recipeRow

// Recipe answers only when one row of the kind opens the area: the quest and repeatable versions of a
// normal fight are two rows, and the column that tells them apart is not read.
func (r recipeTable) Recipe(worldAreaID string, uber bool) (Recipe, bool) {
	var found []Recipe
	for _, row := range r[worldAreaID] {
		if row.uber == uber {
			found = append(found, row.Recipe)
		}
	}
	if len(found) != 1 {
		return Recipe{}, false
	}
	return found[0], true
}

// modUberBossKey is the recipe mod that marks an uber fight.
const modUberBossKey = "UberBossKeyImplicit"

func (t *Tables) loadRecipes(ctx context.Context, version string, cache loader.AssetCache, areas []*poe.WorldArea) (recipeTable, error) {
	rows, err := loader.LoadRaw[*poe.MapDeviceRecipe](ctx, version, "MapDeviceRecipes", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("MapDeviceRecipes: %w", err)
	}
	out := recipeTable{}
	for _, r := range rows {
		if r.WorldArea == nil || *r.WorldArea < 0 || *r.WorldArea >= len(areas) {
			continue
		}
		row := recipeRow{Recipe: Recipe{AreaLevel: r.AreaLevel}}
		for _, k := range r.Mods {
			if k >= 0 && k < len(t.modRows) {
				row.ModIDs = append(row.ModIDs, t.modRows[k])
			}
		}
		row.uber = slices.Contains(row.ModIDs, modUberBossKey)
		id := areas[*r.WorldArea].ID
		out[id] = append(out[id], row)
	}
	return out, nil
}

// lifeTables is the derived per-variety additional_life_scaling_index and the per-level table each
// AdditionalLifeScaling IntId names, for the tables the version publishes.
type lifeTables struct {
	index map[string]int
	rows  map[int][]LevelValue
}

func (l lifeTables) Index(varietyID string) (int, bool) {
	i, ok := l.index[varietyID]
	return i, ok
}

func (l lifeTables) Percent(index, level int) (Range, bool) {
	rows, ok := l.rows[index]
	if !ok {
		return Range{}, false
	}
	return LifeTablePercent(rows, level), true
}

// LifeTablePercent reads a per-level life table at level. A row at the level is exact. Between or
// outside the rows the game's lookup is not in the data, so the readings are the highest row below
// (PerLevel's step), the line between the surrounding rows, and no row at all (0).
func LifeTablePercent(rows []LevelValue, level int) Range {
	for _, r := range rows {
		if r.Level == level {
			return Exact(r.Value)
		}
	}
	r := PerLevel(rows, level)
	return Between(r.Low, r.High, 0)
}

func loadLifeTables(ctx context.Context, version string, cache loader.AssetCache, published func(...string) (bool, error)) (*lifeTables, error) {
	index, err := derived.Load[derived.MonsterLifeScaling](ctx, version, cache)
	if err != nil {
		return nil, fmt.Errorf("the derived %s: %w", derived.MonsterLifeScalingTable, err)
	}
	scalings, err := loader.LoadRaw[*poe.AdditionalLifeScaling](ctx, version, "AdditionalLifeScaling", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("AdditionalLifeScaling: %w", err)
	}
	out := &lifeTables{index: make(map[string]int, len(index)), rows: map[int][]LevelValue{}}
	for _, r := range index {
		out.index[varietyKey(r.Variety)] = r.Index
	}
	for _, s := range scalings {
		name := strings.TrimSuffix(path.Base(s.DatFile), path.Ext(s.DatFile))
		ok, err := published(name)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		rows, err := loader.LoadRaw[*raw.LifeScalingPerLevel](ctx, version, name, nil, cache)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		values := make([]LevelValue, len(rows))
		for i, r := range rows {
			values[i] = LevelValue{Level: r.Level, Value: float64(r.MoreLife)}
		}
		out.rows[s.IntID] = values
	}
	return out, nil
}
