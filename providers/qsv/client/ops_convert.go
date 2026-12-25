package client

var conversions = map[string]Op{
	"excel": {
		Call: "excel --quiet $in", Args: "in out", Kind: Excel,
		Flags: "sheet= range= date-format=",
	},
	"excel sheets": {
		Call: "excel --metadata=j $in", Args: "in", Kind: Document,
	},
	"geoconvert": {
		Call: "geoconvert $in $from $to", Args: "in from to out", Kind: Geo,
		Flags: "latitude= longitude= geometry=",
	},
	"json": {
		Call: "json $in", Args: "in out", Kind: CSV,
		Flags: "jaq=",
	},
	"jsonl": {
		Call: "jsonl $in", Args: "in out", Kind: CSV,
		Flags: "ignore-errors",
	},
	"tojsonl": {
		Call: "tojsonl --quiet $in", Args: "in out", Kind: JSONL,
	},
	"readstat": {
		Call: "readstat $in", Args: "in out", Kind: CSV,
		Flags: "value-labels",
	},
	"readstat variables": {
		Call: "readstat --metadata=json $in", Args: "in", Kind: List,
	},
	"writestat": {
		Call: "writestat $in", Args: "in out", Kind: Stat,
		Flags: "dictionary@",
	},
	"snappy compress": {
		Call: "snappy compress --quiet $in", Args: "in out", Kind: Snappy,
	},
	"snappy decompress": {
		Call: "snappy decompress --quiet $in", Args: "in out", Kind: Any,
	},
	"snappy check": {
		Call: "snappy check $in", Args: "in", Kind: SnapCheck,
	},
	"snappy validate": {
		Call: "snappy validate $in", Args: "in", Kind: SnapCheck,
	},
	"to parquet": {
		Call: "to parquet --quiet $dir $in", Args: "in out", Kind: Parquet,
		Flags: "all-strings",
	},
	"to xlsx": {
		Call: "to xlsx --quiet $out $inputs", Args: "out inputs", Kind: XLSX,
		Flags: "all-strings",
	},
	"to ods": {
		Call: "to ods --quiet $out $inputs", Args: "out inputs", Kind: ODS,
	},
	"to sqlite": {
		Call: "to sqlite --quiet $out $inputs", Args: "out inputs", Kind: SQLite,
		Flags: "all-strings",
	},
	"to sqlitedump": {
		Call: "to sqlite --dump --quiet $out $inputs", Args: "out inputs", Kind: Text,
	},
	"to postgresdump": {
		Call: "to postgres --dump --quiet $out $inputs", Args: "out inputs", Kind: Text,
	},
	"to datapackage": {
		Call: "to datapackage --quiet $out $inputs", Args: "out inputs", Kind: JSON,
	},
}
