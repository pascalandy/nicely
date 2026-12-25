package client

var charts = map[string]Op{
	"viz smart": {
		Call: "viz smart $in", Args: "in out", Kind: Chart,
	},
	"viz bar": {
		Call: "viz bar --x=$x --y=$y --agg=$agg $in", Args: "in x y agg out", Kind: Chart,
	},
	"viz line": {
		Call: "viz line --x=$x --y=$y --series=$?series $in", Args: "in x y out series", Kind: Chart,
	},
	"viz scatter": {
		Call: "viz scatter --x=$x --y=$y --series=$?series $in", Args: "in x y out series", Kind: Chart,
	},
	"viz scatter3d": {
		Call: "viz scatter3d --x=$x --y=$y --z=$z $in", Args: "in x y z out", Kind: Chart,
	},
	"viz histogram": {
		Call: "viz histogram --x=$x $in", Args: "in x out", Kind: Chart,
	},
	"viz box": {
		Call: "viz box --y=$y --x=$?x $in", Args: "in y out x", Kind: Chart,
	},
	"viz violin": {
		Call: "viz violin --y=$y --x=$?x $in", Args: "in y out x", Kind: Chart,
	},
	"viz pie": {
		Call: "viz pie --x=$x --y=$?y $in", Args: "in x out y", Kind: Chart,
	},
	"viz funnel": {
		Call: "viz funnel --x=$x --y=$?y $in", Args: "in x out y", Kind: Chart,
	},
	"viz heatmap": {
		Call: "viz heatmap --cols=$?cols $in", Args: "in out cols", Kind: Chart,
	},
	"viz contour": {
		Call: "viz contour --x=$x --y=$y $in", Args: "in x y out", Kind: Chart,
	},
	"viz candlestick": {
		Call: "viz candlestick --x=$x --ohlc-open=$ohlc-open --high=$high --low=$low --close=$close $in", Args: "in x ohlc-open high low close out", Kind: Chart,
	},
	"viz ohlc": {
		Call: "viz ohlc --x=$x --ohlc-open=$ohlc-open --high=$high --low=$low --close=$close $in", Args: "in x ohlc-open high low close out", Kind: Chart,
	},
	"viz sankey": {
		Call: "viz sankey --source=$source --target=$target --value=$?value $in", Args: "in source target out value", Kind: Chart,
	},
	"viz radar": {
		Call: "viz radar --cols=$cols $in", Args: "in cols out", Kind: Chart,
	},
	"viz barpolar": {
		Call: "viz barpolar --x=$x $in", Args: "in x out", Kind: Chart,
	},
	"viz ternary": {
		Call: "viz ternary --cols=$cols $in", Args: "in cols out", Kind: Chart,
	},
	"viz treemap": {
		Call: "viz treemap --cols=$cols --value=$?value $in", Args: "in cols out value", Kind: Chart,
	},
	"viz sunburst": {
		Call: "viz sunburst --cols=$cols --value=$?value $in", Args: "in cols out value", Kind: Chart,
	},
	"viz icicle": {
		Call: "viz icicle --cols=$cols --value=$?value $in", Args: "in cols out value", Kind: Chart,
	},
	"viz splom": {
		Call: "viz splom --cols=$?cols $in", Args: "in out cols", Kind: Chart,
	},
	"viz parcats": {
		Call: "viz parcats --cols=$cols $in", Args: "in cols out", Kind: Chart,
	},
	"viz parcoords": {
		Call: "viz parcoords --cols=$?cols $in", Args: "in out cols", Kind: Chart,
	},
	"viz map": {
		Call: "viz map --lat=$lat --lon=$lon $in", Args: "in lat lon out", Kind: Chart,
	},
	"viz geo": {
		Call: "viz geo --lat=$lat --lon=$lon $in", Args: "in lat lon out", Kind: Chart,
	},
	"viz choropleth": {
		Call: "viz choropleth --locations=$locations --value=$value $in", Args: "in locations value out", Kind: Chart,
		Flags: "location-mode= geojson@",
	},
	"viz geokeys": {
		Call: "viz choropleth --check-geojson-key --locations=$column --geojson=$@geojson $in", Args: "in column geojson", Kind: GeoKeys,
	},
}
