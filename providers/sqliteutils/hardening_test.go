package sqliteutils

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/providertest"
	"github.com/spf13/cobra"
)

func executeManifestCLI(t *testing.T, args ...string) error {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	p := bundle.Printer("en")
	root := &cobra.Command{Use: "ncly", SilenceErrors: true, SilenceUsage: true}
	command.AddGlobalFlags(root, p)
	command.AddManifest(root, p, p, m, func(contract.Command) func(*cobra.Command, []string) error {
		return func(*cobra.Command, []string) error { return nil }
	})
	root.SetArgs(append([]string{"sqliteutils"}, args...))
	return root.Execute()
}

func assertUsageInvalidCLI(t *testing.T, args ...string) {
	t.Helper()
	err := executeManifestCLI(t, args...)
	var fail *command.Failure
	if !errors.As(err, &fail) || len(fail.Outcome.Errors) != 1 {
		t.Fatalf("args %v: expected command failure, got %v", args, err)
	}
	if fail.Outcome.Errors[0].Code != contract.UsageInvalid {
		t.Fatalf("args %v: got %+v, want USAGE_INVALID", args, fail.Outcome.Errors[0])
	}
}

func TestManifestConstraints(t *testing.T) {
	for _, valid := range [][]string{
		{"query", "a.db", "select 1", "--format", "json"},
		{"query", "a.db", "select 1", "--format", "csv"},
		{"query", "a.db", "select 1", "--format", "tsv"},
		{"query", "a.db", "select 1", "--format", "nl"},
		{"query", "a.db", "select 1", "--format", "table"},
		{"memory", "a.csv", "select 1", "--format", "csv"},
		{"rows", "a.db", "t", "--format", "tsv", "--limit", "0", "--offset", "0"},
		{"search", "a.db", "t", "q", "--format", "nl", "--limit", "10", "--offset", "2"},
		{"insert", "a.db", "t", "a.csv", "--csv", "--ignore"},
		{"insert", "a.db", "t", "a.tsv", "--tsv", "--replace"},
		{"upsert", "a.db", "t", "a.nl", "--nl"},
		{"bulk", "a.db", "insert into t values(:a)", "a.csv", "--csv"},
	} {
		if err := executeManifestCLI(t, valid...); err != nil {
			t.Fatalf("valid args %v failed: %v", valid, err)
		}
	}
	for _, invalid := range [][]string{
		{"query", "a.db", "select 1", "--format", "xml"},
		{"memory", "a.csv", "select 1", "--format", "yaml"},
		{"rows", "a.db", "t", "--format", "bad"},
		{"search", "a.db", "t", "q", "--format", "bad"},
		{"rows", "a.db", "t", "--limit", "-1"},
		{"rows", "a.db", "t", "--offset", "-1"},
		{"rows", "a.db", "t", "--limit", "abc"},
		{"search", "a.db", "t", "q", "--limit", "-2"},
		{"search", "a.db", "t", "q", "--offset", "-3"},
		{"search", "a.db", "t", "q", "--offset", "xyz"},
		{"insert", "a.db", "t", "a.csv", "--csv", "--tsv"},
		{"insert", "a.db", "t", "a.csv", "--csv", "--nl"},
		{"insert", "a.db", "t", "a.csv", "--tsv", "--nl"},
		{"insert", "a.db", "t", "a.json", "--ignore", "--replace"},
		{"upsert", "a.db", "t", "a.csv", "--csv", "--tsv"},
		{"upsert", "a.db", "t", "a.csv", "--csv", "--nl"},
		{"bulk", "a.db", "insert into t values(:a)", "a.csv", "--csv", "--tsv"},
		{"bulk", "a.db", "insert into t values(:a)", "a.csv", "--tsv", "--nl"},
	} {
		assertUsageInvalidCLI(t, invalid...)
	}
}

