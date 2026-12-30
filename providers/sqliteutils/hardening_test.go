package sqliteutils

import (
	"encoding/json"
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
	"github.com/pascalandy/nicely/sdk/provider"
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
	t.Setenv("PATH", t.TempDir())
	assertSilentFailure(t, func() provider.Call {
		return call(t, "create-database", filepath.Join(dir, "new.db"))
	}, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman})

	stubDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(stubDir, "sqlite-utils"), []byte("#!/bin/sh\necho hi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", stubDir)
	providertest.Refuses(t, Provider, call(t, "create-database", filepath.Join(dir, "new2.db")), contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)

	fake(t, `echo 'Error: no such table: nope' >&2; exit 1`)
	assertSilentFailure(t, func() provider.Call {
		return call(t, "query", db, "select * from nope")
	}, contract.Verdict{Lead: "SQLITEUTILS_OBJECT_MISSING", Exit: 2})
}

func assertSilentFailure(t *testing.T, makeCall func() provider.Call, want contract.Verdict) {
	t.Helper()
	for _, jsonMode := range []bool{true, false} {
		c := makeCall()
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
			t.Fatalf("json=%v wrote %q to stdout on %s", jsonMode, string(b), want.Lead)
		}
		if v := registry(t).Decide(out); v != want {
			t.Fatalf("json=%v got %+v, want %+v", jsonMode, v, want)
		}
	}
}

func TestStderrWithExitZeroAndUmaskFrom0644Source(t *testing.T) {
	db := fixture(t)
	dir := filepath.Dir(db)
	runtimeErr := contract.Verdict{Lead: contract.Runtime, Exit: 1}

	// Valid stdout + exit-zero stderr warning on reads must fail with RUNTIME and 0 stdout bytes.
	fake(t, `echo 'warning: truncated' >&2; echo '[{"ok":1}]'; exit 0`)
	assertSilentFailure(t, func() provider.Call { return call(t, "query", db, "select 1") }, runtimeErr)

	fake(t, `echo 'warning: truncated' >&2; echo 'CREATE TABLE items (id INTEGER);'; exit 0`)
	assertSilentFailure(t, func() provider.Call { return call(t, "schema", db) }, runtimeErr)

	fake(t, `echo 'warning: truncated' >&2; printf 'BEGIN TRANSACTION;\nCOMMIT;\n'; exit 0`)
	assertSilentFailure(t, func() provider.Call { return call(t, "dump", db) }, runtimeErr)

	// Valid output + exit-zero stderr warning on writes must refuse in dry-run and execution modes without publishing.
	src := filepath.Join(dir, "source.csv")
	if err := os.WriteFile(src, []byte("id,name\n1,Apple\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(src, 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "saved.db")
	fake(t, `/bin/cp '`+db+`' "$4"; echo 'warning: truncated' >&2; exit 0`)
	providertest.Refuses(t, Provider, call(t, "save", outPath, src), runtimeErr, dir)
	assertSilentFailure(t, func() provider.Call { return call(t, "save", outPath, src) }, runtimeErr)
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("expected %s to stay absent, got err=%v", outPath, err)
	}

	fake(t, `case "$1" in vacuum) echo 'warning: truncated' >&2; exit 0;; esac`)
	providertest.Refuses(t, Provider, call(t, "vacuum", db), runtimeErr, dir)
	assertSilentFailure(t, func() provider.Call { return call(t, "vacuum", db) }, runtimeErr)

	// Malformed or truncated stdout on exit 0 (without stderr) is independently rejected.
	fake(t, `echo 'not-json'; exit 0`)
	for _, args := range [][]string{{"query", db, "select 1"}, {"schema", db}, {"dump", db}} {
		assertSilentFailure(t, func() provider.Call { return call(t, args[0], args[1:]...) }, runtimeErr)
	}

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

func TestMissingAndEmptyColumnType(t *testing.T) {
	db := fixture(t)
	dir := filepath.Dir(db)
	runtimeErr := contract.Verdict{Lead: contract.Runtime, Exit: 1}

	tableInfoFake := func(payload string) {
		t.Helper()
		fake(t, `case "$*" in
 "query "*"select m.name,m.type"*) echo '[]';;
 create-table*) exit 0;;
 "query "*"pragma_table_info"*) echo '`+payload+`';;
 *) exit 7;; esac`)
	}

	for _, payload := range []string{
		`[{"name":"id","pk":1,"required":1}]`,
		`[{"name":"id","type":null,"pk":1,"required":1}]`,
	} {
		tableInfoFake(payload)
		providertest.Refuses(t, Provider, call(t, "create-table", db, "new_items", "id", "integer"), runtimeErr, dir)
		assertSilentFailure(t, func() provider.Call {
			return call(t, "create-table", db, "new_items", "id", "integer")
		}, runtimeErr)
	}

	tableInfoFake(`[{"name":"id","type":"","pk":0,"required":0}]`)
	for _, dry := range []bool{true, false} {
		c := call(t, "create-table", db, "new_items", "id", "any")
		if dry {
			c.Flags["dry-run"] = "true"
		}
		got := handle(t.Context(), c)
		if len(got.Errors) > 0 {
			t.Fatalf("dry=%v create-table failed: %+v", dry, got.Errors)
		}
		b, err := json.Marshal(got.Data.(map[string]any)["columns"])
		if err != nil {
			t.Fatal(err)
		}
		const want = `[{"name":"id","type":"","primary_key":false,"required":false}]`
		if string(b) != want {
			t.Fatalf("dry=%v got %s, want %s", dry, string(b), want)
		}
	}
}
