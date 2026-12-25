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

const (
	probeLocked = `{"locked":true,"pdf":true,"pages":0,"encrypted":true,"repaired":false}`
	probeImage  = `{"locked":false,"pdf":false,"pages":1,"encrypted":false,"repaired":false}`
)

func TestRefusesInBothModes(t *testing.T) {
	dir := t.TempDir()
	doc, taken := write(t, dir, "doc.pdf", "%PDF-1.7"), write(t, dir, "taken.pdf", "kept")
	comma, word := write(t, dir, "comma.txt", "a,b\n"), write(t, dir, "word.txt", "word\n")
	dash := write(t, dir, "-dash.pdf", "%PDF-1.7")
	if err := os.Symlink(doc, filepath.Join(dir, "alias.pdf")); err != nil {
		t.Fatal(err)
	}
	locked := write(t, dir, "locked.pdf", "%PDF-1.7")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.pdf")
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	own := func(code contract.Code) contract.Verdict {
		return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
	}
	for _, tc := range []struct {
		name, probe, body, path string
		args                    []string
		flags                   map[string]string
		want                    contract.Verdict
	}{
		{"missing input", probeOK, "", "clean", []string{filepath.Join(dir, "no.pdf"), out}, nil, own(client.CodeFileNotFound)},
		{"missing parent with ..", probeOK, "", "clean", []string{dir + "/no/../doc.pdf", out}, nil, own(client.CodeFileNotFound)},
		{"unreadable input", probeOK, "", "clean", []string{locked, out}, nil, own(client.CodePermissionDenied)},
		{"folder as input", probeOK, "", "clean", []string{dir, out}, nil, usage},
		{"locked input", probeLocked, "", "clean", []string{doc, out}, nil, own(client.CodePasswordRequired)},
		{"image as PDF", probeImage, "", "clean", []string{dash, out}, nil, own(client.CodeNotPDF)},
		{"no encryption", probeOK, "", "decrypt", []string{doc, out}, map[string]string{"password-file": word}, own(client.CodeNotEncrypted)},
		{"password with a comma", probeOK, "", "encrypt", []string{doc, out}, map[string]string{"user-password-file": comma, "owner-password-file": word}, usage},
		{"page past the end", probeOK, "", "render-page", []string{doc, out}, map[string]string{"page": "3"}, own(client.CodePageOutOfRange)},
		{"range past the end", probeOK, "", "clean", []string{doc, out}, map[string]string{"pages": "1,2-3"}, own(client.CodePageOutOfRange)},
		{"broken range", probeOK, "", "clean", []string{doc, out}, map[string]string{"pages": "1-"}, usage},
		{"page zero", probeOK, "", "render-page", []string{doc, out}, map[string]string{"page": "0"}, usage},
		{"resolution over the limit", probeOK, "", "render-page", []string{doc, out}, map[string]string{"resolution": "1201"}, usage},
		{"margin that is no number", probeOK, "", "trim", []string{doc, out}, map[string]string{"margin": "NaN"}, usage},
		{"negative poster margin", probeOK, "", "split-poster", []string{doc, out}, map[string]string{"margin": "-1"}, usage},
		{"occupied output", probeOK, "", "clean", []string{doc, taken}, nil, own(contract.ConfirmationRequired)},
		{"output over the input", probeOK, "", "clean", []string{doc, doc}, map[string]string{"force": "true"}, usage},
		{"output over an alias", probeOK, "", "clean", []string{filepath.Join(dir, "alias.pdf"), doc}, map[string]string{"force": "true"}, usage},
		{"output over the password", probeLocked, "", "decrypt", []string{doc, word}, map[string]string{"password-file": word, "force": "true"}, usage},
		{"page pattern in the output", probeOK, "", "clean", []string{doc, filepath.Join(dir, "p%d.pdf")}, nil, usage},
		{"object without a resource", probeOK, `echo '{"kind":""}'`, "extract-resource", []string{doc, out}, map[string]string{"object": "3"}, own(client.CodeObjectNotFound)},
		{"object that is no stream", probeOK, `echo '1 0 obj <</A 1>>'`, "extract-stream", []string{doc, out}, map[string]string{"object": "1"}, own(client.CodeObjectNotFound)},
		{"no signature field", probeOK, `echo 'No signatures found!' >&2`, "sign", []string{doc, out}, map[string]string{"certificate": word, "password-file": word}, own(client.CodeSignatureMissing)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.want.Lead == client.CodePermissionDenied && os.Getuid() == 0 {
				t.Fatal("run this test as another user than root")
			}
			fakeTool(t, tc.probe, tc.body)
			protected := []string{doc, taken, comma, word, dash}
			providertest.Refuses(t, Provider, provider.Call{Path: "mupdftools " + tc.path, Args: tc.args, Flags: tc.flags, Printer: testPrinter(t)}, tc.want, protected...)
			if _, err := os.Lstat(out); err == nil {
				t.Fatal("a refusal wrote the output")
			}
		})
	}
}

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
		{"unmatched failure", `echo 'something new' >&2; exit 1`, "clean", []string{"doc.pdf", "out"}, nil, contract.Runtime, 1},
		{"crash", `kill -9 $$`, "clean", []string{"doc.pdf", "out"}, nil, contract.Runtime, 1},
		{"truncated PDF after exit 0", `echo '%PDF-1.7' > "$out"; echo '%PDF-1.7' > "$3"`, "merge", []string{"out", "doc.pdf"}, nil, client.CodeOutputInvalid, 1},
		{"truncated image after exit 0", `printf '\211PNG\r\n' > "$out"`, "render-page", []string{"doc.pdf", "out"}, nil, client.CodeOutputInvalid, 1},
		{"no output after exit 0", ``, "draw-svg", []string{"doc.pdf", "out"}, nil, client.CodeOutputInvalid, 1},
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
