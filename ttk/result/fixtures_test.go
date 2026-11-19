package result

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// TTK_FIXTURES_RECORD=1 rewrites the toy-made testdata from the toy generator.
const recordEnv = "TTK_FIXTURES_RECORD"

const rankingFixture = "ranking"

func fixturePath(name string) string { return filepath.Join("testdata", name+".json") }

func encode(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return nil, fmt.Errorf("encode: %w", err)
	}

	return append(b, '\n'), nil
}

func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("decode: %w", err)
	}

	return nil
}

// The fixtures in testdata are frozen: the page's tests pin their exact contents, so they are validated and
// round-tripped here but never re-recorded from the engine. engineMade ones were engine results when frozen; the
// engine's current results live in testdata/engine, recorded and checked by the engine's own test.
var engineMade = map[string]bool{"two-hit": true, "four-minute": true, "ranged": true, "not-killed": true}

func generated() map[string]any {
	out := map[string]any{}
	for name, r := range toyResults() {
		if !engineMade[name] {
			out[name] = r
		}
	}

	out[rankingFixture] = toyRanking()

	return out
}

func validateAny(v any) error {
	switch t := v.(type) {
	case *Result:
		return Validate(t)
	case *Ranking:
		return ValidateRanking(t)
	default:
		return fmt.Errorf("unknown fixture type %T", v)
	}
}

func TestFixturesMatchGenerator(t *testing.T) {
	gen := generated()

	names := make([]string, 0, len(gen))
	for name := range gen {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		v := gen[name]
		if err := validateAny(v); err != nil {
			t.Fatalf("%s: generated fixture fails the validator:\n%v", name, err)
		}

		if os.Getenv(recordEnv) == "1" {
			b, err := encode(v)
			if err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(fixturePath(name), b, 0o600); err != nil {
				t.Fatal(err)
			}

			continue
		}

		data, err := os.ReadFile(fixturePath(name))
		if err != nil {
			t.Fatalf("%s: %v (record with %s=1)", name, err, recordEnv)
		}

		disk := reflect.New(reflect.TypeOf(v).Elem())
		if err := decodeStrict(data, disk.Interface()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if diff := sameWithin(name, reflect.ValueOf(v).Elem(), disk.Elem()); diff != "" {
			t.Fatalf("fixture on disk differs from the generator (record with %s=1): %s", recordEnv, diff)
		}
	}
}

func loadFixtures(t *testing.T) map[string]any {
	t.Helper()

	files, err := filepath.Glob(filepath.Join("testdata", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures found: %v", err)
	}

	out := map[string]any{}

	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}

		name := strings.TrimSuffix(filepath.Base(f), ".json")

		var v any = &Result{}
		if name == rankingFixture {
			v = &Ranking{}
		}

		if err := decodeStrict(data, v); err != nil {
			t.Fatalf("%s: %v", f, err)
		}

		out[name] = v
	}

	return out
}

func TestFixturesOnDiskValidate(t *testing.T) {
	fixtures := loadFixtures(t)

	want := []string{"boss", "two-hit", "four-minute", "ranged", "pack", "not-killed", "map", rankingFixture}
	for _, name := range want {
		if fixtures[name] == nil {
			t.Fatalf("fixture %s missing", name)
		}
	}

	if len(fixtures) != len(want) {
		t.Fatalf("%d fixtures on disk, want %d", len(fixtures), len(want))
	}

	for name, v := range fixtures {
		if err := validateAny(v); err != nil {
			t.Errorf("%s:\n%v", name, err)
		}
	}
}

func TestFixturesRoundTrip(t *testing.T) {
	for name, v := range loadFixtures(t) {
		b, err := encode(v)
		if err != nil {
			t.Fatal(err)
		}

		again := reflect.New(reflect.TypeOf(v).Elem())
		if err := decodeStrict(b, again.Interface()); err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(v, again.Interface()) {
			t.Errorf("%s does not survive a round trip", name)
		}
	}
}

