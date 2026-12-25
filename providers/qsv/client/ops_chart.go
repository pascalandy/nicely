package client

var charts = map[string]Op{
	"viz smart": {
		Call: "viz smart $in", Args: "in out", Kind: Chart,
		Flags: "max-charts=",
	},
	"viz bar": {
		Call: "viz bar --x=$x --y=$y $in", Args: "in x y out", Kind: Chart,
		Flags: "agg= series=",
	},
	"viz line": {
		Call: "viz line --x=$x --y=$y $in", Args: "in x y out", Kind: Chart,
		Flags: "series=",
	},
	"viz scatter": {
		Call: "viz scatter --x=$x --y=$y $in", Args: "in x y out", Kind: Chart,
		Flags: "series= color=",
	},
	"viz scatter3d": {
		Call: "viz scatter3d --x=$x --y=$y --z=$z $in", Args: "in x y z out", Kind: Chart,
	},
	"viz histogram": {
		Call: "viz histogram --x=$x $in", Args: "in x out", Kind: Chart,
		Flags: "bins=",
	},
	"viz box": {
		Call: "viz box --y=$y $in", Args: "in y out", Kind: Chart,
		Flags: "x=",
	},
	"viz violin": {
		Call: "viz violin --y=$y $in", Args: "in y out", Kind: Chart,
		Flags: "x=",
	},
	"viz pie": {
		Call: "viz pie --x=$x $in", Args: "in x out", Kind: Chart,
		Flags: "y=",
	},
	"viz funnel": {
		Call: "viz funnel --x=$x $in", Args: "in x out", Kind: Chart,
		Flags: "y=",
	},
	"viz heatmap": {
		Call: "viz heatmap $in", Args: "in out", Kind: Chart,
		Flags: "cols= x= y= z=",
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
		Call: "viz sankey --source=$source --target=$target $in", Args: "in source target out", Kind: Chart,
		Flags: "value=",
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
		Call: "viz treemap --cols=$cols $in", Args: "in cols out", Kind: Chart,
		Flags: "value=",
	},
	"viz sunburst": {
		Call: "viz sunburst --cols=$cols $in", Args: "in cols out", Kind: Chart,
		Flags: "value=",
	},
	"viz icicle": {
		Call: "viz icicle --cols=$cols $in", Args: "in cols out", Kind: Chart,
	},
	"viz splom": {
		Call: "viz splom $in", Args: "in out", Kind: Chart,
		Flags: "cols=",
	},
	"viz parcats": {
		Call: "viz parcats --cols=$cols $in", Args: "in cols out", Kind: Chart,
	},
	"viz parcoords": {
		Call: "viz parcoords $in", Args: "in out", Kind: Chart,
		Flags: "cols=",
	},
	"viz map": {
		Call: "viz map --lat=$lat --lon=$lon $in", Args: "in lat lon out", Kind: Chart,
		Flags: "density",
	},
	"viz geo": {
		Call: "viz geo --lat=$lat --lon=$lon $in", Args: "in lat lon out", Kind: Chart,
		Flags: "color=",
	},
	"viz choropleth": {
		Call: "viz choropleth --locations=$locations $in", Args: "in locations out", Kind: Chart,
		Flags: "value= location-mode= geojson@",
	},
	"viz geokeys": {
		Call: "viz choropleth --check-geojson-key --locations=$column --geojson=$@geojson $in", Args: "in column geojson", Kind: GeoKeys,
	},
}
