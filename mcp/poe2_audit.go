package mcp

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"

	"github.com/Vilsol/go-pob/data/poe2"
	exposition2 "github.com/Vilsol/go-pob/wasm2/exposition"
)

// finding2 is one line of the PoE2 realism audit. error: the game does not allow it; warning: implausible at the
// character's level, or a risk. The audit never changes a calculated value.
type finding2 struct {
	Severity string `json:"severity"`
	Kind     string `json:"kind"`
	Message  string `json:"message"`
	key      string
}

const (
	sevError   = "error"
	sevWarning = "warning"
)

func (f finding2) line() string { return f.Severity + ": " + f.Message }

// audit2 is the realism audit of one calculated PoE2 snapshot, errors first.
func audit2(p *poe2Calc) []finding2 {
	if p == nil || p.out == nil {
		return nil
	}
	var out []finding2
	for _, part := range [][]finding2{gemLimitFindings(p), supportFamilyFindings(p), pointFindings(p), itemFindings(p), questRewardFindings(p), manaFindings(p), unreadConfigFindings(p), customModFindings(p)} {
		out = append(out, part...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Severity == sevError && out[j].Severity != sevError })
	return out
}

func auditErrors(list []finding2) []finding2 {
	var out []finding2
	for _, f := range list {
		if f.Severity == sevError {
			out = append(out, f)
		}
	}
	return out
}

// auditDiff is the findings of b whose subject a lacks, as warning lines.
func auditDiff(a, b []finding2) []string {
	in := map[string]bool{}
	for _, f := range a {
		in[f.key] = true
	}
	out := []string{}
	for _, f := range b {
		if !in[f.key] {
			out = append(out, f.line())
		}
	}
	return out
}

// gemLimitFindings are PoB-PoE2's own lineage support and gem group warnings (calculator2.GemAssignmentWarnings
// cites them): a lineage support in more skills than MaxLineageCount (an error), more skill groups than
// SkillSlots (a warning). PoB sets no limit on other supports across skills and counts every copy in the numbers.
func gemLimitFindings(p *poe2Calc) []finding2 {
	warnings := exposition2.GemAssignmentWarnings(p.c)
	out := make([]finding2, 0, len(warnings))
	for _, w := range warnings {
		kind := "lineage_supports"
		if strings.HasPrefix(w, "You have too many gem groups") {
			kind = "gem_groups"
		}
		key := w
		if i := strings.Index(w, " Locations:"); i >= 0 {
			key = w[:i]
		} else if kind == "gem_groups" {
			key = ""
		}
		sev := sevError
		if kind == "gem_groups" {
			// ladder characters trip this one too: a group whose granted skill holds another active gem counts
			sev = sevWarning
		}
		out = append(out, finding2{Severity: sev, Kind: kind, key: kind + ":" + key, Message: w})
	}
	return out
}

// supportFamilyFindings: of two supports of one gem family in a group, or two copies of one support, the calculation
// applies one and marks the other superseded (CalcSetup.lua:583-625); the superseded one adds nothing to the numbers.
// A warning about the calculation, not the game: ladder characters socket a lineage support beside its family's gem.
func supportFamilyFindings(p *poe2Calc) []finding2 {
	list := exposition2.SupersededSupports(p.c)
	out := make([]finding2, 0, len(list))
	for _, s := range list {
		msg := fmt.Sprintf("%s on group %d (%s) adds nothing to Path of Building's numbers: ", s.Gem, s.Group, s.Label)
		if s.By != "" {
			msg += fmt.Sprintf("%s in the same group is of its gem family, and the calculation applies only %s", s.By, s.By)
		} else {
			msg += "another support of its gem family in the group supersedes it in the calculation"
		}
		out = append(out, finding2{Severity: sevWarning, Kind: "support_family", key: fmt.Sprintf("support_family:%d:%s", s.Group, s.Gem), Message: msg})
	}
	return out
}

// questCounted is whether buildConfigModList applies a quest reward's mods: a check defaults to on, a list to None
// (ConfigOptions.lua:68-105).
func questCounted(p *poe2Calc, q poe2.QuestReward) (string, bool) {
	in, set := p.out.ConfigInputs["quest"+q.Description+q.Area+q.Info]
	if q.Options == nil {
		return q.Stat, !set || !in.IsBoolean || in.Boolean
	}
	if set && in.IsString && in.String != "None" {
		return in.String, true
	}
	return "", false
}

