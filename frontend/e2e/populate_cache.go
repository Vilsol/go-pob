//go:build ignore

// Fills the Go bundle cache with every data.pob.gg asset the wasm can ask for, so the e2e data route can serve all
// of them: what raw.InitializeAll and raw.LoadDeferred load, the trade site stats list, every asset go-pob-data's
// field list names for the game version (the tables only some pages read, such as the item art tables, included),
// the manifest and the time-to-kill worker's tables, and the tree of every tree version; then the same for the corpus's game data, which the oracle specs load,
// and Path of Exile 2's item tables and trees. The
// lists are Go's own, so a new table is covered without touching this file.
// Usage: go run frontend/e2e/populate_cache.go (GO_POB_CACHE_DIR picks the cache directory).
package main

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"reflect"
	"slices"

	"github.com/Vilsol/go-pob-data/fields"
	"github.com/Vilsol/go-pob-data/loader"

	"github.com/Vilsol/go-pob/data"
	"github.com/Vilsol/go-pob/data/assetcache"
	"github.com/Vilsol/go-pob/data/poe2"
	"github.com/Vilsol/go-pob/data/raw"
	"github.com/Vilsol/go-pob/data/tree2"
	"github.com/Vilsol/go-pob/storage"
	"github.com/Vilsol/go-pob/ttk/api"
)

func refuse(a ...any) {
	fmt.Fprintln(os.Stderr, append([]any{"REFUSING:"}, a...)...)
	os.Exit(1)
}

func fetch(url string) (fetched bool) {
	if storage.Get().ExistsInCache(raw.CacheKey(url)) {
		return false
	}
	resp, err := http.Get(url) //nolint:gosec,noctx // a one-shot fetch of a URL Go's own lists name
	if err != nil {
		refuse(url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		refuse(url, resp.Status)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		refuse(url, err)
	}
	if err := storage.Get().SetCache(raw.CacheKey(url), b); err != nil {
		refuse(url, err)
	}
	return true
}

func main() {
	if err := raw.InitializeAll(raw.LatestVersion, nil); err != nil {
		refuse(err)
	}
	if err := raw.LoadDeferred(); err != nil {
		refuse(err)
	}
	if _, err := raw.TradeStats(); err != nil {
		refuse(err)
	}

	list, ok := fields.For(raw.LatestVersion)
	if !ok {
		// a version with no list has no .min assets; its full assets are named by the same reads
		list, ok = fields.For(raw.DefaultVersion)
	}
	if !ok {
		refuse("go-pob-data has no field list for", raw.LatestVersion)
	}
	ctx := raw.DataContext(context.Background())
	assets, added := 0, 0
	for _, asset := range slices.Sorted(maps.Keys(list.Assets)) {
		t, ok := fields.RowType(asset)
		if !ok {
			refuse("go-pob-data has no row type for", asset)
		}
		assets++
		if fetch(loader.VariantURL(ctx, raw.LatestVersion, asset, reflect.New(t).Interface())) {
			added++
		}
	}

	// the time-to-kill worker reads full tuple assets, and asks the manifest which of its tables a version
	// publishes; the loader never caches the manifest, so it is stored here for the data route alone
	fetch(loader.ManifestURL(raw.LatestVersion))
	ttk := api.GameTables(func() string { return raw.LatestVersion })
	if _, err := ttk.Sources(); err != nil {
		refuse(err)
	}
	if _, err := ttk.Mods(); err != nil {
		refuse(err)
	}

	versions := make([]string, 0, len(data.TreeVersions))
	for v, t := range data.TreeVersions {
		if len(t.RawTree()) == 0 {
			refuse("tree", v, "is empty")
		}
		versions = append(versions, string(v))
	}
	slices.Sort(versions)
	fmt.Printf("bundle cache: game data %s, %d listed assets (%d not loaded at start), %d tree versions %v\n", raw.LatestVersion, assets, added, len(versions), versions)

	// Path of Exile 2: the item tables, and the tree of every tree version a spec can keep
	if os.Getenv("POE_VERSION") == "" {
		if err := poe2.LoadItemTables(); err != nil {
			refuse(err)
		}
		for _, v := range tree2.TreeVersionList {
			if _, err := tree2.LoadData(context.Background(), v, assetcache.AssetLoaderWrapper{Storage: storage.Get()}); err != nil {
				refuse("PoE2 tree", v, err)
			}
		}
		fmt.Printf("bundle cache: PoE2 game data %s, tree versions %v\n", poe2.DataVersion, tree2.TreeVersionList)
	}

	// the specs that compare against PoB's oracle load the corpus's game data
	if os.Getenv("POE_VERSION") == "" && raw.DefaultVersion != raw.LatestVersion {
		cmd := exec.Command(os.Args[0]) //nolint:gosec // this program again, for the other game data version
		cmd.Env = append(os.Environ(), "POE_VERSION="+raw.DefaultVersion)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			refuse("game data", raw.DefaultVersion, err)
		}
	}
}
