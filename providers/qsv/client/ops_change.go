package client

var change = map[string]Op{
	"apply operations": {
		Call: "apply operations $operations $columns $in", Args: "operations columns in out", Kind: CSV,
		Flags: "new-column= comparand= replacement= formatstr=",
		Keep:  true,
	},
	"apply emptyreplace": {
		Call: "apply emptyreplace --replacement=$replacement $columns $in", Args: "columns in replacement out", Kind: CSV,
		Keep: true,
	},
	"apply dynfmt": {
		Call: "apply dynfmt --formatstr=$formatstr --new-column=$new-column $in", Args: "in formatstr new-column out", Kind: CSV,
		Keep: true,
	},
	"apply calcconv": {
		Call: "apply calcconv --formatstr=$formatstr --new-column=$new-column $in", Args: "in formatstr new-column out", Kind: CSV,
		Keep: true,
	},
	"datefmt": {
		Call: "datefmt $columns $in", Args: "columns in out", Kind: CSV,
		Flags: "formatstr= new-column= prefer-dmy",
		Keep:  true,
	},
	"edit": {
		Call: "edit $in $column $row $value", Args: "in column row value out", Kind: CSV,
		Keep: true,
	},
	"enum": {
		Call: "enum $in", Args: "in out", Kind: CSV,
		Flags: "constant= copy= uuid4 hash=",
		Keep:  true,
	},
	"fill": {
		Call: "fill $columns $in", Args: "columns in out", Kind: CSV,
		Flags: "default= groupby=",
		Keep:  true,
	},
	"pseudo": {
		Call: "pseudo $column $in", Args: "column in out", Kind: CSV,
		Flags: "formatstr=",
		Keep:  true,
	},
	"replace": {
		Call: "replace --not-one $pattern $replacement $in", Args: "pattern replacement in out", Kind: CSV,
		Flags: "ignore-case literal select=",
		Keep:  true,
	},
	"safenames rename": {
		Call: "safenames $in", Args: "in out", Kind: CSV,
		Flags: "mode=",
		Keep:  true,
	},
	"safenames check": {
		Call: "safenames --mode=j $in", Args: "in", Kind: Document,
	},
	"rename": {
		Call: "rename $headers $in", Args: "headers in out", Kind: CSV,
		Flags: "pairwise no-headers",
	},
	"select": {
		Call: "select $columns $in", Args: "columns in out", Kind: CSV,
		Keep: true,
	},
}
