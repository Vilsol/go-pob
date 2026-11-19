package sim

import (
	"math"

	"github.com/Vilsol/go-pob/ttk/enemy/bosssheet"
)

// Phase is one stretch of a boss fight: the share of the pool it takes, then how long the boss cannot be damaged.
type Phase struct {
	Name          string
	PoolFraction  float64
	ImmuneSeconds float64
	// Source names where the numbers come from.
	Source string
}

// PhasesFromSheet reads a boss sheet entry's phases.
func PhasesFromSheet(b bosssheet.Boss) []Phase {
	out := make([]Phase, 0, len(b.Phases))
	for _, p := range b.Phases {
		out = append(out, Phase{Name: p.Name, PoolFraction: p.LifeFraction.Value, ImmuneSeconds: p.ImmuneSeconds.Value, Source: p.LifeFraction.Source})
	}

	return out
}

// PhaseSpan is one phase as a fight ran it: from its start to the moment its share was taken, then immune.
type PhaseSpan struct {
	Name                     string
	StartSeconds, EndSeconds float64
	// ImmuneEndSeconds equals EndSeconds when the phase leaves no immune window.
	ImmuneEndSeconds float64
}

// floor is the pool the current phase cannot take the boss below; 0 in the last phase.
func (e *engine) floor() float64 {
	taken := 0.0

	for i := 0; i <= e.phase && i < len(e.sc.Phases)-1; i++ {
		taken += e.sc.Phases[i].PoolFraction
	}

	if e.phase >= len(e.sc.Phases)-1 {
		return 0
	}

	return math.Max(0, e.sc.PoolDamage*(1-taken))
}

func (e *engine) immune() bool { return e.t < e.immuneUntil-eps }

// endPhase starts the next phase: the current one's immune window opens, and its ailments end with it.
func (e *engine) endPhase() {
	p := e.sc.Phases[e.phase]
	sp := &e.tr.Phases[len(e.tr.Phases)-1]
	sp.EndSeconds = e.t
	e.immuneUntil = e.t + p.ImmuneSeconds
	sp.ImmuneEndSeconds = e.immuneUntil

	dropped := e.pending()
	for k := range e.ail {
		e.ail[k].live, e.ail[k].rate, e.ail[k].pending = nil, 0, 0
	}

	if dropped > 0 && !e.light {
		e.tr.drops = append(e.tr.drops, dropRec{t: e.t, amount: dropped})
		e.tr.PhaseReset += dropped
	}

	e.phase++
	next := e.sc.Phases[e.phase]
	e.tr.Phases = append(e.tr.Phases, PhaseSpan{Name: next.Name, StartSeconds: e.immuneUntil})
}

// dropRec is committed ailment damage a phase ended before it was dealt.
type dropRec struct {
	t, amount float64
	mix       []share
}
