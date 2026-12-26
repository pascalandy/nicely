package rmlint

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

const clean = `[{"description":"rmlint json-dump of lint files","checksum_type":"blake2b"},{"progress":100,"aborted":false,"duplicates":0,"duplicate_sets":0}]`

func fake(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	script = "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'version 2.11.0+gfd20430e'; exit 0; fi\n" + script
	if err := os.WriteFile(filepath.Join(dir, "rmlint"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func fixture(t *testing.T) provider.Call {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.WriteFile("-input", []byte("kept"), 0o600); err != nil {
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
	return provider.Call{Path: "rmlint duplicates", Args: []string{"-input", "out"}, Printer: b.Printer("en"), JSON: true}
}

func TestRefusals(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	c := fixture(t)
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, ".")
	fake(t, "exit 1")
	if err := os.WriteFile("occupied", []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		in, out string
		code    contract.Code
	}{
		{"missing/../-input", "out", contract.UsageInvalid},
		{"-input", "missing/../out", contract.UsageInvalid},
		{"-input", "-input", contract.UsageInvalid},
		{"-input", "occupied", contract.ConfirmationRequired},
	} {
		c.Args = []string{tc.in, tc.out}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, ".")
	}
	c.Path = "rmlint replay"
	c.Args = []string{"-input", ".", "out"}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, ".")
}

func TestFailure(t *testing.T) {
	for _, script := range []string{"echo unknown >&2; exit 7", "echo '['", "echo '" + clean + " garbage'"} {
		c := fixture(t)
		fake(t, script)
		out := handle(t.Context(), c)
		entries, err := os.ReadDir(".")
		if err != nil || len(entries) != 1 || entries[0].Name() != "-input" || len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
			t.Fatalf("%v %v %v", out, entries, err)
		}
	}
}

func TestPublication(t *testing.T) {
	c := fixture(t)
	if err := os.MkdirAll("dir/child", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("dir/child", "link"); err != nil {
		t.Fatal(err)
	}
	c.Args[1] = "link/../out"
	fake(t, `[ "$5" = -- ] && [ "$6" = ./-input ] || exit 9
echo '`+clean+`'`)
	c.JSON = false
	var text bytes.Buffer
	c.Stdout = &text
	c.Flags = map[string]string{"dry-run": "true"}
	if out := handle(t.Context(), c); len(out.Errors) != 0 || !strings.Contains(text.String(), "Would write") {
		t.Fatal(out, text.String())
	}
	if _, err := os.Stat("dir/out"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	c.Flags = nil
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	out := handle(t.Context(), c)
	b, err := os.ReadFile("dir/out")
	if err != nil || string(b) != clean+"\n" || !strings.Contains(text.String(), "Saved 0 findings") {
		t.Fatal(out, err, text.String())
	}
	info, err := os.Stat("dir/out")
	if err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatal(info, err)
	}
}

func TestRace(t *testing.T) {
	c := fixture(t)
	fake(t, "echo competitor >out; echo '"+clean+"'")
	out := handle(t.Context(), c)
	b, err := os.ReadFile("out")
	if err != nil || string(b) != "competitor\n" || len(out.Errors) != 1 || out.Errors[0].Code != contract.ConfirmationRequired {
		t.Fatal(out, err)
	}
}

func TestCancel(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		signal os.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		c := fixture(t)
		marker := filepath.Join(t.TempDir(), "started")
		fake(t, ": > '"+marker+"'\nexec /bin/sleep 10")
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{"."}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}
