package calculator2

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/Vilsol/go-pob/data/tree2"
	"github.com/Vilsol/go-pob/mod"
)

// PowerStat is a data.powerStatList entry. Negate is its transform (the "Taken ... dmg" stats).
type PowerStat struct {
	Stat           string
	Label          string
	CombinedOffDef bool
	IgnoreForNodes bool
	IgnoreForItems bool
	ReverseSort    bool
	ItemField      string
	Negate         bool
	RequiresEHP    bool
}

// PowerStatList is data.powerStatList; the Name entry's transform strips a leading "The ".
//
//pob2:block:src/Modules/Data.lua:132-190
var PowerStatList = []PowerStat{
	{Label: "Offence/Defence", CombinedOffDef: true, IgnoreForItems: true},
	{Label: "Name", ItemField: "Name", IgnoreForNodes: true, ReverseSort: true},
	{Stat: "FullDPS", Label: "Full DPS"},
	{Stat: "CombinedDPS", Label: "Combined DPS"},
	{Stat: "TotalDPS", Label: "Hit DPS"},
	{Stat: "WithImpaleDPS", Label: "Impale + Hit DPS"},
	{Stat: "AverageDamage", Label: "Average Hit"},
	{Stat: "Speed", Label: "Attack/Cast Speed"},
	{Stat: "TotalDot", Label: "DoT DPS"},
	{Stat: "BleedDPS", Label: "Bleed DPS"},
	{Stat: "IgniteDPS", Label: "Ignite DPS"},
	{Stat: "PoisonDPS", Label: "Poison DPS"},
	{Stat: "Life", Label: "Life"},
	{Stat: "LifeRegen", Label: "Life regen"},
	{Stat: "LifeLeechRateTotal", Label: "Life leech"},
	{Stat: "Armour", Label: "Armour"},
	{Stat: "Evasion", Label: "Evasion"},
	{Stat: "EnergyShield", Label: "Energy Shield"},
	{Stat: "EnergyShieldRecoveryCap", Label: "Recoverable ES"},
	{Stat: "EnergyShieldRegen", Label: "Energy Shield regen"},
	{Stat: "EnergyShieldLeechRateTotal", Label: "Energy Shield leech"},
	{Stat: "Mana", Label: "Mana"},
	{Stat: "ManaRegen", Label: "Mana regen"},
	{Stat: "ManaLeechRateTotal", Label: "Mana leech"},
	{Stat: "Ward", Label: "Runic Ward"},
	{Stat: "Spirit", Label: "Spirit"},
	{Stat: "Str", Label: "Strength"},
	{Stat: "Dex", Label: "Dexterity"},
	{Stat: "Int", Label: "Intelligence"},
	{Stat: "TotalAttr", Label: "Total Attributes"},
	{Stat: "MeleeAvoidChance", Label: "Melee avoid chance"},
	{Stat: "SpellAvoidChance", Label: "Spell avoid chance"},
	{Stat: "ProjectileAvoidChance", Label: "Projectile avoid chance"},
	{Stat: "TotalEHP", Label: "Effective Hit Pool", RequiresEHP: true},
	{Stat: "SecondMinimalMaximumHitTaken", Label: "Eff. Maximum Hit Taken", RequiresEHP: true},
	{Stat: "PhysicalMaximumHitTaken", Label: "Physical Max Hit", RequiresEHP: true},
	{Stat: "LightningMaximumHitTaken", Label: "Lightning Max Hit", RequiresEHP: true},
	{Stat: "ColdMaximumHitTaken", Label: "Cold Max Hit", RequiresEHP: true},
	{Stat: "FireMaximumHitTaken", Label: "Fire Max Hit", RequiresEHP: true},
	{Stat: "ChaosMaximumHitTaken", Label: "Chaos Max Hit", RequiresEHP: true},
	{Stat: "PhysicalTakenHit", Label: "Taken Phys dmg", Negate: true, RequiresEHP: true},
	{Stat: "LightningTakenHit", Label: "Taken Lightning dmg", Negate: true, RequiresEHP: true},
	{Stat: "ColdTakenHit", Label: "Taken Cold dmg", Negate: true, RequiresEHP: true},
	{Stat: "FireTakenHit", Label: "Taken Fire dmg", Negate: true, RequiresEHP: true},
	{Stat: "ChaosTakenHit", Label: "Taken Chaos dmg", Negate: true, RequiresEHP: true},
	{Stat: "CritChance", Label: "Crit Chance"},
	{Stat: "CritMultiplier", Label: "Crit Multiplier"},
	{Stat: "BleedChance", Label: "Bleed Chance"},
	{Stat: "FreezeChance", Label: "Freeze Chance"},
	{Stat: "IgniteChance", Label: "Ignite Chance"},
	{Stat: "ShockChance", Label: "Shock Chance"},
	{Stat: "EffectiveMovementSpeedMod", Label: "Move speed"},
	{Stat: "LightRadiusMod", Label: "Light Radius"},
	{Stat: "BlockChance", Label: "Block Chance"},
	{Stat: "SpellBlockChance", Label: "Spell Block Chance"},
	{Stat: "SpellSuppressionChance", Label: "Spell Suppression Chance"},
	{Stat: "EffectiveLootRarityMod", Label: "Rarity of Items found"},
}

