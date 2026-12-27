package docling

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func setup(t *testing.T, script string) (provider.Call, contract.Registry, string) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	bin := t.TempDir()
	for name, content := range map[string]string{"-in.html": "<p>Body</p>", "kept": "old", filepath.Join(bin, "docling"): "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'Docling version: 2.159.2'; exit 0; fi\n" + script + "\n"} {
		if err := os.WriteFile(name, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "docling convert", Args: []string{"-in.html", "out.md"}, Flags: map[string]string{}, Printer: bundle.Printer("en"), Mode: contract.NonInteractive}, m.Registry(), dir
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	call, _, dir := setup(t, "exit 1")
	for _, tc := range []struct {
		in, out, to string
		code        contract.Code
	}{
		{"missing/../-in.html", "out", "", "DOCLING_INVALID_INPUT"}, {"https://example.com/in.html", "out", "", "DOCLING_INVALID_INPUT"}, {"-in.html", "kept", "", "DOCLING_OUTPUT_EXISTS"}, {"-in.html", "-in.html", "", contract.UsageInvalid}, {"-in.html", "out", "chunks", contract.UsageInvalid},
	} {
		call.Args = []string{tc.in, tc.out}
		call.Flags["to"] = tc.to
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
	}
	t.Setenv("PATH", t.TempDir())
	call.Flags["to"] = "md"
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
}

const output = `while [ "$1" != --output-file ]; do shift || exit 1; done
`

func TestConversion(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	call, r, _ := setup(t, output+`printf Body > "$2"`)
	if err := os.MkdirAll("tree/child", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("tree/child", "link"); err != nil {
		t.Fatal(err)
	}
	call.Args[1] = "link/../out.md"
	var buf bytes.Buffer
	call.Stdout = &buf
	for _, dry := range []string{"true", "false"} {
		call.Flags["dry-run"] = dry
		out := handle(t.Context(), call)
		if r.Decide(out).Exit != 0 || !strings.Contains(buf.String(), "out.md") {
			t.Fatal(out, buf.String())
		}
		buf.Reset()
		if _, err := os.Stat("tree/out.md"); dry == "true" && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if info, err := os.Stat("tree/out.md"); err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatal(info, err)
	}
	if b, err := os.ReadFile("tree/out.md"); err != nil || string(b) != "Body" {
		t.Fatal(string(b), err)
	}
}

func TestFailedPublication(t *testing.T) {
	for _, script := range []string{"exit 9", output + `printf '{' > "$2"`} {
		t.Run(script, func(t *testing.T) {
			call, r, _ := setup(t, script)
			call.Flags["to"] = "json"
			if got := r.Decide(handle(t.Context(), call)); got.Lead != contract.Runtime {
				t.Fatal(got)
			}
			if _, err := os.Stat("out.md"); !os.IsNotExist(err) {
				t.Fatal(err)
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	call, r, dir := setup(t, `: > "$MARKER"; exec /bin/sleep 60`)
	marker := filepath.Join(t.TempDir(), "marker")
	t.Setenv("MARKER", marker)
	providertest.Cancels(t, r, providertest.CancelCase{Marker: marker, Signal: syscall.SIGTERM, Want: contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, call) })
}

func TestCompetingWriter(t *testing.T) {
	call, registry, dir := setup(t, output+`printf competitor > out.md
printf Body > "$2"`)
	if got := registry.Decide(handle(t.Context(), call)); got.Lead != "DOCLING_OUTPUT_EXISTS" {
		t.Fatal(got)
	}
	if b, err := os.ReadFile("out.md"); err != nil || string(b) != "competitor" {
		t.Fatal(string(b), err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 3 {
		t.Fatal(entries, err)
	}
}

func TestMalformedCatalogs(t *testing.T) {
	call, registry, _ := setup(t, "echo 'unexpected response'")
	for _, path := range []string{"docling options", "docling models"} {
		call.Path = path
		call.Args = []string{"ocr"}
		if path == "docling models" {
			call.Args = nil
		}
		if got := registry.Decide(handle(t.Context(), call)); got.Lead != contract.Runtime {
			t.Fatal(got)
		}
	}
}
