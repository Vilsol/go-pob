package calculator

import (
	"math"
	"os"
	"slices"
	"strconv"
	"testing"
)

// brandKeys are the outputs a brand's Full DPS entry carries: its duration, the brands attached and the limit
// (CalcOffence.lua:1463-1464) and its activations per brand (:2503), besides its cast and activation rates.
var brandKeys = []string{"Duration", "AttachedBrandCount", "ActiveBrandLimit", "BrandTicks"}

func brandEntry(t *testing.T, env *Environment, name string) string {
	t.Helper()
	for i, e := range env.Player.SkillDPS {
		if e.Name == name {
			return "FullDPS" + strconv.Itoa(i)
		}
	}
	t.Fatalf("REFUSING: no Full DPS entry %q", name)
	return ""
}

// TestPerHitFullDPSBrand: a brand's entry is of kind brand and carries the brand's own outputs; a brand with a
// duration activates floor(Duration * HitSpeed) times (CalcOffence.lua:2503), one attached without end
// (brand_atttached_duration_is_infinite, SkillStatMap.lua:2169-2171) reports neither.
func TestPerHitFullDPSBrand(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		build, entry string
		limited      bool
	}{
		{"1144-hierophant-armageddon-brand.xml", "Armageddon Brand", true},
		{"0280-elementalist-fireball.xml", "Penance Brand", false},
	} {
		env := GetMiscCalculator(parseCorpusBuild(t, c.build)).Calc(&CalcOverride{PerHitOutputs: true})
		prefix := brandEntry(t, env, c.entry)
		out := env.Player.Output

		if kind := env.Player.OutputStrings[prefix+"Kind"]; kind != "brand" {
			t.Errorf("%s: %s %s is kind %q, want brand", c.build, prefix, c.entry, kind)
		}
		for _, k := range []string{"AttachedBrandCount", "ActiveBrandLimit", "Speed", "HitSpeed"} {
			if out[prefix+k] <= 0 {
				t.Errorf("%s: %s%s = %v, want the brand's own nonzero figure", c.build, prefix, k, out[prefix+k])
			}
		}
		ticks, ok := out[prefix+"BrandTicks"]
		switch {
		case ok != c.limited:
			t.Errorf("%s: %sBrandTicks reported %v, want %v", c.build, prefix, ok, c.limited)
		case c.limited && ticks != math.Floor(out[prefix+"Duration"]*out[prefix+"HitSpeed"]):
			t.Errorf("%s: %sBrandTicks %v, floor(Duration * HitSpeed) = %v", c.build, prefix, ticks, math.Floor(out[prefix+"Duration"]*out[prefix+"HitSpeed"]))
		}
	}
}

// TestPerHitFullDPSBrandIsPoBs: on builds whose main skill is the brand in their Full DPS list, the entry's brand
// outputs are PoB's own for that skill.
func TestPerHitFullDPSBrandIsPoBs(t *testing.T) {
	if os.Getenv("CORPUS") != "true" {
		t.Skip("set CORPUS=true")
	}
	requireGameData(t, "3.30")

	oracle, err := oracleForLoadedData()
	if err != nil {
		t.Fatalf("REFUSING: cannot load the oracle blob: %v", err)
	}

	for _, c := range []struct {
		build, entry string
		keys, absent []string
	}{
		{"1144-hierophant-armageddon-brand.xml", "Armageddon Brand", brandKeys, nil},
		{"0078-elementalist-penance-brand.xml", "Penance Brand", brandKeys[1:3], []string{"Duration", "BrandTicks"}},
	} {
		rec, ok := oracle[c.build]
		if !ok {
			t.Fatalf("REFUSING: %s has no record in the oracle blob", c.build)
		}

		env := GetMiscCalculator(parseCorpusBuild(t, c.build)).Calc(&CalcOverride{PerHitOutputs: true})
		prefix := brandEntry(t, env, c.entry)
		for _, k := range slices.Concat(c.keys, []string{"Speed", "HitSpeed"}) {
			want, ok := rec.Output[k]
			if !ok || want == 0 {
				t.Fatalf("REFUSING: PoB reports no nonzero %s for %s", k, c.build)
			}
			if got := env.Player.Output[prefix+k]; math.Abs(got-want) > math.Abs(want)*oracleDumpTolerance {
				t.Errorf("%s: %s%s = %v, PoB reports %v", c.build, prefix, k, got, want)
			}
		}
		for _, k := range c.absent {
			if _, ok := rec.Output[k]; ok {
				t.Fatalf("REFUSING: PoB reports %s for %s", k, c.build)
			}
			if v, ok := env.Player.Output[prefix+k]; ok {
				t.Errorf("%s: %s%s = %v, PoB reports none", c.build, prefix, k, v)
			}
		}
	}
}
