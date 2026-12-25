package client

// verbsFirst holds the verbs from altkv to head, as Verb describes them.
var verbsFirst = []Verb{
	{Name: "altkv"},
	{Name: "bar", Flags: []string{
		"fields -f %s",
		"low --lo %s",
		"high --hi %s",
	}},
	{Name: "bootstrap", Flags: []string{
		"count -n %s",
		"seed main --seed %s",
	}},
	{Name: "bootstrap-ci", Flags: []string{
		"fields -f %s",
		"statistics -a %s",
		"group-by -g %s",
		"confidence -c %s",
		"seed main --seed %s",
	}},
	{Name: "case", Flags: []string{
		"fields -f %s",
		"keys-only -k",
		"values-only -v",
		"upper -u",
		"lower -l",
		"title -t",
	}},
	{Name: "cat", Flags: []string{
		"number -n",
		"number-name -N %s",
		"start --start %s",
		"group-by -g %s",
		"file-name --filename",
		"delimiter main --ifs %s",
		"implicit-header main --implicit-csv-header",
		"decompress -",
		"output-delimiter main --ofs %s",
		"pair-separator main --ips %s",
		"output-pair-separator main --ops %s",
		"repeat-delimiter main --repifs",
		"line-ending main --ors %s",
		"headerless-output main --headerless-csv-output",
		"ragged main --allow-ragged-csv-input",
		"lazy-quotes main --lazy-quotes",
		"quote-all main --quote-all",
		"skip-comments main --skip-comments",
		"text-values main -S",
		"octal main -O",
		"number-format main --ofmt %s",
		"nesting-separator main --flatsep %s",
		"no-flatten main --no-auto-flatten",
		"no-unflatten main --no-auto-unflatten",
	}},
	{Name: "check", Flags: []string{
		"max-errors -n %s",
	}},
	{Name: "clean-whitespace", Flags: []string{
		"keys-only -k",
		"values-only -v",
	}},
	{Name: "count", Flags: []string{
		"group-by -g %s",
		"distinct-only -n",
		"count-name -o %s",
	}},
	{Name: "count-distinct", Flags: []string{
		"fields -f %s",
		"exclude -x %s",
		"distinct-only -n",
		"separate -u",
	}},
	{Name: "count-similar", Flags: []string{
		"group-by -g %s",
	}},
	{Name: "cut", Flags: []string{
		"fields -f %s",
		"ordered -o",
		"complement -x",
		"regex -r",
	}},
	{Name: "decimate", Flags: []string{
		"every -n %s",
		"group-by -g %s",
	}},
	{Name: "describe", Flags: []string{
		"max-values -n %s",
	}},
	{Name: "fill-down", Flags: []string{
		"fields -f %s",
		"all --all",
		"only-if-absent -a",
	}},
	{Name: "fill-empty", Flags: []string{
		"value -v %s",
	}},
	{Name: "filter", Args: 1, Flags: []string{
		"invert -x",
		"define -s %s",
		"seed main --seed %s",
	}},
	{Name: "flatten", Flags: []string{
		"fields -f %s",
	}},
	{Name: "format-values", Flags: []string{
		"integer-format -i %s",
		"float-format -f %s",
		"text-format -s %s",
	}},
	{Name: "fraction", Flags: []string{
		"fields -f %s",
		"group-by -g %s",
		"percent -p",
		"cumulative -c",
	}},
	{Name: "gap", Flags: []string{
		"every -n %s",
		"group-by -g %s",
	}},
	{Name: "grep", Args: 1, Flags: []string{
		"ignore-case -i",
		"invert -v",
		"values-only -a",
	}},
	{Name: "group-by", Flags: []string{
		"fields last %s",
	}},
	{Name: "group-like"},
	{Name: "gsub", Args: 2, Flags: []string{
		"fields -f %s",
		"field-pattern -r -f %s",
		"all -a",
	}},
	{Name: "having-fields", Flags: []string{
		"at-least --at-least %s",
		"which-are --which-are %s",
		"at-most --at-most %s",
		"any-matching --any-matching %s",
	}},
	{Name: "head", Flags: []string{
		"count -n %s",
		"group-by -g %s",
	}},
}
