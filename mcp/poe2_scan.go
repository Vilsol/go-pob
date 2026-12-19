package mcp

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// scanBuild2 is scan_build on a PoE2 build: the uniques part, each gear slot's uniques ranked as rank_candidates
// kind=uniques ranks them. The other parts read PoE1 data or rules and answer the named error.
func (s *Server) scanBuild2(args json.RawMessage) (any, *ToolError) {
	var in scanIn
	if e := decode(args, schemaScanBuild, &in); e != nil {
		return nil, e
	}
	if in.Apply != "" {
		parts := strings.Split(in.Apply, "|")
		if parts[0] != "unique" {
			return nil, poe2Unsupported("scan_build apply="+parts[0]+"|...", "On a PoE2 build scan_build applies unique rows only.")
		}
		if len(parts) != 3 {
			return nil, invalidArg("apply takes a row id from scan_build results, e.g. unique|Amulet|<name>.", nil)
		}
		return s.runEdit2(in.Handle, in.DryRun, in.Watch, 1, func(ec *edit2Ctx, _ int) *ToolError {
			return applyItemOp2(ec, itemOp{Op: "equip_unique", Name: parts[2], Slot: parts[1]})
		})
	}
	if len(in.CostBudget) > 0 || in.RankBy != "" || in.FitBudget || in.AllowUnknownPrice {
		return nil, poe2Unsupported("scan_build cost_budget/rank_by/fit_budget", "PoE2 budgets are not priced yet (price_build prices the build); drop the budget options.")
	}
	for _, p := range in.Parts {
		if p != "uniques" {
			return nil, poe2Unsupported("scan_build parts="+p, "On a PoE2 build scan_build runs parts=[\"uniques\"].")
		}
	}
	h, e := s.get(in.Handle)
	if e != nil {
		return nil, e
	}
	base, e := h.calc2At(h.cur)
	if e != nil {
		return nil, e
	}
	key := in.Stat
	if key == "" {
		key = mainDPS
	}
	if norm(key) == norm("OffenceDefence") || norm(key) == norm("Offence/Defence") {
		return nil, offDefRefusal2("scan_build", "uniques")
	}
	if !base.known(key) {
		return nil, unknownStat2(key)
	}
	perSlot := in.PerSlot
	if perSlot <= 0 {
		perSlot = 2
	}
	perSlot = min(perSlot, 5)
	slots := gearSlots
	if len(in.Slots) > 0 {
		slots = in.Slots
	}
	start := time.Now()
	r := &rank2{key: key, watch: []string{key, "Life", "TotalEHP"}, xml: h.revs[h.cur].xml, base: base, baseRoom: headroom2(base), start: start}
	r.in.MaxLevelReq = in.MaxLevelReq
	res := map[string]any{"handle": h.id, "revision": h.cur, "game": "poe2", "stat": key, "base": round(base.value(key)), "base_headroom": r.baseRoom}
	var all []map[string]any
	partial := false
	empty := map[string]string{}
	for i, slot := range slots {
		r.in.Slot = slot
		r.deadline = start.Add(scanBudget * time.Duration(i+1) / time.Duration(len(slots)))
		rows, _, cut, e := r.uniques()
		if e != nil {
			if e.Code == CodeUnsupportedForPoE2 || e.Code == CodeInvalidSlot {
				empty[slot] = e.Message
				continue
			}
			return nil, e
		}
		partial = partial || cut
		kept := 0
		for _, row := range rows {
			if kept == perSlot {
				break
			}
			if row["gain"].(float64) <= 0 {
				break
			}
			room, _ := row["headroom"].(map[string]float64)
			if in.KeepResists && slices.ContainsFunc([]string{"Fire", "Cold", "Lightning"}, func(el string) bool { return room != nil && room[el] < 0 }) {
				continue
			}
			row["id"] = fmt.Sprintf("unique|%s|%s", slot, row["name"])
			row["slot"] = slot
			all = append(all, row)
			kept++
		}
		if kept == 0 {
			empty[slot] = "no unique gains"
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i]["gain"].(float64) > all[j]["gain"].(float64) })
	if len(empty) > 0 {
		res["empty_parts"] = empty
	}
	if len(r.skipped) > 0 {
		res["skipped"] = r.skipped
	}
	res["results"] = toAny(nonNil(all))
	res["elapsed_ms"] = time.Since(start).Milliseconds()
	if partial {
		res["partial"] = true
	}
	res["hint"] = "Apply a row with scan_build apply=<its id> (dry_run previews); re-scan after each change."
	fitBudget(res, "results", capScan, "narrow slots, or lower per_slot")
	return res, nil
}
