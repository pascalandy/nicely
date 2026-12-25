package client

var reading = map[string]Op{
	"blake3 hash": {
		Call: "blake3 $&inputs", Args: "out inputs", Kind: Hash,
	},
	"blake3 check": {
		Call: "blake3 --check $@sums", Args: "sums", Kind: HashCheck,
	},
	"clean": {
		Call: "clean", Args: "folder", Kind: Clean,
		Flags: "stale",
	},
	"count": {
		Call: "count --json --width $in", Args: "in", Kind: Document,
	},
	"headers": {
		Call: "headers --just-names $inputs", Args: "inputs", Kind: Names,
		Flags: "union",
	},
	"sniff": {
		Call: "sniff --json $in", Args: "in", Kind: Document,
		Flags: "delimiter=",
	},
	"sniff mime": {
		Call: "sniff --json --just-mime $in", Args: "in", Kind: Mime,
	},
	"sortcheck": {
		Call: "sortcheck --json $in", Args: "in", Kind: SortCheck,
		Flags: "select=",
	},
	"flatten": {
		Call: "flatten $in", Args: "in", Kind: Plain,
	},
	"table": {
		Call: "table $in", Args: "in out", Kind: Text,
		Flags: "align=",
	},
	"fmt": {
		Call: "fmt $in", Args: "in out", Kind: Text,
		Flags: "out-delimiter= crlf quote-always",
	},
	"input": {
		Call: "input $in", Args: "in out", Kind: CSV,
		Flags: "delimiter= skip-lines= auto-skip trim-fields",
	},
	"index": {
		Call: "index $in", Args: "in out", Kind: Index,
	},
	"fixedwidth": {
		Call: "fixedwidth $in", Args: "in out", Kind: CSV,
		Flags: "widths=",
	},
}
