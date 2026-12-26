package client

var rows = map[string]Op{
	"behead": {
		Call: "behead $in", Args: "in out", Kind: Headless,
	},
	"dedup": {
		Call: "dedup --quiet --select=$?select $in", Args: "in out select", Kind: CSV,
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
		Call: "extdedup --quiet --select=$?select $in $out", Args: "in out select", Kind: Lines,
	},
	"extsort": {
		Call: "extsort --select=$?select $in $out", Args: "in out select", Kind: Lines,
		Index: true,
	},
	"fixlengths": {
		Call: "fixlengths --quiet $in", Args: "in out", Kind: CSV,
	},
	"reverse": {
		Call: "reverse $in", Args: "in out", Kind: CSV,
		Keep: true,
	},
	"sample": {
		Call: "sample --seed=$?seed $size $in", Args: "size in out seed", Kind: CSV,
	},
	"search": {
		Call: "search --not-one --select=$?select $pattern $in", Args: "pattern in out select", Kind: CSV,
		Flags: "invert-match match*",
	},
	"searchset": {
		Call: "searchset --not-one --select=$?select $@patterns $in", Args: "patterns in out select", Kind: CSV,
	},
	"slice": {
		Call: "slice --start=$?start --len=$?len $in", Args: "in start len", Kind: Rows,
	},
	"sort": {
		Call: "sort --select=$?select $in", Args: "in out select", Kind: CSV,
		Flags: "reverse compare*",
	},
	"transpose": {
		Call: "transpose $in", Args: "in out", Kind: CSV,
	},
	"transpose long": {
		Call: "transpose --long=$columns $in", Args: "columns in out", Kind: CSV,
	},
}
