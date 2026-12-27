package himalaya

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

func TestManifest(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func callFor(t *testing.T, root string) provider.Call {
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "himalaya message delete", Args: []string{"mbox", root, "inbox", "sample"}, Printer: bundle.Printer("en"), JSON: true, Flags: map[string]string{}}
}

func fake(t *testing.T, version, body string) {
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'himalaya v" + version + "'; exit 0; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "himalaya"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	c := callFor(t, dir)
	t.Setenv("PATH", "")
	prereq := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	providertest.Refuses(t, Provider, c, prereq, dir)
	fake(t, "3.0.0", "exit 1")
	providertest.Refuses(t, Provider, c, prereq, dir)
	fake(t, "2.2.1", "exit 1")
	for _, bad := range []string{"imap", "smtp", "gmail", "msgraph", "jmap", "sieve", "--send"} {
		c.Args[0] = bad
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	}
	c.Args[0] = "mbox"
	c.Args[3] = "--send"
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
}

func TestMalformed(t *testing.T) {
	c := callFor(t, t.TempDir())
	c.Flags["force"] = "true"
	for _, body := range []string{"exit 1", "echo '{'", "echo '{}'", "echo '{\"action\":\"deleted\",\"count\":0}'"} {
		fake(t, "2.2.1", body)
		out := handle(t.Context(), c)
		if len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
			t.Fatal(out)
		}
	}
}

func TestCancellation(t *testing.T) {
	dir := t.TempDir()
	c := callFor(t, dir)
	c.Flags["force"] = "true"
	marker := filepath.Join(t.TempDir(), "started")
	fake(t, "2.2.1", "echo started > '"+marker+"'\nexec /bin/sleep 10")
	providertest.Cancels(t, contract.Core, providertest.CancelCase{Marker: marker, Signal: syscall.SIGTERM, Want: contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
}
