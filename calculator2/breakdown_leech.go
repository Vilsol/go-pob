package calculator2

import (
	"math"
)

// Leech breakdowns

// damageTypeColors is colorCodes[dmgType:upper()] or colorCodes.NORMAL.
//
//pob2:block:src/Data/Global.lua:8,src/Data/Global.lua:25-28
var damageTypeColors = map[string]string{"Fire": "^xB97123", "Cold": "^x3F6DB3", "Lightning": "^xADAA47", "Chaos": "^xD02090"}

const colorNormal = "^xC8C8C8"

// formatLeechRange formats a min..max integer range, collapsing equal rounded endpoints to a single number.
//
//pob2:src/Modules/CalcBreakdown.lua:216-220
func formatLeechRange(minVal, maxVal float64) string {
	rMin := math.Floor(minVal + 0.5)
	rMax := math.Floor(maxVal + 0.5)
	if rMin != rMax {
		return sFormat("%d - %d", rMin, rMax)
	}
	return sFormat("%d", rMax)
}

// buildLeechDamageTypeTable builds the per-damage-type leech table (colList, rowList) for a Hit or Crit pass.
// handOutput is globalOutput, output.MainHand or output.OffHand; passData is the per-pass leechable damage and share
// table, nil when the pass had no breakdown.
//
//pob2:src/Modules/CalcBreakdown.lua:231-266
func buildLeechDamageTypeTable(handOutput map[string]float64, res string, dmgTypeList []string, passData leechPassData, passTag, dmgLabel string) ([]BreakdownCol, []map[string]string) {
	colList := []BreakdownCol{
		{Label: "Damage Type", Key: "type"},
		{Label: dmgLabel, Key: "hitDmg"},
		{Label: "Hit Share", Key: "share"},
		{Label: "Leechable Dmg", Key: "dmg"},
		{Label: "Leech %", Key: "pct"},
		{Label: "Base Leech", Key: "baseLeech"},
	}
	rowList := []map[string]string{}
	minMaxTag := ""
	if passTag == "Crit" {
		minMaxTag = "Crit"
	}
	var passTable map[string]*leechPassEntry
	if passData != nil {
		passTable = passData[passTag]
	}
	for _, dmgType := range dmgTypeList {
		preMin := handOutput[dmgType+minMaxTag+"Min"]
		preMax := handOutput[dmgType+minMaxTag+"Max"]
		if preMax > 0 {
			entry := passTable[dmgType]
			var leechPct, leechDmgMin, leechDmgMax, shareMin, shareMax float64
			if entry != nil {
				leechPct = entry.leechPct[res]
				leechDmgMin, leechDmgMax = entry.leechableMin, entry.leechableMax
				shareMin, shareMax = entry.shareMin*100, entry.shareMax*100
			} else {
				leechPct = handOutput[res+"LeechFrom"+dmgType]
			}
			shareStr := sFormat("%.1f%%", shareMax)
			if math.Abs(shareMax-shareMin) > 0.05 {
				shareStr = sFormat("%.1f%% - %.1f%%", shareMin, shareMax)
			}
			dmgColor, ok := damageTypeColors[dmgType]
			if !ok {
				dmgColor = colorNormal
			}
			row := map[string]string{
				"type":      dmgColor + dmgType + "^7",
				"hitDmg":    formatLeechRange(preMin, preMax),
				"share":     shareStr,
				"dmg":       "0",
				"pct":       "0%",
				"baseLeech": "0",
			}
			if leechPct > 0 {
				row["dmg"] = formatLeechRange(leechDmgMin, leechDmgMax)
				row["pct"] = sFormat("%.2f%%", leechPct)
				row["baseLeech"] = formatLeechRange(leechDmgMin*leechPct/100, leechDmgMax*leechPct/100)
			}
			rowList = append(rowList, row)
		}
	}
	return colList, rowList
}

