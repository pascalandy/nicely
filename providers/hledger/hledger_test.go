package hledger

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/hledger/client"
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

func write(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func fake(t *testing.T, body string) {
	path := write(t, "hledger", "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'hledger 1.52.4, linux-x86_64'; exit; fi\n"+body+"\n")
	t.Setenv("PATH", filepath.Dir(path))
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRefusals(t *testing.T) {
	src := write(t, "data.journal", "; sample\n")
	call := provider.Call{Path: "hledger catchup", Args: []string{src, src}, Printer: testPrinter(t)}
	t.Setenv("PATH", t.TempDir())
	call.Args[1] = src + ".out"
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, filepath.Dir(src))
	fake(t, "exit 8")
	call.Args[1] = src
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: client.Invalid, Exit: contract.ExitUsage}, filepath.Dir(src))
}

func TestReports(t *testing.T) {
	src := write(t, "book", "; entries\n")
	var buf bytes.Buffer
	call := provider.Call{Path: "hledger accounts", Args: []string{src}, Printer: testPrinter(t), Stdout: &buf}
	fake(t, "echo assets")
	out := handle(t.Context(), call)
	if len(out.Errors) != 0 || buf.String() != "assets\n" {
		t.Fatalf("%+v %q", out, buf.String())
	}
	for _, body := range []string{"printf partial", "exit 1", "printf '\\000\\n'"} {
		fake(t, body)
		if v := registry(t).Decide(handle(t.Context(), call)); v.Lead != contract.Runtime || v.Exit != 1 {
			t.Fatal(v)
		}
	}
	fake(t, "echo 'hledger: Error: unexpected input' >&2; exit 1")
	if v := registry(t).Decide(handle(t.Context(), call)); v.Lead != client.Invalid || v.Exit != 2 {
		t.Fatal(v)
	}
}

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	started, kept := filepath.Join(dir, "started"), write(t, "kept.txt", "kept\n")
	fake(t, ": > '"+started+"'; exec /bin/sleep 10")
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		_ = os.Remove(started)
		printer := testPrinter(t)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: started, Signal: tc.signal, Want: tc.want, Paths: []string{kept}},
			func(ctx context.Context) contract.Outcome {
				return handle(ctx, provider.Call{Path: "hledger accounts", Args: []string{kept}, JSON: true, Printer: printer})
			})
	}
}
