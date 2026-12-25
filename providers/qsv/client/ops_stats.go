package client

var statistics = map[string]Op{
	"stats": {
		Call: "stats --force $in", Args: "in", Kind: Rows,
		Flags: "select= everything infer-dates",
	},
	"frequency": {
		Call: "frequency --force $in", Args: "in", Kind: Rows,
		Flags: "select= limit=",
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
		Call: "pragmastat --standalone $in", Args: "in", Kind: Rows,
		Flags: "select=",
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
		Flags: "add-vocab=",
	},
	"denull apply": {
		Call: "denull --apply $in", Args: "in out", Kind: CSV,
		Flags: "add-vocab=",
		Keep:  true,
	},
	"schema json": {
		Call: "schema --stdout $in", Args: "in out", Kind: JSON,
		Flags: "strict-formats",
	},
	"schema polars": {
		Call: "schema --polars $in", Args: "in out", Kind: JSON,
		Side: ".pschema.json",
	},
	"profile": {
		Call: "profile $in", Args: "in out", Kind: JSON,
	},
	"synthesize": {
		Call: "synthesize $in", Args: "in out", Kind: Synth,
		Flags: "rows= seed=",
	},
	"synthesize fit": {
		Call: "synthesize --rows=1 --save-model=$result $in", Args: "in out", Kind: JSON,
	},
	"synthesize model": {
		Call: "synthesize --model=$@model", Args: "model out", Kind: Synth,
		Flags: "rows=",
	},
	"scoresql": {
		Call: "scoresql --json --quiet $inputs $sql", Args: "sql inputs", Kind: Document,
	},
}
