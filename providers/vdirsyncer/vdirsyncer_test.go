package vdirsyncer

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

func setup(t *testing.T) provider.Call {
	t.Helper()
	dir := t.TempDir()
	for _, side := range []string{"left", "right"} {
		if err := os.MkdirAll(filepath.Join(dir, "-pair", side), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	return provider.Call{Printer: bundle.Printer("en"), Path: "vdirsyncer sync", Args: []string{"-pair", "out"}}
}

func fake(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "vdirsyncer"), []byte("#!/bin/sh\n"+`if [ "$1" = "--version" ]; then echo "vdirsyncer, version 0.21.0"; exit 0; fi
`+body), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	call := setup(t)
	t.Setenv("PATH", t.TempDir())
	for _, v := range []string{"sync", "metasync", "discover"} {
		call.Path = "vdirsyncer " + v
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, ".")
	}
	fake(t, "exit 1")
	call.Args[1] = "-pair"
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: "VDIRSYNCER_OUTPUT_UNAVAILABLE", Exit: contract.ExitUsage}, ".")
	call.Args[1] = "out"
	for _, file := range []string{"a.ics", "a.vcf"} {
		if err := os.WriteFile("-pair/left/"+file, []byte("BEGIN:VCALENDAR"), 0o600); err != nil {
			t.Fatal(err)
		}
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: "VDIRSYNCER_INVALID_PAIR", Exit: contract.ExitUsage}, ".")
		if err := os.Remove("-pair/left/" + file); err != nil {
			t.Fatal(err)
		}
	}
	call.Args[0] = "missing/../-pair"
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: "VDIRSYNCER_INVALID_PAIR", Exit: contract.ExitUsage}, ".")
}

func TestPlanAndFailure(t *testing.T) {
	call := setup(t)
	fake(t, "echo '{'")
	if err := os.Symlink("-pair/left", "link"); err != nil {
		t.Fatal(err)
	}
	call.Args[0] = "link/.."
	var buf bytes.Buffer
	call.Stdout = &buf
	call.Flags = map[string]string{"dry-run": "true"}
	if out := handle(t.Context(), call); len(out.Errors) != 0 || !bytes.Contains(buf.Bytes(), []byte("Synchronize")) {
		t.Fatalf("%+v %s", out, buf.String())
	}
	call.Flags = nil
	for _, body := range []string{"echo '{'", "exit 1"} {
		fake(t, body)
		out := handle(t.Context(), call)
		if len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
			t.Fatal(out)
		}
		if _, err := os.Stat("out"); !os.IsNotExist(err) {
			t.Fatal("published failed output")
		}
	}
}

func TestCancel(t *testing.T) {
	call := setup(t)
	marker := filepath.Join(t.TempDir(), "started")
	fake(t, ": > "+marker+"\nexec /bin/sleep 10")
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: syscall.SIGTERM, Want: contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}, Paths: []string{"."}}, func(ctx context.Context) contract.Outcome { return handle(ctx, call) })
}
