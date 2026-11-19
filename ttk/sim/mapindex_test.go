package sim

import (
	"testing"

	"github.com/Vilsol/go-pob/ttk/result"
)

// The map index adds its lines: each encounter's averaged time times its count, a pack's to lethal, and travel
// over the build's movement speed; twice the speed halves the travel and nothing else.
func TestMapIndexAddsItsLines(t *testing.T) {
	b := loadBuild(t, committedBuild(fixtureBuild))
	cache := NewCache()

	boss, err := Prepare(b, Setup{Encounter: result.Encounter{Name: "Boss"}, Enemy: fixtureEnemy(2e7), Cache: cache})
	if err != nil {
		t.Fatal(err)
	}

	rare, err := Prepare(b, Setup{Encounter: result.Encounter{Name: "Rare"}, Enemy: fixtureEnemy(2e6), Cache: cache})
	if err != nil {
		t.Fatal(err)
	}

	pack, err := PreparePack(b, Setup{Encounter: result.Encounter{Name: "Pack"}, Cache: cache},
		[]PackMember{{Label: "Brute", Enemy: packMonster("Brute", 3e5, 30), Count: 6}}, 3)
	if err != nil {
		t.Fatal(err)
	}

	encounters := map[string]Encounter{"pack": {Name: "Pack", Pack: pack}, "rare": {Name: "Rare", Request: rare}, "boss": {Name: "Boss", Request: boss}}
	lines := StandardMap("pack", "rare", "boss")
	speed := MovementSpeed(b)

	r, err := MapIndex("Standard map", lines, encounters, speed)
	if err != nil {
		t.Fatal(err)
	}

	if err := result.Validate(r); err != nil {
		t.Fatalf("map fails the validator:\n%v", err)
	}

	fast, err := MapIndex("Standard map", lines, encounters, 2*speed)
	if err != nil {
		t.Fatal(err)
	}

	pt, err := runPack(pack, Expected, 0, false)
	if err != nil {
		t.Fatal(err)
	}

	for i, l := range r.Map.Lines {
		t.Logf("%-6s %-28s ×%-3d %8.3f s each, travel %6.2f s, %8.2f s", l.Kind, l.Label, l.Count, l.EachSeconds, l.TravelSeconds, l.TotalSeconds)

		if l.Kind == result.MapPack && l.EachSeconds != pt.Merged.LethalSeconds {
			t.Errorf("a pack line counts %v s, the pack is lethal at %v s", l.EachSeconds, pt.Merged.LethalSeconds)
		}

		if f := fast.Map.Lines[i]; f.EachSeconds != l.EachSeconds || !near(f.TravelSeconds*2, l.TravelSeconds, 1e-12) {
			t.Errorf("line %d at twice the speed: %+v against %+v", i, f, l)
		}
	}

	t.Logf("index %.2f s at %.0f%% movement speed", r.Map.TotalSeconds, speed*100)
}
