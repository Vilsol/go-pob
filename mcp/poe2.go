package mcp

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Vilsol/go-pob/data/poe2"
	exposition2 "github.com/Vilsol/go-pob/wasm2/exposition"
)

// Path of Exile 2 builds are calculated by the PoE2 web app's own Go calculator (wasm2/exposition), whose game data
// loads on the first PoE2 call.

// display_stats_poe2.json, minion_display_stats_poe2.json and config_options_poe2.json are PoB-PoE2's
// BuildDisplayStats.lua and ConfigOptions.lua lists, written by oracle/display_stats.lua and
// oracle/config_options.lua run on the pinned PoB-PoE2 checkout.
//
//go:embed display_stats_poe2.json
var displayStatsPoE2JSON []byte

//go:embed minion_display_stats_poe2.json
var minionDisplayStatsPoE2JSON []byte

//go:embed config_options_poe2.json
var configOptionsPoE2JSON []byte

var configOptionsPoE2 = sync.OnceValue(func() []configOption { return parseConfigOptions(configOptionsPoE2JSON) })

// poe2Calc is one calculated PoE2 snapshot: the app's calculator over it and the outputs of its calculation.
type poe2Calc struct {
	c   *exposition2.Calculator
	out *exposition2.Outputs
}

type poe2Loader struct {
	started atomic.Bool
	once    sync.Once
	ready   atomic.Bool
	err     atomic.Value
}

// LoadPoE2Data loads the PoE2 passive tree and game data; the first PoE2 tool call starts it in the background.
func (s *Server) LoadPoE2Data() error {
	s.poe2Data.started.Store(true)
	s.poe2Data.once.Do(func() {
		if err := exposition2.Preload(nil); err != nil {
			s.poe2Data.err.Store(err)
			return
		}
		s.poe2Data.ready.Store(true)
	})
	if err, ok := s.poe2Data.err.Load().(error); ok {
		return err
	}
	return nil
}

func (s *Server) poe2Ready() *ToolError {
	if s.poe2Data.ready.Load() {
		return nil
	}
	if err, ok := s.poe2Data.err.Load().(error); ok && err != nil {
		return errf(CodeInternal, "Path of Exile 2 game data failed to load: %v", err)
	}
	if s.poe2Data.started.CompareAndSwap(false, true) {
		go func() { _ = s.LoadPoE2Data() }()
	}
	e := errf(CodeDataLoading, "Path of Exile 2 game data is still loading; the first PoE2 build of a session loads it.")
	e.RetryAfterMs = 3000
	e.Hint = "Retry the same call in a few seconds."
	return e
}

// gameOf reads a game argument: "poe1", "poe2" or "" for one it does not know.
func gameOf(s string) string {
	switch strings.ReplaceAll(norm(s), " ", "") {
	case "poe1", "1", "pathofexile", "pathofexile1", "poe":
		return "poe1"
	case "poe2", "2", "pathofexile2":
		return "poe2"
	}
	return ""
}

func invalidGame(v string) *ToolError {
	e := errf(CodeInvalidValue, "No game %q.", v)
	e.Allowed = []any{"poe1", "poe2"}
	return e
}

func poe2Unsupported(what, hint string) *ToolError {
	e := errf(CodeUnsupportedForPoE2, "%s does not work on Path of Exile 2 builds yet.", what)
	e.Game = "poe2"
	e.Unsupported = what
	e.Hint = hint
	return e
}

func refHandle(r string) string {
	id, _, _ := strings.Cut(r, "@")
	return id
}

