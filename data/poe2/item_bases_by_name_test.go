package poe2

import (
	"testing"

	"github.com/Vilsol/go-pob-data/poe2/pobdata"
)

// Data.lua sorts the bases sharing a name: shown before hidden, then by req.level (nil is 1), then by id.
func TestBasesByNameIsItemBasesByNameOrder(t *testing.T) {
	keyed := []pobdata.KeyedItemBase{
		{ID: "a", ItemBase: pobdata.ItemBase{Name: "X", Hidden: true}},
		{ID: "b", ItemBase: pobdata.ItemBase{Name: "X", Req: pobdata.BaseReq{Level: 5}}},
		{ID: "c", ItemBase: pobdata.ItemBase{Name: "X", Req: pobdata.BaseReq{Level: 2}}},
		{ID: "d", ItemBase: pobdata.ItemBase{Name: "X"}},
		{ID: "e", ItemBase: pobdata.ItemBase{Name: "X", Req: pobdata.BaseReq{Level: 1}}},
		{ID: "f", ItemBase: pobdata.ItemBase{Name: "W", Hidden: true}},
	}
	_, ids := basesByName(keyed)
	want := []string{"f", "d", "e", "c", "b", "a"}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("order %v, want %v", ids, want)
		}
	}
}

func TestBaseByNameIsGetItemBase(t *testing.T) {
	if err := LoadItemTables(); err != nil {
		t.Skipf("SKIP: the item tables do not load: %v", err)
	}
	for _, tc := range []struct{ name, want string }{
		{"Plumed Cap", "Plumed Cap"},
		{"Armoured Cap", "Plumed Cap"},
		{"Plumed Cap (Runemastered)", "Plumed Cap"},
		{"Nothing Like A Base", ""},
	} {
		base, ok := BaseByName(tc.name)
		if got := ""; ok {
			got = base.Name
			if got != tc.want {
				t.Errorf("BaseByName(%q) is %q, want %q", tc.name, got, tc.want)
			}
		} else if tc.want != "" {
			t.Errorf("BaseByName(%q) found nothing, want %q", tc.name, tc.want)
		}
	}
	ids := ItemBaseIDs()
	shared := 0
	for i, b := range ItemBases() {
		if i > 0 && ItemBases()[i-1].Name == b.Name {
			shared++
			continue
		}
		if first, ok := BaseByName(b.Name); !ok || first != &ItemBases()[i] {
			t.Errorf("BaseByName(%q) is not the first base of that name (%s)", b.Name, ids[i])
		}
	}
	if shared == 0 {
		t.Error("no two bases share a name; 1.0 has bases that do")
	}
}

// data.getItemBaseDistinction: two implicit-less bases of one name are told apart by level, and a pre-1.0 name lists
// its renamed base's candidates.
func TestBaseDistinctionAndRenamedCandidates(t *testing.T) {
	if err := LoadItemTables(); err != nil {
		t.Skipf("SKIP: the item tables do not load: %v", err)
	}
	helms := BasesListed("Runeforged Gladiatorial Helm")
	if len(helms) != 2 {
		t.Fatalf("%d Runeforged Gladiatorial Helm bases, PoB-PoE2 2", len(helms))
	}
	if a, b := BaseDistinction(helms[0], helms), BaseDistinction(helms[1], helms); a != "Level 59" || b != "Level 80" {
		t.Errorf("distinctions %q %q, want Level 59 and Level 80", a, b)
	}
	if old, renamed := BasesListed("Steeltoe Boots"), BasesListed("Studded Boots"); len(old) != 2 || old[0] != renamed[0] || old[1] != renamed[1] {
		t.Errorf("Steeltoe Boots lists %d bases, not Studded Boots' %d", len(old), len(renamed))
	}
	if id := BaseID(helms[1]); id != "Metadata/Items/Armours/Helmets/FourHelmetStrDex6EndgameVerisium" {
		t.Errorf("BaseID %q", id)
	}
	if b, ok := BaseByID("Metadata/Items/Armours/Helmets/FourHelmetStrDex6EndgameVerisium"); !ok || b != helms[1] {
		t.Error("BaseByID does not return the listed base")
	}
}
