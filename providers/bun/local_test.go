package bun

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestLocalRefusals(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", t.TempDir())
	put(t, "one.json", `{"name":"qa-dep","version":"1.0.0"}`)
	put(t, "two.json", `{"name":"qa-dep","version":"1.1.0"}`)
	put(t, "other.json", `{"name":"other","version":"1.1.0"}`)
	put(t, "scripts.json", `{"name":"qa-dep","version":"1.0.0","scripts":{"install":"exit 1"}}`)
	put(t, "registry.json", `{"name":"qa-dep","version":"1.0.0","dependencies":{"other":"latest"}}`)
	check := func(op string, args []string, want contract.Verdict) {
		t.Helper()
		c := call(t, op, args...)
		got := registry(t).Decide(Provider.Handlers[c.Path](t.Context(), c))
		if got.Exit != want.Exit || got.Lead != want.Lead {
			t.Fatalf("%s %v: %v", op, args, got)
		}
	}
	for _, op := range []string{"install", "add", "remove", "update"} {
		args := []string{"one.json"}
		bad := []string{"https://example.com/a", "http://localhost:8080/a", "//example.com/a", "scripts.json", "registry.json"}
		if op == "update" {
			args = append(args, "two.json")
			bad = append(bad, "one.json", "other.json")
		}
		check(op, args, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78})
		for _, input := range bad {
			args[len(args)-1] = input
			check(op, args, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2})
		}
	}
}

func TestLocalNoEffect(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "old.json", `{"name":"qa-dep","version":"1.0.0"}`)
	put(t, "new.json", `{"name":"qa-dep","version":"1.1.0"}`)
	put(t, "package.json", "untouched")
	fake(t, "exit 0")
	for _, op := range []string{"install", "add", "remove", "update"} {
		args := []string{"old.json"}
		if op == "update" {
			args = append(args, "new.json")
		}
		c := call(t, op, args...)
		if v := registry(t).Decide(local(op)(t.Context(), c)); v.Lead != contract.Runtime {
			t.Fatal(op, v)
		}
	}
	if data, err := os.ReadFile("package.json"); err != nil || string(data) != "untouched" {
		t.Fatal("caller project changed")
	}
}

func TestLocalCancel(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "old.json", `{"name":"qa-dep","version":"1.0.0"}`)
	marker := filepath.Join(t.TempDir(), "started")
	fake(t, ": > '"+marker+"'\nexec /bin/sleep 10")
	c := call(t, "install", "old.json")
	providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: syscall.SIGTERM, Want: contract.Verdict{Lead: contract.Terminated, Exit: 143}, Paths: []string{"old.json"}}, func(ctx context.Context) contract.Outcome { return local("install")(ctx, c) })
}

func TestLocalTemporaryProject(t *testing.T) {
	caller := t.TempDir()
	t.Chdir(caller)
	scratch := t.TempDir()
	t.Setenv("TMPDIR", scratch)
	t.Setenv("EXPECTED_SCRATCH", scratch)
	put(t, "old.json", `{"name":"qa-dep","version":"1.0.0"}`)
	put(t, "package.json", "caller")
	fake(t, `set -eu
test "$1" = install && test "$2" = --cwd || exit 1
root=${3%/app}
test "${root%/*}" = "$EXPECTED_SCRATCH"
test "$HOME" = "$root/home"
test "$TMPDIR" = "$root/tmp"
test "$BUN_INSTALL_CACHE_DIR" = "$root/cache"
test -d "$HOME" && test -d "$TMPDIR" && test -d "$BUN_INSTALL_CACHE_DIR" || exit 1
test -f "$3/package.json"
test -f "$root/old.tgz"
printf '%s' "$root" > observed
exit 1`)
	c := call(t, "install", "old.json")
	local("install")(t.Context(), c)
	root, err := os.ReadFile("observed")
	if err != nil || filepath.Dir(string(root)) != scratch {
		t.Fatalf("private project missing: %q %v", root, err)
	}
	if _, err = os.Stat(string(root)); !os.IsNotExist(err) {
		t.Fatal("temporary project survived failure")
	}
	if data, err := os.ReadFile("package.json"); err != nil || string(data) != "caller" {
		t.Fatal("caller project changed")
	}
}
