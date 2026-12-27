package khard

import (
	"context"
	"io/fs"
	"os"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func testCall(t *testing.T, dir string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	b, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/contact.yaml", []byte("First name: Alice"), 0o600); err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "khard new", Printer: b.Printer("en"), JSON: true, Args: []string{dir + "/contact.yaml", dir + "/out.vcf"}}
}

func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(bin+"/khard", []byte("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'khard 0.22.0'; exit 0; fi\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestRefusals(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	c := testCall(t, dir)
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
	fake(t, "exit 9")
	c.Args[1] = c.Args[0]
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
	c.Args[1] = dir + "/out.vcf"
	if err := os.WriteFile(dir+"/out.vcf", []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}, dir)
}

func TestMalformed(t *testing.T) {
	for _, script := range []string{"exit 0", "exit 9"} {
		fake(t, script)
		dir := t.TempDir()
		o := handle(t.Context(), testCall(t, dir))
		if len(o.Errors) != 1 || o.Errors[0].Code != contract.Runtime {
			t.Fatal(o)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
			t.Fatal(files, err)
		}
	}
}

func TestCancel(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sig  syscall.Signal
		code contract.Code
		exit contract.ExitCode
	}{{syscall.SIGINT, contract.Interrupted, 130}, {syscall.SIGTERM, contract.Terminated, 143}} {
		dir := t.TempDir()
		marker := t.TempDir() + "/start"
		fake(t, ": > \""+marker+"\"\nexec /bin/sleep 10")
		c := testCall(t, dir)
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: tc.sig, Want: contract.Verdict{Lead: tc.code, Exit: tc.exit}, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}

func TestReport(t *testing.T) {
	c := testCall(t, t.TempDir())
	c.Path = "khard list"
	c.Args = c.Args[:1]
	fake(t, "printf 'test-c\\tZoë\\tÉtoile\\n東京\\tVide\\n'")
	o := handle(t.Context(), c)
	if len(o.Errors) != 0 || o.Data.(map[string]any)["text"] != "test-c\tZoë\tÉtoile\n東京\tVide\n" {
		t.Fatal(o)
	}
	fake(t, "exit 1")
	o = handle(t.Context(), c)
	if len(o.Errors) != 0 || o.Data.(map[string]any)["found"] != false {
		t.Fatal(o)
	}
	fake(t, "echo 'Error: Could not parse file broken.vcf' >&2; exit 1")
	o = handle(t.Context(), c)
	if len(o.Errors) != 1 || o.Errors[0].Code != contract.UsageInvalid {
		t.Fatal(o)
	}
}

func TestExport(t *testing.T) {
	dir := t.TempDir()
	c := testCall(t, dir)
	c.Path = "khard export"
	card := "BEGIN:VCARD\nVERSION:3.0\nUID:test\nFN:Alice\nEND:VCARD\n"
	if err := os.WriteFile(c.Args[0], []byte(card), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, "for last do :; done\nprintf '%s' '"+card+"' > \"$last\"")
	c.Flags = map[string]string{"dry-run": "true"}
	if o := handle(t.Context(), c); len(o.Errors) != 0 {
		t.Fatal(o)
	}
	if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	c.Flags = nil
	if o := handle(t.Context(), c); len(o.Errors) != 0 {
		t.Fatal(o)
	}
	got, err := os.ReadFile(c.Args[1])
	if err != nil || string(got) != card {
		t.Fatal(string(got), err)
	}
	c.Flags = map[string]string{"force": "true"}
	fake(t, "for last do :; done\necho BEGIN:VCARD > \"$last\"")
	if o := handle(t.Context(), c); len(o.Errors) != 1 || o.Errors[0].Code != contract.Runtime {
		t.Fatal(o)
	}
	got, err = os.ReadFile(c.Args[1])
	if err != nil || string(got) != card {
		t.Fatal(string(got), err)
	}
}
