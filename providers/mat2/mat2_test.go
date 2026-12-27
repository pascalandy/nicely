package mat2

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

func fixture(t *testing.T, script string) provider.Call {
	t.Helper()
	bin := t.TempDir()
	for name, body := range map[string]string{"mat2": "if [ \"$1\" = --version ]; then echo 'mat2 0.15.0'; exit 0; fi\n" + script, "exiftool": "echo 13.68", "perl": "echo 5.44.0"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Chdir(t.TempDir())
	if err := os.WriteFile("-a.css", []byte("/*note*/body{}"), 0o600); err != nil {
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
	return provider.Call{Path: "mat2 clean", Args: []string{"-a.css", "out.css"}, Printer: b.Printer("en")}
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRefusals(t *testing.T) {
	c := fixture(t, "exit 1")
	for _, args := range [][]string{{"-a.css", "-a.css"}, {"missing/../-a.css", "out.css"}, {"-a.css", "out.png"}} {
		c.Args = args
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, ".")
	}
	c.Args = []string{"-a.css", "out.css"}
	if err := os.WriteFile("out.css", []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}, ".")
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, ".")
}

func TestDrift(t *testing.T) {
	c := fixture(t, `case "$1" in --show) echo nonsense;; --inplace) printf body > "$2";; *) exit 8;; esac`)
	for _, job := range []string{"clean", "show", "formats"} {
		c.Path = "mat2 " + job
		if job == "show" {
			c.Args = c.Args[:1]
		}
		if job == "formats" {
			c.Args = nil
		}
		o := handle(t.Context(), c)
		if len(o.Errors) != 1 || o.Errors[0].Code != contract.Runtime {
			t.Fatal(o)
		}
	}
	if _, err := os.Stat("out.css"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestClean(t *testing.T) {
	c := fixture(t, `printf 'body{}' > "$2"`)
	var out bytes.Buffer
	c.Stdout = &out
	o := handle(t.Context(), c)
	b, err := os.ReadFile("out.css")
	if err != nil || string(b) != "body{}" || !bytes.Contains(out.Bytes(), []byte("Saved")) {
		t.Fatal(o, err, out.String())
	}
}

func TestCancellation(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for sig, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT: {Lead: contract.Interrupted, Exit: 130}, syscall.SIGTERM: {Lead: contract.Terminated, Exit: 143},
	} {
		marker := filepath.Join(t.TempDir(), "started")
		c := fixture(t, ": > '"+marker+"'\nexec /bin/sleep 60")
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{"."}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}

func TestConcurrentWriter(t *testing.T) {
	c := fixture(t, `printf 'body{}' > "$2"
printf 'another writer' > out.css`)
	if err := os.WriteFile("out.css", []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Flags = map[string]string{"force": "true"}
	o := handle(t.Context(), c)
	b, err := os.ReadFile("out.css")
	if err != nil || string(b) != "another writer" || len(o.Errors) != 1 || o.Errors[0].Code != contract.Runtime {
		t.Fatal(o, err, string(b))
	}
}

func TestPathResolution(t *testing.T) {
	c := fixture(t, `printf 'body{}' > "$2"`)
	if err := os.MkdirAll("one/two", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("one/two", "link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename("-a.css", "one/a.css"); err != nil {
		t.Fatal(err)
	}
	c.Args = []string{"link/../a.css", "out.css"}
	if o := handle(t.Context(), c); len(o.Errors) > 0 {
		t.Fatal(o)
	}
}

func TestMissingPerl(t *testing.T) {
	c := fixture(t, "exit 1")
	bin := os.Getenv("PATH")
	if err := os.Rename(filepath.Join(bin, "perl"), filepath.Join(bin, "disabled")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "exiftool"), []byte("#!/bin/sh\n: > probed\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, ".")
}

func TestCompetingCreate(t *testing.T) {
	for _, force := range []string{"false", "true"} {
		c := fixture(t, `printf 'body{}' > "$2"
printf x >> out.css`)
		c.Flags = map[string]string{"force": force}
		want := contract.ConfirmationRequired
		if force == "true" {
			want = contract.Runtime
		}
		o := handle(t.Context(), c)
		b, err := os.ReadFile("out.css")
		if err != nil || string(b) != "x" || len(o.Errors) != 1 || o.Errors[0].Code != want {
			t.Fatal(o, err, string(b))
		}
	}
}
