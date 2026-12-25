package client

// verbsThird holds the verbs from sort to utf8-to-latin1, as Verb describes them.
var verbsThird = []Verb{
	{Name: "sort", Flags: []string{
		"by sort %s",
		"sort-fields-first -b",
	}},
	{Name: "sort-within-records", Flags: []string{
		"field-pattern -r %s",
		"recursive -r",
	}},
	{Name: "sparkline", Flags: []string{
		"fields -f %s",
	}},
	{Name: "sparsify", Flags: []string{
		"value -s %s",
	}},
	{Name: "split", Flags: []string{
		"size -n %s",
		"parts -m %s",
		"group-by -g %s",
		"output-dir -",
		"prefix --prefix %s",
	}},
	{Name: "ssub", Args: 2, Flags: []string{
		"fields -f %s",
		"field-pattern -r -f %s",
		"all -a",
	}},
	{Name: "stats1", Flags: []string{
		"statistics -a %s",
		"fields -f %s",
		"field-pattern --fr %s",
		"group-by -g %s",
		"window -w %s",
	}},
	{Name: "stats2", Flags: []string{
		"statistics -a %s",
		"fields -f %s",
		"group-by -g %s",
		"fit --fit",
	}},
	{Name: "step", Flags: []string{
		"steppers -a %s",
		"fields -f %s",
		"group-by -g %s",
		"weights -d %s",
	}},
	{Name: "sub", Args: 2, Flags: []string{
		"fields -f %s",
		"field-pattern -r -f %s",
		"all -a",
	}},
	{Name: "summary", Flags: []string{
		"statistics -a %s",
		"exclude -x %s",
		"all --all",
		"transpose --transpose",
	}},
	{Name: "surv", Flags: []string{
		"duration -d %s",
		"status -s %s",
	}},
	{Name: "tac"},
	{Name: "tail", Flags: []string{
		"count -n %s",
		"start -n +%s",
		"group-by -g %s",
	}},
	{Name: "tee"},
	{Name: "template", Flags: []string{
		"fields -f %s",
		"template-file -t %s",
		"fill --fill-with %s",
	}},
	{Name: "termcvt", Aux: true, Flags: []string{
		"mode --%s",
	}},
	{Name: "top", Flags: []string{
		"fields -f %s",
		"count -n %s",
		"group-by -g %s",
		"smallest --min",
		"whole-records -a",
	}},
	{Name: "unflatten", Flags: []string{
		"separator -s %s",
	}},
	{Name: "unhex", Aux: true},
	{Name: "uniq", Flags: []string{
		"fields -g %s",
		"exclude -x %s",
		"all -a",
		"counts -c",
		"distinct-only -n",
	}},
	{Name: "unspace", Flags: []string{
		"fill -f %s",
	}},
	{Name: "unsparsify", Flags: []string{
		"fields -f %s",
		"fill --fill-with %s",
		"from-header --from-header",
		"ragged main --allow-ragged-csv-input",
	}},
	{Name: "utf8-to-latin1"},
}
