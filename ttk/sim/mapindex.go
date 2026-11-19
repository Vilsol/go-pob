package sim

import (
	"fmt"
	"math"

	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/ttk/result"
)

// StandardMap is the map index's default map, editable line by line: its packs, rares and boss name saved
// encounters, and travel is the walking a map takes at base movement speed. The counts and the travel are a
// convention, not a measurement of any map.
func StandardMap(pack, rare, boss string) []result.MapLineSetup {
	return []result.MapLineSetup{
		{Kind: result.MapPack, Encounter: pack, Count: 40},
		{Kind: result.MapRare, Encounter: rare, Count: 4},
		{Kind: result.MapTravel, Count: 1, BaseTravelSeconds: 90},
		{Kind: result.MapBoss, Encounter: boss, Count: 1},
	}
}

// MovementSpeed is the build's movement speed modifier as the calc reports it: 1 is base speed.
func MovementSpeed(b *pob.PathOfBuilding) float64 {
	return calculator.GetMiscCalculator(b).Base().Player.Output["EffectiveMovementSpeedMod"]
}

// MapIndex sums a map: each line's encounter run once, averaged, times its count, and travel at the build's
// movement speed (speed is the calc's modifier, 1 at base). A pack counts until it is lethal, which is when a
// clear moves on; a rare or a boss until it is dead. It is an index to compare builds by, not a prediction.
func MapIndex(name string, lines []result.MapLineSetup, encounters map[string]Encounter, speed float64) (*result.Result, error) {
	if speed <= 0 {
		return nil, fmt.Errorf("map index: movement speed %v", speed)
	}

	r := &result.Result{
		Schema:    result.Schema,
		Encounter: result.EncounterSummary{Name: name, Kind: result.KindMap},
		Status:    result.Status{Outcome: result.OutcomeKilled, Phases: []result.Phase{result.PhaseAveraged}},
		Spread:    result.SpreadFigure,
		Map:       &result.MapIndex{Label: name + " (index, not a prediction)"},
	}

	each := map[string]float64{}

	for _, l := range lines {
		line := result.MapLine{Kind: l.Kind, Encounter: l.Encounter, Count: l.Count, Label: l.Encounter}

		if l.Kind == result.MapTravel {
			line.Label = fmt.Sprintf("Travel at %.0f%% movement speed", speed*100)
			line.Encounter = ""
			line.TravelSeconds = l.BaseTravelSeconds / speed
		} else {
			e, ok := encounters[l.Encounter]
			if !ok {
				return nil, fmt.Errorf("map index: no encounter %q", l.Encounter)
			}

			if e.Name != "" {
				line.Label = e.Name
			}

			if _, seen := each[l.Encounter]; !seen {
				t, killed, capSeconds, err := encounterSeconds(e)
				if err != nil {
					return nil, fmt.Errorf("map index: %s: %w", l.Encounter, err)
				}

				if !killed {
					r.Status.Outcome = result.OutcomeNotKilled
					r.Status.Reason = fmt.Sprintf("%s is not killed within %g s; the index counts the cap", l.Encounter, capSeconds)
					r.Status.CapSeconds = math.Max(r.Status.CapSeconds, capSeconds)
				}

				each[l.Encounter] = t
			}

			line.EachSeconds = each[l.Encounter]
			line.TravelSeconds = l.BaseTravelSeconds / speed
		}

		line.TotalSeconds = float64(line.Count)*line.EachSeconds + line.TravelSeconds
		r.Map.Lines = append(r.Map.Lines, line)
		r.Map.TotalSeconds += line.TotalSeconds
	}

	return r, nil
}

// encounterSeconds is an encounter's averaged time for the map index: a pack's to lethal, anything else's to dead,
// the cap when not killed.
func encounterSeconds(e Encounter) (float64, bool, float64, error) {
	if e.Pack != nil {
		pt, err := runPack(e.Pack, Expected, 0, false)
		if err != nil {
			return 0, false, 0, err
		}

		capSeconds := e.Pack.Kinds[0].Request.Scenario.CapSeconds
		if !pt.Merged.Killed {
			return pt.Merged.EndSeconds, false, capSeconds, nil
		}

		return pt.Merged.LethalSeconds, true, capSeconds, nil
	}

	tr, err := Run(&e.Request.Scenario, e.Request.Lookup, Expected, 0)
	if err != nil {
		return 0, false, 0, err
	}

	return tr.EndSeconds, tr.Killed, e.Request.Scenario.CapSeconds, nil
}