// appendLeechRollLines appends the expected uniform-max roll breakdown lines for one leech roll branch. countLine ""
// is nil.
//
//pob2:src/Modules/CalcBreakdown.lua:278-295
func appendLeechRollLines(out []string, header, countLine string, rollMin, rollMax, instances, rollFactor, effectiveAmt float64, singleLabel string) []string {
	out = append(out, "", header)
	if countLine != "" {
		out = append(out, countLine)
	}
	rMin, rMax := math.Floor(rollMin+0.5), math.Floor(rollMax+0.5)
	if rMin != rMax {
		rollPct := rollFactor * 100
		if instances > 1 {
			out = append(out, sFormat("%.2f / (%.2f + 1) = %.1f%% ^8(expected roll)", instances, instances, rollPct))
		} else {
			out = append(out, sFormat("50.0%% ^8(expected roll; <= 1 %s)", singleLabel))
		}
		out = append(out, sFormat("%d + (%d - %d) x %.1f%% ^8(min + (max - min) x expected roll)", rMin, rMax, rMin, rollPct))
	}
	return append(out, sFormat("= %d", math.Floor(effectiveAmt+0.5)))
}

// leechBase is breakdown.leechBase, Stage 1: per-hand / skill base leech (damage types, 40k cap, base leech before
// amount/res mods). It returns a second breakdown for Critical Hits when crit and non-crit leech differ, nil
// otherwise. rollData nil is the Lua's nil.
//
//pob2:src/Modules/CalcBreakdown.lua:308-379
func (b *Breakdown) leechBase(handOutput map[string]float64, res string, dmgTypeList []string, hitRate float64, passData leechPassData, totalCritMax float64, rollData *leechRollData) (*BreakdownEntry, *BreakdownEntry) {
	var out []string
	critChance := handOutput["CritChance"] / 100
	hitAvgTotal := handOutput[res+"LeechAmountHitAvg"]
	critAvgTotal := handOutput[res+"LeechAmountCritAvg"]
	hitMinTotal := handOutput[res+"LeechAmountHitMin"]
	hitMaxTotal := handOutput[res+"LeechAmountHitMax"]
	critMinTotal := handOutput[res+"LeechAmountCritMin"]
	critMaxTotal := handOutput[res+"LeechAmountCritMax"]
	duration := handOutput[res+"LeechDuration"]
	activeInstances := handOutput[res+"LeechActiveInstances"]
	critActiveChance := handOutput[res+"LeechCritActiveChance"]
	critDiffers := critChance > 0 && critChance < 1 && (math.Floor(critAvgTotal+0.5) != math.Floor(hitAvgTotal+0.5) || math.Floor(critMinTotal+0.5) != math.Floor(hitMinTotal+0.5) || math.Floor(critMaxTotal+0.5) != math.Floor(hitMaxTotal+0.5))
	maxPossibleHit := handOutput["TotalMax"]
	if critChance > 0 {
		maxPossibleHit = math.Max(handOutput["TotalMax"], totalCritMax)
	}
	isFullyInstant := handOutput[res+"LeechInstantProportion"] >= 1

	leechDmgCap := miscConstant("LeechDmgCap")
	if maxPossibleHit > leechDmgCap {
		out = append(out, sFormat("^8Hit damage is capped at %d for leech", leechDmgCap))
		if critChance > 0 && critChance < 1 && !critDiffers {
			out = append(out, "^8Critical hits have no added effect due to damage cap")
		}
		out = append(out, "")
	}

	if activeInstances > 0 {
		if activeInstances > 1 {
			out = append(out, "Overlapping Instances:")
		} else {
			out = append(out, "Active Instances:")
		}
		out = append(out,
			sFormat("%.2fs ^8(leech duration)", duration),
			sFormat("x %.2f ^8(hits per second)", hitRate),
			sFormat("= %.2f", activeInstances))
		if activeInstances < 1 {
			out = append(out, sFormat("^8(%.1f%% leech uptime; non-overlapping instances use average roll)", activeInstances*100))
		}
	}

	baseEff := handOutput[res+"LeechBaseEffective"]
	switch {
	case isFullyInstant:
		out = append(out, "Effective Base Leech (average hit; 100% instant):", sFormat("= %d", math.Floor(baseEff+0.5)))
	case critDiffers:
		totalInst := handOutput[res+"LeechInstances"]
		var nonCritInst, critInst, nonCritEff, critEff float64
		nonCritFactor, critFactor := 0.5, 0.5
		if rollData != nil {
			nonCritInst, critInst = rollData.nonCritRollInstances, rollData.critInstances
			nonCritEff, critEff = rollData.nonCritEffective, rollData.critEffective
			nonCritFactor, critFactor = rollData.nonCritRollFactor, rollData.critRollFactor
		} else {
			if hitMaxTotal > 0 {
				nonCritInst = activeInstances
			}
			if critMaxTotal > 0 {
				critInst = totalInst * critChance
			}
		}
		out = appendLeechRollLines(out, "Non-Crit Base Leech:", sFormat("%.2f ^8(active instances when no hit crits)", nonCritInst), hitMinTotal, hitMaxTotal, nonCritInst, nonCritFactor, nonCritEff, "active instance")
		out = appendLeechRollLines(out, "Crit Base Leech:", sFormat("%.2f x %.1f%% = %.2f ^8(crit instances)", totalInst, critChance*100, critInst), critMinTotal, critMaxTotal, critInst, critFactor, critEff, "crit instance")
		out = append(out, "", "Effective Base Leech:",
			sFormat("%d x %.1f%% ^8(non-crit portion)", math.Floor(nonCritEff+0.5), (1-critActiveChance)*100),
			sFormat("+ %d x %.1f%% ^8(chance of >= 1 crit in %.2f instances)", math.Floor(critEff+0.5), critActiveChance*100, math.Max(activeInstances, 1)),
			sFormat("= %d", math.Floor(baseEff+0.5)))
	default:
		isCritBranch := critChance >= 1 || (hitMaxTotal <= 0 && critMaxTotal > 0)
		singleInst, singleFactor := activeInstances, 0.5
		if rollData != nil {
			singleInst, singleFactor = rollData.nonCritRollInstances, rollData.nonCritRollFactor
			if isCritBranch {
				singleInst, singleFactor = rollData.critInstances, rollData.critRollFactor
			}
		}
		out = appendLeechRollLines(out, "Effective Base Leech:", "", handOutput[res+"LeechBaseMin"], handOutput[res+"LeechBaseMax"], singleInst, singleFactor, baseEff, "active instance")
	}

	e := &BreakdownEntry{Lines: out}
	var critOut *BreakdownEntry
	if critDiffers {
		e.Label = "Non-Crit Hits"
		e.ColList, e.RowList = buildLeechDamageTypeTable(handOutput, res, dmgTypeList, passData, "Hit", "Hit Dmg")

		critOut = &BreakdownEntry{Label: "Critical Hits"}
		critOut.ColList, critOut.RowList = buildLeechDamageTypeTable(handOutput, res, dmgTypeList, passData, "Crit", "Crit Dmg")
	} else {
		tag, dmgLabel := "Hit", "Hit Dmg"
		if critChance >= 1 {
			tag, dmgLabel = "Crit", "Crit Dmg"
		}
		e.ColList, e.RowList = buildLeechDamageTypeTable(handOutput, res, dmgTypeList, passData, tag, dmgLabel)
	}

	return e, critOut
}

