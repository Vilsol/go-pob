package prices

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// poe2Snapshot is testdata/poe2_prices.json: poe.ninja's Path of Exile 2 responses for Conquerors of Wraeclast,
// trimmed to the rows the tests read.
func poe2Snapshot(t *testing.T) Snapshot {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "poe2_prices.json"))
	if err != nil {
		t.Fatal(err)
	}
	var snap Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil || snap.PoE2 == nil {
		t.Fatalf("fixture: %v", err)
	}
	return snap
}

func poe2Book(t *testing.T) *Book2 {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "poe2_prices.json"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := FromSnapshot(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return b.PoE2()
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// The exchange's values are in divines (its primary) and 56.58 exalted per divine (its core.rates); the item
// overviews' are in exalted.
const fixtureExaltedPerDivine = 56.58

func TestPoE2Lookups(t *testing.T) {
	b := poe2Book(t)
	for _, c := range []struct {
		name, base string
		corrupted  bool
		want       float64
		listings   int
	}{
		{"Tyranny's Grip", "Ironhead Spear", false, 2.27, 689},
		{"Tyranny's Grip", "Runemastered Ironhead Spear", false, 86.22, 4},
		// a base poe.ninja does not list takes the most listed row
		{"Tyranny's Grip", "Some Other Spear", false, 2.27, 689},
		// a corrupted copy with no corrupted row takes the uncorrupted one
		{"Deidbell", "Elite Greathelm", true, 2.24, 347},
		{"Nascent Hope", "Thawing Charm", false, 10.98, 30},
	} {
		q, ok := b.Unique(c.name, c.base, c.corrupted)
		if !ok || !near(q.Exalted, c.want) || q.Listings == nil || *q.Listings != c.listings {
			t.Errorf("Unique(%s, %s, %v) = %+v %v, want %v with %d listings", c.name, c.base, c.corrupted, q, ok, c.want, c.listings)
		}
	}
	if _, ok := b.Unique("Not A Unique", "", false); ok {
		t.Error("priced a unique poe.ninja does not list")
	}
	if q, ok := b.Socketable("Greater Iron Rune"); !ok || !near(q.Exalted, 0.0921*fixtureExaltedPerDivine) || q.Listings != nil {
		t.Errorf("Greater Iron Rune = %+v %v", q, ok)
	}
	if q, ok := b.Socketable("Soul Core of Tacati"); !ok || !near(q.Exalted, 0.03179*fixtureExaltedPerDivine) {
		t.Errorf("Soul Core of Tacati = %+v %v", q, ok)
	}
	if q, ok := b.LineageGem("Ahn's Citadel"); !ok || !near(q.Exalted, 2.59*fixtureExaltedPerDivine) {
		t.Errorf("Ahn's Citadel = %+v %v", q, ok)
	}
	if q, lvl, ok := b.UncutGem("Skill", 20); !ok || lvl != 20 || !near(q.Exalted, 0.8063*fixtureExaltedPerDivine) {
		t.Errorf("uncut skill 20 = %+v %d %v", q, lvl, ok)
	}
	if q, lvl, ok := b.UncutGem("Skill", 22); !ok || lvl != 20 || !near(q.Exalted, 0.8063*fixtureExaltedPerDivine) {
		t.Errorf("a level above the highest listed takes it: %+v %d %v", q, lvl, ok)
	}
	if _, _, ok := b.UncutGem("Spirit", 3); ok {
		t.Error("priced an uncut gem level the exchange does not list")
	}
	if d, ok := b.Divine(); !ok || !near(d, fixtureExaltedPerDivine) {
		t.Errorf("divine = %v %v", d, ok)
	}
	if league, at := b.Info(); league != "Conquerors of Wraeclast" || at.IsZero() {
		t.Errorf("info = %s %v", league, at)
	}
}

// TestPoE2FeedPrimary: a feed's values are converted by its own primary and core.rates; a feed with no exalted rate
// prices nothing and says so.
func TestPoE2FeedPrimary(t *testing.T) {
	snap := Snapshot{PoE2: &Snapshot2{League: "L", Responses: map[Category2]json.RawMessage{
		UniqueArmours: json.RawMessage(`{"core":{"primary":"divine","rates":{"exalted":50}},"lines":[{"name":"A","baseType":"B","primaryValue":2,"listingCount":20}]}`),
		UniqueWeapons: json.RawMessage(`{"core":{"primary":"chaos","rates":{"divine":0.1}},"lines":[{"name":"W","baseType":"B","primaryValue":2,"listingCount":20}]}`),
	}}}
	raw, _ := json.Marshal(snap)
	b, err := FromSnapshot(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if q, ok := b.PoE2().Unique("A", "B", false); !ok || q.Exalted != 100 {
		t.Errorf("divine-primary feed = %+v %v", q, ok)
	}
	if _, ok := b.PoE2().Unique("W", "B", false); ok {
		t.Error("priced a feed with no exalted rate")
	}
	if w := b.PoE2().Warning(); !strings.Contains(w, "UniqueWeapons: no exalted rate") {
		t.Errorf("warning = %q", w)
	}
}

func TestSnapshotWithoutPoE2(t *testing.T) {
	b, err := FromSnapshot(strings.NewReader(`{"league":"L","fetched_at":"2026-01-01T00:00:00Z","responses":{"Currency":` + fixtures["Currency"] + `}}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.PoE2().Ready(); err == nil || !strings.Contains(err.Error(), "no Path of Exile 2 prices") {
		t.Fatalf("ready = %v", err)
	}
	if _, ok := b.PoE2().Socketable("Greater Iron Rune"); ok {
		t.Fatal("a snapshot without PoE2 prices priced a rune")
	}
	if _, err := FromSnapshot(strings.NewReader(`{"poe2":{"league":"","responses":{}}}`)); err == nil {
		t.Fatal("read an empty poe2 half")
	}
}

// fakeNinja2 serves the PoE2 fixture by the request's type parameter and PoE1's through fakeNinja.
type fakeNinja2 struct {
	poe1     *fakeNinja
	snap     Snapshot
	requests atomic.Int32
	paths    []string
}

func (f *fakeNinja2) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.HasPrefix(r.URL.Path, apiPath2+"/") {
		return f.poe1.RoundTrip(r)
	}
	f.requests.Add(1)
	f.paths = append(f.paths, r.URL.Path+"?"+r.URL.RawQuery)
	body := `[{"id":"Conquerors of Wraeclast","name":"Conquerors of Wraeclast"},{"id":"HC Conquerors of Wraeclast","name":"HC Conquerors of Wraeclast"}]`
	if !strings.HasSuffix(r.URL.Path, "/leagues") {
		c := Category2(r.URL.Query().Get("type"))
		want := "/stash/current/item/overview"
		if c.Exchange() {
			want = "/exchange/current/overview"
		}
		raw, ok := f.snap.PoE2.Responses[c]
		if !ok || r.URL.Path != apiPath2+want || r.URL.Query().Get("league") != "Conquerors of Wraeclast" {
			return &http.Response{StatusCode: http.StatusNotFound, Status: "404 Not Found", Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
		}
		body = string(raw)
	}
	return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
}

// TestPoE2LiveAndSnapshot: the live book reads the first PoE2 league through the price service's /poe2 paths, and a
// snapshot it writes holds both games and never fetches.
func TestPoE2LiveAndSnapshot(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	fake := &fakeNinja2{poe1: &fakeNinja{}, snap: poe2Snapshot(t)}
	client := &http.Client{Transport: fake}
	b, _ := liveBook(t, fake.poe1, &now)
	b.src.(*Live).Client = client
	b.poe2 = newBook2(&Live{Base: DefaultURL, API: apiPath2, Dir: t.TempDir(), TTL: DefaultTTL, Client: client, Now: func() time.Time { return now }})
	if q, ok := b.PoE2().Unique("Birth of Fury", "Stone Greaves", false); !ok || !near(q.Exalted, 13.37) {
		t.Fatalf("live unique = %+v %v", q, ok)
	}
	if fake.paths[0] != apiPath2+"/leagues?" || !strings.Contains(fake.paths[1], "type=UniqueWeapons") {
		t.Fatalf("requests = %v", fake.paths)
	}
	var buf bytes.Buffer
	if err := b.WriteSnapshot(&buf); err != nil {
		t.Fatal(err)
	}
	before := fake.requests.Load() + fake.poe1.requests.Load()
	snap, err := FromSnapshot(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if q, ok := snap.PoE2().Socketable("Greater Desert Rune"); !ok || !near(q.Exalted, 0.04172*fixtureExaltedPerDivine) {
		t.Fatalf("snapshot rune = %+v %v", q, ok)
	}
	if p, _, ok := snap.Gem("Test Bolt", 20, 20, false); !ok || p != 12 {
		t.Fatalf("snapshot PoE1 gem = %v %v", p, ok)
	}
	if fake.requests.Load()+fake.poe1.requests.Load() != before {
		t.Fatal("a snapshot book fetched")
	}
	if len(fake.paths) != 1+len(Categories2) {
		t.Fatalf("each PoE2 overview should be fetched once, then cached: %v", fake.paths)
	}
}
