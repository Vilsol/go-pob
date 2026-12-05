package sim

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"sync"

	"github.com/Vilsol/go-pob/builds"
	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/utils"
)

// Lookup maps a state to the calc's outputs for it. Only states the timeline visits are calculated.
type Lookup interface {
	Outputs(s State) (*Outputs, error)
	// Calcs counts calcs this lookup paid for, not cache hits.
	Calcs() int
}

// Enemy is what a calc is told about the enemy; the pool itself is the timeline's.
type Enemy struct {
	Name string
	// Level 0 keeps Config's enemy level.
	Level              int
	LifeDamage         float64
	EnergyShieldDamage float64
	// A nil defence keeps Config's value.
	FireResist, ColdResist, LightningResist, ChaosResist *float64
	Armour, Evasion                                      *float64
	DamageTakenMorePercent                               float64
	// Mods are further enemy mods (monster mods); ModsKey names them in the cache key.
	Mods    []mod.Mod
	ModsKey string
}

// Key is the enemy's part of the state cache key.
func (e Enemy) Key() string {
	f := func(p *float64) string {
		if p == nil {
			return "-"
		}

		return strconv.FormatFloat(*p, 'g', -1, 64)
	}

	return fmt.Sprintf("%s|%d|%g|%g|%s|%s|%s|%s|%s|%s|%g|%s", e.Name, e.Level, e.LifeDamage, e.EnergyShieldDamage,
		f(e.FireResist), f(e.ColdResist), f(e.LightningResist), f(e.ChaosResist), f(e.Armour), f(e.Evasion), e.DamageTakenMorePercent, e.ModsKey)
}

func (e Enemy) override() calculator.CalcOverride {
	o := calculator.CalcOverride{PerHitOutputs: true, EnemyLife: e.LifeDamage}

	num := func(name string, p *float64) {
		if p != nil {
			o.ConfigInputs = append(o.ConfigInputs, pob.Input{Name: name, Number: utils.Ptr(*p)})
		}
	}

	if e.Level > 0 {
		num("enemyLevel", utils.Ptr(float64(e.Level)))
	}

	num("enemyFireResist", e.FireResist)
	num("enemyColdResist", e.ColdResist)
	num("enemyLightningResist", e.LightningResist)
	num("enemyChaosResist", e.ChaosResist)
	num("enemyArmour", e.Armour)
	num("enemyEvasion", e.Evasion)

	if e.DamageTakenMorePercent != 0 {
		o.EnemyMods = []mod.Mod{mod.NewFloat("DamageTaken", mod.TypeMore, e.DamageTakenMorePercent).Source("Encounter")}
	}

	o.EnemyMods = append(o.EnemyMods, e.Mods...)

	return o
}

// Cache keeps calc outputs across runs, keyed by build fingerprint, enemy and state, so warm and cold
// variants, holds and re-runs of one enemy pay for each state once.
type Cache struct {
	mu      sync.Mutex
	entries map[string]*Outputs
	calcs   int
}

func NewCache() *Cache { return &Cache{entries: map[string]*Outputs{}} }

// Calcs counts calcs paid for through this cache.
func (c *Cache) Calcs() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.calcs
}

// BuildFingerprint keys a build's saved state.
func BuildFingerprint(b *pob.PathOfBuilding) (string, error) {
	data, err := builds.SerializeBuild(b)
	if err != nil {
		return "", fmt.Errorf("serialise build: %w", err)
	}

	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:8]), nil
}

// CalcLookup is a Lookup over the calc, against one enemy, with toggles mapped to item slots.
type CalcLookup struct {
	misc  *calculator.MiscCalculator
	build string
	enemy Enemy
	slots []string
	// bands: the state's life band replaces Config's enemy life conditions.
	bands bool
	// steady ailments stay at the calc's rate instead of running as instances.
	steady [ailmentKinds]bool
	// stacks are asserted through their Config inputs, a count of 0 as zero rather than unset.
	stacks []StackRamp
	// timed add their enemy mods while on, their inactive ones while off.
	timed []Timed
	// recent replace Config's recently conditions; folded assert their effects fully on or off.
	recent []Recent
	folded []Folded
	// whatIf is made in every state's calc; whatIfKey names it in the cache key.
	whatIf    *calculator.CalcOverride
	whatIfKey string
	cache     *Cache
	calcs     int
}

var ErrShowAverage = errors.New("the main skill reports damage per use, not a rate")

// NewCalcLookup reads states of misc's build against enemy. slots[i] is toggle i's item slot.
func NewCalcLookup(misc *calculator.MiscCalculator, buildKey string, enemy Enemy, slots []string, cache *Cache) *CalcLookup {
	if cache == nil {
		cache = NewCache()
	}

	return &CalcLookup{misc: misc, build: buildKey, enemy: enemy, slots: slots, cache: cache}
}

func (l *CalcLookup) Calcs() int { return l.calcs }

// KeepSteady leaves ailment k at the calc's steady rate in every state.
func (l *CalcLookup) KeepSteady(k AilmentKind) *CalcLookup {
	l.steady[k] = true

	return l
}

func timedKey(ts []Timed) string {
	k := ""
	for _, t := range ts {
		k += "/" + t.ID + ":" + t.Key
	}

	return k
}

// OwnTimed makes each state's timed enemy states add their enemy mods.
func (l *CalcLookup) OwnTimed(ts []Timed) *CalcLookup {
	l.timed = ts

	return l
}

// OwnRecent makes each state's recently conditions replace Config's.
func (l *CalcLookup) OwnRecent(rs []Recent) *CalcLookup {
	l.recent = rs

	return l
}

