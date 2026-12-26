package mupdftools

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/mupdftools/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestMissingProgram(t *testing.T) {
	dir := t.TempDir()
	doc := write(t, dir, "doc.pdf", "%PDF-1.7")
	t.Setenv("PATH", t.TempDir())
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	providertest.Refuses(t, Provider, provider.Call{Path: "mupdftools clean", Args: []string{doc, filepath.Join(dir, "out.pdf")}, Printer: testPrinter(t)}, want, dir)
	if got := registry(t).Decide(run(t, "mupdftools list-pages", []string{doc}, nil)); got != want {
		t.Fatalf("list-pages = %+v", got)
	}
}

func TestRunFailures(t *testing.T) {
	for _, tc := range []struct {
		name, body, path string
		args             []string
		flags            map[string]string
		code             contract.Code
		exit             contract.ExitCode
	}{
		{"invalid pattern", `echo 'argument error: regcomp failure: x' >&2; exit 1`, "search", []string{"[", "doc.pdf"}, nil, client.CodePatternInvalid, 2},
		{"box missing after exit 0", `echo 'No box found for page 0' >&2`, "trim", []string{"doc.pdf", "out"}, nil, client.CodeBoxMissing, 2},
		{"wrong password", `echo '{"wrong_password":true}'`, "decrypt", []string{"doc.pdf", "out"}, map[string]string{"password-file": "word"}, client.CodePasswordWrong, 2},
		{"missing language", `echo 'library error: Tesseract language initialisation failed' >&2; exit 1`, "read-scan", []string{"doc.pdf", "out"}, nil, client.CodeLanguageMissing, 78},
		{"invalid certificate", `case "$1" in sign) printf 'Verifying signature 7:\n\tSignature is not signed.\n' ;; *) echo 'Error: Invalid pfx file: x' >&2; exit 1 ;; esac`, "sign", []string{"doc.pdf", "out"}, map[string]string{"certificate": "word", "password-file": "word"}, client.CodeCertificateInvalid, 2},
		{"failed script", `echo 'Error: x' >&2; exit 1`, "run-script", []string{"word", "out"}, nil, client.CodeScriptFailed, 1},
		{"script without output", ``, "run-script", []string{"word", "out"}, nil, client.CodeOutputInvalid, 1},
		{"damaged input", `echo 'format error: no objects found' >&2; exit 1`, "clean", []string{"doc.pdf", "out"}, nil, client.CodeInputInvalid, 2},
		{"no text", `echo > "$out"`, "extract-text", []string{"doc.pdf", "out"}, nil, client.CodeEmptyOutput, 2},
		{"search in a damaged file", `echo 'format error: invalid strip byte count 12288' >&2; exit 1`, "search", []string{"x", "doc.pdf"}, nil, client.CodeInputInvalid, 2},
		{"blank page after exit 0", `echo 'warning: cannot render image on page' >&2; echo x > "$out"`, "convert", []string{"doc.pdf", "out"}, nil, client.CodeInputInvalid, 2},
		{"drawing copies a cut image", `case "$*" in *"-s 5"*) echo 'page doc.pdf 1 colorwarning: premature end of file in jpeg' >&2 ;; *) echo '<svg/>' > "$out" ;; esac`, "draw-svg", []string{"doc.pdf", "out"}, nil, client.CodeInputInvalid, 2},
		{"search with an unknown line", `echo 'something new' >&2; exit 1`, "search", []string{"x", "doc.pdf"}, nil, contract.Runtime, 1},
		{"search with an error after a warning", `printf 'warning: minor\ncannot open stream\n' >&2; exit 1`, "search", []string{"x", "doc.pdf"}, nil, contract.Runtime, 1},
		{"HTML copies a cut image", `case "$*" in *"-s 5"*) echo 'warning: premature end of file in jpeg' >&2 ;; *) echo '<!DOCTYPE html></html>' > "$out" ;; esac`, "extract-text", []string{"doc.pdf", "out"}, map[string]string{"format": "html"}, client.CodeInputInvalid, 2},
		{"XHTML copies a cut image", `case "$*" in *"-s 5"*) echo 'warning: premature end of file in jpeg' >&2 ;; *) echo '<html/>' > "$out" ;; esac`, "extract-text", []string{"doc.pdf", "out"}, map[string]string{"format": "xhtml"}, client.CodeInputInvalid, 2},
		{"search with another error", `echo 'system error: x' >&2; exit 1`, "search", []string{"x", "doc.pdf"}, nil, contract.Runtime, 1},
		{"full disk", `echo 'system error: No space left on device' >&2; exit 1`, "clean", []string{"doc.pdf", "out"}, nil, contract.Runtime, 1},
		{"unmatched failure", `echo 'something new' >&2; exit 1`, "clean", []string{"doc.pdf", "out"}, nil, contract.Runtime, 1},
		{"crash", `kill -9 $$`, "clean", []string{"doc.pdf", "out"}, nil, contract.Runtime, 1},
		{"truncated PDF after exit 0", `echo '%PDF-1.7' > "$out"; echo '%PDF-1.7' > "$3"`, "merge", []string{"out", "doc.pdf"}, nil, client.CodeOutputInvalid, 1},
		{"truncated image after exit 0", `printf '\211PNG\r\n' > "$out"`, "render-page", []string{"doc.pdf", "out"}, nil, client.CodeOutputInvalid, 1},
		{"no output after exit 0", ``, "draw-svg", []string{"doc.pdf", "out"}, nil, client.CodeOutputInvalid, 1},
		{"empty pattern", ``, "search", []string{"", "doc.pdf"}, nil, contract.UsageInvalid, 2},
		{"pattern like an option", ``, "search", []string{"-x", "doc.pdf"}, nil, contract.UsageInvalid, 2},
		{"broken object path", ``, "show-object", []string{"doc.pdf", "../x"}, nil, contract.UsageInvalid, 2},
		{"another encryption", `echo '{"pages":2,"encryption":"Standard V2 R3 128-bit RC4"}'; echo x > "$3"`, "encrypt", []string{"doc.pdf", "out"}, map[string]string{"user-password-file": "word", "owner-password-file": "word"}, client.CodeOutputInvalid, 1},
		{"drifted pages", `echo nothing`, "list-pages", []string{"doc.pdf"}, nil, contract.Runtime, 1},
		{"drifted resources", `echo nothing`, "list-resources", []string{"doc.pdf"}, nil, contract.Runtime, 1},
		{"drifted signatures", `echo nothing`, "check-signatures", []string{"doc.pdf"}, nil, contract.Runtime, 1},
		{"drifted layers", `echo 'layer one' >&2`, "list-layers", []string{"doc.pdf"}, nil, contract.Runtime, 1},
		{"drifted fingerprints", `echo 'page doc.pdf 1 color' >&2`, "fingerprint-pages", []string{"doc.pdf"}, nil, contract.Runtime, 1},
		{"drifted matches", `echo nothing`, "search", []string{"x", "doc.pdf"}, nil, contract.Runtime, 1},
		{"missing object", `echo null`, "show-object", []string{"doc.pdf", "Nope"}, nil, client.CodeObjectNotFound, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeTool(t, map[bool]string{true: probeLocked, false: probeOK}[tc.path == "decrypt"], tc.body)
			dir := t.TempDir()
			t.Chdir(dir)
			write(t, dir, "doc.pdf", "%PDF-1.7")
			write(t, dir, "word", "word\n")
			got := registry(t).Decide(run(t, "mupdftools "+tc.path, tc.args, tc.flags))
			if got.Lead != tc.code || got.Exit != tc.exit {
				t.Fatalf("verdict = %+v, want %s with exit %d", got, tc.code, tc.exit)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 2 {
				t.Fatalf("the folder holds %v, %v", entries, err)
			}
		})
	}
}
