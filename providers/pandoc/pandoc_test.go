package pandoc

import (
	"bytes"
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

func setup(t *testing.T, body string) (provider.Call, contract.Registry) {
	t.Helper()
	dir := t.TempDir()
	if body != "" {
		script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'pandoc 3.11'; exit 0; fi\n" + body
		if err := os.WriteFile(filepath.Join(dir, "pandoc"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	b, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "pandoc inputs", JSON: true, Printer: b.Printer("en")}, m.Registry()
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	c, _ := setup(t, "echo markdown")
	var out bytes.Buffer
	c.Stdout = &out
	for _, json := range []bool{true, false} {
		c.JSON = json
		got := read(t.Context(), c)
		data, _ := got.Data.(map[string]any)
		if data["text"] != "markdown\n" || data["bytes"] != 9 || json && out.Len() != 0 || !json && out.String() != "markdown\n" {
			t.Fatalf("%+v %q", got, out.String())
		}
	}
}

func TestErrors(t *testing.T) {
	for _, tt := range []struct {
		name, script string
		want         contract.Verdict
	}{
		{"absent", "", contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}},
		{"drift", "echo 'bad list'", contract.Verdict{Lead: contract.Runtime, Exit: 1}},
		{"unknown", "exit 42", contract.Verdict{Lead: contract.Runtime, Exit: 1}},
		{"invalid", "echo 'Unknown input format' >&2; exit 6", contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, r := setup(t, tt.script)
			for _, json := range []bool{false, true} {
				c.JSON = json
				if v := r.Decide(read(t.Context(), c)); v != tt.want {
					t.Fatalf("got %+v", v)
				}
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	for sig, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: 130},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: 143},
	} {
		marker := filepath.Join(t.TempDir(), "started")
		c, r := setup(t, ": > '"+marker+"'\nexec /bin/sleep 10")
		providertest.Cancels(t, r, providertest.CancelCase{Marker: marker, Signal: sig, Want: want}, func(ctx context.Context) contract.Outcome { return read(ctx, c) })
	}
}
