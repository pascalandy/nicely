package gnuplot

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

func fake(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'gnuplot 6.0 patchlevel 6'; exit 0; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "gnuplot"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	for _, tc := range []struct {
		body, arg string
		code      contract.Code
	}{
		{"", "x", "PREREQ_MISSING"}, {"exit 1", "x", "RUNTIME"}, {"echo bad", "x", "RUNTIME"}, {"exit 0", "x; quit", "GNUPLOT_INVALID_INPUT"},
	} {
		if tc.body != "" {
			fake(t, tc.body)
		}
		out := draw(t.Context(), provider.Call{Path: "gnuplot plot", Args: []string{tc.arg}, Printer: testPrinter(t), JSON: true})
		if len(out.Errors) != 1 || out.Errors[0].Code != tc.code {
			t.Fatalf("%s: %+v", tc.code, out)
		}
	}
}

func TestCancels(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	fake(t, ": > '"+started+"'; exec /bin/sleep 10")
	printer := testPrinter(t)
	providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: started, Signal: syscall.SIGINT, Want: contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}}, func(ctx context.Context) contract.Outcome {
		return draw(ctx, provider.Call{Path: "gnuplot plot", Args: []string{"x"}, JSON: true, Printer: printer})
	})
}
