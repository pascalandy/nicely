package qsv

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/qsv/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

const geoStores = `echo '{"provider":"x","exists":true,"entry_count":1}'`

// TestPlannedDeletion names the entries of the caller and the source that the run would add.
func TestPlannedDeletion(t *testing.T) {
	fakeQSV(t, `echo '[{"logical_name":"k"}]'`)
	out := run(t, "cache clear", []string{put(t, t.TempDir(), "in.csv", "a\n1\n")}, map[string]string{"dry-run": "true"})
	data, _ := out.Data.(map[string]any)
	if names, _ := data["cached"].([]string); len(out.Errors) != 0 || strings.Join(names, " ") != "k in.csv" {
		t.Fatalf("got %+v", out)
	}
}

// TestValidateCSV gives the report of a bad file, which qsv writes on stderr.
func TestValidateCSV(t *testing.T) {
	dir := t.TempDir()
	in, cut := put(t, dir, "in.csv", "a\n1\n"), put(t, dir, "cut.csv", "a\n\"1")
	for _, tc := range []struct{ fake, path, problem string }{
		{`echo '{"num_records":1,"fields":["a"]}'`, in, ""},
		{`echo '{"num_records":1,"fields":["a"]}'`, cut, "looks cut"},
		{says("1", `{"errors":[{"detail":"CSV error: x"}]}`), in, "CSV error: x"},
	} {
		fakeQSV(t, tc.fake)
		out := run(t, "validate csv", []string{tc.path}, nil)
		data, _ := out.Data.(map[string]any)
		problem, _ := data["problem"].(string)
		if len(out.Errors) != 0 || data["passed"] != (tc.problem == "") || !strings.Contains(problem, tc.problem) {
			t.Errorf("%s: got %+v", tc.problem, out)
		}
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
		{"cut Avro result", `if [ "$1" = count ]; then exit 1; fi; ` + good, "sqlp export", []string{"x", "avro", "out", "in"}, nil, contract.Runtime, contract.ExitRuntime},
		{"cut Arrow result", `if [ "$1" = sqlp ] && [ -s "$OUT" ]; then exit 1; fi; ` + good + `; case "$*" in *read_ipc*) exit 1;; esac`, "sqlp export", []string{"x", "arrow", "out", "in"}, nil, contract.Runtime, contract.ExitRuntime},
		{"cut SVG", `printf '<svg><g>' > "$OUT"`, "geoconvert", []string{"in", "csv", "svg", "out", "a"}, nil, contract.Runtime, contract.ExitRuntime},
		{"other words of clean", "echo hello", "clean", []string{"."}, nil, contract.Runtime, contract.ExitRuntime},
		{"cut list of clean", "echo 'would remove: ./a (1 bytes)'", "clean", []string{"."}, nil, contract.Runtime, contract.ExitRuntime},
		{"other words of geokeys", "echo hello", "viz geokeys", []string{"in", "a", "in"}, nil, contract.Runtime, contract.ExitRuntime},
		{"other words of forget", "echo hello >&2", "describegpt forget", []string{"in", "tags"}, nil, contract.Runtime, contract.ExitRuntime},
		{"remote schema", says("1", "Resource x: Retrieval is disabled, cannot fetch x"), "validate schema", []string{"in"}, nil, client.CodeNetworkRefused, contract.ExitUsage},
		{"cache without an answer", "exit 1", "cache add", []string{"in", "k"}, nil, contract.Runtime, contract.ExitRuntime},
		{"clear without force", "echo '[]'", "cache clear", nil, nil, contract.ConfirmationRequired, contract.ExitUsage},
		{"clear with a source and without force", `case "$QSV_CACHE_DIR $*" in */tmp\ *) ;; *--name=*) echo x > seeded;; esac; echo '[]'`, "cache clear", []string{"in"}, nil, contract.ConfirmationRequired, contract.ExitUsage},
		{"wrong age with a source and force", `case "$*" in *cache-prune*) echo "invalid --older-than value 'x'" >&2; exit 1;; esac; case "$QSV_CACHE_DIR" in */tmp) ;; *) echo x > seeded;; esac; echo '[]'`, "cache prune", []string{"x", "in"}, map[string]string{"force": "true"}, client.CodeInvalidRequest, contract.ExitUsage},
		{"prune without force", "echo '[]'", "cache prune", []string{"1"}, nil, contract.ConfirmationRequired, contract.ExitUsage},
		{"geocache clear without force", geoStores, "geocache clear", nil, nil, contract.ConfirmationRequired, contract.ExitUsage},
		{"geocache prune without force", geoStores, "geocache prune", []string{"1"}, nil, contract.ConfirmationRequired, contract.ExitUsage},
		{"flush without force", "exit 0", "describegpt flush", nil, nil, contract.ConfirmationRequired, contract.ExitUsage},
		{"forget without force", "echo 'Removed the cached Tags answer' >&2", "describegpt forget", []string{"in", "tags"}, nil, contract.ConfirmationRequired, contract.ExitUsage},
		{"clean without force", "echo 'would remove: ./a (1 bytes)'; echo 'Dry-run: would remove 1 file(s), 1 bytes. Pass --force to delete.'", "clean", []string{"."}, nil, contract.ConfirmationRequired, contract.ExitUsage},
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
