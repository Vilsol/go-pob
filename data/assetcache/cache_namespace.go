package assetcache

const DataModuleVersion = "v0.5.18-0.20261206014458-7db8d794bc80"

const DataModulePath = "github.com/Vilsol/go-pob-data"

func CacheKey(url string) string {
	return DataModuleVersion + "|" + url
}
