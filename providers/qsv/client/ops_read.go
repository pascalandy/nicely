package client

var reading = map[string]Op{
	"blake3 hash": {
		Call: "blake3 $&inputs", Args: "out inputs", Kind: Hash,
		Flags: "length= derive-key=",
	},
	"blake3 check": {
		Call: "blake3 --check $@sums", Args: "sums", Kind: HashCheck,
	},
	"clean": {
		Call: "clean", Args: "folder", Kind: Clean,
		Flags: "stale all",
	},
	"count": {
		Call: "count --json --width $in", Args: "in", Kind: Document,
		Flags: "no-headers flexible",
	},
	"headers": {
		Call: "headers --just-names $inputs", Args: "inputs", Kind: Names,
		Flags: "union trim",
	},
	"sniff": {
		Call: "sniff --json $in", Args: "in", Kind: Document,
		Flags: "sample= delimiter= stats-types",
	},
	"sniff mime": {
		Call: "sniff --json --just-mime $in", Args: "in", Kind: Mime,
	},
	"sortcheck": {
		Call: "sortcheck --json $in", Args: "in", Kind: SortCheck,
		Flags: "select= numeric natural ignore-case",
	},
	"flatten": {
		Call: "flatten $in", Args: "in", Kind: Plain,
		Flags: "condense= field-separator= separator=",
	},
	"table": {
		Call: "table $in", Args: "in out", Kind: Text,
		Flags: "width= pad= align= condense=",
	},
	"fmt": {
		Call: "fmt $in", Args: "in out", Kind: Text,
		Flags: "out-delimiter= crlf ascii quote= quote-always quote-never escape= no-final-newline",
	},
	"input": {
		Call: "input $in", Args: "in out", Kind: CSV,
		Flags: "delimiter= quote= escape= no-quoting quote-style= skip-lines= auto-skip skip-lastlines= trim-headers trim-fields comment= encoding-errors=",
	},
	"index": {
		Call: "index $in", Args: "in out", Kind: Index,
	},
	"fixedwidth": {
		Call: "fixedwidth $in", Args: "in out", Kind: CSV,
		Flags: "positions= widths=",
	},
}
