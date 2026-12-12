package poe2

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/Vilsol/go-pob-data/poe2/pobdata"

	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/storage"
)

// DataVersion is the go-pob-data version every PoE2 game table is read from; PoB-PoE2 ships one data set, whatever
// tree a spec is on.
const DataVersion = "1.0"

// itemTablesVersion is the go-pob-data version whose pob/ assets hold the item tables.
const itemTablesVersion = DataVersion

type itemTableSet struct {
	bases          []ItemBase
	baseIDs        []string
	mods           []ItemMod
	exclusive      []ExclusiveMod
	modScalability map[string][]ModScalabilityEntry
}

var loadItemTables = sync.OnceValues(func() (*itemTableSet, error) {
	ctx := context.Background()
	cache := assetcache.AssetLoaderWrapper{Storage: storage.Get()}
	keyed, err := pobdata.Load[pobdata.KeyedItemBase](ctx, itemTablesVersion, keyedItemBasesAsset, cache)
	if err != nil {
		return nil, fmt.Errorf("item bases: %w", err)
	}
	mods, err := pobdata.Load[ItemMod](ctx, itemTablesVersion, itemModsAsset, cache)
	if err != nil {
		return nil, fmt.Errorf("item mods: %w", err)
	}
	exclusive, err := pobdata.Load[ExclusiveMod](ctx, itemTablesVersion, exclusiveModsAsset, cache)
	if err != nil {
		return nil, fmt.Errorf("exclusive mods: %w", err)
	}
	scalability, err := pobdata.Load[pobdata.ModScalability](ctx, itemTablesVersion, modScalabilityAsset, cache)
	if err != nil {
		return nil, fmt.Errorf("mod scalability: %w", err)
	}
	bases, baseIDs := basesByName(keyed)
	return &itemTableSet{
		bases:          bases,
		baseIDs:        baseIDs,
		mods:           mods,
		exclusive:      exclusive,
		modScalability: modScalabilityByLine(scalability),
	}, nil
})

// LoadItemTables loads data.itemBases, data.itemMods and data.modScalability from go-pob-data. Every
// reader of them loads them on first use and panics with this error, so callers that can return one
// call this first.
func LoadItemTables() error {
	_, err := loadItemTables()
	return err
}

func itemTables() *itemTableSet {
	tables, err := loadItemTables()
	if err != nil {
		panic(fmt.Errorf("PoE2 item tables: %w", err))
	}
	return tables
}

// basesByName is data.itemBasesByName flattened: by name, each name's bases best default first.
//
//pob2:block:src/Modules/Data.lua:1168-1190
func basesByName(keyed []pobdata.KeyedItemBase) ([]ItemBase, []string) {
	sorted := make([]pobdata.KeyedItemBase, len(keyed))
	copy(sorted, keyed)
	level := func(b *pobdata.KeyedItemBase) float64 {
		if b.Req.Level == 0 {
			return 1
		}
		return b.Req.Level
	}
	sort.Slice(sorted, func(i, j int) bool {
		a, b := &sorted[i], &sorted[j]
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if a.Hidden != b.Hidden {
			return !a.Hidden
		}
		if level(a) != level(b) {
			return level(a) < level(b)
		}
		return a.ID < b.ID
	})
	bases, ids := make([]ItemBase, len(sorted)), make([]string, len(sorted))
	for i := range sorted {
		bases[i], ids[i] = sorted[i].ItemBase, sorted[i].ID
	}
	return bases, ids
}

// ItemBases is data.itemBases, sorted by name; bases sharing a name are in data.itemBasesByName's order.
func ItemBases() []ItemBase {
	return itemTables().bases
}

// ItemBaseIDs is each ItemBases entry's data.itemBases key, its base type id.
func ItemBaseIDs() []string {
	return itemTables().baseIDs
}

// BasesListed is data.itemBasesByName[name]: the bases of that display name, best default first, a pre-1.0 name
// listing its renamed base's (Data.lua:1272-1275); nil when PoB has no such key.
//
//pob2:block:src/Modules/Data.lua:1168-1190
func BasesListed(name string) []*ItemBase {
	j := sort.Search(len(RenamedBases), func(j int) bool { return RenamedBases[j].Old >= name })
	if j < len(RenamedBases) && RenamedBases[j].Old == name {
		name = RenamedBases[j].New
	}
	bases := ItemBases()
	lo := sort.Search(len(bases), func(i int) bool { return bases[i].Name >= name })
	var out []*ItemBase
	for i := lo; i < len(bases) && bases[i].Name == name; i++ {
		out = append(out, &bases[i])
	}
	return out
}

var baseIndexes = sync.OnceValues(func() (map[string]int, map[*ItemBase]int) {
	bases, ids := ItemBases(), ItemBaseIDs()
	byID, byPtr := make(map[string]int, len(ids)), make(map[*ItemBase]int, len(ids))
	for i := range bases {
		byID[ids[i]] = i
		byPtr[&bases[i]] = i
	}
	return byID, byPtr
})

// BaseByID is data.itemBases[id].
func BaseByID(id string) (*ItemBase, bool) {
	byID, _ := baseIndexes()
	if i, ok := byID[id]; ok {
		return &ItemBases()[i], true
	}
	return nil, false
}

// BaseID is base.id, the data.itemBases key of a base ItemBases holds; "" for any other.
func BaseID(base *ItemBase) string {
	_, byPtr := baseIndexes()
	if i, ok := byPtr[base]; ok {
		return ItemBaseIDs()[i]
	}
	return ""
}

// baseImplicitLines is base.implicitLines.
func baseImplicitLines(base *ItemBase) []string {
	var out []string
	for _, line := range strings.Split(base.Implicit, "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

var grantsSkillLevelRe = regexp.MustCompile(`^Grants Skill: Level \(\d+-\d+\) `)

// BaseDistinction is data.getItemBaseDistinction: a suffix that tells base apart from the others sharing its
// name, an implicit or level no other base has, or the base index.
//
//pob2:src/Modules/Data.lua:1203-1231
func BaseDistinction(base *ItemBase, others []*ItemBase) string {
	lines := baseImplicitLines(base)
	for index, line := range lines {
		unique := true
		for _, other := range others {
			if other != base {
				if ol := baseImplicitLines(other); index < len(ol) && ol[index] == line {
					unique = false
					break
				}
			}
		}
		if unique {
			return grantsSkillLevelRe.ReplaceAllString(line, "")
		}
	}
	uniqueLevel := true
	for _, other := range others {
		if other != base && other.Req.Level == base.Req.Level {
			uniqueLevel = false
			break
		}
	}
	if uniqueLevel {
		level := base.Req.Level
		if level == 0 {
			level = 1
		}
		return "Level " + strconv.FormatFloat(level, 'f', -1, 64)
	}
	for index, other := range BasesListed(base.Name) {
		if other == base {
			return "#" + strconv.Itoa(index+1)
		}
	}
	return ""
}

// ExclusiveMods is data.itemMods.Exclusive's lines and stat orders, sorted by id.
func ExclusiveMods() []ExclusiveMod {
	return itemTables().exclusive
}
