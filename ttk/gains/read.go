package gains

import (
	"strings"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/data"
	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/pob"
)

// Line is one mod line the build carries, with where it comes from.
type Line struct {
	Text, From string
}

// GemStat is one stat of a gem that affects the main skill, at the gem's level.
type GemStat struct {
	Effect, Stat string
	Value        float64
}

// Build is what the rules read: the build's mod lines, the main skill's gem stats and kinds, and the calc's
// outputs in the state Config asserts.
type Build struct {
	Lines  []Line
	Gems   []GemStat
	Output map[string]float64
	// Skill is the main skill's granted effect id; Melee and Attack its kinds.
	Skill         string
	Melee, Attack bool
}

// Read collects a build's sources of gain from the calc of the state Config asserts.
func Read(b *pob.PathOfBuilding, env *calculator.Environment) *Build {
	out := &Build{Output: env.Player.Output}

	ids := map[int]bool{}

	if sets := b.Items.ItemSets; len(sets) > 0 {
		for _, s := range sets[min(max(b.Items.ActiveItemSet-1, 0), len(sets)-1)].Slots {
			ids[s.ItemID] = true
		}
	}

	if specs := b.Tree.Specs; len(specs) > 0 {
		for _, s := range specs[b.ActiveSpecIndex()].Sockets {
			ids[s.ItemID] = true
		}
	}

	for _, it := range b.Items.Items {
		if !ids[it.ID] {
			continue
		}

		lines := strings.Split(it.Text, "\n")
		name := ""

		for _, l := range lines {
			if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "Rarity:") {
				name = l

				break
			}
		}

		for _, l := range lines {
			if l = strings.TrimSpace(l); l != "" {
				out.Lines = append(out.Lines, Line{Text: l, From: "item " + name})
			}
		}
	}

	for _, n := range env.AllocatedNodes {
		name := ""
		if n.Name != nil {
			name = *n.Name
		}

		for _, l := range n.Stats {
			out.Lines = append(out.Lines, Line{Text: l, From: "passive " + name})
		}
	}

	ms := env.Player.MainSkill
	if ms == nil {
		return out
	}

	out.Melee, out.Attack = ms.SkillTypes[data.SkillTypeMelee], ms.SkillTypes[data.SkillTypeAttack]

	if ms.ActiveEffect != nil && ms.ActiveEffect.GrantedEffect != nil && ms.ActiveEffect.GrantedEffect.Raw != nil {
		out.Skill = ms.ActiveEffect.GrantedEffect.Raw.ID
	}

	for _, ge := range ms.EffectList {
		if ge == nil || ge.GrantedEffect == nil || ge.GrantedEffect.Raw == nil {
			continue
		}

		cge := raw.GetCalculatedGrantedEffect(ge.GrantedEffect.Raw)
		id := ge.GrantedEffect.Raw.ID

		for stat, v := range cge.GetCalculatedConstantStats() {
			out.Gems = append(out.Gems, GemStat{Effect: id, Stat: stat, Value: v})
		}

		lv := cge.GetCalculatedLevels()[ge.Level]
		if lv == nil {
			continue
		}

		for i, stat := range cge.GetCalculatedStats() {
			if i < len(lv.Values) {
				out.Gems = append(out.Gems, GemStat{Effect: id, Stat: stat, Value: lv.Values[i]})
			}
		}
	}

	return out
}

// Gem is the value of stat on the main skill's gems, summed, and whether any carries it.
func (b *Build) Gem(stat string) (float64, bool) {
	v, ok := 0.0, false

	for _, g := range b.Gems {
		if g.Stat == stat {
			v += g.Value
			ok = true
		}
	}

	return v, ok
}
