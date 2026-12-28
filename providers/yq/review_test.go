package yq

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/yq/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestReviewRefusals holds the refusals that the first review asked for. A run and its dry run agree.
func TestReviewRefusals(t *testing.T) {
	usage, hint := contract.UsageInvalid, map[string]string{"properties-separator": ":="}
	for _, tc := range []struct {
		name, results, body, command string
		args                         []string
		flags                        map[string]string
		code                         contract.Code
		exit                         contract.ExitCode
	}{
		{"two signs", one, good, "transform", []string{".", "in.yaml", "out.props"}, hint, usage, 2},
		{"one sign twice", one, good, "transform", []string{".", "in.yaml", "out.props"}, map[string]string{"properties-separator": "=="}, usage, 2},
		{"quote between columns", one, good, "transform", []string{".", "in.yaml", "out.csv"}, map[string]string{"csv-separator": `"`}, usage, 2},
		{"control character between columns", one, good, "transform", []string{".", "in.yaml", "out.csv"}, map[string]string{"csv-separator": "\x01"}, usage, 2},
		{"negative indent", one, good, "transform", []string{".", "in.yaml", "out.yaml"}, map[string]string{"indent": "-1"}, usage, 2},
		{"missing input before a used output", one, good, "transform", []string{".", "nope.yaml", "kept.yaml"}, nil, client.CodeFileNotFound, 2},
		{"one key twice", one, good, "edit", []string{".", "twice.yaml"}, force, client.CodeInvalidInput, 2},
		{"one column twice", one, good, "transform", []string{".", "twice.csv", "out.json"}, nil, client.CodeInvalidInput, 2},
		{"one front matter key twice", one, good, "front-matter transform", []string{".", "twice.md", "out.md"}, nil, client.CodeInvalidInput, 2},
		{"lost comment", one, "echo '[s]'", "edit", []string{".", "in.ini"}, force, client.CodeUnsupportedOutput, 2},
		{"lost value in place", `a: 1\nb: ~\0`, "case \"$*\" in *' -i '*) echo 'a = 1' > \"$TMPDIR/edit\";; *) echo 'a = 1';; esac", "edit", []string{".", "in.toml"}, force, client.CodeUnsupportedOutput, 2},
		{"empty map as shell", `{}\0`, "exit 0", "build", []string{"{}", "out.sh"}, nil, client.CodeEmptyOutput, 2},
		{"message of -e in another command", "", fail1("Error: Error: no matches found"), "text", []string{".", "in.yaml", "out"}, nil, client.CodeExpressionFailed, 2},
		{"HCL reference", one, `case "$*" in *json*) echo '[{"p":"a","t":"!!str","s":"","v":"var.a"}]';; *) echo 'a = 1';; esac`, "edit", []string{".", "in.hcl"}, force, client.CodeUnsupportedOutput, 2},
		{"HCL map as a block", one, `case "$*" in */again*json*|*json*/again*) echo '[{"p":"m","k":"map","s":""}]';; *json*) echo '[{"p":"m","k":"map","s":"flow"}]';; *) echo 'a = 1';; esac`, "edit", []string{".", "in.hcl"}, force, client.CodeUnsupportedOutput, 2},
		{"invalid HCL output", `'; case "$*" in */again*) echo "Error: bad file 'x/again': cut" >&2; exit 1;; esac; printf 'a: 1\0`, `case "$*" in */again*) echo "Error: bad file 'x/again': cut" >&2; exit 1;; *json*) echo '[]';; *' -i '*) echo 'a = 1' > "$TMPDIR/edit";; *) echo 'a = 1';; esac`, "edit", []string{".", "in.hcl"}, force, client.CodeUnsupportedOutput, 2},
		{"changed HCL text", one, `case "$*" in *same.hcl*) echo '[]';; *json*) echo '[{"p":"a","t":"!!int","s":"","v":"1"}]';; *) echo 'a = 1';; esac`, "edit", []string{".", "in.hcl"}, force, client.CodeUnsupportedOutput, 2},
		{"cut shell text", `a: hello world\0`, "printf \"a='hel\"", "transform", []string{".", "in.yaml", "out.sh"}, nil, contract.Runtime, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeYQ(t, tc.results, tc.body)
			dir := t.TempDir()
			for name, text := range map[string]string{
				"in.yaml": "a: 1\n", "kept.yaml": "kept: 1\n", "twice.yaml": "a: 1\na: 2\n", "twice.csv": "a,a\n1,2\n",
				"twice.md": "---\na: 1\na: 2\n---\nbody\n", "in.ini": "; c\n[s]\n", "in.toml": "a = 1\n", "in.hcl": "a = 1\n",
			} {
				put(t, dir, name, text)
			}
			t.Chdir(dir)
			c := provider.Call{Path: "yq " + tc.command, Args: tc.args, Flags: tc.flags, Printer: testPrinter(t)}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.code, Exit: tc.exit}, dir)
		})
	}
}

