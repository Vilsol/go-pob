package mcp

import "time"

// the rank and scan tests grade values, so a slow machine must not cut a ranking or a scan short
func init() {
	rankBudget = 10 * time.Minute
	scanBudget = 10 * time.Minute
}
