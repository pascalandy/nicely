package client

var statistics = map[string]Op{
	"stats": {
		Call: "stats --force --select=$?select $in", Args: "in select", Kind: Rows,
		Flags: "everything",
	},
	"frequency": {
		Call: "frequency --force --select=$?select $in", Args: "in select", Kind: Rows,
		Flags: "limit=",
	},
	"moarstats": {
		Call: "moarstats --force $in", Args: "in out", Kind: CSV,
		Flags: "advanced",
	},
	"moarstats bivariate": {
		Call: "moarstats --force --bivariate $in", Args: "in out", Kind: CSV,
		Side: ".stats.bivariate.csv",
	},
	"pragmastat": {
		Call: "pragmastat --standalone --select=$?select $in", Args: "in select", Kind: Rows,
	},
	"pragmastat pairs": {
		Call: "pragmastat --twosample $in", Args: "in", Kind: Rows,
	},
	"pragmastat test": {
		Call: "pragmastat --compare1=$thresholds $in", Args: "thresholds in", Kind: Rows,
	},
	"pragmastat testpairs": {
		Call: "pragmastat --compare2=$thresholds $in", Args: "thresholds in", Kind: Rows,
	},
	"denull report": {
		Call: "denull $in", Args: "in", Kind: Rows,
	},
	"denull apply": {
		Call: "denull --apply $in", Args: "in out", Kind: CSV,
		Keep: true,
	},
	"schema json": {
		Call: "schema --stdout $in", Args: "in out", Kind: JSON,
	},
	"schema polars": {
		Call: "schema --polars $in", Args: "in out", Kind: JSON,
		Side: ".pschema.json",
	},
	"profile": {
		Call: "profile $in", Args: "in out", Kind: JSON,
	},
	"synthesize": {
		Call: "synthesize --rows=$rows $in", Args: "in rows out", Kind: Synth,
		Flags: "seed=",
	},
	"synthesize fit": {
		Call: "synthesize --rows=1 --save-model=$result $in", Args: "in out", Kind: JSON,
	},
	"synthesize model": {
		Call: "synthesize --model=$@model", Args: "model out", Kind: Synth,
	},
	"scoresql": {
		Call: "scoresql --json --quiet $inputs $sql", Args: "sql inputs", Kind: Document,
	},
}
