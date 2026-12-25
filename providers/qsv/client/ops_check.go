package client

var checks = map[string]Op{
	"validate csv": {
		Call: "validate --json $in", Args: "in", Kind: WellFormed,
	},
	"validate data": {
		Call: "validate --offline --quiet $in $@schema", Args: "in schema", Kind: Validate,
		Flags: "trim no-format-validation",
	},
	"validate split": {
		Call: "validate --offline --quiet $in $@schema", Args: "in schema folder", Kind: ValidSplit,
		Flags: "trim",
	},
	"validate schema": {
		Call: "validate schema --offline $@schema", Args: "schema", Kind: SchemaCheck,
	},
	"describegpt prepare": {
		Call: "describegpt --prepare-context $in", Args: "in out", Kind: JSON,
		Flags: "dictionary description tags num-tags= language=",
	},
	"describegpt process": {
		Call: "describegpt --process-response $in", Args: "in responses out", Kind: Text,
		Flags: "dictionary description tags format=",
	},
	"describegpt flush": {
		Call: "describegpt --flush-cache", Args: "", Kind: ModelDelete,
	},
}
