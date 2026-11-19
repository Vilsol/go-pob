package sim

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/moddb"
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

// Toggles reads the active flask and tincture slots of a build. base is the build's calc with Config
// as saved; its mod list supplies the flask figures the item tooltip shows.
func Toggles(b *pob.PathOfBuilding, base *calculator.Environment) ([]Toggle, []Skipped) {
	set := activeItemSet(b)
	if set == nil {
		return nil, nil
	}

	text := map[int]string{}
	for _, it := range b.Items.Items {
		text[it.ID] = it.Text
	}

	var items []slotItem

	empty := 0

	for _, s := range set.Slots {
		if !strings.HasPrefix(s.Name, "Flask ") {
			continue
		}

		if s.ItemID == 0 {
			empty++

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

	db := base.ModDB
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
			t := flaskToggle(si, label, db, empty)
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

// flaskToggle reads the figures the item tooltip's "effective flask stats" show.
func flaskToggle(si slotItem, label string, db *moddb.ModDB, empty int) Toggle {
	fb := si.item.Base.Flask
	sum := func(typ mod.Type, name string) float64 { return db.Sum(typ, nil, name) }
	more := func(name string) float64 { return db.More(nil, name) }
	t := flaskFigures(si.item.FlaskData, fb.Life != 0, fb.Mana != 0, sum, more, empty)
	t.ID = "flask:" + si.slot
	t.Label = label
	t.Slot = si.slot
	t.Kind = KindFlask
	t.ChargesMax = si.item.FlaskData["chargesMax"]

	return t
}

func flaskFigures(fd map[string]float64, life, mana bool, sum func(typ mod.Type, name string) float64, more func(name string) float64, empty int) Toggle {
	durInc := sum(mod.TypeIncrease, "FlaskDuration")
	duration := fd["duration"] * (1 + durInc/100)
	rateInc := sum(mod.TypeIncrease, "FlaskRecoveryRate")

	switch {
	case life:
		duration = duration / (1 + rateInc/100) / (1 + sum(mod.TypeIncrease, "FlaskLifeRecoveryRate")/100) / more("FlaskLifeRecoveryRate")
		if fd["instantPerc"]+sum(mod.TypeBase, "LifeFlaskInstantRecovery") >= 100 {
			duration = 0
		}
	case mana:
		duration = duration / (1 + rateInc/100) / (1 + sum(mod.TypeIncrease, "FlaskManaRecoveryRate")/100)
		if fd["instantPerc"]+sum(mod.TypeBase, "ManaFlaskInstantRecovery") >= 100 {
			duration = 0
		}
	}

	used := fd["chargesUsed"] * (1 + sum(mod.TypeIncrease, "FlaskChargesUsed")/100)
	gain := fd["gainMod"] * (1 + sum(mod.TypeIncrease, "FlaskChargesGained")/100)

	generated := sum(mod.TypeBase, "FlaskChargesGenerated")

	switch {
	case life:
		generated += sum(mod.TypeBase, "LifeFlaskChargesGenerated")
	case mana:
		generated += sum(mod.TypeBase, "ManaFlaskChargesGenerated")
	default:
		generated += sum(mod.TypeBase, "UtilityFlaskChargesGenerated")
	}

	return Toggle{
		DurationSeconds:    duration,
		ChargesUsed:        used,
		GainMod:            gain,
		GainPerSecond:      (generated + sum(mod.TypeBase, "FlaskChargesGeneratedPerEmptyFlask")*float64(empty)) * gain,
		NotConsumeFraction: math.Min(sum(mod.TypeBase, "FlaskChanceNotConsumeCharges"), 100) / 100,
	}
}
