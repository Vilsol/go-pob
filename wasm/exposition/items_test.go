package exposition

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/Vilsol/go-pob-data/poe"

	"github.com/Vilsol/go-pob/builds"
	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/storage"
)

func corpusBuild(t *testing.T, file string) *pob.PathOfBuilding {
	t.Helper()
	xml, err := os.ReadFile(filepath.Join("..", "..", "testdata", "corpus-"+raw.LatestVersion, file))
	if err != nil {
		t.Fatalf("REFUSING: %v (fetch the corpus with `mise run testdata`)", err)
	}
	build, err := builds.ParseBuild(xml)
	if err != nil {
		t.Fatal(err)
	}
	return build
}

const pastedHelmet = `Item Class: Helmets
Rarity: Rare
Doom Visor
Hubris Circlet
--------
Quality: +20% (augmented)
Energy Shield: 250 (augmented)
--------
Requirements:
Level: 69
Int: 154
--------
Sockets: B-B-B-G
--------
Item Level: 84
--------
+2 to Level of Socketed Minion Gems
+80 to maximum Life
+40% to Fire Resistance
+35% to Cold Resistance (crafted)
`

func TestParseItemPaste(t *testing.T) {
	if err := poe.InitializeAll(raw.DataContext(t.Context()), raw.LatestVersion, assetcache.AssetLoaderWrapper{Storage: storage.Get()}, nil); err != nil {
		t.Fatal(err)
	}
	build := corpusBuild(t, "0280-elementalist-fireball.xml")

	p, err := ParseItem(build, pastedHelmet, calculator.ItemTooltipStats{})
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Doom Visor, Hubris Circlet" || p.Rarity != "RARE" || p.Type != "Helmet" || p.Quality != 20 || p.ItemLevel != 84 {
		t.Errorf("header: %q %q %q q%d ilvl%d", p.Name, p.Rarity, p.Type, p.Quality, p.ItemLevel)
	}
	if p.Sockets != "B-B-B-G" {
		t.Errorf("sockets %q", p.Sockets)
	}
	want := []ItemModLine{
		{"+2 to Level of Socketed Minion Gems", "MAGIC"}, {"+80 to maximum Life", "MAGIC"},
		{"+40% to Fire Resistance", "MAGIC"}, {"+35% to Cold Resistance", "CRAFTED"},
	}
	if !slices.Equal(p.Explicits, want) {
		t.Errorf("explicits %v, want %v", p.Explicits, want)
	}
	if !slices.Equal(p.FitSlots, []string{"Helmet"}) {
		t.Errorf("fits %v", p.FitSlots)
	}
	if p.ComparisonSlot != "Helmet" {
		t.Errorf("comparison slot %q", p.ComparisonSlot)
	}
	if p.Width != 2 || p.Height != 2 {
		t.Errorf("helmet cells %dx%d, want 2x2", p.Width, p.Height)
	}
	wand, err := ParseItem(build, "Rarity: Normal\nImbued Wand\n", calculator.ItemTooltipStats{})
	if err != nil {
		t.Fatal(err)
	}
	if wand.Width != 1 || wand.Height != 3 {
		t.Errorf("wand cells %dx%d, want 1x3", wand.Width, wand.Height)
	}

	if _, err := ParseItem(build, "Rarity: Rare\nNot A Thing\nNor A Base\n", calculator.ItemTooltipStats{}); err == nil {
		t.Error("an item with no base parsed")
	}
	if _, err := ParseItem(build, "  ", calculator.ItemTooltipStats{}); err == nil {
		t.Error("an empty paste parsed")
	}
}

// TestCompareThenEquip: Equip lands the pasted text so that a recompute reads the same item the compare used, and the compare leaves the build as it was.
func TestCompareThenEquip(t *testing.T) {
	if err := poe.InitializeAll(raw.DataContext(t.Context()), raw.LatestVersion, assetcache.AssetLoaderWrapper{Storage: storage.Get()}, nil); err != nil {
		t.Fatal(err)
	}
	build := corpusBuild(t, "0280-elementalist-fireball.xml")
	misc := GetMiscCalculator(build)
	items := len(build.Items.Items)

	cmp, err := misc.CompareItem(pastedHelmet)
	if err != nil {
		t.Fatal(err)
	}
	if len(cmp) != 1 || cmp[0].SlotName != "Helmet" || cmp[0].Replacing == nil || cmp[0].Replacing.Name != "Honourhome, Soldier Helmet" {
		t.Fatalf("compare: %+v", cmp)
	}
	if len(build.Items.Items) != items {
		t.Fatal("the compare added an item")
	}
	if _, err := EquipItem(build, pastedHelmet, "Body Armour"); err == nil {
		t.Error("a helmet equipped in Body Armour")
	}
	if _, err := EquipItem(build, pastedHelmet, "Helmet"); err != nil {
		t.Fatal(err)
	}
	after := GetMiscCalculator(build).Base()
	for _, k := range []string{"Life", "EnergyShield", "FireResist", "ColdResist"} {
		if after.Output[k] != cmp[0].Output.Output[k] {
			t.Errorf("%s: compare %v, after equipping %v", k, cmp[0].Output.Output[k], after.Output[k])
		}
	}
	var helmet *EquippedSlot
	for _, e := range EquippedItems(build) {
		if e.SlotName == "Helmet" {
			helmet = &e
		}
	}
	if helmet == nil || helmet.Name != "Doom Visor, Hubris Circlet" {
		t.Errorf("equipped helmet: %+v", helmet)
	}
}

