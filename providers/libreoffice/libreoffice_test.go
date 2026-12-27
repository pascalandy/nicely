package libreoffice

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

func printer(t *testing.T) *i18n.Printer {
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
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "note.txt")
	out := filepath.Join(dir, "note.pdf")
	if err := os.WriteFile(in, []byte("Orchard"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := provider.Call{Path: "libreoffice convert", Args: []string{in, out}, JSON: true, Printer: printer(t)}
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	c.Flags = nil
	c.Args[1] = in
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	c.Args[1] = out
	marker := filepath.Join(t.TempDir(), "started")
	for name, v := range map[string]string{"soffice": "26.8.3.1", "basename": "9.12", "dirname": "9.12", "ls": "9.12", "uname": "9.12", "grep": "3.12-modified", "sed": "4.10"} {
		script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo " + v + "; exit 0; fi\n: > '" + marker + "'\nexec /bin/sleep 10\n"
		if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: syscall.SIGINT, Want: contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
}
