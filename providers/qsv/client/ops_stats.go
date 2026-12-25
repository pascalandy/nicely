package client

var statistics = map[string]Op{
	"stats": {
		Call: "stats --force $in", Args: "in", Kind: Rows,
		Flags: "select= everything typesonly infer-boolean mode cardinality median mad quartiles percentiles percentile-list= infer-dates dates-whitelist= prefer-dmy nulls round= weight=",
	},
	"frequency": {
		Call: "frequency --force $in", Args: "in", Kind: Rows,
		Flags: "select= limit= asc no-other no-nulls ignore-case rank-strategy= weight=",
	},
	"moarstats": {
		Call: "moarstats --force $in", Args: "in out", Kind: CSV,
		Flags: "advanced round= stats-options= use-percentiles",
	},
	"moarstats bivariate": {
		Call: "moarstats --force --bivariate $in", Args: "in out", Kind: CSV,
		Flags: "bivariate-stats=",
		Side:  ".stats.bivariate.csv",
	},
	"pragmastat": {
		Call: "pragmastat --standalone $in", Args: "in", Kind: Rows,
		Flags: "select= misrate= round= no-bounds subsample= seed=",
	},
	"pragmastat pairs": {
		Call: "pragmastat --twosample $in", Args: "in", Kind: Rows,
		Flags: "select=",
	},
	"pragmastat test": {
		Call: "pragmastat --compare1=$thresholds $in", Args: "thresholds in", Kind: Rows,
		Flags: "select=",
	},
	"pragmastat testpairs": {
		Call: "pragmastat --compare2=$thresholds $in", Args: "thresholds in", Kind: Rows,
		Flags: "select=",
	},
	"denull report": {
		Call: "denull $in", Args: "in", Kind: Rows,
		Flags: "select= vocab= add-vocab= max-distinct= all-columns",
	},
	"denull apply": {
		Call: "denull --apply $in", Args: "in out", Kind: CSV,
		Flags: "select= add-vocab=",
		Keep:  true,
	},
	"schema json": {
		Call: "schema --stdout $in", Args: "in out", Kind: JSON,
		Flags: "enum-threshold= ignore-case strict-dates strict-formats pattern-columns= dates-whitelist=",
	},
	"schema polars": {
		Call: "schema --polars $in", Args: "in out", Kind: JSON,
		Side: ".pschema.json",
	},
	"profile": {
		Call: "profile $in", Args: "in out", Kind: JSON,
		Flags: "spec@ initial-context@ no-projection no-ckan profile=",
	},
	"synthesize": {
		Call: "synthesize $in", Args: "in out", Kind: Synth,
		Flags: "rows= seed= format= min-count=",
	},
	"synthesize fit": {
		Call: "synthesize --rows=1 --save-model=$result $in", Args: "in out", Kind: JSON,
		Flags: "seed= min-count=",
	},
	"synthesize model": {
		Call: "synthesize --model=$@model", Args: "model out", Kind: Synth,
		Flags: "rows= seed= format=",
	},
	"scoresql": {
		Call: "scoresql --json --quiet $inputs $sql", Args: "sql inputs", Kind: Document,
	},
}
