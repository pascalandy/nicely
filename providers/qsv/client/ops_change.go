package client

var change = map[string]Op{
	"apply operations": {
		Call: "apply operations $operations $columns $in", Args: "operations columns in out", Kind: CSV,
		Flags: "new-column= rename= comparand= replacement= formatstr=",
		Keep:  true,
	},
	"apply emptyreplace": {
		Call: "apply emptyreplace $columns $in", Args: "columns in out", Kind: CSV,
		Flags: "replacement=",
		Keep:  true,
	},
	"apply dynfmt": {
		Call: "apply dynfmt $in", Args: "in out", Kind: CSV,
		Flags: "formatstr= new-column=",
		Keep:  true,
	},
	"apply calcconv": {
		Call: "apply calcconv $in", Args: "in out", Kind: CSV,
		Flags: "formatstr= new-column=",
		Keep:  true,
	},
	"datefmt": {
		Call: "datefmt $columns $in", Args: "columns in out", Kind: CSV,
		Flags: "formatstr= new-column= rename= prefer-dmy input-tz= output-tz= keep-zero-time ts-resolution=",
		Keep:  true,
	},
	"edit": {
		Call: "edit $in $column $row $value", Args: "in column row value out", Kind: CSV,
		Keep: true,
	},
	"enum": {
		Call: "enum $in", Args: "in out", Kind: CSV,
		Flags: "new-column= start= increment= constant= copy= uuid4 uuid7 hash=",
		Keep:  true,
	},
	"fill": {
		Call: "fill $columns $in", Args: "columns in out", Kind: CSV,
		Flags: "default= first backfill groupby=",
		Keep:  true,
	},
	"pseudo": {
		Call: "pseudo $column $in", Args: "column in out", Kind: CSV,
		Flags: "start= increment= formatstr=",
		Keep:  true,
	},
	"replace": {
		Call: "replace --not-one $pattern $replacement $in", Args: "pattern replacement in out", Kind: CSV,
		Flags: "ignore-case literal exact select= unicode",
		Keep:  true,
	},
	"safenames rename": {
		Call: "safenames $in", Args: "in out", Kind: CSV,
		Flags: "mode= reserved= prefix= collapse unicode",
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
		Flags: "sort random seed=",
		Keep:  true,
	},
}
