package assetcache

const DataModuleVersion = "v0.5.18-0.20261212061502-95ff4823f57b"

const DataModulePath = "github.com/Vilsol/go-pob-data"

func CacheKey(url string) string {
	return DataModuleVersion + "|" + url
}