// leechDuration is breakdown.leechDuration: base 1s divided by the faster/slower leech speed modifier. rawSpeedMod is
// the unclamped calcLib.mod(..., "<Res>LeechRate").
//
//pob2:src/Modules/CalcBreakdown.lua:385-400
func (b *Breakdown) leechDuration(res string, rawSpeedMod float64) *BreakdownEntry {
	output := b.output
	if output[res+"LeechInstantProportion"] >= 1 {
		return &BreakdownEntry{Lines: []string{"0.00s ^8(100% of leech is instant)"}}
	}
	duration := output[res+"LeechDuration"]
	clampedSpeedMod := math.Max(rawSpeedMod, 0.01)
	out := []string{sFormat("%.2fs ^8(base leech duration)", miscConstant("LeechBaseDuration"))}
	if clampedSpeedMod != 1 {
		clampNote := ""
		if rawSpeedMod < 0.01 {
			clampNote = ", clamped at 99% slower"
		}
		out = append(out, sFormat("/ %.2f ^8(leech speed modifier%s)", clampedSpeedMod, clampNote))
	}
	return &BreakdownEntry{Lines: append(out, sFormat("= %.2fs", duration))}
}

// leechData is CalcOffence's per-resource leech breakdown data.
type leechData struct {
	amountMod, hitRawAmount, avgBasePerHit, hitOverTimeScaled, hitOverTimeAmount, hitInstantPerHit, overTimeInstances float64
	isDualWield, combinesHits, doubleHits, combinedHitCapped, alternatingNonOverlap                                   bool
	mhAmount, ohAmount, mhInstances, ohInstances                                                                      float64
}

