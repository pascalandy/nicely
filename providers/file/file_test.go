package file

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

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	refuses := func(call provider.Call, want contract.Verdict) {
		t.Helper()
		for _, call.JSON = range []bool{true, false} {
			out := Provider.Handlers[call.Path](t.Context(), call)
			if got := m.Registry().Decide(out); got != want {
				t.Fatalf("%s: got %v, want %v", call.Path, got, want)
			}
		}
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	dir := t.TempDir()
	call := provider.Call{Printer: testPrinter(t), Args: []string{filepath.Join(dir, "sample")}}
	for _, job := range []string{"identify", "sum"} {
		call.Path = "file " + job
		refuses(call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman})
	}
	marker := filepath.Join(bin, "started")
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo file-5.48; exit 0; fi\n: > '" + marker + "'\nexec /bin/sleep 10\n"
	if err := os.WriteFile(filepath.Join(bin, "file"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	call.Path = "file identify"
	refuses(call, contract.Verdict{Lead: "FILE_INPUT", Exit: contract.ExitUsage})
	if err := os.WriteFile(call.Args[0], []byte("sample"), 0o600); err != nil {
		t.Fatal(err)
	}
	providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: syscall.SIGINT, Want: contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return Provider.Handlers[call.Path](ctx, call) })
}
