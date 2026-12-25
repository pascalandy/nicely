package client

var combine = map[string]Op{
	"cat rows": {
		Call: "cat rows $inputs", Args: "out inputs", Kind: CSV,
	},
	"cat rowskey": {
		Call: "cat rowskey $inputs", Args: "out inputs", Kind: CSV,
		Flags: "group=",
	},
	"cat columns": {
		Call: "cat columns $inputs", Args: "out inputs", Kind: CSV,
	},
	"join": {
		Call: "join $columns1 $in1 $columns2 $in2", Args: "columns1 in1 columns2 in2 out", Kind: CSV,
		Flags: "type*",
	},
	"join cross": {
		Call: "join --cross 1 $in1 1 $in2", Args: "in1 in2 out", Kind: CSV,
	},
	"joinp": {
		Call: "joinp --quiet $columns1 $in1 $columns2 $in2", Args: "columns1 in1 columns2 in2 out", Kind: CSV,
		Flags: "type*",
	},
	"joinp cross": {
		Call: "joinp --cross $in1 $in2", Args: "in1 in2 out", Kind: CSV,
	},
	"joinp where": {
		Call: "joinp --quiet --non-equi=$expression $in1 $in2", Args: "expression in1 in2 out", Kind: CSV,
	},
	"joinp asof": {
		Call: "joinp --quiet --asof $columns1 $in1 $columns2 $in2", Args: "columns1 in1 columns2 in2 out", Kind: CSV,
	},
	"diff": {
		Call: "diff $in1 $in2", Args: "in1 in2 out", Kind: CSV,
		Flags: "key=",
	},
	"partition": {
		Call: "partition $column $dir $in", Args: "column in folder", Kind: Folder,
	},
	"split": {
		Call: "split --quiet --size=$size $dir $in", Args: "in size folder", Kind: Folder,
	},
}
