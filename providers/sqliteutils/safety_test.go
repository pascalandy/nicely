package sqliteutils

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func call(t *testing.T, job string, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "sqliteutils " + job, Printer: bundle.Printer("en"), Args: args, JSON: true, Flags: map[string]string{"force": "true"}}
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o700); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("live.json")
	if err != nil {
		t.Fatal(err)
	}
	var plan struct{ Fixtures map[string][]byte }
	if err := json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "base.db")
	write(t, path, plan.Fixtures["base.db"])
	return path
}

func fake(t *testing.T, body string) {
	t.Helper()
	fakeSchema(t, `case "$3" in "select type kind"*) echo '[]';exit 0;; esac
`+body)
}

func fakeSchema(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	write(t, filepath.Join(bin, "sqlite-utils"), []byte(`#!/bin/sh
if [ "$1" = "--version" ]; then echo 'sqlite-utils, version 4.4'; exit 0; fi
if [ "$3" = "pragma integrity_check" ]; then echo '[{"integrity_check":"ok"}]'; exit 0; fi
`+body))
	t.Setenv("PATH", bin)
}

func registry(t *testing.T) contract.Registry {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func TestRefusals(t *testing.T) {
	db := fixture(t)
	dir := filepath.Dir(db)
	bad := dir + "/bad"
	write(t, bad, []byte("[{"))
	fake(t, "echo 'Error: table already exists' >&2; exit 1")
	refuse := func(code, job string, args ...string) {
		t.Helper()
		providertest.Refuses(t, Provider, call(t, job, args...), contract.Verdict{Lead: contract.Code("SQLITEUTILS_" + code), Exit: 2}, dir)
	}
	refuse("INPUT_INVALID", "insert", db, "items", bad)
	refuse("INPUT_INVALID", "insert", db, "items", db)
	refuse("INPUT_INVALID", "create-database", dir+"/missing/../out")
	refuse("DATABASE_INVALID", "vacuum", bad)
	refuse("OUTPUT_OCCUPIED", "save", db, bad)
	refuse("SQL_INVALID", "execute", db, "attach 'x' as aux")
	refuse("OPERATION_FAILED", "create-table", db, "items", "id", "integer")
	write(t, db+"-wal", nil)
	refuse("DATABASE_BUSY", "vacuum", db)
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, call(t, "create-database", dir+"/new"), contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
}

func TestConflict(t *testing.T) {
	db := fixture(t)
	fake(t, "echo competing > '"+db+"'")
	got := registry(t).Decide(handle(t.Context(), call(t, "vacuum", db)))
	if got.Lead != "SQLITEUTILS_OUTPUT_CONFLICT" || got.Exit != 1 {
		t.Fatalf("%+v", got)
	}
	b, err := os.ReadFile(db)
	if err != nil || string(b) != "competing\n" {
		t.Fatal("lost competing writer")
	}
}

func TestMalformed(t *testing.T) {
	db := fixture(t)
	for _, script := range []string{"echo 'unknown failure' >&2; exit 1", "echo '[{'"} {
		fake(t, script)
		providertest.Refuses(t, Provider, call(t, "execute", db, "delete from items"), contract.Verdict{Lead: contract.Runtime, Exit: 1}, filepath.Dir(db))
	}
	fake(t, "echo partial > \"$3\"")
	providertest.Refuses(t, Provider, call(t, "vacuum", db), contract.Verdict{Lead: contract.Runtime, Exit: 1}, filepath.Dir(db))
}

func TestCancel(t *testing.T) {
	for signal, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT: {Lead: contract.Interrupted, Exit: 130}, syscall.SIGTERM: {Lead: contract.Terminated, Exit: 143},
	} {
		db := fixture(t)
		marker := filepath.Join(t.TempDir(), "started")
		fake(t, ": > '"+marker+"'; exec /bin/sleep 60")
		c := call(t, "vacuum", db)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{filepath.Dir(db)}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}

func TestValues(t *testing.T) {
	db := fixture(t)
	const rows = `[{"id":9223372036854775807,"v":null,"z":"001","s":"","b":{"$base64":true,"encoded":"AA=="}}]`
	fake(t, "echo '"+rows+"'")
	c := call(t, "query", db, "select * from items")
	got := handle(t.Context(), c)
	encoded, _ := json.Marshal(got.Data.(map[string]any)["rows"])
	if len(got.Errors) > 0 || !strings.Contains(string(encoded), "9223372036854775807") {
		t.Fatalf("%+v", got)
	}
	for _, sql := range []string{"pragma journal_mode=wal", "ATTACH 'out' AS ext", "with t as (select 1) delete from items", "create trigger x", "select 1; update items set id=1", "select load_extension('x')"} {
		c.Args[1] = sql
		if v := registry(t).Decide(handle(t.Context(), c)); v.Lead != "SQLITEUTILS_SQL_INVALID" || v.Exit != 2 {
			t.Fatalf("%s %+v", sql, v)
		}
	}
}

func TestPathsAndPublication(t *testing.T) {
	db := fixture(t)
	dir := filepath.Dir(db)
	t.Chdir(dir)
	if err := os.MkdirAll("outer/inner", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("outer/inner", "link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(db, "alias"); err != nil {
		t.Fatal(err)
	}
	fake(t, "/bin/cp '"+db+"' \"$3\"")
	providertest.Refuses(t, Provider, call(t, "insert-files", db, "docs", "alias"), contract.Verdict{Lead: "SQLITEUTILS_INPUT_INVALID", Exit: 2}, dir)
	for _, path := range []string{"link/../copy.db", "-new.db"} {
		c := call(t, "create-database", path)
		c.Flags["dry-run"] = "true"
		if out := handle(t.Context(), c); len(out.Errors) > 0 {
			t.Fatal(out.Errors)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("dry run published")
		}
		delete(c.Flags, "dry-run")
		old := syscall.Umask(0o077)
		out := handle(t.Context(), c)
		syscall.Umask(old)
		if len(out.Errors) > 0 {
			t.Fatal(out.Errors)
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatal("unsafe output permissions")
		}
	}
	if _, err := os.Stat("outer/copy.db"); err != nil {
		t.Fatal(err)
	}
}

func TestHuman(t *testing.T) {
	db := fixture(t)
	fake(t, `case "$*" in
 "query "*"sqlite_master"*) echo '[{"name":"items","type":"table","col":"id"},{"name":"items_fts","type":"table","col":"id"}]';;
 *) echo '[{"id":1}]';; esac`)
	c := call(t, "rows", db, "items")
	c.JSON = false
	f, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	c.Stdout = f
	out := handle(t.Context(), c)
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(f.Name())
	if err != nil || len(out.Errors) > 0 || !strings.Contains(string(b), "Result from") || !strings.Contains(string(b), `"id":1`) {
		t.Fatalf("%s %+v", b, out.Errors)
	}
}
