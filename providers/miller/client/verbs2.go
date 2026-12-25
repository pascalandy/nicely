package client

// verbsSecond holds the verbs from hex to skip-trivial-records, as Verb describes them.
var verbsSecond = []Verb{
	{Name: "hex", Aux: true, Flags: []string{
		"raw -r",
	}},
	{Name: "histogram", Flags: []string{
		"fields -f %s",
		"low --lo %s",
		"high --hi %s",
		"bins --nbins %s",
		"auto --auto",
		"sparkline -s",
	}},
	{Name: "join", Flags: []string{
		"left -f %s",
		"left-format --i%s",
		"on -j %s",
		"left-on -l %s",
		"right-on -r %s",
		"left-keep --lk %s",
		"unpaired-only --np",
		"unpaired-left --ul",
		"unpaired-right --ur",
	}},
	{Name: "json-parse", Flags: []string{
		"fields -f %s",
		"keep-invalid -k",
	}},
	{Name: "json-stringify", Flags: []string{
		"fields -f %s",
	}},
	{Name: "label", Flags: []string{
		"names last %s",
	}},
	{Name: "latin1-to-utf8"},
	{Name: "least-frequent", Flags: []string{
		"fields -f %s",
		"count -n %s",
	}},
	{Name: "lecat", Aux: true},
	{Name: "merge-fields", Flags: []string{
		"statistics -a %s",
		"fields -f %s",
		"collapse -c %s",
		"name -o %s",
		"keep-inputs -k",
	}},
	{Name: "most-frequent", Flags: []string{
		"fields -f %s",
		"count -n %s",
	}},
	{Name: "nest", Flags: []string{
		"explode --explode",
		"implode --implode",
		"values --values",
		"pairs --pairs",
		"across-records --across-records",
		"across-fields --across-fields",
		"field -f %s",
		"separator --nested-fs %s",
	}},
	{Name: "nothing"},
	{Name: "put", Args: 1, Flags: []string{
		"quiet -q",
		"define -s %s",
		"timezone main --tz %s",
		"seed main --seed %s",
	}},
	{Name: "rank", Flags: []string{
		"fields -f %s",
		"group-by -g %s",
	}},
	{Name: "regularize"},
	{Name: "remove-empty-columns"},
	{Name: "rename", Flags: []string{
		"names last %s",
		"regex -r",
		"global -g",
	}},
	{Name: "reorder", Flags: []string{
		"fields -f %s",
		"end -e",
		"before -b %s",
		"after -a %s",
	}},
	{Name: "repeat", Flags: []string{
		"count -n %s",
		"field -f %s",
	}},
	{Name: "reshape", Flags: []string{
		"fields -i %s",
		"field-pattern -r %s",
		"into -o %s",
		"split -s %s",
		"sort-new -S",
	}},
	{Name: "sample", Flags: []string{
		"count -k %s",
		"group-by -g %s",
		"seed main --seed %s",
	}},
	{Name: "sec2gmt", Flags: []string{
		"fields last %s",
		"decimals -%s",
		"unit --%s",
	}},
	{Name: "sec2gmtdate", Flags: []string{
		"fields last %s",
	}},
	{Name: "seqgen", Flags: []string{
		"name -f %s",
		"start --start %s",
		"stop --stop %s",
		"step --step %s",
	}},
	{Name: "shuffle", Flags: []string{
		"seed main --seed %s",
	}},
	{Name: "skip-trivial-records"},
}
