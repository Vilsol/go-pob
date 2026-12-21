package mcp

import (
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

// questReach2 is how many levels below a quest's area characters reach it: of 3,165 characters of the 1.0 ladder's
// first three days none holds more passives than its level and the quests up to 10 levels above it give (bonusPoints2
// aside), and a reach of 9 leaves one out. bonusPoints2 is the most that level 94 and higher characters hold beyond every quest's points (4 of
// 600 on the 0.5 ladder hold 2, two of the 1.0 ones 1); nothing in the data accounts for them.
const (
	questReach2  = 10
	bonusPoints2 = 2
)

// allowedAtLevel2 is the most passives (outside the ascendancy, a node in several weapon sets counted once) a character
// of level holds: one per level after the first, extra from its mods, the points of the quests in reach, and
// bonusPoints2 once every quest is.
func allowedAtLevel2(level, extra int) int {
	qp, all := 0, true
	for _, q := range poe2.QuestRewards {
		if int(q.AreaLevel) <= level+questReach2 {
			qp += int(q.QuestPoints)
		} else if q.QuestPoints > 0 {
			all = false
		}
	}
	if all {
		qp += bonusPoints2
	}
	return max(level-1+extra+qp, 0)
}
