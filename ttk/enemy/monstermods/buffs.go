package monstermods

// BuffDefinitions stands in for the BuffDefinitions table (buff id to its stat ids), which
// go-pob-data does not publish yet. A nil source cannot answer.
type BuffDefinitions interface {
	Stats(buffID string) (stats []string, ok bool)
}

// WaitsBuffDefinitions names the table a buff's stat names wait for.
const WaitsBuffDefinitions = "BuffDefinitions"
