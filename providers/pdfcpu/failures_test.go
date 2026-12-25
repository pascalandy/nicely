package pdfcpu

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/pdfcpu/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// says fails one command with a text on stderr.
func says(command, text string) string {
	return `case "$1 $2" in '` + command + `'*) echo '` + text + `' >&2; exit 1;; esac`
}

func TestFailuresOfTheTool(t *testing.T) {
	dir := t.TempDir()
	in, out := put(t, filepath.Join(dir, "in.pdf"), sample), filepath.Join(dir, "out.pdf")
	password := put(t, filepath.Join(dir, "secret"), "word\n")
	type args = []string
	change := args{in, out}
	for name, tc := range map[string]struct {
		extra, path string
		args        args
		flags       flags
		want        contract.Code
		exit        contract.ExitCode
	}{
		"password required":  {says("validate", "please provide the correct password"), "optimize", change, nil, client.CodePasswordRequired, 2},
		"password wrong":     {says("validate", "please provide the correct password"), "info", args{in}, flags{"password-file": password}, client.CodePasswordWrong, 2},
		"skipped object":     {`[ "$1" != validate ] || echo 'pdfcpu skipped: obj #6 reason: x' >&2`, "optimize", change, nil, client.CodeInvalidPDF, 2},
		"harmless skip":      {`case "$1" in validate) echo 'pdfcpu skipped: page 2: active content: JavaScript' >&2;; optimize) echo boom >&2; exit 1;; esac`, "optimize", change, nil, contract.Runtime, 1},
		"not valid":          {says("validate", "validation error (obj#:2): catalog"), "validate", args{in}, nil, client.CodeInvalidPDF, 2},
		"layout":             {says("resize", "resize: parse configuration: unknown parameter prefix"), "resize", args{in, out, "zz:1"}, nil, client.CodeInvalidLayout, 2},
		"layout value":       {says("stamp add", "illegal opacity: 0.0 <= r <= 1.0, 3"), "stamp add", change, flags{"text": "x", "layout": "op:3"}, client.CodeInvalidLayout, 2},
		"no signature":       {says("signatures validate", "validate signatures: no signatures present"), "signatures validate", args{in}, nil, client.CodeNothingFound, 2},
		"no form":            {says("form list", "AcroForm Fields: no form available"), "form list", args{in}, nil, client.CodeNothingFound, 2},
		"property name":      {says("properties add", `property name "CreationDate" not allowed`), "properties add", args{in, out, "CreationDate=x"}, nil, client.CodeInvalidData, 2},
		"no metadata":        {says("keywords add", "Info dictionary: missing"), "keywords add", args{in, out, "x"}, nil, client.CodeUnsupported, 2},
		"same values":        {says("form lock", "lock form fields: no form fields affected") + `; [ "$1 $2" != 'form list' ] || { echo '{"forms":[{"textfield":[{"id":"1","name":"a"}]}]}'; exit 0; }`, "form lock", change, nil, client.CodeNothingFound, 2},
		"unknown font":       {says("form lock", "font Roboto-Regular not available: unknown font") + `; [ "$1 $2" != 'form list' ] || { echo '{"forms":[{"textfield":[{"id":"1","name":"a"}]}]}'; exit 0; }`, "form lock", change, nil, client.CodeUnsupported, 2},
		"unknown":            {says("optimize", "boom"), "optimize", change, nil, contract.Runtime, 1},
		"cut output":         {`if [ "$1" = optimize ]; then printf '%%PDF-1.7 3\n' > "$out"; exit 0; fi`, "optimize", change, nil, contract.Runtime, 1},
		"no output":          {`[ "$1" != optimize ] || exit 0`, "optimize", change, nil, contract.Runtime, 1},
		"lost page":          {`if [ "$1" = optimize ]; then write 2; exit 0; fi`, "optimize", change, nil, contract.Runtime, 1},
		"trim lied":          {"", "trim", change, flags{"pages": "1"}, contract.Runtime, 1},
		"rotate lied":        {"", "rotate", args{in, out, "90"}, nil, contract.Runtime, 1},
		"stamp lied":         {"", "stamp add", change, flags{"text": "x"}, contract.Runtime, 1},
		"keyword lied":       {"", "keywords add", args{in, out, "x"}, nil, contract.Runtime, 1},
		"encrypt lied":       {`[ "$1 $2" != 'permissions list' ] || { echo 'permission bits: 000000000000 (x000)'; exit 0; }`, "encrypt", change, flags{"owner-password-file": password}, contract.Runtime, 1},
		"drifted info":       {`[ "$1" != info ] || { echo '{}'; exit 0; }`, "info", args{in}, nil, contract.Runtime, 1},
		"drifted boxes":      {`[ "$1" != boxes ] || { echo new; exit 0; }`, "boxes list", args{in}, nil, contract.Runtime, 1},
		"drifted images":     {`[ "$1" != images ] || { echo '2 images available'; exit 0; }`, "images list", args{in}, nil, contract.Runtime, 1},
		"drifted form":       {`[ "$1" != form ] || { echo '{"forms":[]}'; exit 0; }`, "form list", args{in}, nil, contract.Runtime, 1},
		"drifted rights":     {`[ "$1" != permissions ] || { echo new; exit 0; }`, "permissions list", args{in}, nil, contract.Runtime, 1},
		"drifted setting":    {`[ "$1" != pagemode ] || { echo two words; exit 0; }`, "pagemode list", args{in}, nil, contract.Runtime, 1},
		"drifted marks":      {`[ "$1" != annotations ] || { echo new; exit 0; }`, "annotations list", args{in}, nil, contract.Runtime, 1},
		"drifted signature":  {`[ "$1" != signatures ] || { echo new; exit 0; }`, "signatures validate", args{in}, nil, contract.Runtime, 1},
		"changed after sign": {`[ "$1" != signatures ] || { printf '\n1:\nform signature\n\n  Cryptographic signature: unknown\n  Signed content digest:   mismatch\n  Status:            signature is invalid\n  Document modified: true\n'; exit 0; }`, "signatures validate", args{in}, nil, client.CodeSignature, 1},
		"empty folder":       {`[ "$1" != extract ] || exit 0`, "extract", args{in, filepath.Join(dir, "new")}, flags{"mode": "image"}, client.CodeNothingFound, 2},
		"lost part":          {`if [ "$1" = split ]; then printf '%%PDF-1.7 1\n%%%%EOF\n' > "$5/x_1.pdf"; exit 0; fi`, "split", args{in, filepath.Join(dir, "new")}, nil, contract.Runtime, 1},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.extra)
			got := registry(t).Decide(outcome(t, provider.Call{Path: "pdfcpu " + tc.path, Args: tc.args, Flags: tc.flags, JSON: true}))
			if got.Lead != tc.want || got.Exit != tc.exit {
				t.Errorf("got %+v, want %s", got, tc.want)
			}
			entries, err := os.ReadDir(dir)
			if data, readErr := os.ReadFile(in); err != nil || len(entries) != 2 || readErr != nil || string(data) != sample {
				t.Errorf("the failure left files or changed the source: %v", entries)
			}
		})
	}
}

