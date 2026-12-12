package calculator2

import "github.com/Vilsol/go-pob/data/poe2"

// The local PoE2 corpus and oracle links under testdata/, named after the game data version they were dumped against.
const (
	poe2CorpusName = "corpus-poe2-" + poe2.DataVersion
	poe2OracleName = "oracle-poe2-" + poe2.DataVersion
	poe2OracleFile = "output-poe2-" + poe2.DataVersion
	poe2FullDPS    = "full-dps-poe2-" + poe2.DataVersion
	poe2Label      = "PoE2 " + poe2.DataVersion
)
