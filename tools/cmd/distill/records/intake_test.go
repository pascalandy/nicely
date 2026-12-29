package records

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestIntake(t *testing.T) {
	const valid = `format_version=1
contract_version=1
[[facts]]
kind="sourced"
statement="Writes a file."
source="sources/help"
revision="1"
read="Options"
[[facts]]
kind="inference"
statement="Local only."
[[facts]]
kind="unknown"
statement="Check retries."
id="retry-logic"
[[experiments]]
command="demo"
result="exit 1"
[[env_vars]]
name="_LANG2"
effect="locale"
handling="strip"
[[disabled_protections]]
feature="network-access"
reason="offline"
flag="--offline"
`
	check := func(data string, pass bool) {
		t.Helper()
		files := fstest.MapFS{"intake.toml": {Data: []byte(data)}, "sources/capture": {Data: []byte("output")}}
		ds := CheckIntake(files, map[string]bool{"sources/help": true})
		if pass != (len(ds) == 0) {
			t.Errorf("pass=%v, got %v for %s", pass, ds, data)
		}
	}
	check(valid, true)
	check(valid[strings.Index(valid, "[[facts]]"):], true)
	for _, source := range []string{"sources/help and sources/manual", "sources/capture", "manual section 5"} {
		check(strings.Replace(valid, "sources/help", source, 1), true)
	}
	for _, tc := range [][2]string{
		{"format_version=1", "format_version=2"},
		{"contract_version=1", ""},
		{"contract_version=1", "contract_version=0"},
		{"kind=", "other="},
		{"sourced", "opinion"},
		{"Writes a file.", "  "},
		{"sources/help", "sources/missing"},
		{"sources/help", "sources/../capture"},
		{"source=", "other="},
		{"revision=", "other="},
		{"read=", "other="},
		{"[[facts]]", "unexpected=true\n[[facts]]"},
		{"retry-logic", "Invalid"},
		{"command=", "other="},
		{"result=", "other="},
		{"_LANG2", "lang"},
		{"locale", " "},
		{"strip", "erase"},
		{"network-access", "Bad name"},
		{"reason=", "other="},
		{"flag=", "other="},
	} {
		check(strings.Replace(valid, tc[0], tc[1], 1), false)
	}
	for _, kind := range []string{"inference", "unknown"} {
		for _, field := range []string{"source", "revision", "read"} {
			check("[[facts]]\nkind='"+kind+"'\nstatement='x'\n"+field+"='x'", false)
		}
	}
	for _, kind := range []string{"inference", "sourced"} {
		check(strings.Replace(valid, `kind="`+kind+`"`, `kind="`+kind+"\"\nid='extra'", 1), false)
	}
	check("", false)
}
