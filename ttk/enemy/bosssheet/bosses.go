package bosssheet

// Hand-written. Sources are the 3.30 client's monster scripts, which go-pob-data does not publish,
// read once with go-pob-data's extractor and not re-read since; their numbers (life thresholds,
// durations) were not read.

const (
	srcUberElderScript = "client script Metadata/Monsters/AtlasBosses/TheElder/TheElderUber.ot, 3.30"
	srcExarchScript    = "client script Metadata/Monsters/AtlasInvaders/CleansingMonsters/CleansingBoss.ot, 3.30"
)

var uberElder = Boss{
	Facts: []Fact{
		{Text: "The Elder's script sets set_cannot_die = 1", Source: srcUberElderScript},
		{Text: "Immunity buffs uber_elder_immune_buff and uber_shaper_immune_buff, switched by a minion_phase state machine", Source: srcUberElderScript},
	},
	Missing: "phase life thresholds and immune durations: no source read",
}

var exarch = Boss{
	Facts: []Fact{
		{Text: "Phases are driven by a StateMachine on life_percent_param", Source: srcExarchScript},
	},
	Missing: "the life_percent_param thresholds and any immune durations: no source read",
}

func with(b Boss, stock string) Boss {
	b.Stock = stock
	return b
}

// Bosses is every entry.
var Bosses = []Boss{
	with(uberElder, "uber-elder"),
	with(uberElder, "uber-elder-uber"),
	with(exarch, "exarch"),
	with(exarch, "exarch-uber"),
}