func TestRemainingCodes(t *testing.T) {
	for code, exit := range map[contract.Code]contract.ExitCode{client.CodeOutputConflict: 1, client.CodePermissionDenied: 2} {
		got := registry(t).Decide(failed(provider.Call{Printer: printer(t)}, &client.Error{Code: code, Path: "x"}))
		if got.Lead != code || got.Exit != exit {
			t.Errorf("%s: %+v", code, got)
		}
	}
}

func TestUnreadableInput(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	tool(t, "")
	file := put(t, filepath.Join(t.TempDir(), "x.pdf"), sample)
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	got := registry(t).Decide(outcome(t, provider.Call{Path: "pdfcpu info", Args: []string{file}, JSON: true}))
	if got.Lead != client.CodePermissionDenied || got.Exit != contract.ExitUsage {
		t.Errorf("got %+v", got)
	}
}

func TestCancels(t *testing.T) {
	for sig, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		t.Run(sig.String(), func(t *testing.T) {
			dir := t.TempDir()
			in, marker := put(t, filepath.Join(dir, "in.pdf"), sample), filepath.Join(t.TempDir(), "started")
			tool(t, `if [ "$1" = optimize ]; then : > "`+marker+`"; exec /bin/sleep 60; fi`)
			call := provider.Call{Path: "pdfcpu optimize", Args: []string{in, filepath.Join(dir, "out.pdf")}, JSON: true, Printer: printer(t)}
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers[call.Path](ctx, call)
			})
		})
	}
}
