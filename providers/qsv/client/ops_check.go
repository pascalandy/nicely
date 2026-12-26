package client

var checks = map[string]Op{
	"validate csv": {
		Call: "validate --json $in", Args: "in", Kind: WellFormed,
	},
	"validate data": {
		Call: "validate --offline --quiet $in $@schema", Args: "in schema", Kind: Validate,
	},
	"validate split": {
		Call: "validate --offline --quiet $in $@schema", Args: "in schema folder", Kind: ValidSplit,
	},
	"validate schema": {
		Call: "validate schema --offline $@schema", Args: "schema", Kind: SchemaCheck,
	},
	"describegpt prepare": {
		Call: "describegpt --prepare-context --$phase $in", Args: "in phase out", Kind: JSON,
	},
	"describegpt process": {
		Call: "describegpt --process-response --$phase $in", Args: "in responses phase out", Kind: Text,
	},
	"describegpt forget": {
		Call: "describegpt --forget --$phase --model=$?model $in", Args: "in phase model", Kind: ModelForget,
	},
	"describegpt flush": {
		Call: "describegpt --flush-cache", Args: "", Kind: ModelDelete,
	},
}
