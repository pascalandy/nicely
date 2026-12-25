package client

var rows = map[string]Op{
	"behead": {
		Call: "behead $in", Args: "in out", Kind: Headless,
	},
	"dedup": {
		Call: "dedup --quiet $in", Args: "in out", Kind: CSV,
		Flags: "select=",
	},
	"exclude": {
		Call: "exclude $columns1 $in1 $columns2 $in2", Args: "columns1 in1 columns2 in2 out", Kind: CSV,
		Flags: "invert",
	},
	"explode": {
		Call: "explode $column $separator $in", Args: "column separator in out", Kind: CSV,
	},
	"implode": {
		Call: "implode --keys=$keys --value=$value $separator $in", Args: "separator in keys value out", Kind: CSV,
	},
	"extdedup": {
		Call: "extdedup --quiet $in $out", Args: "in out", Kind: Lines,
		Flags: "select=",
	},
	"extsort": {
		Call: "extsort $in $out", Args: "in out", Kind: Lines,
		Flags: "select=",
		Index: true,
	},
	"fixlengths": {
		Call: "fixlengths --quiet $in", Args: "in out", Kind: CSV,
		Flags: "length=",
	},
	"reverse": {
		Call: "reverse $in", Args: "in out", Kind: CSV,
		Keep: true,
	},
	"sample": {
		Call: "sample $size $in", Args: "size in out", Kind: CSV,
		Flags: "seed= stratified= weighted=",
	},
	"search": {
		Call: "search --not-one $pattern $in", Args: "pattern in out", Kind: CSV,
		Flags: "ignore-case select= invert-match",
	},
	"searchset": {
		Call: "searchset --not-one $@patterns $in", Args: "patterns in out", Kind: CSV,
	},
	"slice": {
		Call: "slice $in", Args: "in", Kind: Rows,
		Flags: "start= len=",
	},
	"sort": {
		Call: "sort $in", Args: "in out", Kind: CSV,
		Flags: "select= numeric reverse unique",
	},
	"transpose": {
		Call: "transpose $in", Args: "in out", Kind: CSV,
	},
	"transpose long": {
		Call: "transpose --long=$columns $in", Args: "columns in out", Kind: CSV,
	},
}
