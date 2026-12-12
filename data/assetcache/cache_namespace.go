package assetcache

const DataModuleVersion = "v0.5.18-0.20261212020934-5f252fb19456"

const DataModulePath = "github.com/Vilsol/go-pob-data"

func CacheKey(url string) string {
	return DataModuleVersion + "|" + url
}
