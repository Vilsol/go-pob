package monstermods

import (
	"context"
	"fmt"

	"github.com/Vilsol/go-pob-data/loader"
	"github.com/Vilsol/go-pob-data/poe"
)

// BuffDefinitions is the BuffDefinitions table: buff id to its stat ids. go-pob-data publishes it
// from 3.30 on; a nil source cannot answer.
type BuffDefinitions interface {
	Stats(buffID string) (stats []string, ok bool)
}

// WaitsBuffDefinitions names the table a buff's stat names wait for.
const WaitsBuffDefinitions = "BuffDefinitions"

// buffStats is BuffDefinitions.StatsKeys by BuffDefinitions.Id.
type buffStats map[string][]string

func (b buffStats) Stats(buffID string) ([]string, bool) {
	s, ok := b[buffID]
	return s, ok
}

// loadBuffs reads BuffDefinitions when version publishes it.
func loadBuffs(ctx context.Context, version string, cache loader.AssetCache, statID func(int) string) (buffStats, bool, error) {
	ok, err := loader.HasTable(ctx, version, "BuffDefinitions")
	if err != nil {
		return nil, false, fmt.Errorf("the manifest of %s: %w", version, err)
	}
	if !ok {
		return nil, false, nil
	}
	rows, err := loader.LoadRaw[*poe.BuffDefinition](ctx, version, "BuffDefinitions", nil, cache)
	if err != nil {
		return nil, false, fmt.Errorf("BuffDefinitions: %w", err)
	}
	out := make(buffStats, len(rows))
	for _, r := range rows {
		if _, dup := out[r.ID]; dup {
			continue
		}
		stats := make([]string, len(r.StatsKeys))
		for i, k := range r.StatsKeys {
			stats[i] = statID(k)
		}
		out[r.ID] = stats
	}
	return out, true, nil
}
