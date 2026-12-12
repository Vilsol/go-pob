package poe2

import (
	"regexp"
	"sort"
)

var baseNameSuffixRe = regexp.MustCompile(` \(.+\)$`)

// BaseByName is data.getItemBase(name): the default base of a name, a pre-1.0 name resolving to its renamed base.
//
//pob2:block:src/Modules/Data.lua:1192-1196
func BaseByName(name string) (*ItemBase, bool) {
	if base, ok := baseByListedName(name); ok {
		return base, true
	}
	return baseByListedName(baseNameSuffixRe.ReplaceAllString(name, ""))
}

// baseByListedName is data.itemBasesByName[name][1], whose keys include data.renamedBases' old names.
//
//pob2:block:src/Modules/Data.lua:1272-1275
func baseByListedName(name string) (*ItemBase, bool) {
	j := sort.Search(len(RenamedBases), func(j int) bool { return RenamedBases[j].Old >= name })
	if j < len(RenamedBases) && RenamedBases[j].Old == name {
		return baseNamed(RenamedBases[j].New)
	}
	return baseNamed(name)
}

func baseNamed(name string) (*ItemBase, bool) {
	bases := ItemBases()
	i := sort.Search(len(bases), func(i int) bool { return bases[i].Name >= name })
	if i < len(bases) && bases[i].Name == name {
		return &bases[i], true
	}
	return nil, false
}

// RuneModsByName is data.itemMods.Runes[name]: its slot entries, sorted by slot.
//
//pob2:block:src/Classes/Item.lua:1793-1793
func RuneModsByName(name string) []RuneMod {
	lo := sort.Search(len(RuneMods), func(i int) bool { return RuneMods[i].Rune >= name })
	hi := lo
	for hi < len(RuneMods) && RuneMods[hi].Rune == name {
		hi++
	}
	return RuneMods[lo:hi:hi]
}

// RuneModForSlot is data.itemMods.Runes[name][slot].
//
//pob2:block:src/Classes/Item.lua:2346-2346
func RuneModForSlot(name, slot string) (*RuneMod, bool) {
	mods := RuneModsByName(name)
	i := sort.Search(len(mods), func(i int) bool { return mods[i].Slot >= slot })
	if i < len(mods) && mods[i].Slot == slot {
		return &mods[i], true
	}
	return nil, false
}

// GemByID is data.gems[id].
//
//pob2:block:src/Classes/ItemsTab.lua:4200-4200
func GemByID(id string) (*Gem, bool) {
	i := sort.Search(len(Gems), func(i int) bool { return Gems[i].ID >= id })
	if i < len(Gems) && Gems[i].ID == id {
		return &Gems[i], true
	}
	return nil, false
}

// ItemModsOf is data.itemMods[category], sorted by id; nil when PoB has no such table.
//
//pob2:block:src/Classes/Item.lua:1906-1908
func ItemModsOf(category string) []ItemMod {
	mods := itemTables().mods
	lo := sort.Search(len(mods), func(i int) bool { return mods[i].Category >= category })
	hi := lo
	for hi < len(mods) && mods[hi].Category == category {
		hi++
	}
	if lo == hi {
		return nil
	}
	return mods[lo:hi:hi]
}

// ItemModByID is data.itemMods[category][id].
func ItemModByID(category, id string) (*ItemMod, bool) {
	mods := ItemModsOf(category)
	i := sort.Search(len(mods), func(i int) bool { return mods[i].ID >= id })
	if i < len(mods) && mods[i].ID == id {
		return &mods[i], true
	}
	return nil, false
}
