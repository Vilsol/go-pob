package sim

import (
	"sort"
	"strconv"
	"strings"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/pob"
)

type ToggleKind string

const (
	KindFlask    ToggleKind = "flask"
	KindTincture ToggleKind = "tincture"
)

// Toggle is one owned on-or-off state: a flask or tincture slot. Config asserts every one on.
type Toggle struct {
	ID    string
	Label string
	Slot  string
	Kind  ToggleKind
	// DurationSeconds 0 with ChargesUsed 0 is always on (a tincture is kept on from t=0).
	DurationSeconds float64
	ChargesMax      float64
	ChargesUsed     float64
	// GainPerSecond is charges generated per second; GainMod scales charges gained from crits.
	GainPerSecond      float64
	GainMod            float64
	NotConsumeFraction float64
}

// AlwaysOn reports a toggle the timeline keeps on for the whole fight.
func (t *Toggle) AlwaysOn() bool { return t.ChargesUsed <= 0 || t.DurationSeconds <= 0 }

// Skipped is an equipped flask the timeline leaves to Config, with why.
type Skipped struct {
	Label  string
	Slot   string
	Reason string
}

func activeItemSet(b *pob.PathOfBuilding) *pob.ItemSet {
	for i := range b.Items.ItemSets {
		if id, err := strconv.Atoi(b.Items.ItemSets[i].ID); err == nil && id == b.Items.ActiveItemSet {
			return &b.Items.ItemSets[i]
		}
	}

	if len(b.Items.ItemSets) > 0 {
		return &b.Items.ItemSets[0]
	}

	return nil
}

type slotItem struct {
	slot string
	num  int
	item *calculator.Item
}

// Toggles reads the active flask and tincture slots of a build. figures is the build's calc with Config as
// saved and PerHitOutputs on, which reports each flask's figures.
func Toggles(b *pob.PathOfBuilding, figures *calculator.Environment) ([]Toggle, []Skipped) {
	set := activeItemSet(b)
	if set == nil {
		return nil, nil
	}

	text := map[int]string{}
	for _, it := range b.Items.Items {
		text[it.ID] = it.Text
	}

	var items []slotItem

	for _, s := range set.Slots {
		if !strings.HasPrefix(s.Name, "Flask ") || s.ItemID == 0 {
			continue
		}

		if !s.Active {
			continue
		}

		it := calculator.PeekItem(text[s.ItemID])
		if it == nil || it.Base == nil {
			continue
		}

		num, _ := strconv.Atoi(strings.TrimPrefix(s.Name, "Flask "))
		items = append(items, slotItem{slot: s.Name, num: num, item: it})
	}

	sort.Slice(items, func(i, j int) bool { return items[i].num < items[j].num })

	db := figures.ModDB
	permanent := permanentMagicUtility(items, db.Sum(mod.TypeBase, nil, "LeftActiveMagicUtilityFlasks"), db.Sum(mod.TypeBase, nil, "RightActiveMagicUtilityFlasks"))

	var (
		out  []Toggle
		skip []Skipped
	)

	for i, si := range items {
		label := si.item.Title
		if label == "" {
			label = si.item.BaseName
		}

		switch {
		case si.item.Type == "Tincture":
			out = append(out, Toggle{ID: "tincture:" + si.slot, Label: label, Slot: si.slot, Kind: KindTincture})
		case si.item.Base.Flask == nil:
		case permanent[i]:
			skip = append(skip, Skipped{Label: label, Slot: si.slot, Reason: "its effect is permanent"})
		default:
			t := flaskToggle(si, label, figures.Player.Output)
			if t.DurationSeconds <= 0 {
				skip = append(skip, Skipped{Label: label, Slot: si.slot, Reason: "it recovers instantly"})

				continue
			}

			out = append(out, t)
		}
	}

	return out, skip
}

func isMagicUtility(it *calculator.Item) bool {
	return it.Rarity == calculator.RarityMagic && it.Base.Flask != nil && it.Base.Flask.Life == 0 && it.Base.Flask.Mana == 0
}

// permanentMagicUtility marks the leftmost and rightmost magic utility flasks a mod keeps active.
func permanentMagicUtility(items []slotItem, left, right float64) map[int]bool {
	var magic []int

	for i, si := range items {
		if isMagicUtility(si.item) {
			magic = append(magic, i)
		}
	}

	out := map[int]bool{}
	for i := 0; i < min(int(left), len(magic)); i++ {
		out[magic[i]] = true
	}

	for i := len(magic) - 1; i >= max(len(magic)-int(right), 0); i-- {
		out[magic[i]] = true
	}

	return out
}

// flaskToggle reads the figures the calc reports for the flask in slot n ("Flask<n>Duration" and the rest).
func flaskToggle(si slotItem, label string, out map[string]float64) Toggle {
	key := "Flask" + strconv.Itoa(si.num)
	fb := si.item.Base.Flask
	duration := out[key+"Duration"]

	if (fb.Life != 0 || fb.Mana != 0) && out[key+"InstantPercent"] >= 100 {
		duration = 0
	}

	return Toggle{
		ID: "flask:" + si.slot, Label: label, Slot: si.slot, Kind: KindFlask,
		DurationSeconds:    duration,
		ChargesMax:         out[key+"ChargesMax"],
		ChargesUsed:        out[key+"ChargesUsed"],
		GainMod:            out[key+"GainMod"],
		GainPerSecond:      out[key+"ChargesGenerated"] + out[key+"ChargesGeneratedEmptySlots"],
		NotConsumeFraction: out[key+"NotConsumeChance"] / 100,
	}
}
