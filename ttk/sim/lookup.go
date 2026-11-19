package sim

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"sync"

	"github.com/Vilsol/go-pob/builds"
	"github.com/Vilsol/go-pob/calculator"
	"github.com/Vilsol/go-pob/mod"
	"github.com/Vilsol/go-pob/pob"
	"github.com/Vilsol/go-pob/utils"
)

// State is the set of owned toggles that are on: bit i is Toggles[i].
type State uint32

// On reports whether toggle i is on.
func (s State) On(i int) bool { return s&(1<<i) != 0 }

// With returns s with toggle i set to on.
func (s State) With(i int, on bool) State {
	if on {
		return s | 1<<i
	}

	return s &^ (1 << i)
}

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
}

// Key is the enemy's part of the state cache key.
func (e Enemy) Key() string {
	f := func(p *float64) string {
		if p == nil {
			return "-"
		}

		return strconv.FormatFloat(*p, 'g', -1, 64)
	}

	return fmt.Sprintf("%s|%d|%g|%g|%s|%s|%s|%s|%s|%s|%g", e.Name, e.Level, e.LifeDamage, e.EnergyShieldDamage,
		f(e.FireResist), f(e.ColdResist), f(e.LightningResist), f(e.ChaosResist), f(e.Armour), f(e.Evasion), e.DamageTakenMorePercent)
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
	cache *Cache
	calcs int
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

func (l *CalcLookup) key(s State) string {
	return l.build + "#" + l.enemy.Key() + "#" + strconv.FormatUint(uint64(s), 2) + "/" + strconv.Itoa(len(l.slots))
}

func (l *CalcLookup) Outputs(s State) (*Outputs, error) {
	k := l.key(s)

	l.cache.mu.Lock()
	o, ok := l.cache.entries[k]
	l.cache.mu.Unlock()

	if !ok {
		o = l.calc(k, s)
	}

	if o.ShowAverage {
		return o, fmt.Errorf("%s: %w", o.Skill, ErrShowAverage)
	}

	return o, nil
}

func (l *CalcLookup) calc(k string, s State) *Outputs {
	ov := l.enemy.override()
	if len(l.slots) > 0 {
		ov.SlotActive = make(map[string]bool, len(l.slots))
		for i, slot := range l.slots {
			ov.SlotActive[slot] = s.On(i)
		}
	}

	out := Extract(l.misc.Calc(&ov))
	l.calcs++

	l.cache.mu.Lock()
	l.cache.entries[k] = &out
	l.cache.calcs++
	l.cache.mu.Unlock()

	return &out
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
