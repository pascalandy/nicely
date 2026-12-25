package poppler

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/poppler/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusals(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.pdf"), "x")
	writeFile(t, filepath.Join(dir, "old"), "old")
	if err := os.Symlink(input, filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "folder"), 0o700); err != nil {
		t.Fatal(err)
	}
	usage := contract.UsageInvalid
	for name, tc := range map[string]struct {
		input, output string
		flags         flags
		code          contract.Code
	}{
		"missing input":    {"none", "x", nil, usage},
		"folder input":     {"folder", "x", nil, usage},
		"no folder":        {"a.pdf", "none/x", nil, usage},
		"parent of none":   {"a.pdf", "none/../x", nil, usage},
		"folder output":    {"a.pdf", "folder", flags{"force": "true"}, usage},
		"input as output":  {"a.pdf", "a.pdf", flags{"force": "true"}, usage},
		"link to input":    {"a.pdf", "alias", flags{"force": "true"}, usage},
		"page 0":           {"a.pdf", "x", flags{"first-page": "0"}, usage},
		"last page +2":     {"a.pdf", "x", flags{"last-page": "+2"}, usage},
		"pages reversed":   {"a.pdf", "x", flags{"first-page": "3", "last-page": "2"}, usage},
		"short crop":       {"a.pdf", "x", flags{"crop": "1,2,3"}, usage},
		"empty crop":       {"a.pdf", "x", flags{"crop": "1,2,0,3"}, usage},
		"negative crop":    {"a.pdf", "x", flags{"crop": "-1,2,3,3"}, usage},
		"huge crop":        {"a.pdf", "x", flags{"crop": "1,2,3,100001"}, usage},
		"zero spacing":     {"a.pdf", "x", flags{"column-spacing": "0"}, usage},
		"wide spacing":     {"a.pdf", "x", flags{"column-spacing": "10.1"}, usage},
		"infinite spacing": {"a.pdf", "x", flags{"column-spacing": "NaN"}, usage},
		"odd spacing":      {"a.pdf", "x", flags{"column-spacing": "1e0"}, usage},
		"occupied":         {"a.pdf", "old", nil, contract.ConfirmationRequired},
	} {
		t.Run(name, func(t *testing.T) {
			call := newCall(t, "text", tc.flags, dir+"/"+tc.input, dir+"/"+tc.output)
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}

func TestToolRefusals(t *testing.T) {
	bad := contract.Verdict{Lead: client.CodeInputInvalid, Exit: contract.ExitUsage}
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for name, tc := range map[string]struct {
		verb, script string
		want         contract.Verdict
	}{
		"damaged":       {"text", `echo "Syntax Error: Couldn't read xref table" >&2; exit 1`, bad},
		"empty file":    {"text", `echo 'Syntax Error: Document stream is empty' >&2; exit 1`, bad},
		"no pages":      {"text", `printf 'Syntax Error: Invalid page count 0\nCommand Line Error: Wrong page range given: x\n' >&2; exit 99`, bad},
		"no catalog":    {"text", `printf "Syntax Error: Catalog object is wrong type (null)\nSyntax Error: Couldn't read page catalog\n" >&2; exit 1`, bad},
		"no page list":  {"text", `echo 'Command Line Error: Wrong page range given: the first page (1) can not be after the last page (0).' >&2; exit 99`, bad},
		"lost page":     {"text", `printf 'Internal Error: x\nSyntax Error: Kid object (page 2) is wrong type (null)\n' >&2; printf 'One\n\f'; exit 0`, bad},
		"password":      {"layout", `echo 'Command Line Error: Incorrect password' >&2; exit 1`, contract.Verdict{Lead: client.CodePasswordRequired, Exit: contract.ExitUsage}},
		"after the end": {"raw", `echo 'Command Line Error: Wrong page range given: x' >&2; exit 99`, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}},
		"scan":          {"text", `printf '\f\f'; exit 0`, contract.Verdict{Lead: client.CodeNoText, Exit: contract.ExitUsage}},
		"unknown exit":  {"text", `echo odd >&2; exit 3`, failed},
		"no output":     {"text", `exit 0`, failed},
		"cut text":      {"text", `printf 'One\n'; exit 0`, failed},
		"cut page":      {"html", `printf '<head>\n<pre>\nOne\n\f'; exit 0`, failed},
		"cut boxes":     {"blocks", `printf '<doc><page><word>One</word>'; exit 0`, failed},
		"cut table":     {"table", `printf 'level\n1\t1'; exit 0`, failed},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			dir := t.TempDir()
			input := writeFile(t, filepath.Join(dir, "a.pdf"), "x")
			old := writeFile(t, filepath.Join(dir, "x"), "old")
			providertest.Refuses(t, Provider, newCall(t, tc.verb, flags{"force": "true"}, input, old), tc.want, dir)
		})
	}
	// The second call of another encoding ends early.
	tool(t, `case "$all" in *Latin1*) printf One; exit 0;; esac`)
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.pdf"), "x")
	providertest.Refuses(t, Provider, newCall(t, "text", flags{"encoding": "Latin1"}, input, dir+"/x"), failed, dir)
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.pdf"), "x")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for _, verb := range verbs {
		providertest.Refuses(t, Provider, newCall(t, verb, nil, input, filepath.Join(dir, "x")), want, dir)
	}
	if v, _ := run(t, newCall(t, "encodings", nil)); v != want {
		t.Errorf("%+v", v)
	}
}

// TestCompetingWriter lets another program take the output during the extraction.
func TestCompetingWriter(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(t.TempDir(), "a.pdf"), "x")
	tool(t, `echo other > '`+dir+`/x'`)
	if v, _ := run(t, newCall(t, "text", nil, input, dir+"/x")); v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
		t.Errorf("%+v", v)
	}
	if raw, _ := os.ReadFile(dir + "/x"); string(raw) != "other\n" || names(t, dir) != "x" {
		t.Errorf("the other writer lost its file: %q %s", raw, names(t, dir))
	}
	// With --force, the new file of another program stays too, whether the call saw an older file or none.
	for _, old := range []string{"", "old"} {
		dir := t.TempDir()
		if old != "" {
			writeFile(t, dir+"/x", old)
		}
		tool(t, `echo other > '`+dir+`/new'; /bin/mv '`+dir+`/new' '`+dir+`/x'`)
		if v, _ := run(t, newCall(t, "text", flags{"force": "true"}, input, dir+"/x")); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
			t.Errorf("%q: %+v", old, v)
		}
		if raw, _ := os.ReadFile(dir + "/x"); string(raw) != "other\n" || names(t, dir) != "x" {
			t.Errorf("%q: the other writer lost its file: %q %s", old, raw, names(t, dir))
		}
	}
}

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		signal os.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		dir, marker := t.TempDir(), filepath.Join(t.TempDir(), "started")
		output := writeFile(t, filepath.Join(dir, "x"), "old")
		tool(t, `: > '`+marker+`'; exec /bin/sleep 60`)
		call := newCall(t, "text", flags{"force": "true"}, writeFile(t, filepath.Join(dir, "a.pdf"), "x"), output)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return write(ctx, call)
		})
	}
}
