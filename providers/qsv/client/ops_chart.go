package client

var charts = map[string]Op{
	"viz smart": {
		Call: "viz smart $in", Args: "in out", Kind: Chart,
		Flags: "title= max-charts= limit= smarter bivariate",
	},
	"viz bar": {
		Call: "viz bar $in", Args: "in out", Kind: Chart,
		Flags: "title= x= y= agg= series=",
	},
	"viz line": {
		Call: "viz line $in", Args: "in out", Kind: Chart,
		Flags: "title= x= y= agg= series=",
	},
	"viz scatter": {
		Call: "viz scatter $in", Args: "in out", Kind: Chart,
		Flags: "title= x= y= series= color= size=",
	},
	"viz scatter3d": {
		Call: "viz scatter3d $in", Args: "in out", Kind: Chart,
		Flags: "title= x= y= z= series=",
	},
	"viz histogram": {
		Call: "viz histogram $in", Args: "in out", Kind: Chart,
		Flags: "title= x= bins=",
	},
	"viz box": {
		Call: "viz box $in", Args: "in out", Kind: Chart,
		Flags: "title= y= x=",
	},
	"viz violin": {
		Call: "viz violin $in", Args: "in out", Kind: Chart,
		Flags: "title= y= x=",
	},
	"viz pie": {
		Call: "viz pie $in", Args: "in out", Kind: Chart,
		Flags: "title= x= y= donut",
	},
	"viz funnel": {
		Call: "viz funnel $in", Args: "in out", Kind: Chart,
		Flags: "title= x= y= area",
	},
	"viz heatmap": {
		Call: "viz heatmap $in", Args: "in out", Kind: Chart,
		Flags: "title= cols= x= y= z=",
	},
	"viz contour": {
		Call: "viz contour $in", Args: "in out", Kind: Chart,
		Flags: "title= x= y= bins=",
	},
	"viz candlestick": {
		Call: "viz candlestick $in", Args: "in out", Kind: Chart,
		Flags: "title= x= ohlc-open= high= low= close=",
	},
	"viz ohlc": {
		Call: "viz ohlc $in", Args: "in out", Kind: Chart,
		Flags: "title= x= ohlc-open= high= low= close=",
	},
	"viz sankey": {
		Call: "viz sankey $in", Args: "in out", Kind: Chart,
		Flags: "title= source= target= value=",
	},
	"viz radar": {
		Call: "viz radar $in", Args: "in out", Kind: Chart,
		Flags: "title= cols= series=",
	},
	"viz barpolar": {
		Call: "viz barpolar $in", Args: "in out", Kind: Chart,
		Flags: "title= x= y= degrees series=",
	},
	"viz ternary": {
		Call: "viz ternary $in", Args: "in out", Kind: Chart,
		Flags: "title= cols= series=",
	},
	"viz treemap": {
		Call: "viz treemap $in", Args: "in out", Kind: Chart,
		Flags: "title= cols= value=",
	},
	"viz sunburst": {
		Call: "viz sunburst $in", Args: "in out", Kind: Chart,
		Flags: "title= cols= value=",
	},
	"viz icicle": {
		Call: "viz icicle $in", Args: "in out", Kind: Chart,
		Flags: "title= cols= value=",
	},
	"viz splom": {
		Call: "viz splom $in", Args: "in out", Kind: Chart,
		Flags: "title= cols=",
	},
	"viz parcats": {
		Call: "viz parcats $in", Args: "in out", Kind: Chart,
		Flags: "title= cols=",
	},
	"viz parcoords": {
		Call: "viz parcoords $in", Args: "in out", Kind: Chart,
		Flags: "title= cols= color=",
	},
	"viz map": {
		Call: "viz map $in", Args: "in out", Kind: Chart,
		Flags: "title= lat= lon= density color=",
	},
	"viz geo": {
		Call: "viz geo $in", Args: "in out", Kind: Chart,
		Flags: "title= lat= lon= projection= color=",
	},
	"viz choropleth": {
		Call: "viz choropleth $in", Args: "in out", Kind: Chart,
		Flags: "title= locations= value= location-mode= geojson@",
	},
	"viz geokeys": {
		Call: "viz choropleth --check-geojson-key --locations=$column --geojson=$@geojson $in", Args: "in column geojson", Kind: GeoKeys,
	},
}
