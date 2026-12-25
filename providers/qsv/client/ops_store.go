package client

var stores = map[string]Op{
	"cache add": {
		Call: "get --name=$name $&in", Args: "in name", Kind: CacheWrite,
		Flags: "ttl= refresh= compress=",
	},
	"cache list": {
		Call: "get cache-list --json", Args: "", Kind: CacheList,
		Flags: "verify",
	},
	"cache fetch": {
		Call: "get cache-fetch $name", Args: "name out", Kind: Any,
	},
	"cache clear": {
		Call: "get cache-clear", Args: "", Kind: CacheDelete,
	},
	"cache prune": {
		Call: "get cache-prune --older-than=$age", Args: "age", Kind: CacheDelete,
	},
	"cache ttl": {
		Call: "get cache-set-ttl --ttl=$seconds $name", Args: "name seconds", Kind: CacheWrite,
	},
	"cache policy": {
		Call: "get cache-set-policy --refresh=$rule $name", Args: "name rule", Kind: CacheWrite,
	},
	"geocache info": {
		Call: "geocode cache-info", Args: "", Kind: GeoInfo,
	},
	"geocache clear": {
		Call: "geocode cache-clear", Args: "", Kind: GeoDelete,
	},
	"geocache prune": {
		Call: "geocode cache-prune --older-than=$age", Args: "age", Kind: GeoDelete,
	},
}