// PowerOutput is a calculation's output table and its minion's, as calcFunc returns it.
type PowerOutput struct {
	Output map[string]float64
	Minion map[string]float64
}

func powerOutput(env *Environment) PowerOutput {
	out := PowerOutput{Output: env.Player.Output}
	if main := env.Player.MainSkill; main != nil && main.Minion != nil {
		out.Minion = main.Minion.Output
	}
	return out
}

// GetFromOutput is data.powerStatList.GetFromOutput.
//
//pob2:block:src/Modules/Data.lua:196-222
func (s *PowerStat) GetFromOutput(o PowerOutput) float64 {
	v := s.entry(o)
	if s.Negate {
		return -v
	}
	return v
}

func (s *PowerStat) entry(o PowerOutput) float64 {
	if s.Stat == "FullDPS" {
		if v, ok := o.Output["FullDPS"]; ok {
			return v
		}
		// if the user doesn't have full dps, we default to adding the player and minion dps together
		return o.Output["CombinedDPS"] + o.Minion["CombinedDPS"]
	}
	if minionStat, ok := strings.CutPrefix(s.Stat, "Minion"); ok && minionStat != "" {
		return o.Minion[minionStat]
	}
	if s.Stat == "AverageDamage" || s.Stat == "TotalDot" || strings.Contains(s.Stat, "DPS") {
		return o.Output[s.Stat] + o.Minion[s.Stat]
	}
	return o.Output[s.Stat]
}

//pob2:block:src/Classes/CalcsTab.lua:771-775
func calculatePowerStat(selection *PowerStat, original, modified PowerOutput) float64 {
	return selection.GetFromOutput(original) - selection.GetFromOutput(modified)
}

// orNil is output.X where a nil output reads as the fallback field.
func orNil(o map[string]float64, key, fallback string) float64 {
	if v, ok := o[key]; ok {
		return v
	}
	return o[fallback]
}

//pob2:block:src/Classes/CalcsTab.lua:777-787
func calculateCombinedOffDefStat(original, modified PowerOutput) (float64, float64) {
	o, m := original.Output, modified.Output
	esO, esM := orNil(o, "EnergyShieldRecoveryCap", "EnergyShield"), orNil(m, "EnergyShieldRecoveryCap", "EnergyShield")
	defence := (o["LifeUnreserved"]-m["LifeUnreserved"])/math.Max(3000, m["Life"]) +
		(o["Armour"]-m["Armour"])/math.Max(10000, m["Armour"]) +
		(esO-esM)/math.Max(3000, esM) +
		(o["Evasion"]-m["Evasion"])/math.Max(10000, m["Evasion"]) +
		(o["LifeRegenRecovery"]-m["LifeRegenRecovery"])/500 +
		(o["EnergyShieldRegenRecovery"]-m["EnergyShieldRegenRecovery"])/1000
	modifiedDps := m["CombinedDPS"] + modified.Minion["CombinedDPS"]
	dpsIncr := o["CombinedDPS"] + original.Minion["CombinedDPS"] - modifiedDps
	return dpsIncr / modifiedDps, defence
}

