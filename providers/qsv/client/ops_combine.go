package client

var combine = map[string]Op{
	"cat rows": {
		Call: "cat rows $inputs", Args: "out inputs", Kind: CSV,
		Flags: "flexible",
	},
	"cat rowskey": {
		Call: "cat rowskey $inputs", Args: "out inputs", Kind: CSV,
		Flags: "group= group-name=",
	},
	"cat columns": {
		Call: "cat columns $inputs", Args: "out inputs", Kind: CSV,
		Flags: "pad",
	},
	"join": {
		Call: "join $columns1 $in1 $columns2 $in2", Args: "columns1 in1 columns2 in2 out", Kind: CSV,
		Flags: "left left-anti left-semi right right-anti right-semi full ignore-case ignore-leading-zeros nulls",
	},
	"join cross": {
		Call: "join --cross 1 $in1 1 $in2", Args: "in1 in2 out", Kind: CSV,
	},
	"joinp": {
		Call: "joinp --quiet $columns1 $in1 $columns2 $in2", Args: "columns1 in1 columns2 in2 out", Kind: CSV,
		Flags: "left left-anti left-semi right right-anti right-semi full coalesce filter-left= filter-right= validate= sql-filter= ignore-case ignore-leading-zeros",
	},
	"joinp cross": {
		Call: "joinp --cross $in1 $in2", Args: "in1 in2 out", Kind: CSV,
	},
	"joinp where": {
		Call: "joinp --quiet --non-equi=$expression $in1 $in2", Args: "expression in1 in2 out", Kind: CSV,
	},
	"joinp asof": {
		Call: "joinp --quiet --asof $columns1 $in1 $columns2 $in2", Args: "columns1 in1 columns2 in2 out", Kind: CSV,
		Flags: "strategy= tolerance= allow-exact-matches",
	},
	"diff": {
		Call: "diff $in1 $in2", Args: "in1 in2 out", Kind: CSV,
		Flags: "key= sort-columns= drop-equal-fields drop-equal-columns",
	},
	"partition": {
		Call: "partition $column $dir $in", Args: "column in folder", Kind: Folder,
		Flags: "filename= prefix-length= drop",
	},
	"split": {
		Call: "split --quiet $dir $in", Args: "in folder", Kind: Folder,
		Flags: "size= chunks= kb-size= filename= pad=",
	},
}