// questRewardFindings flags each counted reward from an area above the character's level (QuestRewards.lua's
// AreaLevel).
func questRewardFindings(p *poe2Calc) []finding2 {
	level := p.out.Level
	var out []finding2
	for _, q := range poe2.QuestRewards {
		if q.NoConfig || int(q.AreaLevel) <= level {
			continue
		}
		stat, ok := questCounted(p, q)
		if !ok {
			continue
		}
		stat = strings.Join(strings.Fields(strings.ReplaceAll(stat, "\n", ", ")), " ")
		key, off := "quest"+q.Description+q.Area+q.Info, "false"
		if q.Options != nil {
			off = `"None"`
		}
		out = append(out, finding2{Severity: sevWarning, Kind: "quest_reward", key: "quest:" + key,
			Message: fmt.Sprintf("quest reward %s: %s (%s, area level %d: %s) counted at character level %d; edit_build set_config var=%q value=%s turns it off", q.Description, q.Area, q.Info, int(q.AreaLevel), stat, level, key, off)})
	}
	return out
}

// pointFindings: Build.lua:1040-1043 estimates the level an allocation needs. A warning, not an error: ladder
// characters allocate up to two passives more than that estimate allows at their level.
func pointFindings(p *poe2Calc) []finding2 {
	pt := points2(p)
	level := p.out.Level
	if pt.LevelNeeded <= level {
		return nil
	}
	return []finding2{{Severity: sevWarning, Kind: "passive_points", key: "points",
		Message: fmt.Sprintf("%d passive points allocated, which Path of Building estimates needs character level %d; level %d allows %d (points.allowed_at_level; real characters run up to 2 above that estimate)", pt.Used, pt.LevelNeeded, level, pt.AllowedAtLevel)}}
}

// itemFindings: an item's level requirement above the character's level (PoB-PoE2's AddRequirementsToTooltip
// colours it), a magic or rare item with more prefixes or suffixes than Item.lua:1832-1846 allows, counting the lines
// the base's affix table places.
func itemFindings(p *poe2Calc) []finding2 {
	items, err := exposition2.ItemAudits(p.c)
	if err != nil {
		return nil
	}
	level := p.out.Level
	var out []finding2
	for _, it := range items {
		name := plain(it.Name)
		if it.LevelReq > level {
			why := ""
			if it.RuneLevel >= it.LevelReq {
				why = " (a socketed rune or soul core)"
			}
			out = append(out, finding2{Severity: sevError, Kind: "item_level", key: "item_level:" + it.Slot,
				Message: fmt.Sprintf("%s in %s requires level %d%s; the character is level %d", name, it.Slot, it.LevelReq, why, level)})
		}
		// a rare jewel is not judged: ladder jewels carry more lines of one type than the pin's jewel table allows
		if it.Rarity != "MAGIC" && (it.Rarity != "RARE" || it.Jewel) {
			continue
		}
		var over []string
		if it.Prefixes > it.PrefixLimit {
			over = append(over, fmt.Sprintf("%d prefixes (at most %d)", it.Prefixes, it.PrefixLimit))
		}
		if it.Suffixes > it.SuffixLimit {
			over = append(over, fmt.Sprintf("%d suffixes (at most %d)", it.Suffixes, it.SuffixLimit))
		}
		if total := it.Prefixes + it.Suffixes + it.Unknown; it.Rarity == "MAGIC" && len(over) == 0 && total > it.PrefixLimit+it.SuffixLimit && it.Unknown > 0 {
			over = append(over, fmt.Sprintf("%d explicit modifiers (at most %d)", total, it.PrefixLimit+it.SuffixLimit))
		}
		if len(over) == 0 {
			continue
		}
		msg := fmt.Sprintf("%s %s in %s has %s", strings.ToLower(it.Rarity), name, it.Slot, strings.Join(over, " and "))
		if it.Unknown > 0 {
			msg += fmt.Sprintf("; %d line(s) could not be told prefix or suffix: %s", it.Unknown, strings.Join(it.UnknownLines, "; "))
		}
		if it.Crafted > 0 {
			msg += fmt.Sprintf("; %d crafted line(s) not counted", it.Crafted)
		}
		out = append(out, finding2{Severity: sevError, Kind: "affix_count", key: "affix:" + it.Slot, Message: msg})
	}
	return out
}