// leechAmount is breakdown.leechAmount, Stage 2: combining MH/OH sources and applying leech amount & enemy resistance
// modifiers. enemyLeechResistance is the enemy leech resistance percentage (0 to 100).
//
//pob2:src/Modules/CalcBreakdown.lua:408-497
func (b *Breakdown) leechAmount(res string, leechData *leechData, enemyLeechResistance float64, enemyLevel int) *BreakdownEntry {
	output := b.output
	var out []string
	instantProp := output[res+"LeechInstantProportion"]
	instantAmt := output[res+"LeechAmountInstant"]
	totalAmt := output[res+"LeechAmountTotal"]
	overTimeAmt := math.Max(totalAmt-instantAmt, 0)
	hasInstant := instantProp > 0 && instantAmt > 0
	enemyLeechResMod := math.Max((100-enemyLeechResistance)/100, 0)

	hitScaled := leechData.hitOverTimeScaled

	if overTimeAmt > 0 && leechData.hitOverTimeAmount > 0 {
		combinedRounded := math.Floor(leechData.hitRawAmount + 0.5)
		if leechData.isDualWield {
			switch {
			case leechData.combinesHits:
				out = append(out, "Combined Base Leech (both weapons hit as one):",
					sFormat("%d ^8(Main Hand)", math.Floor(leechData.mhAmount+0.5)),
					sFormat("+ %d ^8(Off Hand)", math.Floor(leechData.ohAmount+0.5)))
				if leechData.combinedHitCapped {
					out = append(out, sFormat("^8(combined hit scaled to %d damage cap)", miscConstant("LeechDmgCap")))
				}
				out = append(out, sFormat("= %d", combinedRounded))
			case leechData.alternatingNonOverlap:
				totalInst := leechData.mhInstances + leechData.ohInstances
				mhShare, ohShare := 50.0, 50.0
				if totalInst > 0 {
					mhShare = leechData.mhInstances / totalInst * 100
					ohShare = leechData.ohInstances / totalInst * 100
				}
				out = append(out, "Combined Base Leech (alternating, non-overlapping):",
					sFormat("%d x %.1f%% ^8(Main Hand)", math.Floor(leechData.mhAmount+0.5), mhShare),
					sFormat("+ %d x %.1f%% ^8(Off Hand)", math.Floor(leechData.ohAmount+0.5), ohShare),
					sFormat("= %d", combinedRounded))
			default:
				dwHeader, dwNote := "Combined Base Leech (alternating weapons):", "strongest active instance applies"
				if leechData.doubleHits {
					dwHeader, dwNote = "Combined Base Leech (both weapons hit separately):", "expected strongest simultaneous hit"
				}
				out = append(out, dwHeader,
					sFormat("%d ^8(Main Hand)", math.Floor(leechData.mhAmount+0.5)),
					sFormat("%d ^8(Off Hand)", math.Floor(leechData.ohAmount+0.5)),
					sFormat("= %d ^8(%s)", combinedRounded, dwNote))
			}
			out = append(out, "")
		}
		hitLabel := ""
		if hasInstant {
			hitLabel = "Over-Time Leech Amount:"
		} else if leechData.isDualWield {
			hitLabel = "Final Leech Amount:"
		}
		baseLabel := "effective base leech"
		if leechData.isDualWield {
			baseLabel = "combined base leech"
		}
		var hitLines int
		out, hitLines = b.multiChain(out, multiChainSpec{
			Label: hitLabel,
			Base:  &chainLink{Format: "%d ^8(%s)", Value: &combinedRounded, Args: []any{baseLabel}},
			Links: []chainLink{
				link("%.2f ^8(leech amount modifier)", leechData.amountMod),
				{Format: "%.4f ^8(level %d enemy leech resistance: %.2f%%)", Value: &enemyLeechResMod, Args: []any{float64(enemyLevel), enemyLeechResistance}},
			},
			NoTotal: true,
		})
		if hasInstant {
			if hitLines > 0 {
				out = append(out, sFormat("= %.1f", hitScaled))
			}
			out = append(out, sFormat("x %.2f ^8(non-instant portion)", 1-instantProp))
		}
		out = append(out, sFormat("= %.1f", leechData.hitOverTimeAmount))
	}

	if hasInstant {
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, "Instant Leech Amount (average instance):", "^8(uses average instance, not strongest active instance)")
		avgBase := math.Floor(leechData.avgBasePerHit + 0.5)
		var hitInstantLines int
		out, hitInstantLines = b.multiChain(out, multiChainSpec{
			Base: &chainLink{Format: "%d ^8(average base leech)", Value: &avgBase},
			Links: []chainLink{
				link("%.2f ^8(leech amount modifier)", leechData.amountMod),
				{Format: "%.4f ^8(level %d enemy leech resistance: %.2f%%)", Value: &enemyLeechResMod, Args: []any{float64(enemyLevel), enemyLeechResistance}},
			},
			NoTotal: true,
		})
		if instantProp < 1 {
			if hitInstantLines > 0 {
				out = append(out, sFormat("= %.1f", leechData.avgBasePerHit*leechData.amountMod*enemyLeechResMod))
			}
			out = append(out, sFormat("x %.2f ^8(instant portion)", instantProp))
		}
		out = append(out, sFormat("= %.1f", leechData.hitInstantPerHit))

		if overTimeAmt > 0 {
			out = append(out, "", "Total:",
				sFormat("%.1f ^8(over-time)", overTimeAmt),
				sFormat("+ %.1f ^8(instant)", leechData.hitInstantPerHit),
				sFormat("= %.1f", totalAmt))
		}
	}

	return &BreakdownEntry{Lines: out}
}