// poe2Route is the PoE2 implementation of a tool when its arguments name a PoE2 build or game "poe2"; nil runs the
// PoE1 tool. import_build detects the game from the build itself.
func (s *Server) poe2Route(name string, args json.RawMessage) (toolFunc, *ToolError) {
	var p struct {
		Handle     any `json:"handle"`
		A          any `json:"a"`
		B          any `json:"b"`
		FromHandle any `json:"from_handle"`
		Game       any `json:"game"`
	}
	_ = json.Unmarshal(args, &p)
	str := func(v any) string { t, _ := v.(string); return t }
	handleOf := func(v any) *handle { return s.handles[refHandle(str(v))] }
	isPoE2 := func(v any) bool { h := handleOf(v); return h != nil && h.poe2 }
	poe2 := false
	switch name {
	case "import_build":
		return nil, nil
	case "new_build":
		poe2 = gameOf(str(p.Game)) == "poe2" || isPoE2(p.FromHandle)
	case "search_data":
		if gameOf(str(p.Game)) == "poe1" && isPoE2(p.Handle) {
			return nil, invalidArg("handle is a Path of Exile 2 build; drop game or pass game=poe2.", []string{"game", "handle"})
		}
		poe2 = gameOf(str(p.Game)) == "poe2" || isPoE2(p.Handle)
	case "compare_builds":
		a, b := handleOf(p.A), handleOf(p.B)
		if a != nil && b != nil && a.poe2 != b.poe2 {
			return nil, poe2Unsupported("compare_builds across games", "Compare two Path of Exile 2 builds, or two Path of Exile 1 builds.")
		}
		poe2 = a != nil && a.poe2
	default:
		poe2 = isPoE2(p.Handle)
	}
	if !poe2 {
		return nil, nil
	}
	if e := s.poe2Ready(); e != nil {
		return nil, e
	}
	if f, ok := poe2Tools()[name]; ok {
		return f, nil
	}
	return nil, poe2Unsupported(name, "On a PoE2 build use "+strings.Join(poe2ToolNames(), ", ")+".")
}

func poe2Tools() map[string]toolFunc {
	return map[string]toolFunc{
		"new_build":       (*Server).newBuild2,
		"get_build":       (*Server).getBuild2,
		"get_stats":       (*Server).getStats2,
		"search_data":     (*Server).searchData2,
		"edit_tree":       (*Server).editTree2,
		"edit_items":      (*Server).editItems2,
		"edit_skills":     (*Server).editSkills2,
		"edit_build":      (*Server).editBuild2,
		"compare_builds":  (*Server).compareBuilds2,
		"revert_build":    (*Server).revertBuild2,
		"export_build":    (*Server).exportBuild,
		"rank_candidates": (*Server).rankCandidates2,
		"scan_build":      (*Server).scanBuild2,
		"optimize":        (*Server).optimize2,
		"price_build":     (*Server).priceBuild2,
	}
}

