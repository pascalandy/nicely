package zbar

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/zbar/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const (
	png     = "\x89PNG\r\n\x1a\nstub"
	oneCode = `<barcodes><source><index num='0'><symbol type='QR-Code' orientation='UP'><polygon points='+1,+2 +5,+9'/><data>hello</data></symbol></index></source></barcodes>`
	twoCode = `<barcodes><source><index num='0'><symbol type='QR-Code'><data>a</data></symbol><symbol type='EAN-8'><data>b</data></symbol></index></source></barcodes>`
	noCode  = `<barcodes><source></source></barcodes>`
)

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

// fake installs a zbarimg that runs xml for the scan and raw for the exact read.
func fake(t *testing.T, xml, raw string) {
	t.Helper()
	script := "#!/bin/sh\ncase \"$*\" in\n--version) echo 0.23.95 ;;\n*--raw*) " + raw + " ;;\n*) " + xml + " ;;\nesac\n"
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "zbarimg"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func says(document string) string { return "printf '%s' \"" + document + "\"" }

func write(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	image := write(t, filepath.Join(dir, "code.png"), png)
	text := write(t, filepath.Join(dir, "notes.txt"), "plain")
	jpeg := write(t, filepath.Join(dir, "cut.jpg"), "\xff\xd8\xff\xda\x00\x02 cut")
	kept := write(t, filepath.Join(dir, "kept.bin"), "kept")
	out := filepath.Join(dir, "out.bin")
	fails := func(message string) string { return "echo 'ERROR: " + message + "' >&2; exit 1" }
	usage := contract.ExitUsage
	for _, tc := range []struct {
		name, path, xml, raw string
		args                 []string
		symbology            string
		code                 contract.Code
		exit                 contract.ExitCode
	}{
		{"missing", "zbar scan", "exit 9", "", []string{filepath.Join(dir, "absent")}, "", client.CodeFileNotFound, usage},
		{"missing parent", "zbar scan", "exit 9", "", []string{dir + "/absent/../code.png"}, "", client.CodeFileNotFound, usage},
		{"folder", "zbar scan", "exit 9", "", []string{dir}, "", contract.UsageInvalid, usage},
		{"format", "zbar scan", "exit 9", "", []string{text}, "", client.CodeUnsupportedFormat, usage},
		{"symbology", "zbar scan", "exit 9", "", []string{image}, "aztec", contract.UsageInvalid, usage},
		{"damaged", "zbar scan", fails("Read Exception (x)"), "", []string{image}, "", client.CodeInvalidImage, usage},
		{"cut jpeg", "zbar scan", says(noCode) + "; exit 4", "", []string{jpeg}, "", client.CodeInvalidImage, usage},
		{"cut jpeg with a code", "zbar extract", says(oneCode), "printf hello", []string{jpeg, out}, "", client.CodeInvalidImage, usage},
		{"too large", "zbar extract", fails("Image pixel width limit exceeded (x)"), "", []string{image, out}, "", contract.UsageInvalid, usage},
		{"unreadable", "zbar scan", fails("Unable to open file (x)"), "", []string{image}, "", client.CodePermissionDenied, usage},
		{"unmatched", "zbar scan", fails("boom"), "", []string{image}, "", contract.Runtime, contract.ExitRuntime},
		{"cut output", "zbar scan", says(oneCode[:60]), "", []string{image}, "", contract.Runtime, contract.ExitRuntime},
		{"silent success", "zbar scan", says(noCode), "", []string{image}, "", contract.Runtime, contract.ExitRuntime},
		{"occupied", "zbar extract", says(oneCode), "printf hello", []string{image, kept}, "", contract.ConfirmationRequired, usage},
		{"same file", "zbar extract", says(oneCode), "printf hello", []string{image, image}, "", contract.UsageInvalid, usage},
		{"no code", "zbar extract", says(noCode) + "; exit 4", "", []string{image, out}, "", client.CodeNoCode, usage},
		{"several", "zbar extract", says(twoCode), "", []string{image, out}, "", client.CodeMultipleCodes, usage},
		{"reads differ", "zbar extract", says(oneCode), "printf hel", []string{image, out}, "", contract.Runtime, contract.ExitRuntime},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := tc.raw
			if raw == "" {
				raw = "exit 9"
			}
			fake(t, tc.xml, raw)
			call := provider.Call{Path: tc.path, Args: tc.args, Printer: testPrinter(t)}
			if tc.symbology != "" {
				call.Lists = map[string][]string{"symbology": {tc.symbology}}
			}
			// Refuses compares the run with the dry run, and a scan has no dry run.
			if tc.path == "zbar extract" {
				providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: tc.exit}, dir)
				return
			}
			call.JSON = true
			if v := registry(t).Decide(handleScan(t.Context(), call)); v.Lead != tc.code || v.Exit != tc.exit {
				t.Fatalf("got %+v", v)
			}
		})
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	image := write(t, filepath.Join(dir, "code.png"), png)
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	call := provider.Call{Path: "zbar extract", Args: []string{image, filepath.Join(dir, "out")}, Printer: testPrinter(t)}
	providertest.Refuses(t, Provider, call, want, dir)
	out := handleScan(t.Context(), provider.Call{Path: "zbar scan", Args: []string{image}, JSON: true, Printer: testPrinter(t)})
	if v := registry(t).Decide(out); v != want {
		t.Fatalf("got %+v", v)
	}
}

