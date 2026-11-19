package monstermods

import "regexp"

// Group is where a monster mod comes from, by its Mods.GenerationType.
type Group string

const (
	GroupPrefix   Group = "prefix"   // generation type 1
	GroupSuffix   Group = "suffix"   // generation type 2
	GroupRarity   Group = "rarity"   // generation type 3, the hidden mods the game gives by rarity
	GroupInnate   Group = "innate"   // generation type 3, every other monster's own mods
	GroupBestiary Group = "bestiary" // generation type 13
	GroupDelirium Group = "delirium" // generation type 20
	GroupOther    Group = "other"    // any other generation type; Mod.GenerationType says which
)

// rarityModID matches the hidden mods the game applies by rarity (MonsterMagic, MonsterRare3, ...).
var rarityModID = regexp.MustCompile(`^Monster(Magic|Rare|Unique)\d*$`)

// GroupOf classifies a Mods row of the monster domain.
func GroupOf(m Mod) Group {
	switch m.GenerationType {
	case 1:
		return GroupPrefix
	case 2:
		return GroupSuffix
	case 3:
		if rarityModID.MatchString(m.ID) {
			return GroupRarity
		}
		return GroupInnate
	case 13:
		return GroupBestiary
	case 20:
		return GroupDelirium
	}
	return GroupOther
}
