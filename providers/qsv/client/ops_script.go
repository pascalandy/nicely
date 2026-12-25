package client

var scripts = map[string]Op{
	"sqlp": {
		Call: "sqlp --quiet $inputs $sql", Args: "sql inputs", Kind: Rows,
		Flags: "try-parsedates rnull-values= ignore-errors infer-len=",
	},
	"sqlp export": {
		Call: "sqlp --quiet $inputs $sql", Args: "sql out inputs", Kind: SQL,
		Flags: "format= try-parsedates date-format= float-precision= wnull-value= compression= statistics",
	},
	"luau map": {
		Call: "luau map $columns $script $in", Args: "columns script in out", Kind: CSV,
		Flags: "begin= remap colindex no-globals",
		Keep:  true,
	},
	"luau filter": {
		Call: "luau filter $script $in", Args: "script in out", Kind: CSV,
		Flags: "begin= colindex no-globals",
	},
	"foreach": {
		Call: "foreach --dry-run=false $column $command $in", Args: "column command in out", Kind: Text,
		Flags:   "unify new-column=",
		NoTrial: true,
	},
	"foreach plan": {
		Call: "foreach --dry-run=true $column $command $in", Args: "column command in out", Kind: Text,
	},
	"template": {
		Call: "template $in", Args: "in out", Kind: Text,
		Flags: "template= template-file@ globals-json@",
	},
	"template files": {
		Call: "template --outsubdir-size=65535 $in $dir", Args: "in folder", Kind: Folder,
		Flags: "template= template-file@ globals-json@ outfilename=",
	},
	"pivotp": {
		Call: "pivotp --quiet $columns $in", Args: "columns in out", Kind: CSV,
		Flags: "index= values= agg= sort-columns grand-total subtotal total-label=",
	},
	"pivotp group": {
		Call: "pivotp --quiet $in", Args: "in out", Kind: CSV,
		Flags: "index= values= agg= grand-total",
	},
	"timebucketp": {
		Call: "timebucketp --quiet $in", Args: "in out", Kind: CSV,
		Flags: "index= every= period= offset= by= agg= label= closed= fill-gaps boundaries",
	},
	"timebucketp rolling": {
		Call: "timebucketp --quiet --rolling $in", Args: "in out", Kind: CSV,
		Flags: "index= period= by= agg=",
	},
}