func poe2ToolNames() []string {
	var out []string
	for n := range poe2Tools() {
		if n != "new_build" {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// calc2 parses and calculates one PoE2 snapshot.
func calc2(xml []byte) (*poe2Calc, error) {
	c, err := exposition2.ParseBuild(string(xml))
	if err != nil {
		return nil, err
	}
	out, err := c.Calculate()
	if err != nil {
		return nil, err
	}
	return &poe2Calc{c: c, out: out}, nil
}

func (h *handle) calc2At(rev int) (*poe2Calc, *ToolError) {
	if e := h.check(rev); e != nil {
		return nil, e
	}
	r := h.revs[rev]
	if r.p2 == nil {
		p, err := calc2(r.xml)
		if err != nil {
			return nil, errf(CodeInternal, "snapshot does not calculate: %v", err)
		}
		r.p2 = p
	}
	return r.p2, nil
}

// snapshot2 serializes a working calculator and calculates the snapshot afresh, so a revision's numbers are those
// of its own XML.
func snapshot2(c *exposition2.Calculator) ([]byte, *poe2Calc, *ToolError) {
	text, err := c.Serialize()
	if err != nil {
		return nil, nil, errf(CodeInternal, "the build does not serialize: %v", err)
	}
	p, err := calc2([]byte(text))
	if err != nil {
		return nil, nil, errf(CodeInternal, "the build does not calculate: %v", err)
	}
	return []byte(text), p, nil
}

func (s *Server) addHandle2(c *exposition2.Calculator, name, source, again string, versions map[string]any) (*handle, *ToolError) {
	xml, p, e := snapshot2(c)
	if e != nil {
		return nil, e
	}
	h := &handle{id: s.allocHandle(), name: name, revs: []*revision{{xml: xml, p2: p}}, versions: versions, source: source, again: again, poe2: true}
	s.register(h)
	return h, nil
}

func (s *Server) commit2(h *handle, xml []byte, p *poe2Calc) int {
	if h.cur != h.latest() {
		if h.parents == nil {
			h.parents = map[int]int{}
		}
		h.parents[len(h.revs)] = h.cur
	}
	h.revs = append(h.revs, &revision{xml: xml, p2: p})
	h.cur = h.latest()
	for i := range h.revs {
		if i < h.latest()-maxSnapshots+1 && i != 0 {
			h.revs[i] = nil
		} else if h.revs[i] != nil && i != h.cur && i != 0 && i < h.cur-2 {
			h.revs[i].p2 = nil
		}
	}
	return h.cur
}

// working parses the handle's current snapshot into a calculator the edits change.
func (h *handle) working() (*poe2Calc, *ToolError) {
	if e := h.check(h.cur); e != nil {
		return nil, e
	}
	p, err := calc2(h.revs[h.cur].xml)
	if err != nil {
		return nil, errf(CodeInternal, "snapshot does not calculate: %v", err)
	}
	return p, nil
}

func versions2(c *exposition2.Calculator, buildTree string) map[string]any {
	v := map[string]any{"game": "poe2", "game_data": poe2.DataVersion, "tree": treeVersion2(c)}
	if buildTree != "" {
		v["build_tree"] = buildTree
	}
	return v
}

// value reads one stat key; MainDPS is the player's and the main skill's minion's CombinedDPS, as for PoE1.
func (p *poe2Calc) value(key string) float64 {
	v, _ := p.stat(key)
	return v
}

func (p *poe2Calc) stat(key string) (float64, bool) {
	if p == nil || p.out == nil {
		return 0, false
	}
	if key == mainDPS {
		return p.out.Output["CombinedDPS"] + p.out.Minion["CombinedDPS"], true
	}
	if v, ok := p.out.Output[key]; ok {
		return v, true
	}
	if m, ok := strings.CutPrefix(key, "Minion"); ok && p.out.Minion != nil {
		if v, ok := p.out.Minion[m]; ok {
			return v, true
		}
	}
	return 0, false
}

func (p *poe2Calc) known(key string) bool {
	if _, ok := statTable2()[key]; ok {
		return true
	}
	_, ok := p.stat(key)
	return ok
}

// summaryKeys2 is the PoE1 summary set as PoB-PoE2's sidebar lists it: its Effective rows for block and suppression,
// plus Spirit and Deflection, the PoE2 sidebar's own pool and avoidance rows.
var summaryKeys2 = []string{
	mainDPS, "FullDPS", "Speed", "CritChance", "HitChance", "Life", "EnergyShield", "Mana", "Spirit", "LifeUnreserved",
	"ManaUnreserved", "TotalEHP", "Armour", "Evasion", "DeflectChance", "FireResist", "ColdResist", "LightningResist",
	"ChaosResist", "EffectiveBlockChance", "EffectiveSpellSuppressionChance", "Str", "Dex", "Int",
}

var statGroups2 = map[string][]string{
	"offence": {mainDPS, "FullDPS", "CombinedDPS", "TotalDPS", "AverageHit", "AverageDamage", "Speed", "HitChance",
		"CritChance", "CritMultiplier", "TotalDot", "BleedDPS", "IgniteDPS", "PoisonDPS", "WithImpaleDPS",
		"ImpaleDPS", "CullingDPS", "ManaCost", "LifeCost", "ESCost", "ManaPerSecondCost", "AreaOfEffectRadiusMetres"},
	"defence": {"Life", "LifeUnreserved", "EnergyShield", "Mana", "ManaUnreserved", "Spirit", "SpiritUnreserved",
		"Ward", "TotalEHP", "PhysicalMaximumHitTaken", "FireMaximumHitTaken", "ColdMaximumHitTaken",
		"LightningMaximumHitTaken", "ChaosMaximumHitTaken", "Armour", "PhysicalDamageReduction", "Evasion",
		"EvadeChance", "MeleeEvadeChance", "DeflectionRating", "DeflectChance", "EffectiveBlockChance",
		"EffectiveSpellBlockChance", "EffectiveSpellSuppressionChance"},
	"resist": {"FireResist", "FireResistOverCap", "FireResistTotal", "ColdResist", "ColdResistOverCap",
		"ColdResistTotal", "LightningResist", "LightningResistOverCap", "LightningResistTotal", "ChaosResist",
		"ChaosResistOverCap", "ChaosResistTotal"},
	"attributes": {"Str", "Dex", "Int", "ReqStr", "ReqDex", "ReqInt"},
	"charges": {"PowerCharges", "PowerChargesMax", "FrenzyCharges", "FrenzyChargesMax", "EnduranceCharges",
		"EnduranceChargesMax"},
	"minion": {"MinionCombinedDPS", "MinionTotalDPS", "MinionSpeed", "MinionLife", "MinionEnergyShield",
		"MinionFireResist", "MinionColdResist", "MinionLightningResist", "MinionChaosResist"},
	"recovery": {"LifeRegenRecovery", "LifeLeechGainRate", "LifeRecoverable", "ManaRegenRecovery",
		"ManaLeechGainRate", "EnergyShieldRegenRecovery", "EnergyShieldLeechGainRate", "EnergyShieldRecoveryCap"},
}

var statTable2 = sync.OnceValue(func() map[string]*statInfo {
	out := map[string]*statInfo{}
	add := func(key, label string, modNames []string) {
		if key == "" || strings.Contains(key, ":") {
			return
		}
		if s, ok := out[key]; ok {
			if s.Label == "" {
				s.Label = label
			}
			if len(s.ModNames) == 0 {
				s.ModNames = modNames
			}
			return
		}
		out[key] = &statInfo{Key: key, Label: label, ModNames: modNames}
	}
	var player, minion []displayStat
	_ = json.Unmarshal(displayStatsPoE2JSON, &player)
	_ = json.Unmarshal(minionDisplayStatsPoE2JSON, &minion)
	for _, d := range player {
		add(d.Stat, d.Label, d.ModNames)
	}
	for _, d := range minion {
		add("Minion"+d.Stat, "Minion "+d.Label, d.ModNames)
	}
	for _, p := range exposition2.PowerStats() {
		add(p.Stat, p.Label, nil)
	}
	add(mainDPS, "Main skill DPS (player + minion Combined DPS)", nil)
	for _, g := range groupNames {
		for _, k := range statGroups2[g] {
			add(k, "", nil)
			if out[k].Group == "" {
				out[k].Group = g
			}
		}
	}
	for k, s := range out {
		if s.Label == "" {
			s.Label = k
		}
		if s.Group == "" && strings.HasPrefix(k, "Minion") {
			s.Group = "minion"
		}
	}
	return out
})

func statKeys2() []string {
	keys := make([]string, 0, len(statTable2()))
	for k := range statTable2() {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// treeState is the snapshot's TreeState; nil only when the build was never calculated.
func (p *poe2Calc) treeState() *exposition2.TreeState {
	st, err := p.c.TreeState()
	if err != nil {
		return nil
	}
	return st
}

type points2Info struct {
	Used          int    `json:"used"`
	Max           int    `json:"max"`
	MaxFromLevels int    `json:"max_from_levels"`
	MaxFromQuests int    `json:"max_from_quests"`
	ExtraPoints   int    `json:"extra_points"`
	AscUsed       int    `json:"ascendancy_used"`
	AscMax        int    `json:"ascendancy_max"`
	WeaponSetUsed []int  `json:"weapon_set_used"`
	WeaponSetMax  int    `json:"weapon_set_max"`
	LevelNeeded   int    `json:"level_needed"`
	Act           string `json:"act"`
	// AllowedAtLevel is allowedAtLevel2, which real characters stay within; LevelNeeded's estimate they exceed.
	AllowedAtLevel int    `json:"allowed_at_level"`
	Note           string `json:"note,omitempty"`
}

// points2Note names what the point display's numbers count; summaries carry it, stat deltas do not.
const points2Note = "used: passives outside the ascendancy, a node in several weapon sets counted once. max: Path of Building's level-100 total, the same at every character level (max_from_levels + max_from_quests + extra_points the build's mods grant). Ascendancy points are separate. level_needed: the character level Path of Building estimates the allocation needs, in act. allowed_at_level: the most passives a character of this level can hold: level - 1, extra_points and the points of quests up to 10 levels above it, the furthest ahead real 1.0 characters are, with 2 spare once every quest counts; more is an audit warning."

// points2 is PoB-PoE2's points estimate (Build.lua:1025-1103): passives against the maximum, ascendancy points and
// the weapon set passives, and the level the allocation needs. max is Build.lua:1038's 99 + maxWeaponSets + extra,
// maxWeaponSets being every quest's passive points.
func points2(p *poe2Calc) points2Info {
	st := p.treeState()
	if st == nil {
		return points2Info{}
	}
	g := st.Progress
	used := []int{g.WeaponSet1Used, g.WeaponSet2Used, g.WeaponSet3Used}[:max(min(g.WeaponSetCount, 3), 2)]
	return points2Info{Used: g.NormalPassives, Max: g.UsedMax, MaxFromLevels: 99, MaxFromQuests: g.UsedMax - 99 - g.Extra,
		ExtraPoints: g.Extra, AscUsed: g.AscUsed, AscMax: g.AscMax, WeaponSetUsed: used, WeaponSetMax: g.WeaponSetMax,
		LevelNeeded: g.Level, Act: g.Act, AllowedAtLevel: allowedAtLevel2(p.out.Level, g.Extra)}
}

// points2Summary is points2 with points2Note.
func points2Summary(p *poe2Calc) points2Info {
	pt := points2(p)
	pt.Note = points2Note
	return pt
}

// warnings2 is the PoE2 sidebar's attribute and pool warnings (BuildDisplayStats.lua's warnFuncs of the
// requirement, unreserved Spirit, Life and Mana rows) and its points warnings.
func warnings2(p *poe2Calc) []string {
	var out []string
	push := func(t string) {
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	o := p.out.Output
	for _, a := range []struct{ name, stat, req string }{{"Strength", "Str", "ReqStr"}, {"Dexterity", "Dex", "ReqDex"}, {"Intelligence", "Int", "ReqInt"}} {
		if v, ok := o[a.req]; ok && v > o[a.stat] {
			push(requirementWarning(a.name, p.out.ReqItemNames[a.req+"Item"]))
		}
	}
	for _, r := range []struct{ stat, pool, text string }{
		{"SpiritUnreserved", "Spirit", "Your unreserved Spirit is negative"},
		{"LifeUnreserved", "Life", "Your unreserved Life is below 1"},
		{"ManaUnreserved", "Mana", "Your unreserved Mana is negative"},
	} {
		v, ok := o[r.stat]
		if !ok || v >= o[r.pool] {
			continue
		}
		if r.stat == "LifeUnreserved" && v <= 0 || r.stat != "LifeUnreserved" && v < 0 {
			push(r.text)
		}
	}
	if st := p.treeState(); st != nil {
		for _, w := range st.Progress.Warnings {
			push(w)
		}
	}
	return out
}

var colorCodeRe = regexp.MustCompile(`\^(x[0-9A-Fa-f]{6}|[0-9])`)

func plain(s string) string {
	return colorCodeRe.ReplaceAllString(s, "")
}

type mainSkill2Info struct {
	Group    int      `json:"group"`
	Name     string   `json:"name"`
	Slot     string   `json:"slot,omitempty"`
	Supports []string `json:"supports"`
}

func mainSkill2(p *poe2Calc) *mainSkill2Info {
	i := p.out.MainSocketGroup
	if i < 1 || i > len(p.out.SocketGroups) {
		return nil
	}
	view := p.out.SocketGroups[i-1]
	info := &mainSkill2Info{Group: i, Name: view.Label, Supports: []string{}}
	if k := p.out.MainActiveSkill; k >= 1 && k <= len(view.Skills) {
		info.Name = view.Skills[k-1]
	}
	if groups, err := p.c.SkillGroups(); err == nil && i <= len(groups) {
		info.Slot = groups[i-1].Slot
		for _, g := range groups[i-1].Gems {
			if g.Support && g.Enabled {
				info.Supports = append(info.Supports, g.Name)
			}
		}
	}
	return info
}

func ascendancy2(out *exposition2.Outputs) any {
	if out.AscendClassName == "" || out.AscendClassName == "None" {
		return nil
	}
	return out.AscendClassName
}

func summary2(h *handle, rev int) (map[string]any, *ToolError) {
	p, e := h.calc2At(rev)
	if e != nil {
		return nil, e
	}
	stats := map[string]float64{}
	for _, k := range summaryKeys2 {
		v, _ := p.stat(k)
		if v != 0 || strings.HasSuffix(k, "Resist") || k == "Life" {
			stats[k] = round(v)
		}
	}
	sum := map[string]any{
		"game":       "poe2",
		"class":      p.out.ClassName,
		"ascendancy": ascendancy2(p.out),
		"level":      p.out.Level,
		"main_skill": mainSkill2(p),
		"stats":      stats,
		"points":     points2Summary(p),
		"warnings":   nonNil(warnings2(p)),
		"audit":      nonNil(audit2(p)),
	}
	if m := manaUse2(p); m != nil {
		sum["mana_use"] = m
	}
	return sum, nil
}

func resistBlock2(before, after *poe2Calc) map[string]resistRow {
	room := func(p *poe2Calc) map[string]float64 {
		out := map[string]float64{}
		for _, el := range resistElems {
			out[el] = round(p.value(el+"ResistOverCap") - p.value("Missing"+el+"Resist"))
		}
		return out
	}
	hb, ha := room(before), room(after)
	out := make(map[string]resistRow, len(resistElems))
	for _, el := range resistElems {
		row := resistRow{Resist: round(after.value(el + "Resist")), Total: round(after.value(el + "ResistTotal")), Headroom: ha[el], UnderCap: ha[el] < 0}
		if d := round(ha[el] - hb[el]); d != 0 {
			row.HeadroomChange = &d
		}
		out[el] = row
	}
	return out
}

// deltaResult2 is the stat delta of §2 over PoE2 outputs.
func deltaResult2(h *handle, rev int, before, after *poe2Calc, dryRun bool, applied []string, watch []string) map[string]any {
	must := []string{mainDPS}
	if before.out.Output["FullDPS"] > 0 {
		must = []string{"FullDPS", mainDPS}
	}
	for _, w := range append(slices.Clone(watch), "TotalEHP", "Life") {
		if after.known(w) && !slices.Contains(must, w) {
			must = append(must, w)
		}
	}
	all, more := statDeltaOf(before.value, after.value, append(slices.Clone(summaryKeys2), watch...), must, 12)
	rows := []deltaRow{}
	unchanged := map[string]float64{}
	for _, r := range all {
		if slices.Contains(must, r.Stat) && r.Before == r.After {
			unchanged[r.Stat] = r.After
			continue
		}
		rows = append(rows, r)
	}
	wb, wa := warnings2(before), warnings2(after)
	ab, aa := audit2(before), audit2(after)
	res := map[string]any{
		"handle": h.id, "revision": rev, "dry_run": dryRun,
		"applied":          nonNil(applied),
		"delta":            rows,
		"resists":          resistBlock2(before, after),
		"points":           points2(after),
		"warnings_added":   append(diffStrings(wb, wa), auditDiff(ab, aa)...),
		"warnings_removed": append(diffStrings(wa, wb), auditDiff(aa, ab)...),
	}
	if len(unchanged) > 0 {
		res["unchanged"] = unchanged
	}
	if more > 0 {
		res["more"] = more
	}
	return res
}

func unknownWatch2(p *poe2Calc, watch []string) []string {
	var out []string
	for _, w := range watch {
		if !p.known(w) {
			out = append(out, w)
		}
	}
	return out
}

func poe2ListRow(h *handle) map[string]any {
	row := map[string]any{"handle": h.id, "name": h.name, "revision": h.cur, "latest_revision": h.latest(), "game": "poe2", "exported": h.exported}
	if p, e := h.calc2At(h.cur); e == nil {
		row["class"], row["ascendancy"], row["level"] = p.out.ClassName, ascendancy2(p.out), p.out.Level
	}
	return row
}
