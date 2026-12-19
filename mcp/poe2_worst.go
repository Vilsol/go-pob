package mcp

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/Vilsol/go-pob/calculator2"
)

// A PoE2 worst case is the build calculated by the PoE2 calculator with what config assumes about combat turned off
// (forcedConditions2) and the marks the build's own hits consume left out; it never adjusts a calculated value.

// mark2 is an enabled mark skill whose description says the mark is consumed when it activates. Path of Building
// applies a mark's effect as a curse for as long as its group is enabled (the skill data's statMap); consumption is in
// the description only.
type mark2 struct {
	group int
	name  string
	// byHits is a mark the next Critical Hit on the target activates: the build's own critical hits consume it
	byHits bool
	why    string
}

var (
	markConsumedRe = regexp.MustCompile(`(?i)\bconsum`)
	markByCritRe   = regexp.MustCompile(`(?i)next critical hit the target receives activates the mark`)
	markTriggerRe  = regexp.MustCompile(`(?i)(?:when|if) [^.]*?(?:,|activates|the mark)`)
)

// consumedMarks2 lists the enabled marks the skill data describes as consumed on activation.
func consumedMarks2(p *poe2Calc) []mark2 {
	groups, err := p.c.SkillGroups()
	if err != nil {
		return nil
	}
	var out []mark2
	for i, g := range groups {
		if !g.Enabled {
			continue
		}
		for _, gem := range g.Gems {
			if gem.Support || !gem.Enabled {
				continue
			}
			d, ok := gemData2()[gem.ID]
			if !ok {
				continue
			}
			ge, ok := calculator2.SkillEffect(d.GrantedEffectID)
			if !ok || !ge.SkillTypes["Mark"] || !markConsumedRe.MatchString(ge.Description) {
				continue
			}
			m := mark2{group: i + 1, name: ge.Name}
			if markByCritRe.MatchString(ge.Description) {
				m.byHits = true
				m.why = "the next Critical Hit on the target activates and consumes it (skill description); Path of Building keeps its effect on all the time"
			} else {
				trigger := "an event other than a hit"
				if t := markTriggerRe.FindString(ge.Description); t != "" {
					trigger = strings.TrimRight(t, ", ")
				}
				m.why = fmt.Sprintf("consumed %s (skill description); how often that happens is not in the data", trigger)
			}
			out = append(out, m)
			break
		}
	}
	return out
}

// chargeVarRe takes the charge kind from a config option that asserts charges: use<Kind>Charges or
// override<Kind>Charges.
var chargeVarRe = regexp.MustCompile(`^(?:use|override)(\w+?)Charges$`)

// chargeOnGainRe is a line that needs a charge gained elsewhere: "when you gain a Frenzy Charge".
var chargeOnGainRe = regexp.MustCompile(`(?i)\bwhen(?:ever)? you gain\b`)

// chargeSource2 finds a line of the build that grants a charge by its wording: an allocated passive, an equipped item
// or an enabled skill's description. Empty when none does.
func chargeSource2(p *poe2Calc, kind string) string {
	re := regexp.MustCompile(`(?i)\b(?:gain|gains|grant|grants|granting)\b[^.]*\b` + kind + ` charges?\b`)
	grants := func(l string) bool { return re.MatchString(l) && !chargeOnGainRe.MatchString(l) }
	if st := p.treeState(); st != nil {
		idx := tree2Nodes(treeVersion2(p.c))
		for _, id := range st.Alloc {
			for _, l := range idx.byID[id].Stats {
				if grants(l) {
					return fmt.Sprintf("passive %s: %s", idx.byID[id].Name, l)
				}
			}
		}
	}
	if items, err := p.c.EquippedItems(); err == nil {
		for _, it := range items.Items {
			for _, l := range itemLines(it) {
				if grants(l) {
					name, _ := itemNames(it)
					return fmt.Sprintf("%s in %s: %s", name, it.Slot, l)
				}
			}
		}
	}
	if groups, err := p.c.SkillGroups(); err == nil {
		for _, g := range groups {
			if !g.Enabled {
				continue
			}
			for _, gem := range g.Gems {
				if d, ok := gemData2()[gem.ID]; ok && gem.Enabled {
					if ge, ok := calculator2.SkillEffect(d.GrantedEffectID); ok && grants(ge.Description) {
						return "skill " + ge.Name + " (its description)"
					}
				}
			}
		}
	}
	return ""
}

// worstWorld2 is xml calculated with forced conditions off and the marks consumed by the build's hits disabled.
func worstWorld2(xml []byte, forced []string, marks []mark2) ([]byte, *poe2Calc, *ToolError) {
	w, err := calc2(xml)
	if err != nil {
		return nil, nil, errf(CodeInternal, "snapshot does not calculate: %v", err)
	}
	for _, f := range forced {
		w.c.SetConfigInput(f, calculator2.ConfigValue{}, true)
	}
	for _, m := range marks {
		if err := w.c.SetSocketGroupEnabled(m.group, false); err != nil {
			return nil, nil, errf(CodeInternal, "disabling group %d: %v", m.group, err)
		}
	}
	text, err := w.c.Serialize()
	if err != nil {
		return nil, nil, errf(CodeInternal, "the build does not serialize: %v", err)
	}
	p, err := calc2([]byte(text))
	if err != nil {
		return nil, nil, errf(CodeInternal, "the build does not calculate: %v", err)
	}
	return []byte(text), p, nil
}

