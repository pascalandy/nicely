package zip

import (
	"archive/zip"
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

func setup(t *testing.T, body string) provider.Call {
	t.Helper()
	if e := provider.Check(Provider); e != nil {
		t.Fatal(e)
	}
	sub, e := fs.Sub(locales, "locales")
	if e != nil {
		t.Fatal(e)
	}
	b, e := i18n.Load(i18n.Locales(), sub)
	if e != nil {
		t.Fatal(e)
	}
	bin := t.TempDir()
	for name, v := range map[string]string{"zip": "3.0", "unzip": "6.00"} {
		if e = os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nif [ \"$1\" = -v ]; then echo "+v+"; exit 0; fi\n"+body), 0o700); e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("PATH", bin)
	t.Chdir(t.TempDir())
	f, e := os.Create("a.zip")
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(f)
	if _, e = z.Create("note"); e != nil {
		t.Fatal(e)
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	return provider.Call{Path: "zip extract", Args: []string{"a.zip", "out"}, Printer: b.Printer("en"), JSON: true}
}

func TestRefusals(t *testing.T) {
	c := setup(t, "exit 1")
	c.Args[1] = "a.zip"
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "ZIP_OUTPUT_EXISTS", Exit: 2}, "a.zip")
	c.Args[0] = "absent"
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "ZIP_INVALID_INPUT", Exit: 2}, "a.zip")
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, "a.zip")
	c.Path = "zip create"
	c.Args = []string{"out.zip", "a.zip"}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, "a.zip")
}

func TestRuntime(t *testing.T) {
	c := setup(t, "exit 41")
	m, e := contract.ParseManifest(manifest, "")
	if e != nil {
		t.Fatal(e)
	}
	if v := m.Registry().Decide(handle(t.Context(), c)); v.Lead != contract.Runtime || v.Exit != 1 {
		t.Fatal(v)
	}
}

func TestCancel(t *testing.T) {
	for _, s := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(s.String(), func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "started")
			c := setup(t, ": > \""+marker+"\"\nexec /bin/sleep 10")
			m, e := contract.ParseManifest(manifest, "")
			if e != nil {
				t.Fatal(e)
			}
			want := contract.Verdict{Lead: contract.Interrupted, Exit: 130}
			if s == syscall.SIGTERM {
				want = contract.Verdict{Lead: contract.Terminated, Exit: 143}
			}
			providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: s, Want: want, Paths: []string{"a.zip"}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
		})
	}
}