// leechRate is breakdown.leechRate, Stage 3: leech recovery rate per second (or per hit when showAverage).
//
//pob2:src/Modules/CalcBreakdown.lua:504-573
func (b *Breakdown) leechRate(res string, hitRate float64, leechData *leechData) *BreakdownEntry {
	output := b.output
	var out []string
	instantAmt := output[res+"LeechAmountInstant"]
	instantRate := output[res+"LeechRateInstant"]
	overTimeRate := output[res+"LeechRateOverTime"]
	totalRate := output[res+"LeechRateTotal"]
	instantProp := output[res+"LeechInstantProportion"]
	duration := output[res+"LeechDuration"]
	recoveryRateMod, ok := output[res+"RecoveryRateMod"]
	if !ok {
		recoveryRateMod = 1
	}
	overTimeAmount := leechData.hitOverTimeAmount
	activeInstances := leechData.overTimeInstances
	hitInstantPerHit := leechData.hitInstantPerHit

	if truthy(b.actor.MainSkill.SkillData["showAverage"]) {
		perHit := output[res+"LeechAmountPerHit"]
		overTimePerHit := math.Max(perHit-instantAmt, 0)
		if instantAmt > 0 {
			out = append(out, "Instant Leech:", sFormat("%.1f ^8(%d%% instant)", instantAmt, math.Floor(float64(instantProp*100)+0.5)))
		}
		if overTimePerHit > 0 {
			if instantAmt > 0 {
				out = append(out, "")
			}
			divisor := 1.0
			if recoveryRateMod > 0 {
				divisor = recoveryRateMod
			}
			base := overTimePerHit / divisor
			out, _ = b.multiChain(out, multiChainSpec{
				Label: "Over-Time Leech:",
				Base:  &chainLink{Format: "%.1f ^8(over-time leech per hit)", Value: &base},
				Links: []chainLink{link("%.2f ^8(recovery rate modifier)", recoveryRateMod)},
				Total: sFormat("= %.1f", overTimePerHit),
			})
		}
		if instantAmt > 0 && overTimePerHit > 0 {
			out = append(out, "", "Total Leech per Hit:",
				sFormat("%.1f ^8(instant)", instantAmt),
				sFormat("+ %.1f ^8(over-time)", overTimePerHit),
				sFormat("= %.1f ^8per hit", perHit))
		}
	} else {
		if instantRate > 0 {
			out, _ = b.multiChain(out, multiChainSpec{
				Label: "Instant Leech Rate:",
				Base:  &chainLink{Format: "%.1f ^8(instant leech per instance; %d%% instant)", Value: &hitInstantPerHit, Args: []any{math.Floor(float64(instantProp*100) + 0.5)}},
				Links: []chainLink{link("%.2f ^8(hits per second)", hitRate)},
				Total: sFormat("= %.1f ^8per second", instantRate),
			})
		}
		if overTimeRate > 0 {
			if instantRate > 0 {
				out = append(out, "")
			}
			out = append(out, "Over-Time Leech Rate:",
				sFormat("%.1f ^8(active instance over-time amount)", overTimeAmount),
				sFormat("/ %.2fs ^8(leech duration)", duration))
			uptime := math.Min(activeInstances, 1)
			out, _ = b.multiChain(out, multiChainSpec{
				Links: []chainLink{
					link("%.2f ^8(recovery rate modifier)", recoveryRateMod),
					{Format: "%.2f ^8(uptime with %.2f active instances)", Value: &uptime, Args: []any{activeInstances}},
				},
				Total: sFormat("= %.1f ^8per second", overTimeRate),
			})
		}
		if instantRate > 0 && overTimeRate > 0 {
			out = append(out, "", "Total Leech Rate:",
				sFormat("%.1f ^8(instant)", instantRate),
				sFormat("+ %.1f ^8(over-time)", overTimeRate),
				sFormat("= %.1f ^8per second", totalRate))
		}
	}
	return &BreakdownEntry{Lines: out}
}