func TestEnvironmentIsolation(t *testing.T) {
	db := fixture(t)
	t.Setenv("PYTHONPATH", "/tmp/evil-pythonpath")
	t.Setenv("PYTHONWARNINGS", "error")
	t.Setenv("PYTHONINSPECT", "1")
	t.Setenv("LC_ALL", "fr_FR.UTF-8")
	fake(t, `if [ -n "$PYTHONPATH" ] || [ -n "$PYTHONWARNINGS" ] || [ -n "$PYTHONINSPECT" ]; then echo "leaked env" >&2; exit 1; fi
if [ "$LC_ALL" != "C" ] || [ "$PYTHONUTF8" != "1" ] || [ "$PYTHONNOUSERSITE" != "1" ]; then echo "missing env" >&2; exit 1; fi
echo '[{"ok":1}]'`)
	got := handle(t.Context(), call(t, "query", db, "select 1"))
	if len(got.Errors) > 0 {
		t.Fatalf("expected isolated environment, got %+v", got.Errors)
	}
}

func TestStdoutSilenceOnErrorAndPrereqModes(t *testing.T) {
	db := fixture(t)
	dir := filepath.Dir(db)
	for _, jsonMode := range []bool{true, false} {
		t.Setenv("PATH", t.TempDir())
		c := call(t, "create-database", filepath.Join(dir, "new.db"))
		c.JSON = jsonMode
		f, err := os.CreateTemp(t.TempDir(), "stdout")
		if err != nil {
			t.Fatal(err)
		}
		c.Stdout = f
		out := handle(t.Context(), c)
		_ = f.Close()
		b, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		if len(b) != 0 {
			t.Fatalf("json=%v wrote %q to stdout on PREREQ_MISSING", jsonMode, string(b))
		}
		if v := registry(t).Decide(out); v.Lead != contract.PrereqMissing || v.Exit != contract.ExitHuman {
			t.Fatalf("json=%v got %+v", jsonMode, v)
		}
	}
	stubDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(stubDir, "sqlite-utils"), []byte("#!/bin/sh\necho hi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", stubDir)
	providertest.Refuses(t, Provider, call(t, "create-database", filepath.Join(dir, "new2.db")), contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)

	fake(t, `echo 'Error: no such table: nope' >&2; exit 1`)
	for _, jsonMode := range []bool{true, false} {
		c := call(t, "query", db, "select * from nope")
		c.JSON = jsonMode
		f, err := os.CreateTemp(t.TempDir(), "stdout")
		if err != nil {
			t.Fatal(err)
		}
		c.Stdout = f
		out := handle(t.Context(), c)
		_ = f.Close()
		b, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		if len(b) != 0 {
			t.Fatalf("json=%v wrote %q to stdout on error", jsonMode, string(b))
		}
		if v := registry(t).Decide(out); v.Lead != "SQLITEUTILS_OBJECT_MISSING" || v.Exit != 2 {
			t.Fatalf("json=%v got %+v", jsonMode, v)
		}
	}
}

func TestStderrWithExitZeroAndUmaskFrom0644Source(t *testing.T) {
	db := fixture(t)
	dir := filepath.Dir(db)
	fake(t, `echo 'warning: truncated' >&2; echo 'not-json'; exit 0`)
	for _, args := range [][]string{{"query", db, "select 1"}, {"schema", db}, {"dump", db}} {
		got := handle(t.Context(), call(t, args[0], args[1:]...))
		if v := registry(t).Decide(got); v.Lead != contract.Runtime || v.Exit != 1 {
			t.Fatalf("%v: got %+v", args, v)
		}
	}
	src := filepath.Join(dir, "source.csv")
	if err := os.WriteFile(src, []byte("id,name\n1,Apple\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(src, 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "saved.db")
	fake(t, `/bin/cp '`+db+`' "$4"`)
	old := syscall.Umask(0o077)
	out := handle(t.Context(), call(t, "save", outPath, src))
	syscall.Umask(old)
	if len(out.Errors) > 0 {
		t.Fatalf("save failed: %+v", out.Errors)
	}
	info, err := os.Stat(outPath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600, got %v err=%v", info.Mode().Perm(), err)
	}
	if !strings.HasSuffix(outPath, "saved.db") {
		t.Fatal(outPath)
	}
}
