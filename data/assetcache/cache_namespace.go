package assetcache

const DataModuleVersion = "v0.5.18-0.20261119025914-0c917113423c"

const DataModulePath = "github.com/Vilsol/go-pob-data"

func CacheKey(url string) string {
	return DataModuleVersion + "|" + url
}
