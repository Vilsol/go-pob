package result

import (
	"reflect"
	"strings"
	"testing"
)

// Every type that crosses to the page must stay plain data that crystalline
// passes through its JSON path unchanged, with the unit in every number's name.
var unitSuffixes = []string{"Seconds", "Fraction", "Damage", "DPS", "PerSecond", "Ratio", "Value", "Hits"}

func TestShapeCrossesTheBoundary(t *testing.T) {
	roots := []any{
		Result{}, Window{}, Summary{}, Ranking{},
		RunRequest{}, Progress{}, CancelRequest{}, TraceQuery{}, SeedRequest{}, HoldRequest{}, RankRequest{}, PreviewRequest{},
	}

	seen := map[reflect.Type]bool{}

	var walk func(path string, typ reflect.Type)
	walk = func(path string, typ reflect.Type) {
		switch typ.Kind() {
		case reflect.Struct:
			if seen[typ] {
				return
			}

			seen[typ] = true

			if typ.NumMethod() > 0 || reflect.PointerTo(typ).NumMethod() > 0 {
				t.Errorf("%s: %s has methods; plain data drops them", path, typ)
			}

			for i := range typ.NumField() {
				f := typ.Field(i)
				if !f.IsExported() {
					t.Errorf("%s.%s: unexported fields do not cross", path, f.Name)
				}

				if f.Tag != "" {
					t.Errorf("%s.%s: tag %q; crystalline keys by Go name, so fixtures and live results would differ", path, f.Name, f.Tag)
				}

				elem := f.Type
				for elem.Kind() == reflect.Slice || elem.Kind() == reflect.Pointer {
					elem = elem.Elem()
				}

				if elem.Kind() == reflect.Float64 && !hasUnit(f.Name) {
					t.Errorf("%s.%s: number without a unit suffix %v", path, f.Name, unitSuffixes)
				}

				walk(path+"."+f.Name, f.Type)
			}
		case reflect.Slice, reflect.Pointer:
			walk(path, typ.Elem())
		case reflect.Bool, reflect.String, reflect.Int, reflect.Uint32, reflect.Float64:
		default:
			t.Errorf("%s: kind %s is not plain data (no maps, interfaces, funcs, channels or wide integers)", path, typ.Kind())
		}
	}

	for _, r := range roots {
		walk(reflect.TypeOf(r).Name(), reflect.TypeOf(r))
	}
}

func hasUnit(name string) bool {
	for _, s := range unitSuffixes {
		if strings.HasSuffix(name, s) {
			return true
		}
	}

	return false
}

func TestSummarizeReadsTheAveragedFight(t *testing.T) {
	f := loadFixtures(t)

	boss := f["boss"].(*Result)
	s := Summarize(boss)

	if s.DeadSeconds != boss.Averaged.DeadSeconds || s.FlatSeconds != boss.Averaged.Dead.Rows[0].Seconds || len(s.Causes) != len(boss.Averaged.Dead.Rows) {
		t.Errorf("boss summary: %+v", s)
	}

	r := Summarize(f["ranged"].(*Result))
	if r.RangedInputs != 2 || r.RangeLowSeconds >= r.RangeHighSeconds {
		t.Errorf("ranged summary: %d inputs, %v to %v", r.RangedInputs, r.RangeLowSeconds, r.RangeHighSeconds)
	}

	if m := Summarize(f["map"].(*Result)); m.DeadSeconds != f["map"].(*Result).Map.TotalSeconds {
		t.Errorf("map summary: %v", m.DeadSeconds)
	}

	if two := Summarize(f["two-hit"].(*Result)); !two.Exact || len(two.Outcomes) == 0 {
		t.Errorf("two-hit summary has no hit outcomes")
	}
}