// TestFixtureForms checks each fixture carries the form the page renders it in.
func TestFixtureForms(t *testing.T) {
	f := loadFixtures(t)
	res := func(name string) *Result { return f[name].(*Result) }

	kinds := map[HitKind]int{}

	for _, name := range []string{"boss", "two-hit", "four-minute", "ranged", "pack", "not-killed"} {
		r := res(name)
		if r.Averaged == nil || r.Averaged.Kind != FightAveraged {
			t.Errorf("%s: no averaged fight", name)
		}

		if r.Median == nil || r.Median.Kind != FightSampled || r.Median.Pick != PickMedian || r.Median.Seed != r.Sampled.MedianSeed {
			t.Errorf("%s: no median sampled fight", name)

			continue
		}

		for _, sk := range r.Median.Overview.Skills {
			for c := range sk.Hits {
				kinds[HitNormal] += sk.Hits[c]
				kinds[HitCrit] += sk.Crits[c]
				kinds[HitMiss] += sk.Misses[c]
			}
		}
	}

	for _, k := range []HitKind{HitNormal, HitCrit, HitMiss} {
		if kinds[k] == 0 {
			t.Errorf("no median fight has a %s mark", k)
		}
	}

	checks := []struct {
		name string
		ok   bool
	}{
		{"boss has a phase and an immune window", hasAnnotation(res("boss"), AnnotationPhase) && hasAnnotation(res("boss"), AnnotationImmune)},
		{"boss is lethal before dead", res("boss").Averaged.LethalSeconds < res("boss").Averaged.DeadSeconds},
		{"boss has a split state", len(res("boss").Averaged.Dead.Splits) > 0},
		{"two-hit uses the exact table", res("two-hit").Hits.Exact && res("two-hit").Spread == SpreadHits && res("two-hit").Averaged.Actions == 2},
		{"four-minute lasts four minutes", res("four-minute").Averaged.DeadSeconds > 200 && res("four-minute").Averaged.DeadSeconds < 280},
		{"four-minute spreads as a figure", res("four-minute").Spread == SpreadFigure},
		{"ranged has two inputs", res("ranged").Ranged != nil && len(res("ranged").Ranged.Inputs) == 2},
		{"pack reports kills per second", res("pack").Pack != nil && res("pack").Pack.KillsPerSecond > 0},
		{"not-killed is not killed", res("not-killed").Status.Outcome == OutcomeNotKilled && !res("not-killed").Averaged.Killed},
		{"map is a map", res("map").Map != nil && res("map").Averaged == nil},
		{"ranking has a preview", len(f[rankingFixture].(*Ranking).Previews) == 1},
	}

	for _, c := range checks {
		if !c.ok {
			t.Errorf("%s: false", c.name)
		}
	}
}

func hasAnnotation(r *Result, kind AnnotationKind) bool {
	for _, a := range r.Averaged.Annotations {
		if a.Kind == kind {
			return true
		}
	}

	return false
}

func sameWithin(path string, a, b reflect.Value) string {
	switch a.Kind() {
	case reflect.Float64:
		if !near(a.Float(), b.Float()) {
			return fmt.Sprintf("%s: %v != %v", path, a.Float(), b.Float())
		}
	case reflect.Pointer:
		if a.IsNil() != b.IsNil() {
			return path + ": nil on one side"
		}

		if !a.IsNil() {
			return sameWithin(path, a.Elem(), b.Elem())
		}
	case reflect.Struct:
		for i := range a.NumField() {
			if d := sameWithin(path+"."+a.Type().Field(i).Name, a.Field(i), b.Field(i)); d != "" {
				return d
			}
		}
	case reflect.Slice:
		if a.Len() != b.Len() || a.IsNil() != b.IsNil() {
			return fmt.Sprintf("%s: length %d != %d", path, a.Len(), b.Len())
		}

		for i := range a.Len() {
			if d := sameWithin(fmt.Sprintf("%s[%d]", path, i), a.Index(i), b.Index(i)); d != "" {
				return d
			}
		}
	default:
		if !reflect.DeepEqual(a.Interface(), b.Interface()) {
			return fmt.Sprintf("%s: %v != %v", path, a.Interface(), b.Interface())
		}
	}

	return ""
}
