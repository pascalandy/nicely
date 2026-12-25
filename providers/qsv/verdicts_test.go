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
		{"unknown sheet", `echo '{"sheet_count":1,"sheet":[{"name":"a","row_count":1}]}'`, "excel", []string{"in", "out"}, map[string]string{"sheet": "b"}, client.CodeInvalidRequest},
		{"folder that holds a result", "for a in \"$@\"; do case \"$a\" in */out) printf 'a\\n1\\n' > \"$a/kept\";; esac; done", "split", []string{"in", "1", "."}, nil, contract.ConfirmationRequired},
		{"folder without a parent", good, "split", []string{"in", "1", "nope/new"}, nil, contract.UsageInvalid},
		{"answers without a response", good, "describegpt process", []string{"in", "phases", "tags", "out"}, nil, client.CodeInvalidInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeQSV(t, tc.fake)
			dir := t.TempDir()
			put(t, dir, "in", "a\n1\n")
			put(t, dir, "kept", "old\n")
			put(t, dir, "all.infile-list", "in\n")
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

// TestRunVerdicts covers the ends that only a run or a reading command has.
func TestRunVerdicts(t *testing.T) {
	for _, tc := range []struct {
		name, fake, command string
		args                []string
		flags               map[string]string
		code                contract.Code
		exit                contract.ExitCode
	}{
		{"script that fails", good + "; echo 'Luau errors encountered: 1' >&2; exit 1", "luau filter", []string{"x", "in", "out"}, nil, client.CodeScriptFailed, contract.ExitRuntime},
		{"program that fails", says("1", "foreach: one or more child commands exited"), "foreach", []string{"a", "x", "in", "out"}, nil, client.CodeScriptFailed, contract.ExitRuntime},
		{"unknown exit", says("75", "boom"), "sort", []string{"in", "out"}, nil, contract.Runtime, contract.ExitRuntime},
		{"unknown text", says("1", "boom"), "stats", []string{"in"}, nil, contract.Runtime, contract.ExitRuntime},
		{"truncated CSV", `printf 'a\n1' > "$OUT"`, "sort", []string{"in", "out"}, nil, contract.Runtime, contract.ExitRuntime},
		{"open quote", `printf 'a\n"1\n' > "$OUT"`, "sort", []string{"in", "out"}, nil, contract.Runtime, contract.ExitRuntime},
		{"lost row", `if [ "$1" = count ]; then echo 2; else ` + good + "; fi", "reverse", []string{"in", "out"}, nil, contract.Runtime, contract.ExitRuntime},
		{"no result", "exit 0", "sort", []string{"in", "out"}, nil, contract.Runtime, contract.ExitRuntime},
		{"truncated JSON", `printf '{"a":'`, "schema json", []string{"in", "out"}, nil, contract.Runtime, contract.ExitRuntime},
		{"page without a chart", `printf '<!doctype html></html>' > "$OUT"`, "viz bar", []string{"in", "a", "a", "sum", "out.html"}, nil, contract.Runtime, contract.ExitRuntime},
		{"answer that is no JSON", "echo hello", "sniff", []string{"in"}, nil, contract.Runtime, contract.ExitRuntime},
		{"checksum list without a line", "exit 1", "blake3 check", []string{"in"}, nil, contract.Runtime, contract.ExitRuntime},
		{"deletion without force", "echo '[]'", "cache clear", nil, nil, contract.ConfirmationRequired, contract.ExitUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeQSV(t, tc.fake)
			dir := t.TempDir()
			put(t, dir, "in", "a\n1\n")
			t.Chdir(dir)
			out := run(t, tc.command, tc.args, tc.flags)
			if got := registry(t).Decide(out); got != (contract.Verdict{Lead: tc.code, Exit: tc.exit}) {
				t.Fatalf("got %+v: %+v", got, out.Errors)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 1 {
				t.Fatalf("%d entries remain", len(entries))
			}
		})
	}
}
