package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// pobPinDir mirrors mise.toml's POB_DEFAULT: POB_DIR, else the PathOfBuilding checkout beside the repository.
func pobPinDir() string { return pobPinResolve("POB_DIR", "PathOfBuilding") }

// pob2Checkout mirrors mise.toml's POB2_CHECKOUT: the PoE2 pin's checkout beside the repository.
const pob2Checkout = "PathOfBuilding-PoE2-1.0"

// pob2PinDir mirrors POB2_DEFAULT for the PoE2 pin.
func pob2PinDir() string { return pobPinResolve("POB2_DIR", pob2Checkout) }

func pobPinResolve(env, name string) string {
	if v := os.Getenv(env); v != "" {
		return v
	}
	out, err := exec.CommandContext(context.Background(), "git", "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return filepath.Join("..", name)
	}
	common := strings.TrimSpace(string(out))
	if r, err := filepath.EvalSymlinks(common); err == nil {
		common = r
	}
	return filepath.Join(common, "..", "..", name)
}
