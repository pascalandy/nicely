package trafilatura

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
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

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func fake(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'Trafilatura 2.4.0'; exit 0; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "trafilatura"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, body, format string
		code               contract.Code
		exit               int
	}{
		{"missing", "", "", contract.PrereqMissing, 78},
		{"input", "exit 0", "", "TRAFILATURA_INPUT", 2},
		{"empty", "exit 0", "", "TRAFILATURA_EMPTY", 2},
		{"blank", "echo '   '", "", "TRAFILATURA_EMPTY", 2},
		{"empty-json", `echo '{"text":" "}'`, "json", "TRAFILATURA_EMPTY", 2},
		{"failure", "exit 4", "", contract.Runtime, 1},
		{"malformed", "echo '{'", "json", contract.Runtime, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PATH", t.TempDir())
			if tc.body != "" {
				fake(t, tc.body)
			}
			path := "-"
			if tc.name == "input" {
				path = filepath.Join(t.TempDir(), "absent")
			}
			for _, machine := range []bool{false, true} {
				call := provider.Call{Path: "trafilatura extract", JSON: machine, Args: []string{path}, Flags: map[string]string{"format": tc.format}, Printer: testPrinter(t)}
				got := registry(t).Decide(extract(t.Context(), call))
				if got.Lead != tc.code || int(got.Exit) != tc.exit {
					t.Fatalf("got %+v", got)
				}
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		marker := filepath.Join(t.TempDir(), "started")
		fake(t, ": > '"+marker+"'\nexec /bin/sleep 10")
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want}, func(ctx context.Context) contract.Outcome {
			return extract(ctx, provider.Call{Path: "trafilatura extract", Args: []string{"-"}, JSON: true, Printer: testPrinter(t)})
		})
	}
}
