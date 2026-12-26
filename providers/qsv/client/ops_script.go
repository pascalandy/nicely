package client

var scripts = map[string]Op{
	"sqlp": {
		Call: "sqlp --quiet $inputs $sql", Args: "sql inputs", Kind: Rows,
	},
	"sqlp export": {
		Call: "sqlp --quiet --format=$format $inputs $sql", Args: "sql format out inputs", Kind: SQL,
	},
	"luau map": {
		Call: "luau map --begin=$?begin $columns $script $in", Args: "columns script in out begin", Kind: CSV,
		Keep: true,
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
		Call: "template --template=$template $in", Args: "in template out", Kind: Text,
	},
	"template files": {
		Call: "template --outsubdir-size=65535 --template=$template $in $dir", Args: "in template folder", Kind: Folder,
	},
	"pivotp": {
		Call: "pivotp --quiet --index=$index --values=$values --agg=$agg $columns $in", Args: "columns in index values agg out", Kind: CSV,
	},
	"pivotp group": {
		Call: "pivotp --quiet --index=$index --values=$values --agg=$agg $in", Args: "in index values agg out", Kind: CSV,
	},
	"timebucketp": {
		Call: "timebucketp --quiet --index=$index --every=$every --agg=$agg $in", Args: "in index every agg out", Kind: CSV,
	},
	"timebucketp rolling": {
		Call: "timebucketp --quiet --rolling --index=$index --period=$period --agg=$agg $in", Args: "in index period agg out", Kind: CSV,
	},
}