// TestUnknownOutputFormat names the format, not the option, as the first fault.
func TestUnknownOutputFormat(t *testing.T) {
	fakeYQ(t, one, good)
	in := put(t, t.TempDir(), "in.yaml", "a: 1\n")
	out, _ := decide(t, call(t, "transform", []string{".", in, in + "-out"}, map[string]string{"lua-globals": "true"}))
	if want := testPrinter(t).T("yq.hint.to"); len(out.Errors) != 1 || out.Errors[0].Hint != want {
		t.Fatalf("got %+v", out.Errors)
	}
}

// TestCheckExit accepts the message of -e only with exit 1.
func TestCheckExit(t *testing.T) {
	fakeYQ(t, "", `printf 'false\0'; echo "Error: no matches found" >&2; exit 75`)
	in := put(t, t.TempDir(), "in.yaml", "a: 1\n")
	if _, got := decide(t, call(t, "check", []string{".", in}, nil)); got != (contract.Verdict{Lead: contract.Runtime, Exit: 1}) {
		t.Fatalf("got %+v", got)
	}
}

// TestEditReadsOnce lets another program change the file during the edit. No run of yq may read the changed file.
func TestEditReadsOnce(t *testing.T) {
	in := put(t, t.TempDir(), "in.json", "{\"a\": 1}\n")
	fakeYQ(t, one, `case "$*" in *'`+in+`'*) exit 9;; esac; echo '{"a": 1, "b": 2}' > '`+in+`'; echo '{"a": 1}' > "$TMPDIR/edit"`)
	c := call(t, "edit", []string{".", in}, map[string]string{"force": "true", "dry-run": "true"})
	if out, got := decide(t, c); got != (contract.Verdict{}) {
		t.Fatalf("dry run: got %+v: %+v", got, out.Errors)
	}
	delete(c.Flags, "dry-run")
	put(t, filepath.Dir(in), "in.json", "{\"a\": 1}\n")
	if _, got := decide(t, c); got != (contract.Verdict{Lead: client.CodeOutputConflict, Exit: 1}) {
		t.Fatalf("got %+v", got)
	}
	if text, _ := os.ReadFile(in); string(text) != "{\"a\": 1, \"b\": 2}\n" {
		t.Fatalf("the file holds %q", text)
	}
}

// TestDamagedEditInput names the file of the caller, not the private copy.
func TestDamagedEditInput(t *testing.T) {
	in := put(t, t.TempDir(), "in.yaml", "a: 1\n")
	fakeYQ(t, one, `echo "Error: bad file 'x/input/in.yaml': cut" >&2; exit 1`)
	out, got := decide(t, call(t, "edit", []string{".", in}, force))
	if got != (contract.Verdict{Lead: client.CodeInvalidInput, Exit: 2}) || !strings.Contains(out.Errors[0].Message, provider.DisplayPath(in)) {
		t.Fatalf("got %+v: %+v", got, out.Errors)
	}
}