// NodePower is node.power: what allocating (or, for an allocated node, removing) the node and its path is worth.
// The Has flags tell a field PoB leaves nil from a zero; PathPending is a path power queued and not yet calculated.
type NodePower struct {
	Distance              int
	SingleStat, PathPower float64
	Offence, Defence      float64
	HasSingle, HasPath    bool
	HasOffDef             bool
	PathPending           bool
}

// PowerMax is calcsTab.powerMax.
type PowerMax struct {
	SingleStat, Offence, OffencePerPoint, Defence, DefencePerPoint float64
}

// PowerBuilder is CalcsTab:PowerBuilder run in steps: Step calculates the next nodes, nearest first.
type PowerBuilder struct {
	m        *MiscCalculator
	stat     *PowerStat
	maxDepth int
	base     PowerOutput
	granted  map[int]bool
	cache    map[string]PowerOutput
	modKeys  map[int]string
	tasks    []powerTask
	next     int
	// pathQueue is calcsTab.pathPowerQueue's list, calculated once every node is.
	pathQueue []pathPowerTask
	pathNext  int

	// Power is each node's power, by id; Max is the largest over the reachable non-ascendancy nodes.
	Power map[int]*NodePower
	Max   PowerMax
	// Total is the number of nodes within the depth, the progress denominator.
	Total int
}

type powerTask struct {
	node     *tree2.SpecNode
	distance int
}

type pathPowerTask struct {
	power    *NodePower
	override NodeOverride
}

// Nodes with the same modKey can still calculate differently: radius jewels only apply to the nodes
// in their radius, small, notable and ascendancy passives are scaled separately, and weapon set nodes add a condition
//
//pob2:block:src/Classes/CalcsTab.lua:559-567
func powerCacheKey(env *Environment, node *tree2.SpecNode, modKey string) string {
	key := modKey + "|" + node.Type
	if node.IsAttribute {
		key += "|attribute"
	}
	if node.AscendancyName != "" {
		key += "|" + node.AscendancyName
	}
	key += "|" + strconv.Itoa(node.AllocMode)
	for index, rad := range env.radiusJewelList {
		if rad.nodes[node.ID] != nil {
			key += "|" + strconv.Itoa(index+1)
		}
	}
	return key
}

//pob2:block:src/Classes/TreeTab.lua:992-994
func isPowerReportNode(node *tree2.SpecNode) bool {
	return node.AscendancyName == "" && (node.Type == "Normal" || node.Type == "Keystone" || node.Type == "Notable")
}

// nodeModKey is node.modKey: one entry per mod the node's fully parsed lines give, "" for a node with none.
//
//pob2:block:src/Classes/PassiveTree.lua:520-522
func (b *PowerBuilder) nodeModKey(node *tree2.SpecNode) string {
	if k, ok := b.modKeys[node.ID]; ok {
		return k
	}
	var sb strings.Builder
	for _, m := range b.m.main.nodeModList(node).Mods() {
		sb.WriteString("[")
		sb.WriteString(mod.FormatValue(m.Value()))
		sb.WriteString(" = ")
		sb.WriteString(m.Name())
		sb.WriteString(",")
		sb.WriteString(string(m.Type()))
		sb.WriteString(",")
		sb.WriteString(strconv.FormatInt(int64(m.Flags()), 10))
		sb.WriteString(",")
		sb.WriteString(strconv.FormatInt(int64(m.KeywordFlags()), 10))
		for _, t := range m.Tags() {
			sb.WriteString(",")
			sb.WriteString(mod.FormatValue(t))
		}
		sb.WriteString("]")
	}
	b.modKeys[node.ID] = sb.String()
	return b.modKeys[node.ID]
}