// leechGain is breakdown.leechGain: the combined sidebar breakdown for Leech + Gain on Hit recovery. leechBreakdown
// is breakdown.leechRate's result, nil for none; without gain on hit it is returned as it is.
//
//pob2:src/Modules/CalcBreakdown.lua:580-635
func (b *Breakdown) leechGain(res string, hitRate float64, leechBreakdown *BreakdownEntry) *BreakdownEntry {
	output := b.output
	var out []string
	if truthy(b.actor.MainSkill.SkillData["showAverage"]) {
		leechPerHit := output[res+"LeechAmountPerHit"]
		onHit := output[res+"OnHit"]
		if onHit <= 0 {
			return leechBreakdown
		}
		if leechPerHit > 0 {
			out = append(out, "Leech per Hit:", sFormat("= %.1f", leechPerHit), "")
		}
		out = append(out, "Gain on Hit:", sFormat("= %.1f", onHit))
		if leechPerHit > 0 {
			out = append(out, "", "Total Recovery per Hit:",
				sFormat("%.1f ^8(leech)", leechPerHit),
				sFormat("+ %.1f ^8(gain on hit)", onHit),
				sFormat("= %.1f ^8per hit", leechPerHit+onHit))
		}
	} else {
		leechRate := output[res+"LeechRateTotal"]
		instantRate := output[res+"LeechRateInstant"]
		overTimeRate := output[res+"LeechRateOverTime"]
		onHit := output[res+"OnHit"]
		onHitRate := output[res+"OnHitRate"]
		if onHitRate <= 0 {
			return leechBreakdown
		}
		if leechRate > 0 {
			out = append(out, "Leech Rate:")
			if instantRate > 0 && overTimeRate > 0 {
				out = append(out, sFormat("%.1f ^8(instant leech)", instantRate), sFormat("+ %.1f ^8(over-time leech)", overTimeRate))
			}
			out = append(out, sFormat("= %.1f ^8per second", leechRate), "")
		}
		out, _ = b.multiChain(out, multiChainSpec{
			Label: "Gain on Hit Rate:",
			Base:  &chainLink{Format: "%.1f ^8(gain per hit)", Value: &onHit},
			Links: []chainLink{link("%.2f ^8(hits per second)", hitRate)},
			Total: sFormat("= %.1f ^8per second", onHitRate),
		})
		if leechRate > 0 {
			out = append(out, "", "Total Recovery on Hit:",
				sFormat("%.1f ^8(leech)", leechRate),
				sFormat("+ %.1f ^8(gain on hit)", onHitRate),
				sFormat("= %.1f ^8per second", leechRate+onHitRate))
		}
	}
	return &BreakdownEntry{Lines: out}
}
