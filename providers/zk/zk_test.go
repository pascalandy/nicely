package zk

import (
	"context"
	"io"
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

func TestContract(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	call := provider.Call{Path: "zk init", Args: []string{filepath.Join(dir, "notes")}, Printer: testPrinter(t)}
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
}

func TestCancellation(t *testing.T) {
	bin := t.TempDir()
	marker := filepath.Join(bin, "started")
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'zk 0.15.7'; exit 0; fi\n: > '" + marker + "'\nexec /bin/sleep 60\n"
	if err := os.WriteFile(filepath.Join(bin, "zk"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	dir := t.TempDir()
	call := provider.Call{Path: "zk init", Args: []string{filepath.Join(dir, "notes")}, Printer: testPrinter(t), JSON: true}
	providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: syscall.SIGINT, Want: contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return run(ctx, call) })
}

func TestUnrecognizedFailure(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'zk 0.15.7'; exit 0; fi\necho 'unexpected failure' >&2\nexit 9\n"
	if err := os.WriteFile(filepath.Join(bin, "zk"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	dir := t.TempDir()
	call := provider.Call{Path: "zk init", Args: []string{filepath.Join(dir, "notes")}, Printer: testPrinter(t), JSON: true}
	if got := registry(t).Decide(run(t.Context(), call)); got.Lead != contract.Runtime || got.Exit != contract.ExitRuntime {
		t.Fatalf("unexpected verdict %v", got)
	}
	call.Args[0] = dir
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: "ZK_OCCUPIED", Exit: contract.ExitUsage}, dir)
}

func TestNotebookPaths(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	if err := os.MkdirAll("target/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target/sub", "link"); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.WriteFile(bin+"/zk", []byte(`#!/bin/sh
if [ "$1" = --version ]; then echo 0.15.7; exit; fi
case "$4" in
init) /bin/mkdir -p "$5/.zk"; echo '[note]' > "$5/.zk/config.toml";;
list) test "$9" = '--match=one,two' || exit 9; echo '[]';;
esac
`), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	c := provider.Call{Path: "zk init", Args: []string{"missing/../fresh"}, Flags: map[string]string{}, Printer: testPrinter(t), JSON: true}
	invalid := contract.Verdict{Lead: "ZK_INVALID_NOTEBOOK", Exit: contract.ExitUsage}
	providertest.Refuses(t, Provider, c, invalid, dir)
	c.Args[0] = "link/../-notes/"
	c.Stdout = io.Discard
	if out := run(t.Context(), c); len(out.Errors) > 0 {
		t.Fatal(out.Errors)
	}
	if info, err := os.Stat("target/-notes/.zk/config.toml"); err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("private config: %v, %v", info, err)
	}
	t.Chdir(dir + "/target")
	c.Path = "zk list"
	c.Args[0] = "-notes"
	c.Flags["match"] = "one,two"
	if out := run(t.Context(), c); len(out.Errors) > 0 {
		t.Fatal(out.Errors)
	}
	if err := os.WriteFile("-notes/.zk/templates", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c.Path = "zk new"
	c.Flags = map[string]string{"title": "Demo"}
	providertest.Refuses(t, Provider, c, invalid, dir+"/target/-notes")
}