// NewPowerBuilder is the first part of CalcsTab:PowerBuilder: every node's distance and the nodes to calculate.
// stat is nil or the Offence/Defence entry for the combined power; maxDepth 0 is no limit. The calculator's
// fullDPSOnly and skipEHP options are not ported; they change no value.
//
//pob2:block:src/Classes/CalcsTab.lua:570-647
func NewPowerBuilder(m *MiscCalculator, stat *PowerStat, maxDepth int) *PowerBuilder {
	b := &PowerBuilder{
		m: m, stat: stat, maxDepth: maxDepth, base: powerOutput(m.Base), granted: m.main.GrantedPassives,
		cache: map[string]PowerOutput{}, modKeys: map[int]string{}, Power: map[int]*NodePower{},
	}
	spec := m.main.Spec
	distanceMap := map[int][]*tree2.SpecNode{}
	// PoB walks spec.nodes with pairs(); ids are walked sorted here.
	for _, nodeID := range sortedNodeIDs(spec.Nodes) {
		node := spec.Nodes[nodeID]
		if b.nodeModKey(node) == "" || b.granted[nodeID] {
			continue
		}
		hiddenByLockedAscendancyNode := false
		if node.UnlockConstraint != nil {
			for _, unlockNodeID := range node.UnlockConstraint.Nodes {
				if unlockNode := spec.Nodes[unlockNodeID]; unlockNode != nil && unlockNode.AscendancyName != "" && !unlockNode.Alloc {
					hiddenByLockedAscendancyNode = true
					break
				}
			}
		}
		if hiddenByLockedAscendancyNode {
			continue
		}
		dist := node.PathDist
		for _, leap := range node.IntuitiveLeapLikesAffecting {
			if leap.Alloc {
				dist = max(min(leap.PathDist, dist), 1)
			}
		}
		distanceMap[dist] = append(distanceMap[dist], node)
		b.Power[nodeID] = &NodePower{Distance: dist}
		if maxDepth == 0 || dist <= maxDepth {
			b.Total++
		}
	}
	distances := make([]int, 0, len(distanceMap))
	for d := range distanceMap {
		distances = append(distances, d)
	}
	sort.Ints(distances)
	for _, d := range distances {
		if maxDepth != 0 && maxDepth < d {
			break
		}
		for _, node := range distanceMap[d] {
			b.tasks = append(b.tasks, powerTask{node: node, distance: d})
		}
	}
	return b
}

func (b *PowerBuilder) calc(key string, o NodeOverride) PowerOutput {
	if out, ok := b.cache[key]; ok {
		return out
	}
	out := powerOutput(b.m.CalcNodes(o))
	b.cache[key] = out
	return out
}

func (b *PowerBuilder) singleStat() bool {
	return b.stat != nil && b.stat.Stat != "" && !b.stat.IgnoreForNodes
}

