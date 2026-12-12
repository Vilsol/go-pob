package calculator2

import (
	"fmt"
	"sync"

	"github.com/Vilsol/go-pob/data/poe2"
	"github.com/Vilsol/go-pob/data/tree2"
)

type progressAct struct {
	Level       int
	QuestPoints int
}

// PoE2's data.questRewards has no Cruel quests, so a quest's act is its Act plus one.
//
//pob2:block:src/Modules/Build.lua:83-102
var progressActs = sync.OnceValue(func() []progressAct {
	acts := []progressAct{{Level: 1, QuestPoints: 0}}
	for _, quest := range poe2.QuestRewards {
		if quest.QuestPoints == 0 {
			continue
		}
		act := int(quest.Act) + 1
		if act > len(acts) {
			acts = append(acts, progressAct{Level: int(quest.AreaLevel), QuestPoints: int(quest.QuestPoints) + acts[act-2].QuestPoints})
		} else {
			acts[act-1].QuestPoints += int(quest.QuestPoints)
			acts[act-1].Level = max(acts[act-1].Level, int(quest.AreaLevel))
		}
	}
	return acts
})

// PlayerProgress is what EstimatePlayerProgress shows in the top bar's point display and adds to the warnings.
type PlayerProgress struct {
	Level          int
	Act            string
	Extra          int
	NormalPassives int
	UsedMax        int
	WeaponSet1Used int
	WeaponSet2Used int
	WeaponSet3Used int
	// WeaponSetCount is how many weapon sets the point display shows.
	WeaponSetCount int
	WeaponSetMax   int
	AscUsed        int
	AscMax         int
	Warnings       []string
}

// EstimatePlayerProgress takes itemsTab:GetWeaponSetCount() as weaponSetCount.
func EstimatePlayerProgress(spec *tree2.PassiveSpec, output map[string]float64, weaponSetCount int) PlayerProgress {
	pointsUsed, ascUsed, secondaryAscUsed, _, weaponSet1Used, weaponSet2Used, weaponSet3Used := spec.CountAllocNodes()
	return estimatePlayerProgress(pointsUsed, ascUsed, secondaryAscUsed, [3]int{weaponSet1Used, weaponSet2Used, weaponSet3Used}, weaponSetCount, output)
}

//pob2:src/Modules/Build.lua:1025-1093
func estimatePlayerProgress(pointsUsed, ascUsed, secondaryAscUsed int, weaponSetUsed [3]int, itemsWeaponSetCount int, output map[string]float64) PlayerProgress {
	weaponSetCount := 2
	if weaponSetUsed[2] > 0 {
		weaponSetCount = 3
	}
	weaponSetCount = max(itemsWeaponSetCount, weaponSetCount)
	// A weapon set point is spent once for a node in every set, so only the most used set costs points
	weaponSetPointsShared := -max(weaponSetUsed[0], weaponSetUsed[1], weaponSetUsed[2])
	for set := 1; set <= weaponSetCount; set++ {
		weaponSetPointsShared += weaponSetUsed[set-1]
	}
	extra := int(output["ExtraPoints"])
	acts := progressActs()
	maxActs := len(acts)
	maxWeaponSets := acts[maxActs-1].QuestPoints
	extraWeaponSets := int(output["PassivePointsToWeaponSetPoints"])
	usedMax, ascMax, secondaryAscMax, level, act := 99+maxWeaponSets+extra, 8, 8, 1, 0

	for {
		act++
		level = min(max(pointsUsed+1-acts[act-1].QuestPoints-extra-weaponSetPointsShared, acts[act-1].Level), 100)
		if act == maxActs || level <= acts[act].Level {
			break
		}
	}

	p := PlayerProgress{
		Level: level, Extra: extra, UsedMax: usedMax, AscUsed: ascUsed, AscMax: ascMax,
		WeaponSet1Used: weaponSetUsed[0], WeaponSet2Used: weaponSetUsed[1], WeaponSet3Used: weaponSetUsed[2],
		WeaponSetCount: weaponSetCount, WeaponSetMax: maxWeaponSets + extraWeaponSets,
	}
	warn := func(line string) {
		for _, l := range p.Warnings {
			if l == line {
				return
			}
		}
		p.Warnings = append(p.Warnings, line)
	}

	p.NormalPassives = pointsUsed - weaponSetPointsShared
	if p.NormalPassives > usedMax {
		warn("You have too many passive points allocated")
	}
	if ascUsed > ascMax {
		warn("You have too many ascendancy points allocated")
	}
	if secondaryAscUsed > secondaryAscMax {
		warn("You have too many secondary ascendancy points allocated")
	}

	warningsWeaponSet := false
	weaponSetMostUsed := 0
	for set := 1; set <= weaponSetCount; set++ {
		if weaponSetUsed[set-1] > p.WeaponSetMax {
			warningsWeaponSet = true
			warn(fmt.Sprintf("You have allocated %d too many weapon set %d passives", weaponSetUsed[set-1]-p.WeaponSetMax, set))
		}
		weaponSetMostUsed = max(weaponSetMostUsed, weaponSetUsed[set-1])
	}

	if !warningsWeaponSet {
		// The sets with fewer allocated points are the ones with points to
		// spare, since a node allocated in every set is only paid for once.
		for set := 1; set <= weaponSetCount; set++ {
			if weaponSetUsed[set-1] < weaponSetMostUsed {
				warn(fmt.Sprintf("You have %d Weapon set %d passives available", weaponSetMostUsed-weaponSetUsed[set-1], set))
			}
		}
	}

	if act == maxActs {
		p.Act = "Endgame"
	} else {
		p.Act = fmt.Sprintf("Act %d", act)
	}
	return p
}
