package mcp

import (
	"sync"

	"github.com/Vilsol/go-pob/data/poe2"
)

//pob:block:src/Modules/Build.lua:729-764
var acts = []struct{ level, questPoints int }{
	{1, 0}, {12, 2}, {22, 4}, {32, 6}, {40, 7}, {44, 9}, {50, 12}, {54, 15}, {60, 18}, {64, 20}, {67, 23},
}

//pob:src/Modules/Build.lua:766-769
func actExtra(act, extra int) int {
	if act > 2 {
		return extra
	}
	return 0
}

type progress struct {
	Level    int
	Warnings []string
}

//pob:src/Modules/Build.lua:898-927
func estimatePlayerProgress(pointsUsed, ascUsed, secondaryAscUsed, extra int) progress {
	usedMax, ascMax, secondaryAscMax, level, act := 99+23+extra, 8, 8, 1, 0
	for {
		act++
		level = min(max(pointsUsed+1-acts[act-1].questPoints-actExtra(act, extra), acts[act-1].level), 100)
		if act == 11 || level <= acts[act].level {
			break
		}
	}
	var warnings []string
	if pointsUsed > usedMax {
		warnings = append(warnings, "You have too many passive points allocated")
	}
	if ascUsed > ascMax {
		warnings = append(warnings, "You have too many ascendancy points allocated")
	}
	if secondaryAscUsed > secondaryAscMax {
		warnings = append(warnings, "You have too many secondary ascendancy points allocated")
	}
	return progress{Level: level, Warnings: warnings}
}

// acts2 is PoB-PoE2's acts table: each act's area level and the quest points granted by its end. PoE2's
// data.questRewards has no Cruel quests, so a quest's act is its Act plus one.
//
//pob2:block:src/Modules/Build.lua:83-102
var acts2 = sync.OnceValue(func() []struct{ level, questPoints int } {
	acts := []struct{ level, questPoints int }{{1, 0}}
	for _, quest := range poe2.QuestRewards {
		if quest.QuestPoints == 0 {
			continue
		}
		act := int(quest.Act) + 1
		if act > len(acts) {
			acts = append(acts, struct{ level, questPoints int }{int(quest.AreaLevel), int(quest.QuestPoints) + acts[act-2].questPoints})
		} else {
			acts[act-1].questPoints += int(quest.QuestPoints)
			acts[act-1].level = max(acts[act-1].level, int(quest.AreaLevel))
		}
	}
	return acts
})

// allowedAtLevel2 inverts Build.lua:1040-1043's estimate: the most passives (outside the ascendancy, a node in several
// weapon sets counted once) whose estimated level is the character's, with the quest points of the last act whose
// area level it has reached.
func allowedAtLevel2(level, extra int) int {
	acts := acts2()
	qp := 0
	for _, a := range acts {
		if a.level <= level {
			qp = a.questPoints
		}
	}
	return max(level-1+extra+qp, 0)
}
