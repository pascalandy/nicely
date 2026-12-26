package qsv

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/qsv/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestRefusals checks that a run and its dry run give one verdict and change no file.
func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, fake, command string
		args                []string
		flags               map[string]string
		code                contract.Code
	}{
		{"missing input", good, "sort", []string{"nope", "out"}, nil, client.CodeFileNotFound},
		{"missing parent then ..", good, "sort", []string{"nope/../in", "out"}, nil, client.CodeFileNotFound},
		{"folder input", good, "sort", []string{"sub", "out"}, nil, contract.UsageInvalid},
		{"list of files", good, "cat rows", []string{"out", "all.infile-list"}, nil, contract.UsageInvalid},
		{"missing second file", good, "luau map", []string{"k", "x", "nope", "out"}, nil, client.CodeFileNotFound},
		{"occupied", good, "sort", []string{"in", "kept"}, nil, contract.ConfirmationRequired},
		{"output is input", good, "sort", []string{"in", "in"}, map[string]string{"force": "true"}, contract.UsageInvalid},
		{"output is a link to input", good, "sort", []string{"in", "alias"}, map[string]string{"force": "true"}, contract.UsageInvalid},
		{"no output folder", good, "sort", []string{"in", "nope/out"}, nil, contract.UsageInvalid},
		{"compressed output", good, "sort", []string{"in", "out.csv.sz"}, nil, contract.UsageInvalid},
		{"image of a chart", good, "viz bar", []string{"in", "a", "a", "sum", "out.png"}, nil, contract.UsageInvalid},
		{"empty result", `: > "$OUT"`, "sort", []string{"in", "out"}, nil, client.CodeEmptyOutput},
		{"damaged CSV", says("1", "csv error: CSV error: record 2"), "sort", []string{"in", "out"}, nil, client.CodeInvalidInput},
		{"unknown column", says("1", "Selector name x does not exist as a named header in"), "sort", []string{"in", "out"}, nil, client.CodeInvalidRequest},
		{"usage", says("2", "usage error: x"), "sort", []string{"in", "out"}, nil, client.CodeInvalidRequest},
		{"query", "printf 'Failed to execute query:\\nx\\n\\nERROR: y\\n' >&2; exit 1", "sqlp export", []string{"x", "csv", "out", "in"}, nil, client.CodeInvalidRequest},
		{"network", says("3", "network error: x"), "sort", []string{"in", "out"}, nil, client.CodeNetworkRefused},
		{"remote schema", says("1", "Cannot compile JSONschema. error: Resource x: Retrieval is disabled, cannot fetch x"), "sort", []string{"in", "out"}, nil, client.CodeNetworkRefused},
		{"remote table", says("1", "Polars error: ConnectionRefused"), "sort", []string{"in", "out"}, nil, client.CodeNetworkRefused},
		{"broken schema", says("1", "Cannot compile JSONschema. error: x"), "sort", []string{"in", "out"}, nil, client.CodeInvalidInput},
		{"template that fails", good + "; echo 'qsv template: 4 row(s) failed to render; see x' >&2", "template", []string{"in", "x", "out"}, nil, client.CodeInvalidRequest},
		{"not cached", says("1", "get: no cached entry named x"), "cache fetch", []string{"x", "out"}, nil, client.CodeNotCached},
		{"row out of range", good + "; echo 'Warning: row 9 not found; input passed through unchanged.' >&2", "edit", []string{"in", "a", "9", "x", "out"}, nil, client.CodeInvalidRequest},
		{"unknown column of a template", "echo a", "apply dynfmt", []string{"in", "{b}", "k", "out"}, nil, client.CodeInvalidRequest},
		{"error text in a cell", `if [ "$1" = headers ]; then echo a; else printf 'a,k\n1,ERROR: x\n' > "$OUT"; fi`, "apply calcconv", []string{"in", "{a} +", "k", "out"}, nil, client.CodeInvalidRequest},
		{"unknown sheet", `echo '{"sheet_count":1,"sheet":[{"name":"a","row_count":1}]}'`, "excel", []string{"in", "out", "b"}, nil, client.CodeInvalidRequest},
		{"folder that holds a result", "for a in \"$@\"; do case \"$a\" in */out) printf 'a\\n1\\n' > \"$a/kept\";; esac; done", "split", []string{"in", "1", "."}, nil, contract.ConfirmationRequired},
		{"folder without a parent", good, "split", []string{"in", "1", "nope/new"}, nil, contract.UsageInvalid},
		{"script that writes", good, "luau map", []string{"k", `qsv_writefile("x","y")`, "in", "out"}, nil, contract.UsageInvalid},
		{"script that opens the network", good, "luau filter", []string{`qsv_setenv("HTTP_PROXY", "")`, "in", "out"}, nil, contract.UsageInvalid},
		{"script that hides a name", good, "luau filter", []string{`getfenv()["qsv_".."writefile"]("x","y")`, "in", "out"}, nil, contract.UsageInvalid},
		{"first script that starts a program", good, "luau map", []string{"k", "1", "in", "out", `qsv_shellcmd("ls")`}, nil, contract.UsageInvalid},
		{"script file that writes", good, "luau map", []string{"k", "write.lua", "in", "out"}, nil, contract.UsageInvalid},
		{"named script file that writes", good, "luau map", []string{"k", "file:write.lua", "in", "out"}, nil, contract.UsageInvalid},
		{"query that writes", good, "sqlp export", []string{"/* a */ CoPy (select 1)\nTO 'kept'", "csv", "out", "in"}, nil, contract.UsageInvalid},
		{"query file that writes", good, "sqlp export", []string{"copy.sql", "csv", "out", "in"}, nil, contract.UsageInvalid},
		{"Avro query", good, "sqlp export", []string{"x", "csv", "out", "in.avro"}, nil, contract.UsageInvalid},
		{"cut quote", good, "sort", []string{"cut.csv", "out"}, nil, client.CodeInvalidInput},
		{"cut snappy file", `if [ "$1" = snappy ]; then echo 'failed to fill whole buffer' >&2; exit 1; fi; ` + good, "sort", []string{"in.csv.sz", "out"}, nil, client.CodeInvalidInput},
		{"cut quote in a snappy file", `if [ "$1 $2" = "snappy validate" ]; then exit 0; fi; if [ "$1 $2" = "snappy decompress" ]; then printf 'a\n"1' > "$OUT"; exit 0; fi; ` + good, "sort", []string{"in.csv.sz", "out"}, nil, client.CodeInvalidInput},
		{"cut Avro input", says("1", "io error: Failed to convert special format: avro-error: OutOfSpec"), "sort", []string{"in", "out"}, nil, client.CodeInvalidInput},
		{"other format", says("1", "io error: in is using an unsupported file format: xlsx"), "sort", []string{"in", "out"}, nil, client.CodeInvalidInput},
		{"key of several rows", `printf 'a,b\n1,2\n1,3\n' > "$OUT"`, "diff", []string{"in", "kept", "out"}, nil, client.CodeInvalidRequest},
		{"key outside the columns", `printf 'a,b\n1,2\n' > "$OUT"`, "diff", []string{"in", "kept", "out", "2"}, nil, client.CodeInvalidRequest},
		{"wrong age", says("1", "get: invalid --older-than value 'x'"), "cache prune", []string{"x"}, nil, client.CodeInvalidRequest},
		{"wrong age of answers", says("2", "usage error: Invalid --older-than value 'x'"), "geocache prune", []string{"x"}, nil, client.CodeInvalidRequest},
		{"cut Stata file", good, "readstat", []string{"cut.dta", "out"}, nil, client.CodeInvalidInput},
		{"cut workbook", says("1", "Xlsx error: Zip error: invalid Zip archive"), "excel", []string{"in", "out"}, nil, client.CodeInvalidInput},
		{"cut Parquet file", says("1", "ERROR: Polars error: parquet: File out of specification"), "sqlp export", []string{"x", "csv", "out", "in"}, nil, client.CodeInvalidInput},
		{"cached name", `echo '[{"logical_name":"k"}]'`, "cache add", []string{"in", "k"}, nil, contract.ConfirmationRequired},
		{"cached source", `echo '[{"logical_name":"k"}]'`, "cache ttl", []string{"k", "1", "in"}, nil, contract.UsageInvalid},
		{"answers without a response", good, "describegpt process", []string{"in", "phases", "tags", "out"}, nil, client.CodeInvalidInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeQSV(t, tc.fake)
			dir := t.TempDir()
			put(t, dir, "in", "a\n1\n")
			put(t, dir, "kept", "old\n")
			put(t, dir, "all.infile-list", "in\n")
			put(t, dir, "write.lua", `return qsv_writejson("x", {})`)
			put(t, dir, "copy.sql", "select 1;\ncopy (select 1) to 'kept'")
			put(t, dir, "in.avro", "x")
			put(t, dir, "in.csv.sz", "x")
			put(t, dir, "cut.csv", "a\n\"1")
			put(t, dir, "cut.dta", "<stata_dta>")
			put(t, dir, "phases", `{"phases":[{"kind":"Tags"}]}`)
			if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("in", filepath.Join(dir, "alias")); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			call := provider.Call{Path: "qsv " + tc.command, Args: tc.args, Flags: tc.flags, Printer: testPrinter(t)}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}
