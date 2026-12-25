package client

var stores = map[string]Op{
	"cache add": {
		Call: "get --name=$name $&in", Args: "in name", Kind: CacheWrite,
	},
	"cache list": {
		Call: "get cache-list --json", Args: "source", Kind: CacheList,
	},
	"cache fetch": {
		Call: "get cache-fetch $name", Args: "name out source", Kind: Any,
	},
	"cache clear": {
		Call: "get cache-clear", Args: "source", Kind: CacheDelete,
	},
	"cache prune": {
		Call: "get cache-prune --older-than=$age", Args: "age source", Kind: CacheDelete,
	},
	"cache ttl": {
		Call: "get cache-set-ttl --ttl=$seconds $name", Args: "name seconds source", Kind: CacheWrite,
	},
	"cache policy": {
		Call: "get cache-set-policy --refresh=$rule $name", Args: "name rule source", Kind: CacheWrite,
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
