package gocli

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func call(t *testing.T, path string, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: path, Args: args, Printer: bundle.Printer("en"), JSON: true}
}

func fake(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte("#!/bin/sh\nif [ \"$1\" = version ]; then echo 'go version go1.27.5 linux/amd64'; exit 0; fi\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestAbsent(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	checkReadFailure(t, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman})
}

func TestRefusals(t *testing.T) {
	fake(t, "exit 99")
	src, out := t.TempDir(), t.TempDir()
	for _, tc := range []struct {
		src  string
		code contract.Code
	}{{src, "GO_OCCUPIED"}, {filepath.Join(src, "missing"), "GO_INVALID_INPUT"}} {
		providertest.Refuses(t, Provider, call(t, "go build", tc.src, out), contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, src, out)
	}
}

func TestMalformed(t *testing.T) {
	for _, script := range []string{"echo invalid", "exit 9"} {
		fake(t, script)
		checkReadFailure(t, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime})
	}
}

func TestConsent(t *testing.T) {
	fake(t, "exit 99")
	c := call(t, "go build", t.TempDir(), filepath.Join(t.TempDir(), "out"))
	checkVerdict(t, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage})
}

func checkReadFailure(t *testing.T, want contract.Verdict) {
	t.Helper()
	checkVerdict(t, call(t, "go version"), want)
}

func checkVerdict(t *testing.T, c provider.Call, want contract.Verdict) {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	got := m.Registry().Decide(Provider.Handlers[c.Path](t.Context(), c))
	if got.Lead != want.Lead || got.Exit != want.Exit {
		t.Fatalf("%+v", got)
	}
}

func TestDryRunNeverExecutes(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.Mkdir(src, 0o700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, "ran")
	t.Setenv("TEST_MARKER", marker)
	fake(t, `: > "$TEST_MARKER"; exit 1`)
	c := call(t, "go run", src, filepath.Join(root, "out"))
	c.Flags = map[string]string{"dry-run": "true", "force": "true"}
	o := Provider.Handlers[c.Path](t.Context(), c)
	if len(o.Errors) > 0 || o.Data.(map[string]any)["dry_run"] != true {
		t.Fatalf("%+v", o)
	}
	for _, path := range []string{marker, c.Args[1]} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected effect at %s: %v", path, err)
		}
	}
}

func TestCopyAndPublish(t *testing.T) {
	src := t.TempDir()
	dest := filepath.Join(t.TempDir(), "copy")
	in := filepath.Join(src, "main.go")
	if err := os.WriteFile(in, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, `test "$1" = -C || exit 1
test "$GOENV" = off && test "$GOPROXY" = off && test "$GOTOOLCHAIN" = local || exit 1
echo formatted > "$2/main.go"`)
	c := call(t, "go fmt", src, dest)
	c.Flags = map[string]string{"force": "true"}
	if o := Provider.Handlers[c.Path](t.Context(), c); len(o.Errors) > 0 {
		t.Fatalf("%+v", o)
	}
	for name, want := range map[string]string{in: "original", filepath.Join(dest, "main.go"): "formatted\n"} {
		got, err := os.ReadFile(name)
		if err != nil || string(got) != want {
			t.Fatalf("%s: %q %v", name, got, err)
		}
	}
}

func TestConcurrentOutput(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(root, "copy")
	t.Setenv("TEST_DEST", dest)
	fake(t, `echo protected > "$TEST_DEST"`)
	c := call(t, "go fmt", t.TempDir(), dest)
	c.Flags = map[string]string{"force": "true"}
	o := Provider.Handlers[c.Path](t.Context(), c)
	if len(o.Errors) != 1 || o.Errors[0].Code != "GO_OCCUPIED" {
		t.Fatalf("%+v", o)
	}
	b, err := os.ReadFile(dest)
	if err != nil || string(b) != "protected\n" {
		t.Fatalf("%q %v", b, err)
	}
}
