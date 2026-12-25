package duckdb

import (
	"bytes"
	"compress/gzip"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/duckdb/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestFileGuard gives each answer of the parser about SQL that names a file. Only a SELECT that changes nothing passes.
func TestFileGuard(t *testing.T) {
	tree := func(node string) string { return `{"error":false,"statements":[` + node + `]}` }
	unsafe := refusal(client.CodeSQLUnsafe)
	for name, tc := range map[string]struct {
		parsed, views string
		want          contract.Verdict
	}{
		"SELECT":         {tree(`{"node":{"type":"SELECT_NODE","list":[{"type":"SET_OPERATION_NODE"}]}}`), "0", contract.Verdict{}},
		"COPY":           {`{"error":true,"error_type":"not implemented","error_message":"Only SELECT"}`, "0", unsafe},
		"syntax":         {`{"error":true,"error_type":"parser","error_message":"syntax error"}`, "0", refusal(client.CodeSQLInvalid)},
		"two statements": {tree(`{},{}`), "0", refusal(contract.UsageInvalid)},
		"COPY in WITH":   {tree(`{"node":{"type":"SELECT_NODE","map":[{"query_node":{"type":"COPY_QUERY_NODE"}}]}}`), "0", unsafe},
		"text as SQL":    {tree(`{"node":{"type":"SELECT_NODE","from":{"function_name":"JSON_execute_serialized_sql"}}}`), "0", unsafe},
		"text in query":  {tree(`{"node":{"type":"SELECT_NODE","from":{"function_name":"query"}}}`), "0", unsafe},
		"text in a view": {tree(`{"node":{"type":"SELECT_NODE"}}`), "1", unsafe},
	} {
		tool(t, `case "$all" in *json_serialize_sql*) echo '[{"J":`+tc.parsed+`}]'; exit 0;; *json_execute*) echo '[{"N":`+tc.views+`}]'; exit 0;; esac`)
		for _, path := range []string{"query", "export"} {
			dir := folder(t)
			call := find(t, path).call(t, dir)
			call.Lists = map[string][]string{"file": {dir + "/s.sql"}}
			if tc.want == (contract.Verdict{}) {
				if v, _ := run(t, call); v != tc.want {
					t.Errorf("%s of %s: %+v", path, name, v)
				}
				continue
			}
			refuses(t, call, tc.want, dir)
		}
	}
}

// TestSkippedLines gives a guess of duckdb that leaves out lines. A read warns, and an import refuses.
func TestSkippedLines(t *testing.T) {
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	if _, err := w.Write([]byte("a,b\n#3,4\n")); err != nil || w.Close() != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		guess, text, warning string
	}{
		"comment": {`"Quote":"\"","Comment":"#","SkipRows":0`, "a,b\n1,2\n#3,4\n", "lines: 1"},
		"packed":  {`"Quote":"(empty)","Comment":"#","SkipRows":0`, packed.String(), "lines: 1"},
		"ragged":  {`"Quote":"(empty)","Comment":"(empty)","SkipRows":3`, "a,b\n\n3\n4,5,6\n", "lines: 2"},
		"quote":   {`"Quote":"(empty)","Comment":"(empty)","SkipRows":0`, "a,b\n1,\"x\n", "never ends"},
		"blank":   {`"Quote":"(empty)","Comment":"(empty)","SkipRows":2`, "\n\na,b\n1,2\n", ""},
	} {
		tool(t, `case "$all" in *sniff_csv*) echo '[{"Delimiter":",",`+tc.guess+`}]'; exit 0;; esac`)
		dir := folder(t)
		file := "comment.csv"
		if name == "packed" {
			file = "QUOTE.CSV.GZ"
		}
		if err := os.WriteFile(file, []byte(tc.text), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"query", "export"} {
			call := find(t, path).call(t, dir)
			call.Lists = map[string][]string{"file": {file}}
			out := Provider.Handlers[call.Path](t.Context(), call)
			if len(out.Errors) > 0 || (tc.warning == "") != (len(out.Warnings) == 0) {
				t.Fatalf("%s of %s: %+v", path, name, out)
			}
			if tc.warning != "" && (out.Warnings[0].Code != client.CodeCSVSkipped || !strings.Contains(out.Warnings[0].Message, tc.warning)) {
				t.Errorf("%s of %s: %+v", path, name, out.Warnings)
			}
		}
		call := example{path: "import", args: []string{"$D/a.db", "$D/" + file, "t"}}.call(t, dir)
		if tc.warning != "" {
			refuses(t, call, refusal(client.CodeImportInvalid), dir)
		} else if v, _ := run(t, call); v.Exit != 0 {
			t.Errorf("import of %s: %+v", name, v)
		}
	}
}

// TestReasons checks that a message names the cause, and the file that has the fault.
func TestReasons(t *testing.T) {
	for said, want := range map[string]string{
		"Invalid Input Error: CSV Error on Line: 2\nOriginal Line: 1,Zo?\nInvalid unicode detected.\n": "Line: 2. Invalid unicode detected",
		"Data Corruption Error: Footer length error in file \"p.parquet\"":                             "p.parquet",
	} {
		tool(t, `case "$all" in *"SELECT a"*) printf '`+said+`\n' >&2; exit 1;; esac`)
		out := Provider.Handlers["duckdb query"](t.Context(), find(t, "query").call(t, folder(t)))
		if len(out.Errors) != 1 || out.Errors[0].Code != client.CodeSQLInvalid || !strings.Contains(out.Errors[0].Message, want) {
			t.Errorf("%+v", out.Errors)
		}
	}
}