// TestParseItemOfABuildItemMatchesAFreshParse: a build's item is read from the shared cache.
func TestParseItemOfABuildItemMatchesAFreshParse(t *testing.T) {
	if err := poe.InitializeAll(raw.DataContext(t.Context()), raw.LatestVersion, assetcache.AssetLoaderWrapper{Storage: storage.Get()}, nil); err != nil {
		t.Fatal(err)
	}
	build := corpusBuild(t, "0001-necromancer-unknown.xml")
	if len(build.Items.Items) < 100 {
		t.Fatalf("REFUSING: %d items", len(build.Items.Items))
	}
	for round := range 2 {
		for _, it := range build.Items.Items {
			got, gotErr := ParseItem(build, it.Text, calculator.ItemTooltipStats{})
			fresh, freshErr := parseItem(it.Text)
			if (gotErr == nil) != (freshErr == nil) {
				t.Fatalf("round %d item %d: error %v, fresh %v", round, it.ID, gotErr, freshErr)
			}
			if freshErr != nil {
				continue
			}
			if want := parsedItem(build, fresh, buildItemID(build, it.Text), calculator.ItemTooltipStats{}); !reflect.DeepEqual(got, want) {
				t.Fatalf("round %d item %d: cached %+v\nfresh %+v", round, it.ID, got, want)
			}
		}
	}
	for _, e := range EquippedItems(build) {
		fresh := calculator.ParseItem(e.Text)
		if e.Name != fresh.Name || e.Rarity != string(fresh.Rarity) {
			t.Errorf("equipped %s: %q %q, fresh %q %q", e.SlotName, e.Name, e.Rarity, fresh.Name, fresh.Rarity)
		}
	}
}

// TestSlotItemListsMatchesEachSlotsList: the lists read every item once for all slots, and must equal each slot's own list.
func TestSlotItemListsMatchesEachSlotsList(t *testing.T) {
	if err := poe.InitializeAll(raw.DataContext(t.Context()), raw.LatestVersion, assetcache.AssetLoaderWrapper{Storage: storage.Get()}, nil); err != nil {
		t.Fatal(err)
	}
	filled := 0
	for _, file := range []string{"0001-necromancer-unknown.xml", "0280-elementalist-fireball.xml", "0667-guardian-summon-raging-spirit.xml"} {
		build := corpusBuild(t, file)
		lists := SlotItemLists(build)
		if len(lists) != len(calculator.OrderedItemSlotNames()) {
			t.Fatalf("%s: %d lists", file, len(lists))
		}
		for _, l := range lists {
			if want := calculator.SlotItemIDs(build, l.SlotName); !slices.Equal(l.ItemIDs, want) {
				t.Errorf("%s %s: %v, want %v", file, l.SlotName, l.ItemIDs, want)
			}
			filled += len(l.ItemIDs)
		}
	}
	if filled < 100 {
		t.Fatalf("REFUSING: only %d listed items", filled)
	}
}

// ItemsTab.lua:4580-4586 list a duplicate-variant line once per selected variant.
func TestModLinesDuplicateVariants(t *testing.T) {
	if err := poe.InitializeAll(raw.DataContext(t.Context()), raw.LatestVersion, assetcache.AssetLoaderWrapper{Storage: storage.Get()}, nil); err != nil {
		t.Fatal(err)
	}
	item := calculator.ParseItem("Rarity: UNIQUE\nTest\nHeavy Belt\nVariant: A\nVariant: B\nSelected Variant: 1\nHas Alt Variant: true\nSelected Alt Variant: 1\nAllow Duplicate Variants: true\nImplicits: 0\n{variant:1}+10 to Strength\n{variant:2}+7 to Dexterity")
	got := modLines(item, item.ExplicitModLines)
	if len(got) != 2 || got[0].Line != "+10 to Strength" || got[1].Line != "+10 to Strength" {
		t.Errorf("explicits %v, want +10 to Strength twice", got)
	}
}

// TestEquipItemInTreeSocket: the Items page offers a jewel the tree sockets it fits as "Jewel <node>" slots. PoB keeps
// a tree socket's jewel in the spec (ItemSlotControl.lua:74-80), so equipping one there sockets it on the tree.
func TestEquipItemInTreeSocket(t *testing.T) {
	if err := poe.InitializeAll(raw.DataContext(t.Context()), raw.LatestVersion, assetcache.AssetLoaderWrapper{Storage: storage.Get()}, nil); err != nil {
		t.Fatal(err)
	}
	build := corpusBuild(t, "0004-trickster-lightning-tendrils-of-eccentricity.xml")
	sockets := calculator.ActiveTreeSockets(build)
	if len(sockets) == 0 {
		t.Fatal("the build has no allocated jewel socket")
	}
	slot := "Jewel " + strconv.Itoa(sockets[0])
	jewel := "Rarity: UNIQUE\nReplica Reckless Defence\nCobalt Jewel\nVariant: Pre 3.25.0\nVariant: Current\nSelected Variant: 2\n" +
		"{variant:1}+(2-4)% Chance to Block Attack Damage\n{range:1}{variant:2}+(2-6)% Chance to Block Attack Damage\n" +
		"{variant:1}+(2-4)% Chance to Block Spell Damage\n{range:1}{variant:2}+(2-6)% Chance to Block Spell Damage\n" +
		"+10% chance to be Frozen, Shocked and Ignited"
	id, err := EquipItem(build, jewel, slot)
	if err != nil {
		t.Fatalf("EquipItem(%s): %v", slot, err)
	}
	if got := build.SocketedJewel(sockets[0]); got != id {
		t.Errorf("socket %d holds item %d, want the new jewel %d", sockets[0], got, id)
	}
	if got := build.SetSlotItemID(build.Items.ActiveItemSet, slot); got != 0 {
		t.Errorf("the item set gained a %q slot holding item %d", slot, got)
	}
	if _, err := EquipItem(build, pastedHelmet, slot); err == nil {
		t.Errorf("a helmet was equipped in %s", slot)
	}
}
