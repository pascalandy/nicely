package yq

import (
	"os"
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
		{"cut shell text", `a: hello world\0`, "printf \"a='hel\"", "transform", []string{".", "in.yaml", "out.sh"}, nil, contract.Runtime, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeYQ(t, tc.results, tc.body)
			dir := t.TempDir()
			for name, text := range map[string]string{
				"in.yaml": "a: 1\n", "kept.yaml": "kept: 1\n", "twice.yaml": "a: 1\na: 2\n", "twice.csv": "a,a\n1,2\n",
				"twice.md": "---\na: 1\na: 2\n---\nbody\n", "in.ini": "; c\n[s]\n", "in.toml": "a = 1\n",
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

// TestConflictBeforeTheSecondRead changes the file between the two runs of yq, so their answers differ.
func TestConflictBeforeTheSecondRead(t *testing.T) {
	in := put(t, t.TempDir(), "in.json", "{\"a\": 1}\n")
	fakeYQ(t, `a: 2\nb: 1\0`, `echo '{"a": 3, "c": 4}' > '`+in+`'; printf '{"a":' > "$TMPDIR/edit"`)
	if _, got := decide(t, call(t, "edit", []string{".", in}, force)); got != (contract.Verdict{Lead: client.CodeOutputConflict, Exit: 1}) {
		t.Fatalf("got %+v", got)
	}
	if text, _ := os.ReadFile(in); string(text) != "{\"a\": 3, \"c\": 4}\n" {
		t.Fatalf("the file holds %q", text)
	}
}