// Step calculates up to n nodes and reports whether every node is done; the path powers PowerBuilder queues are
// calculated after the last node, as PathPowerBuilder.
//
//pob2:block:src/Classes/CalcsTab.lua:649-744
func (b *PowerBuilder) Step(n int) bool {
	for ; n > 0 && b.next < len(b.tasks); n-- {
		t := b.tasks[b.next]
		b.next++
		node, distance := t.node, t.distance
		power := b.Power[node.ID]
		key := powerCacheKey(b.m.main, node, b.nodeModKey(node))
		switch {
		case !node.Alloc:
			output := b.calc(key, NodeOverride{AddNodes: map[*tree2.SpecNode]bool{node: true}})
			if b.singleStat() {
				power.SingleStat, power.HasSingle = calculatePowerStat(b.stat, output, b.base), true
				if node.HasPath && node.AscendancyName == "" {
					b.Max.SingleStat = math.Max(b.Max.SingleStat, power.SingleStat)
					if distance <= 1 {
						power.PathPower, power.HasPath = power.SingleStat, true
					} else if power.SingleStat > 0 && isPowerReportNode(node) {
						// The unallocated report only includes nodes with a positive standalone score.
						pathNodes := make(map[*tree2.SpecNode]bool, len(node.Path))
						for _, pathNode := range node.Path {
							pathNodes[pathNode] = true
						}
						power.PathPending = true
						b.pathQueue = append(b.pathQueue, pathPowerTask{power: power, override: NodeOverride{AddNodes: pathNodes}})
					}
				}
			} else if b.stat == nil || !b.stat.IgnoreForNodes {
				power.Offence, power.Defence = calculateCombinedOffDefStat(output, b.base)
				power.HasOffDef = true
				power.SingleStat, power.HasSingle = power.Offence, true
				if node.HasPath && node.AscendancyName == "" {
					b.Max.Offence = math.Max(b.Max.Offence, power.Offence)
					b.Max.Defence = math.Max(b.Max.Defence, power.Defence)
					b.Max.OffencePerPoint = math.Max(b.Max.OffencePerPoint, power.Offence/float64(distance))
					b.Max.DefencePerPoint = math.Max(b.Max.DefencePerPoint, power.Defence/float64(distance))
				}
			}
		default:
			output := b.calc(key+"_remove", NodeOverride{RemoveNodes: map[*tree2.SpecNode]bool{node: true}})
			if b.singleStat() {
				power.SingleStat, power.HasSingle = calculatePowerStat(b.stat, output, b.base), true
				if isPowerReportNode(node) {
					power.PathPower, power.HasPath = power.SingleStat, true
					if len(node.Depends) > 1 {
						pathNodes := make(map[*tree2.SpecNode]bool, len(node.Depends))
						for _, pathNode := range node.Depends {
							pathNodes[pathNode] = true
						}
						power.PathPending = true
						b.pathQueue = append(b.pathQueue, pathPowerTask{power: power, override: NodeOverride{RemoveNodes: pathNodes}})
					}
				}
			}
		}
	}
	//pob2:block:src/Classes/CalcsTab.lua:753-769
	for ; n > 0 && b.next >= len(b.tasks) && b.pathNext < len(b.pathQueue); n-- {
		entry := b.pathQueue[b.pathNext]
		b.pathNext++
		entry.power.PathPower, entry.power.HasPath = calculatePowerStat(b.stat, powerOutput(b.m.CalcNodes(entry.override)), b.base), true
		entry.power.PathPending = false
	}
	return b.next >= len(b.tasks) && b.pathNext >= len(b.pathQueue)
}

// Done is the number of nodes and path powers calculated so far.
func (b *PowerBuilder) Done() int { return b.next + b.pathNext }

// Tasks is the number of nodes the builder calculates, and the path powers it has queued.
func (b *PowerBuilder) Tasks() int { return len(b.tasks) + len(b.pathQueue) }

// PowerReportRow is one TreeTab:BuildPowerReportList row before its display stat's scale and format: Power is the
// node's power and PathPower its path's divided by PathDist, 0 while pending.
type PowerReportRow struct {
	ID        int
	Name      string
	Type      string
	Allocated bool
	Power     float64
	PathPower float64
	PathDist  int
	// PathPending is a path power not yet calculated, shown as "...".
	PathPending bool
}

// PowerReportList is the power report's rows for the stat the builder ran, unsorted; nil for the combined power.
// Cluster notables are left out: the PoE2 tree has none.
//
//pob2:block:src/Classes/TreeTab.lua:996-1065
func (b *PowerBuilder) PowerReportList() []PowerReportRow {
	if b.stat == nil || b.stat.Stat == "" {
		return nil
	}
	spec := b.m.main.Spec
	var report []PowerReportRow
	for _, nodeID := range sortedNodeIDs(spec.Nodes) {
		node := spec.Nodes[nodeID]
		isAlloc := node.Alloc || b.granted[nodeID]
		if !isPowerReportNode(node) {
			continue
		}
		power, ok := b.Power[nodeID]
		if !ok {
			power = &NodePower{}
		}
		var pathDist int
		switch {
		case isAlloc:
			pathDist = max(len(node.Depends), 1)
		case ok:
			pathDist = power.Distance
		default:
			pathDist = max(len(node.Path), 1)
		}
		pathPower := 0.0
		if !power.PathPending {
			pathPower = power.PathPower / float64(pathDist)
		}
		report = append(report, PowerReportRow{
			ID: nodeID, Name: node.Dn, Type: node.Type, Allocated: isAlloc,
			Power: power.SingleStat, PathPower: pathPower, PathDist: pathDist, PathPending: power.PathPending,
		})
	}
	return report
}
