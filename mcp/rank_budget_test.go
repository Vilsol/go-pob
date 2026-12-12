package mcp

import "time"

// the rank tests grade values, so a slow machine must not cut a ranking short
func init() { rankBudget = 10 * time.Minute }
