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
		Call: "datefmt --formatstr=$?formatstr $columns $in", Args: "columns in out formatstr", Kind: CSV,
		Keep: true,
	},
	"edit": {
		Call: "edit $in $column $row $value", Args: "in column row value out", Kind: CSV,
		Keep: true,
	},
	"enum": {
		Call: "enum $in", Args: "in out", Kind: CSV,
		Flags: "constant= hash= kind*",
		Keep:  true,
	},
	"fill": {
		Call: "fill --groupby=$?groupby $columns $in", Args: "columns in out groupby", Kind: CSV,
		Flags: "default=",
		Keep:  true,
	},
	"pseudo": {
		Call: "pseudo $column $in", Args: "column in out", Kind: CSV,
		Keep: true,
	},
	"replace": {
		Call: "replace --not-one --select=$?select $pattern $replacement $in", Args: "pattern replacement in out select", Kind: CSV,
		Flags: "match*",
		Keep:  true,
	},
	"safenames rename": {
		Call: "safenames $in", Args: "in out", Kind: CSV,
		Keep: true,
	},
	"safenames check": {
		Call: "safenames --mode=j $in", Args: "in", Kind: Document,
	},
	"rename": {
		Call: "rename $headers $in", Args: "headers in out", Kind: CSV,
	},
	"select": {
		Call: "select $columns $in", Args: "columns in out", Kind: CSV,
		Keep: true,
	},
}