func judgedMarks(marks []mark2) []mark2 {
	return slices.DeleteFunc(slices.Clone(marks), func(m mark2) bool { return !m.byHits })
}

const worstNote2 = "worst_case is go-pob's second number, calculated by Path of Building-PoE2's calculator: the config's combat conditions (When In Combat, For Effective DPS) turned off and the marks the build's own hits consume disabled. share_pct is the main DPS that one alone is worth, as a share of the configured main DPS; shares need not add up."

// worstCase2 is the main DPS with every forced condition off and every mark the build's hits consume disabled, the
// list of what was turned off with each one's share, marks whose consumption the data does not decide, and the charges
// config asserts with the line that grants each.
func worstCase2(xml []byte, p *poe2Calc) (map[string]any, *ToolError) {
	forced := forcedConditions2(p)
	marks := consumedMarks2(p)
	judged := judgedMarks(marks)
	base := p.value(mainDPS)
	res := map[string]any{"configured_MainDPS": round(base), "note": worstNote2}
	if len(forced)+len(marks) == 0 {
		res["MainDPS"] = round(base)
		res["turned_off"] = []any{}
		return res, nil
	}
	share := func(v float64) float64 {
		if base == 0 {
			return 0
		}
		return round((base - v) / math.Abs(base) * 100)
	}
	_, all, e := worstWorld2(xml, forced, judged)
	if e != nil {
		return nil, e
	}
	res["MainDPS"] = round(all.value(mainDPS))
	res["pct_of_configured"] = round(100 - share(all.value(mainDPS)))
	off := []any{}
	for _, f := range forced {
		_, one, e := worstWorld2(xml, []string{f}, nil)
		if e != nil {
			return nil, e
		}
		off = append(off, map[string]any{"config": f, "share_pct": share(one.value(mainDPS))})
	}
	var notJudged []any
	for _, m := range marks {
		_, one, e := worstWorld2(xml, nil, []mark2{m})
		if e != nil {
			return nil, e
		}
		row := map[string]any{"mark": m.name, "group": m.group, "why": m.why, "share_pct": share(one.value(mainDPS))}
		if m.byHits {
			off = append(off, row)
		} else {
			row["judged"] = "not judged: left on in MainDPS"
			notJudged = append(notJudged, row)
		}
	}
	res["turned_off"] = off
	if len(notJudged) > 0 {
		res["not_judged"] = notJudged
	}
	var charges []any
	for _, f := range forced {
		m := chargeVarRe.FindStringSubmatch(f)
		if m == nil {
			continue
		}
		row := map[string]any{"config": f}
		if src := chargeSource2(p, m[1]); src != "" {
			row["source"] = src
		} else {
			row["source"] = fmt.Sprintf("none found: no allocated passive, equipped item line or enabled skill's description grants a %s Charge by its wording", m[1])
		}
		charges = append(charges, row)
	}
	if len(charges) > 0 {
		res["charges"] = charges
	}
	return res, nil
}

// worstScore2 adds worst_gain (worst_loss for removals) to rows: each row's change applied to the worst-case build.
func (r *rank2) worstScore2(rows []map[string]any) (map[string]any, bool, *ToolError) {
	forced := forcedConditions2(r.base)
	judged := judgedMarks(consumedMarks2(r.base))
	info := map[string]any{"turned_off_config": nonNil(forced)}
	names := make([]string, 0, len(judged))
	for _, m := range judged {
		names = append(names, fmt.Sprintf("%s (group %d)", m.name, m.group))
	}
	info["disabled_marks"] = nonNil(names)
	if len(forced)+len(judged) == 0 {
		info["note"] = "no combat condition is forced in config and no mark the build's hits consume is enabled: the worst case is the build as configured"
		for _, row := range rows {
			delete(row, apply2Key)
		}
		return info, false, nil
	}
	xml, wb, e := worstWorld2(r.xml, forced, judged)
	if e != nil {
		return nil, false, e
	}
	info["base_worst"] = round(r.val(wb))
	removal := r.in.Kind == "remove_nodes"
	cut := false
	for _, row := range rows {
		apply, ok := row[apply2Key].(func(ec *edit2Ctx) *ToolError)
		delete(row, apply2Key)
		if !ok || cut {
			continue
		}
		if r.overBudget() {
			cut = true
			continue
		}
		after, e := tryOn2(xml, apply)
		if e != nil {
			return nil, false, e
		}
		d := r.val(after) - r.val(wb)
		if removal {
			row["worst_loss"] = round(-d) + 0
		} else {
			row["worst_gain"] = round(d) + 0
		}
	}
	key := "worst_gain"
	if removal {
		key = "worst_loss"
	}
	slices.SortStableFunc(rows, func(a, b map[string]any) int {
		av, aok := a[key].(float64)
		bv, bok := b[key].(float64)
		switch {
		case aok != bok:
			if aok {
				return -1
			}
			return 1
		case removal:
			return cmpFloat(av, bv)
		}
		return cmpFloat(bv, av)
	})
	info["note"] = fmt.Sprintf("%s is the row's change on the build with the listed config conditions off and marks disabled, calculated by Path of Building-PoE2's calculator; the shown rows are re-sorted by it, rows it did not reach last.", key)
	return info, cut, nil
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// apply2Key holds on a ranked row the change that made it, until worstScore2 or the ranking takes it off.
const apply2Key = "\x00apply2"
