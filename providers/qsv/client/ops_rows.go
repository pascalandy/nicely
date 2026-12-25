package client

var rows = map[string]Op{
	"behead": {
		Call: "behead $in", Args: "in out", Kind: Headless,
	},
	"dedup": {
		Call: "dedup --quiet $in", Args: "in out", Kind: CSV,
		Flags: "select= numeric ignore-case sorted",
	},
	"exclude": {
		Call: "exclude $columns1 $in1 $columns2 $in2", Args: "columns1 in1 columns2 in2 out", Kind: CSV,
		Flags: "invert ignore-case",
	},
	"explode": {
		Call: "explode $column $separator $in", Args: "column separator in out", Kind: CSV,
		Flags: "rename=",
	},
	"implode": {
		Call: "implode $separator $in", Args: "separator in out", Kind: CSV,
		Flags: "keys= value= rename= sorted skip-empty",
	},
	"extdedup": {
		Call: "extdedup --quiet $in $out", Args: "in out", Kind: Lines,
		Flags: "select=",
	},
	"extsort": {
		Call: "extsort $in $out", Args: "in out", Kind: Lines,
		Flags: "select= reverse no-headers",
		Index: true,
	},
	"fixlengths": {
		Call: "fixlengths --quiet $in", Args: "in out", Kind: CSV,
		Flags: "length= remove-empty insert=",
	},
	"reverse": {
		Call: "reverse $in", Args: "in out", Kind: CSV,
		Flags: "no-headers",
		Keep:  true,
	},
	"sample": {
		Call: "sample $size $in", Args: "size in out", Kind: CSV,
		Flags: "seed= bernoulli systematic= stratified= weighted= cluster= timeseries= ts-interval=",
	},
	"search": {
		Call: "search --not-one $pattern $in", Args: "pattern in out", Kind: CSV,
		Flags: "ignore-case literal exact select= invert-match unicode flag=",
	},
	"searchset": {
		Call: "searchset --not-one $@patterns $in", Args: "patterns in out", Kind: CSV,
		Flags: "ignore-case literal exact select= invert-match unicode flag= flag-matches-only",
	},
	"slice": {
		Call: "slice $in", Args: "in", Kind: Rows,
		Flags: "start= end= len= index= invert",
	},
	"sort": {
		Call: "sort $in", Args: "in out", Kind: CSV,
		Flags: "select= numeric natural reverse ignore-case unique random seed= no-headers",
	},
	"transpose": {
		Call: "transpose $in", Args: "in out", Kind: CSV,
		Flags: "select=",
	},
	"transpose long": {
		Call: "transpose --long=$columns $in", Args: "columns in out", Kind: CSV,
		Flags: "select=",
	},
}
