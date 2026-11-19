package pob

import "testing"

func TestEncounterListPerConfigSet(t *testing.T) {
	b := &PathOfBuilding{}
	if !b.SetEncounterList(0, `{"v":1}`) || b.EncounterList(1) != `{"v":1}` {
		t.Fatal("without config sets, set 1 and the active set are the live inputs")
	}
	if b.SetEncounterList(2, "x") {
		t.Fatal("a set that does not exist refuses")
	}

	b.NewConfigSet("Second")
	if !b.SetEncounterList(2, "two") || b.EncounterList(2) != "two" || b.EncounterList(0) != `{"v":1}` {
		t.Fatalf("each set keeps its own list: %q %q", b.EncounterList(2), b.EncounterList(0))
	}
	b.SetActiveConfigSet(2)
	if b.EncounterList(0) != "two" || b.EncounterList(1) != `{"v":1}` {
		t.Fatalf("switching the set switches the list: %q %q", b.EncounterList(0), b.EncounterList(1))
	}
	b.SetEncounterList(0, "")
	if b.EncounterList(2) != "" || len(b.Config.Inputs) != 0 {
		t.Fatalf("an empty line removes the input: %+v", b.Config.Inputs)
	}
	if b.SetEncounterList(0, "a"); b.SetEncounterList(0, "b") && len(b.Config.Inputs) != 1 {
		t.Fatal("a write replaces the input")
	}
}