// manaFindings: the main skill's mana cost per second (CalcOffence's PerSecondCost) against mana regeneration and
// leech as calculated (BuildDisplayStats.lua:111, 172-174). Ladder characters trip it often: the cost assumes the
// skill used without pause, and mana on kill and flasks are recovery the calculation gives no rate, so the line says
// how long the pool lasts and what it leaves out rather than calling the build broken.
func manaFindings(p *poe2Calc) []finding2 {
	o := p.out.Output
	cost := o["ManaPerSecondCost"]
	recovery := o["ManaRegenRecovery"] + o["ManaLeechGainRate"]
	if cost <= 0 || cost <= recovery {
		return nil
	}
	net := cost - recovery
	pool := max(o["ManaUnreserved"], 0)
	var other []string
	if v := o["ManaOnKill"]; v > 0 {
		other = append(other, fmt.Sprintf("%.0f mana on kill", v))
	}
	other = append(other, "mana flasks")
	return []finding2{{Severity: sevWarning, Kind: "mana", key: "mana",
		Message: fmt.Sprintf("used without pause, the main skill costs %.1f mana per second and mana recovers %.1f (regeneration %.1f, leech %.1f): %.0f unreserved mana lasts %.1f s; %s are not counted, as the calculation gives them no rate. A limit on sustained use, not an impossible build", cost, recovery, o["ManaRegenRecovery"], o["ManaLeechGainRate"], pool, pool/net, strings.Join(other, " and "))}}
}

var configVars2 = sync.OnceValue(func() map[string]bool {
	out := map[string]bool{}
	for _, o := range configOptionsPoE2() {
		if o.Var != "" {
			out[o.Var] = true
		}
	}
	return out
})

// unreadConfig2 lists the build's config inputs no Path of Building PoE2 config option reads.
func unreadConfig2(p *poe2Calc) []string {
	var out []string
	for k := range p.out.ConfigInputs {
		if !configVars2()[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func unreadConfigFindings(p *poe2Calc) []finding2 {
	vars := unreadConfig2(p)
	if len(vars) == 0 {
		return nil
	}
	return []finding2{{Severity: sevWarning, Kind: "config_unread", key: "config_unread",
		Message: fmt.Sprintf("config variables no Path of Building option reads are kept but change nothing: %s (edit_build unset_config removes one)", strings.Join(vars, ", "))}}
}

// customModFindings marks a build whose numbers include custom modifier lines, which no item, passive or skill of the
// game supplies, and what share of main DPS and EHP they supply: the build calculated again without them.
func customModFindings(p *poe2Calc) []finding2 {
	if p.c == nil {
		return nil
	}
	var lines []string
	for _, b := range p.c.CustomModifierBlocks() {
		if !b.Enabled {
			continue
		}
		for _, l := range strings.Split(b.Text, "\n") {
			if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
				lines = append(lines, l)
			}
		}
	}
	if len(lines) == 0 {
		return nil
	}
	msg := fmt.Sprintf("custom modifiers apply (%s), which nothing in the game supplies", strings.Join(lines, "; "))
	if text, err := p.c.Serialize(); err == nil {
		if w, err := exposition2.ParseBuild(text); err == nil {
			w.SetCustomModifierBlocks(nil)
			if out, err := w.Calculate(); err == nil {
				without := &poe2Calc{c: w, out: out}
				share := func(key string) string {
					a, b := p.value(key), without.value(key)
					if a == 0 {
						return fmt.Sprintf("%s %.0f without them", key, b)
					}
					return fmt.Sprintf("%s %.0f with them, %.0f without (%.1f%% from custom modifiers)", key, a, b, (a-b)/math.Abs(a)*100)
				}
				msg += ": " + share(mainDPS) + "; " + share("TotalEHP")
			}
		}
	}
	return []finding2{{Severity: sevWarning, Kind: "custom_mods", key: "custom_mods:" + strings.Join(lines, "\n"), Message: msg}}
}
