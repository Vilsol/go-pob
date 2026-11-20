package enemy

import (
	"context"
	"fmt"
	"strings"

	"github.com/Vilsol/go-pob-data/loader"
	"github.com/Vilsol/go-pob-data/poe"
)

// ColumnsOutsidePrunedSet are the columns LoadTables reads that go-pob's pruned download leaves out
// (read as zero), and that its field list has to add for the enemy model to load from it.
var ColumnsOutsidePrunedSet = []string{
	"DefaultMonsterStats.Evasion", "DefaultMonsterStats.Accuracy", "DefaultMonsterStats.AilmentThreshold",
	"MonsterMapDifficulty.MapLevel", "MonsterMapBossDifficulty.MapLevel",
	"MonsterVarieties.Id", "MonsterVarieties.Name", "MonsterVarieties.MonsterTypesKey", "MonsterVarieties.AilmentThreshold",
	"Mods.Id", "Mods.Domain", "Mods.StatsKey1..StatsKey6", "Mods.Stat1Min..Stat6Min",
}

// LoadTables reads the published tables of version. It refuses tables whose rows lost the columns
// it keys on, which is what the pruned download returns (ColumnsOutsidePrunedSet).
func LoadTables(ctx context.Context, version string, cache loader.AssetCache) (*Tables, error) {
	levels, err := loader.LoadRaw[*poe.DefaultMonsterStat](ctx, version, "DefaultMonsterStats", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("DefaultMonsterStats: %w", err)
	}
	mapRows, err := loader.LoadRaw[*poe.MonsterMapDifficulty](ctx, version, "MonsterMapDifficulty", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("MonsterMapDifficulty: %w", err)
	}
	bossRows, err := loader.LoadRaw[*poe.MonsterMapBossDifficulty](ctx, version, "MonsterMapBossDifficulty", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("MonsterMapBossDifficulty: %w", err)
	}
	constants, err := loader.LoadRaw[*poe.GameConstant](ctx, version, "GameConstants", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("GameConstants: %w", err)
	}
	resists, err := loader.LoadRaw[*poe.MonsterResistance](ctx, version, "MonsterResistances", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("MonsterResistances: %w", err)
	}
	types, err := loader.LoadRaw[*poe.MonsterType](ctx, version, "MonsterTypes", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("MonsterTypes: %w", err)
	}
	varieties, err := loader.LoadRaw[*poe.MonsterVariety](ctx, version, "MonsterVarieties", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("MonsterVarieties: %w", err)
	}
	stats, err := loader.LoadRaw[*poe.Stat](ctx, version, "Stats", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("Stats: %w", err)
	}
	mods, err := loader.LoadRaw[*poe.Mod](ctx, version, "Mods", nil, cache)
	if err != nil {
		return nil, fmt.Errorf("Mods: %w", err)
	}

	t := &Tables{
		Map:               map[int]MapScaling{},
		MapBoss:           map[int]MapBossScaling{},
		RarityLifePercent: map[Rarity]int{Normal: 0},
		Varieties:         make(map[string]Variety, len(varieties)),
		ModStats:          map[string][]ModStat{},
		varietyRows:       make([]string, len(varieties)),
		modRows:           make([]string, len(mods)),
		ailment:           ailmentThresholds{},
	}
	for i, r := range levels {
		t.Levels = append(t.Levels, LevelStats{
			Level: i + 1, Life: r.MonsterLife, Armour: r.Armour, Evasion: r.Evasion, Accuracy: r.Accuracy,
			AilmentThreshold: r.AilmentThreshold,
		})
	}
	for _, r := range mapRows {
		t.Map[r.MapLevel] = MapScaling{Level: r.MapLevel, LifePercent: r.LifePercentIncrease}
	}
	for _, r := range bossRows {
		t.MapBoss[r.MapLevel] = MapBossScaling{Level: r.MapLevel, LifePercent: r.BossLifePercentIncrease, AilmentThresholdPercent: r.BossAilmentPercentDecrease}
	}
	for _, c := range constants {
		if c.Divisor == 0 {
			continue
		}
		switch c.ID {
		case constantESRatio:
			t.EnergyShieldRatio = float64(c.Value) / float64(c.Divisor) / 100
		case constantArmourGrowth:
			t.ArmourGrowth = float64(c.Value) / float64(c.Divisor) / 100
		}
	}

	monsterTypes := make([]MonsterType, len(types))
	for i, r := range types {
		mt := MonsterType{ID: r.ID, Armour: r.Armour, Evasion: r.Evasion, Accuracy: r.Accuracy, EnergyShield: r.EnergyShield}
		if r.Resistances != nil && *r.Resistances < len(resists) {
			res := resists[*r.Resistances]
			mt.Resistances = Resistances{Fire: res.FireMerciless, Cold: res.ColdMerciless, Lightning: res.LightningMerciless, Chaos: res.ChaosMerciless}
		}
		monsterTypes[i] = mt
	}
	for i, r := range varieties {
		v := Variety{ID: varietyKey(r.ID), Name: r.Name, LifeMultiplier: r.LifeMultiplier}
		t.varietyRows[i] = v.ID
		if _, dup := t.ailment[v.ID]; !dup && r.AilmentThreshold != 0 {
			t.ailment[v.ID] = r.AilmentThreshold
		}
		if r.MonsterTypesKey >= 0 && r.MonsterTypesKey < len(monsterTypes) {
			v.Type = monsterTypes[r.MonsterTypesKey]
		}
		if _, dup := t.Varieties[v.ID]; !dup {
			t.Varieties[v.ID] = v
		}
	}

	for i, m := range mods {
		t.modRows[i] = m.ID
		if m.Domain != modDomainMonster && m.Domain != modDomainAtlas && m.Domain != modDomainArea {
			continue
		}
		var out []ModStat
		values := []int{m.Stat1Min, m.Stat2Min, m.Stat3Min, m.Stat4Min, m.Stat5Min, m.Stat6Min}
		for i, key := range []*int{m.StatsKey1, m.StatsKey2, m.StatsKey3, m.StatsKey4, m.StatsKey5, m.StatsKey6} {
			if key != nil && *key < len(stats) {
				out = append(out, ModStat{ID: stats[*key].ID, Value: values[i]})
			}
		}
		t.ModStats[m.ID] = out
	}
	if len(t.Map) < len(mapRows) || len(t.MapBoss) < len(bossRows) || len(t.Varieties) < 2 || len(t.ModStats) == 0 {
		return nil, fmt.Errorf("monster tables of %s lack columns the enemy model reads (a pruned download?): %s",
			version, strings.Join(ColumnsOutsidePrunedSet, ", "))
	}
	for rarity, id := range rarityLifeMods {
		for _, s := range t.ModStats[id] {
			if s.ID == statRarityLife {
				t.RarityLifePercent[rarity] = s.Value
			}
		}
	}
	return t, nil
}

// Mods domains: 3 monster, 5 area (map mods), 14 atlas (the uber map device recipe's mod).
const (
	modDomainMonster = 3
	modDomainArea    = 5
	modDomainAtlas   = 14
)

// varietyKey is the last path element of a MonsterVarieties.Id, which is unique among varieties.
func varietyKey(id string) string {
	return id[strings.LastIndexByte(id, '/')+1:]
}
