package client

var scripts = map[string]Op{
	"sqlp": {
		Call: "sqlp --quiet $inputs $sql", Args: "sql inputs", Kind: Rows,
		Flags: "try-parsedates",
	},
	"sqlp export": {
		Call: "sqlp --quiet --format=$format $inputs $sql", Args: "sql format out inputs", Kind: SQL,
		Flags: "compression=",
	},
	"luau map": {
		Call: "luau map $columns $script $in", Args: "columns script in out", Kind: CSV,
		Flags: "begin= remap",
		Keep:  true,
	},
	"luau filter": {
		Call: "luau filter $script $in", Args: "script in out", Kind: CSV,
	},
	"foreach": {
		Call: "foreach --dry-run=false $column $command $in", Args: "column command in out", Kind: Text,
		Flags:   "unify",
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
		Flags: "template= template-file@ outfilename=",
	},
	"pivotp": {
		Call: "pivotp --quiet --index=$index --values=$values --agg=$agg $columns $in", Args: "columns in index values agg out", Kind: CSV,
		Flags: "grand-total",
	},
	"pivotp group": {
		Call: "pivotp --quiet --index=$index $in", Args: "in index out", Kind: CSV,
		Flags: "values= agg=",
	},
	"timebucketp": {
		Call: "timebucketp --quiet --index=$index --every=$every $in", Args: "in index every out", Kind: CSV,
		Flags: "by= agg= fill-gaps",
	},
	"timebucketp rolling": {
		Call: "timebucketp --quiet --rolling --index=$index --period=$period $in", Args: "in index period out", Kind: CSV,
		Flags: "agg=",
	},
}
