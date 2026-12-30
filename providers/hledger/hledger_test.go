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

func assertVerdict(t *testing.T, call provider.Call, want contract.Verdict) {
	t.Helper()
	for _, jsonMode := range []bool{false, true} {
		c := call
		c.JSON = jsonMode
		var buf bytes.Buffer
		c.Stdout = &buf
		v := registry(t).Decide(handle(t.Context(), c))
		if v.Lead != want.Lead || v.Exit != want.Exit {
			t.Fatalf("json=%v: got %+v, want %+v", jsonMode, v, want)
		}
		if jsonMode && buf.Len() != 0 {
			t.Fatalf("json mode wrote stdout: %q", buf.String())
		}
	}
}

func TestRefusals(t *testing.T) {
	src := write(t, "data.journal", "; sample\n")
	call := provider.Call{Path: "hledger catchup", Args: []string{src, src + ".out"}, Printer: testPrinter(t)}
	t.Setenv("PATH", t.TempDir())
	prereq := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	providertest.Refuses(t, Provider, call, prereq, filepath.Dir(src))
	assertVerdict(t, call, prereq)
	fake(t, "exit 8")
	call.Args[1] = src
	invalid := contract.Verdict{Lead: client.Invalid, Exit: contract.ExitUsage}
	providertest.Refuses(t, Provider, call, invalid, filepath.Dir(src))
	assertVerdict(t, call, invalid)
}

func TestReports(t *testing.T) {
	src := write(t, "book", "; entries\n")
	printer := testPrinter(t)
	fake(t, "echo assets")
	var plain, quiet bytes.Buffer
	out := handle(t.Context(), provider.Call{Path: "hledger accounts", Args: []string{src}, Printer: printer, Stdout: &plain})
	if len(out.Errors) != 0 || plain.String() != "assets\n" {
		t.Fatalf("%+v %q", out, plain.String())
	}
	out = handle(t.Context(), provider.Call{Path: "hledger accounts", Args: []string{src}, JSON: true, Printer: printer, Stdout: &quiet})
	if len(out.Errors) != 0 || quiet.Len() != 0 {
		t.Fatalf("%+v %q", out, quiet.String())
	}
	fake(t, "exit 0")
	plain.Reset()
	quiet.Reset()
	out = handle(t.Context(), provider.Call{Path: "hledger check", Args: []string{src}, Printer: printer, Stdout: &plain})
	if len(out.Errors) != 0 || plain.String() == "" {
		t.Fatalf("%+v %q", out, plain.String())
	}
	out = handle(t.Context(), provider.Call{Path: "hledger check", Args: []string{src}, JSON: true, Printer: printer, Stdout: &quiet})
	if len(out.Errors) != 0 || quiet.Len() != 0 {
		t.Fatalf("%+v %q", out, quiet.String())
	}
	call := provider.Call{Path: "hledger accounts", Args: []string{src}, Printer: printer}
	runtime := contract.Verdict{Lead: contract.Runtime, Exit: 1}
	for _, body := range []string{
		"printf partial",
		"exit 1",
		"echo 'hledger: Error: Equation for Internal Rate of Return (IRR) can not be solved.' >&2; exit 1",
		"printf '\\000\\n'",
		"printf '\\377\\n'",
	} {
		fake(t, body)
		assertVerdict(t, call, runtime)
	}
	fake(t, "echo unexpected")
	assertVerdict(t, provider.Call{Path: "hledger check", Args: []string{src}, Printer: printer}, runtime)
	invalid := contract.Verdict{Lead: client.Invalid, Exit: 2}
	for _, msg := range []string{
		"unexpected input",
		`aregister needs an ACCTPAT argument to select an account, but "assets:missing" did not match any account.`,
		"No relevant transactions found. Check your investments query",
		"Need some transactions classed as investment and not pnl, but the pnl query matches any transaction - will be unable to compute the rates of return",
	} {
		fake(t, "echo 'hledger: Error: "+msg+"' >&2; exit 1")
		assertVerdict(t, call, invalid)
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