// OwnFolded makes each state's folded effects on or off, or Config's average.
func (l *CalcLookup) OwnFolded(fs []Folded) *CalcLookup {
	l.folded = fs

	return l
}

// OwnStacks makes each state's stack counts replace Config's.
func (l *CalcLookup) OwnStacks(stacks []StackRamp) *CalcLookup {
	l.stacks = stacks

	return l
}

// OwnLifeBands makes each state's life band replace Config's enemy life conditions.
func (l *CalcLookup) OwnLifeBands() *CalcLookup {
	l.bands = true

	return l
}

func (l *CalcLookup) key(s State) string {
	return l.build + "#" + l.enemy.Key() + "#" + s.key() + "/" + strconv.Itoa(len(l.slots)) + "/" + strconv.FormatBool(l.bands) + fmt.Sprint(l.steady) + "/" + strconv.Itoa(len(l.stacks)) + timedKey(l.timed) + "/" + strconv.Itoa(len(l.recent)) + "/" + strconv.Itoa(len(l.folded)) + "/" + l.whatIfKey
}

func (l *CalcLookup) Outputs(s State) (*Outputs, error) {
	k := l.key(s)

	l.cache.mu.Lock()
	o, ok := l.cache.entries[k]
	l.cache.mu.Unlock()

	if !ok {
		o = l.calc(k, s)
	}

	if o == nil {
		return nil, fmt.Errorf("state %s: %w", s.key(), ErrNoDamage)
	}

	if o.ShowAverage {
		return o, fmt.Errorf("%s: %w", o.Skill, ErrShowAverage)
	}

	return o, nil
}

func (l *CalcLookup) calc(k string, s State) *Outputs {
	ov := l.override(s)

	out := Extract(l.misc.Calc(&ov))
	out.keepSteady(l.steady)
	l.calcs++

	l.cache.mu.Lock()
	l.cache.entries[k] = &out
	l.cache.calcs++
	l.cache.mu.Unlock()

	return &out
}

// override is the calc override of state s.
func (l *CalcLookup) override(s State) calculator.CalcOverride {
	ov := l.enemy.override()
	if w := l.whatIf; w != nil {
		ov.Conditions, ov.AddNodes, ov.RemoveNodes = w.Conditions, w.AddNodes, w.RemoveNodes
		ov.RepSlotName, ov.RepItem, ov.SocketNodeID, ov.SocketItem = w.RepSlotName, w.RepItem, w.SocketNodeID, w.SocketItem
		ov.AddMods, ov.GemStages, ov.Uptimes, ov.GemSkillParts = w.AddMods, w.GemStages, w.Uptimes, w.GemSkillParts
		ov.ConfigInputs = append(append([]pob.Input(nil), w.ConfigInputs...), ov.ConfigInputs...)
		ov.EnemyMods = append(append([]mod.Mod(nil), ov.EnemyMods...), w.EnemyMods...)
	}

	if len(l.slots) > 0 {
		ov.SlotActive = make(map[string]bool, len(l.slots))
		for i, slot := range l.slots {
			ov.SlotActive[slot] = s.On(i)
		}
	}

	if l.bands {
		ov.ConfigInputs = append(ov.ConfigInputs,
			pob.Input{Name: "conditionEnemyFullLife", Boolean: utils.Ptr(s.Band() == BandFull)},
			pob.Input{Name: "conditionEnemyLowLife", Boolean: utils.Ptr(s.Band() == BandLow)})
	}

	for i, r := range l.stacks {
		if r.Assert != nil {
			r.Assert(s.Stack(i), &ov)

			continue
		}

		if s.Stack(i) == 0 {
			ov.ZeroCounts = append(ov.ZeroCounts, r.Option)

			continue
		}

		ov.ConfigInputs = append(ov.ConfigInputs, pob.Input{Name: r.Option, Number: utils.Ptr(float64(s.Stack(i)))})
	}

	for k, r := range l.recent {
		ov.ConfigInputs = append(ov.ConfigInputs, pob.Input{Name: r.Option, Boolean: utils.Ptr(s.Recent(k))})
	}

	for k, f := range l.folded {
		if v := s.Folded(k); v != FoldedAveraged {
			if ov.Uptimes == nil {
				ov.Uptimes = map[string]float64{}
			} else {
				ov.Uptimes = maps.Clone(ov.Uptimes)
			}

			ov.Uptimes[f.Key] = 100 * float64(v)
		}
	}

	for k, tm := range l.timed {
		if s.Timed(k) {
			ov.EnemyMods = append(ov.EnemyMods, tm.Mods...)
		} else {
			ov.EnemyMods = append(ov.EnemyMods, tm.InactiveMods...)
		}
	}

	return ov
}

// Sidebar is the calc with nothing overridden: Config's enemy, every Config state.
func (l *CalcLookup) Sidebar() Outputs {
	return Extract(l.misc.Base())
}

// StaticLookup serves fixed outputs per state, for generated scenarios. A state missing from States
// takes Default.
type StaticLookup struct {
	States  map[State]*Outputs
	Default *Outputs
	seen    map[State]bool
}

func (l *StaticLookup) Outputs(s State) (*Outputs, error) {
	if l.seen == nil {
		l.seen = map[State]bool{}
	}

	l.seen[s] = true

	if o, ok := l.States[s]; ok {
		return o, nil
	}

	if l.Default == nil {
		return nil, fmt.Errorf("no outputs for state %b", s)
	}

	return l.Default, nil
}

func (l *StaticLookup) Calcs() int { return len(l.seen) }
