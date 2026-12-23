package tesseract

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/tesseract/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const versionLine = `if [ "$1" = "--version" ]; then echo "tesseract 5.5.5"; exit 0; fi`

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

// installFakeTesseract puts a shell stand-in for tesseract 5.5.5 first on PATH.
func installFakeTesseract(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	path := filepath.Join(bin, "tesseract")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+versionLine+"\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func dataOf(t *testing.T, out contract.Outcome) map[string]any {
	t.Helper()
	m, ok := out.Data.(map[string]any)
	if !ok {
		t.Fatalf("data is %T, want a map", out.Data)
	}
	return m
}

const fakePNG = "\x89PNG\r\n\x1a\nfake"

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRefusalsBothModes(t *testing.T) {
	installFakeTesseract(t, "exit 1")
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.png")
	occupied := filepath.Join(dir, "existing.txt")
	listName := filepath.Join(dir, "list.txt")
	writeFile(t, sample, fakePNG)
	writeFile(t, occupied, "kept")
	writeFile(t, listName, sample+"\n")
	sub := filepath.Join(dir, "subdir")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.txt")
	printer := testPrinter(t)
	text := func(args []string, flags map[string]string) provider.Call {
		return provider.Call{Path: "tesseract text", Args: args, Flags: flags, Printer: printer}
	}
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}

	for _, tc := range []struct {
		name string
		call provider.Call
		want contract.Verdict
	}{
		{"missing input", text([]string{filepath.Join(dir, "nope.png"), out}, nil), contract.Verdict{Lead: client.CodeFileNotFound, Exit: contract.ExitUsage}},
		{"occupied output without force", text([]string{sample, occupied}, nil), contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}},
		{"same input and output", text([]string{sample, sample}, nil), usage},
		{"invalid language list", text([]string{sample, out}, map[string]string{"ocr-lang": "eng+"}), usage},
		{"psm 2 yields no text", text([]string{sample, out}, map[string]string{"psm": "2"}), usage},
		{"psm 0 needs a text page", text([]string{sample, out}, map[string]string{"psm": "0"}), usage},
		{"psm that is not a number", text([]string{sample, out}, map[string]string{"psm": "x"}), usage},
		{"input named as a list", text([]string{listName, out}, nil), usage},
		{"directory input", text([]string{sub, out}, nil), usage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			providertest.Refuses(t, Provider, tc.call, tc.want, dir)
		})
	}
}

func TestMissingPrereqBothModes(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.png")
	writeFile(t, sample, fakePNG)
	call := provider.Call{
		Path:    "tesseract text",
		Args:    []string{sample, filepath.Join(dir, "out.txt")},
		Printer: testPrinter(t),
	}
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
}

func TestOCRPublishesVerifiedOutput(t *testing.T) {
	installFakeTesseract(t, `echo "HELLO WORLD"`)
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.png")
	writeFile(t, sample, fakePNG)
	dest := filepath.Join(dir, "out.txt")
	printer := testPrinter(t)
	out := handleOCR(client.FormatText)(t.Context(), provider.Call{
		Path: "tesseract text", Args: []string{sample, dest}, JSON: true, Printer: printer,
	})
	if len(out.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", out.Errors)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "HELLO WORLD\n" {
		t.Fatalf("published %q", got)
	}
	if data := dataOf(t, out); data["bytes_written"] != int64(12) || data["lang"] != "eng" || data["psm"] != 3 {
		t.Fatalf("unexpected data: %+v", data)
	}
}
