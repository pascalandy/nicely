package yq

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/yq/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestReadingVerdicts(t *testing.T) {
	const missed = `echo "Error: no matches found" >&2; exit 1`
	for _, tc := range []struct {
		name, body, command string
		code                contract.Code
		exit                contract.ExitCode
	}{
		{"damaged input", fail1("Error: bad file 'in.yaml': cut"), "query", client.CodeInvalidInput, 2},
		{"syntax", fail1("Error: 1:5: lexer: invalid input text x"), "query", client.CodeInvalidExpression, 2},
		{"blocked operator", fail1("Error: env operations have been disabled"), "check", client.CodeInvalidExpression, 2},
		{"failed expression", fail1("Error: boom"), "inspect", client.CodeExpressionFailed, 2},
		{"value outside JSON", fail1("Error: json: error calling MarshalJSON for type x: y"), "query", client.CodeUnsupportedOutput, 2},
		{"unmatched message", "echo boom >&2; exit 1", "query", contract.Runtime, 1},
		{"unmatched exit", "echo 'Error: boom' >&2; exit 75", "query", contract.Runtime, 1},
		{"cut value", `printf '{"a":1}'`, "query", contract.Runtime, 1},
		{"value that is not JSON", `printf 'a: 1\0'`, "query", contract.Runtime, 1},
		{"check against its exit", `printf 'true\0'; ` + missed, "check", contract.Runtime, 1},
		{"check that passes without a result", "exit 0", "check", contract.Runtime, 1},
		{"unknown node report", "echo hello", "inspect", contract.Runtime, 1},
		{"unknown node key", `printf 'kind: ScalarNode\nnew: 1\n\n'`, "inspect", contract.Runtime, 1},
		{"no front matter", "exit 0", "front-matter query", client.CodeInvalidInput, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeYQ(t, "", tc.body)
			in := put(t, t.TempDir(), "in.yaml", "a: 1\n")
			out, got := decide(t, call(t, tc.command, []string{".", in}, nil))
			if got != (contract.Verdict{Lead: tc.code, Exit: tc.exit}) {
				t.Fatalf("got %+v: %+v", got, out.Errors)
			}
		})
	}
}

func TestSplit(t *testing.T) {
	dir := t.TempDir()
	in := put(t, dir, "in.yaml", "a: 1\n")
	fakeYQ(t, `a: 1\0a: 1\0`, `case "$*" in *--split-exp*) echo 'a: 1' > "$TMPDIR/split/0=x.ncly"; echo 'a: 1' > "$TMPDIR/split/1=y.ncly";; esac`)
	c := call(t, "split", []string{".", in, dir}, nil)
	out, _ := decide(t, c)
	if data, ok := out.Data.(fields); len(out.Errors) != 0 || !ok || data["count"] != 2 || data["complete"] != true {
		t.Fatalf("got %+v", out)
	}
	for _, name := range []string{"x.yaml", "y.yaml"} {
		if text, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(text) != "a: 1\n" {
			t.Fatalf("%s holds %q, %v", name, text, err)
		}
	}
}

func TestHumanText(t *testing.T) {
	dir := t.TempDir()
	in := put(t, dir, "in.yaml", "a: 1\n")
	path := func(name string) string { return filepath.Join(dir, name) }
	for _, tc := range []struct {
		name, results, body, path string
		args                      []string
		flags                     map[string]string
		want                      string
	}{
		{"values", "", `printf '"\302\233\303\251"\00012\000'`, "query", []string{".", in}, nil, "\"\\u009bé\"\n12\n"},
		{"no value", "", "exit 0", "query", []string{".", in}, nil, "The expression gave no value.\n"},
		{"write", one, asJSON, "build", []string{".", path("new.json")}, nil, "Wrote "},
		{"dry run", one, asJSON, "build", []string{".", path("dry.json")}, map[string]string{"dry-run": "true"}, "Planned output "},
		{"lost value", `a: 1\nb: 2\0`, asJSON, "build", []string{".", path("lost.json")}, nil, "Some values are not in "},
		{"true", "", `printf '1\0'`, "check", []string{".", in}, nil, "The check passed.\n"},
		{"false", "", `printf 'null\0'; echo "Error: no matches found" >&2; exit 1`, "check", []string{".", in}, nil, "The check did not pass.\n"},
		{"node", "", `printf "kind: ScalarNode\ntag: '!!int'\nline: 3\ncolumn: 4\n\n"`, "inspect", []string{".", in}, nil, "ScalarNode \"!!int\", line 3, column 4.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeYQ(t, tc.results, tc.body)
			var stdout bytes.Buffer
			c := call(t, tc.path, tc.args, tc.flags)
			c.JSON, c.Stdout = false, &stdout
			out := Provider.Handlers[c.Path](t.Context(), c)
			if len(out.Errors) != 0 || !strings.Contains(stdout.String(), tc.want) {
				t.Fatalf("errors %+v, stdout %q", out.Errors, stdout.String())
			}
		})
	}
}