func TestOutputConflictCode(t *testing.T) {
	out := mapError(provider.Call{Printer: testPrinter(t)}, &client.PathError{Code: client.CodeOutputConflict, Path: "x"})
	if v := registry(t).Decide(out); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Fatalf("got %+v", v)
	}
}

func TestScanText(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	write(t, "-code.png", png)
	fake(t, says(oneCode), "exit 9")
	var stdout bytes.Buffer
	out := handleScan(t.Context(), provider.Call{Path: "zbar scan", Args: []string{"-code.png"}, Stdout: &stdout, Printer: testPrinter(t)})
	if len(out.Errors) != 0 || !strings.Contains(stdout.String(), "qrcode, page 1: ") || !strings.Contains(stdout.String(), "hello") {
		t.Fatalf("%+v %q", out, stdout.String())
	}
}

func TestExtractWritesExactBytes(t *testing.T) {
	dir := t.TempDir()
	image := write(t, filepath.Join(dir, "code.png"), png)
	output := filepath.Join(dir, "out.bin")
	guessed := strings.Replace(oneCode, "<data>hello", "<data format='base64' length='2'>w6k=", 1)
	fake(t, says(guessed), `printf 'a\000\377'`)
	call := provider.Call{Path: "zbar extract", Args: []string{image, output}, Flags: map[string]string{"dry-run": "true"}, JSON: true, Printer: testPrinter(t)}
	if out := handleExtract(t.Context(), call); len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
	if _, err := os.Lstat(output); err == nil {
		t.Fatal("the dry run wrote the output")
	}
	call.Flags = nil
	if out := handleExtract(t.Context(), call); len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
	if got, err := os.ReadFile(output); err != nil || string(got) != "a\x00\xff" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestFirstOfSeveralCodes(t *testing.T) {
	dir := t.TempDir()
	image := write(t, filepath.Join(dir, "code.png"), png)
	output := filepath.Join(dir, "out.bin")
	accent := strings.Replace(oneCode, "<data>hello", "<data format='base64' length='2'>w6k=", 1)
	call := provider.Call{Args: []string{image, output}, Flags: map[string]string{"first": "true"}, JSON: true, Printer: testPrinter(t)}
	first := func(document string) string {
		return `case "$*" in *--oneshot*) ` + says(document) + ";; *) " + says(twoCode) + ";; esac"
	}

	fake(t, first(accent), "printf joined")
	if v := registry(t).Decide(handleExtract(t.Context(), call)); v.Lead != client.CodeMultipleCodes {
		t.Fatalf("got %+v", v)
	}
	codes, err := client.Client{Manifest: manifest}.Scan(t.Context(), call, client.Request{Input: image, First: true})
	if err != nil || len(codes) != 1 || !codes[0].Guessed || string(codes[0].Payload) != "é" {
		t.Fatalf("%+v %v", codes, err)
	}

	fake(t, first(oneCode), "printf joined")
	if out := handleExtract(t.Context(), call); len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
	if got, err := os.ReadFile(output); err != nil || string(got) != "hello" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	image := write(t, filepath.Join(dir, "code.png"), png)
	marker := filepath.Join(dir, "started")
	fake(t, ": > '"+marker+"'; exec /bin/sleep 10", "exit 9")
	printer := testPrinter(t)
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		_ = os.Remove(marker)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{image}},
			func(ctx context.Context) contract.Outcome {
				return handleExtract(ctx, provider.Call{Path: "zbar extract", Args: []string{image, filepath.Join(dir, "out")}, JSON: true, Printer: printer})
			})
	}
}
