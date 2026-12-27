package visidata

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestInputLimits(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	fake(t, "exit 1")
	for name, src := range map[string]string{
		"duplicate": "a,a\nx,y\n", "empty": "a,\nx,y\n", "header-only": "a,b\n", "invalid-utf8": "a,b\nx,\xff\n",
	} {
		t.Run(name, func(t *testing.T) {
			fixture(t, "in.csv", src)
			call := provider.Call{Path: "visidata export", Args: []string{"in.csv", "out.tsv"}, Printer: testPrinter(t)}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
		})
	}
	t.Run("normalized-too-large", func(t *testing.T) {
		field := strings.Repeat(",", 899998)
		fixture(t, "in.tsv", "a\n"+field)
		fixture(t, "loaded", "[\"a\"]\n[\""+field+"\"]\n")
		fake(t, "/bin/cat loaded")
		if out := invoke(t, "sheet", "in.tsv"); len(out.Errors) != 1 || out.Errors[0].Code != contract.UsageInvalid {
			t.Fatal("accepted oversized normalized input")
		}
	})
}

func TestReplayBounds(t *testing.T) {
	t.Chdir(t.TempDir())
	fixture(t, "d.csv", "a,b\nx,2\n")
	fake(t, "printf 'a\\tb\\nx\\t2\\n'")
	for name, log := range map[string]string{"oversize": strings.Repeat(" ", 4097) + "sort-asc", "no-sort": "go-right", "negative": "go-left\nsort-asc", "past-end": "go-right\ngo-right\nsort-asc"} {
		t.Run(name, func(t *testing.T) {
			fixture(t, "log", log)
			if out := invoke(t, "replay", "d.csv", "log"); len(out.Errors) != 1 || out.Errors[0].Code != contract.UsageInvalid {
				t.Fatal(out)
			}
		})
	}
	fixture(t, "log", "go-right\ngo-left\nsort-asc")
	if out := invoke(t, "replay", "d.csv", "log"); len(out.Errors) != 0 || out.Data.(fields)["value"] != "a\tb\nx\t2" {
		t.Fatal(out)
	}
}

func TestSQLiteChecks(t *testing.T) {
	t.Chdir(t.TempDir())
	db := make([]byte, 512)
	copy(db, "SQLite format 3\x00")
	db[16] = 2
	db[31] = 1
	fixture(t, "input.sqlite", string(db))
	fake(t, "exit 1")
	call := provider.Call{Path: "visidata export", Args: []string{"input.sqlite", "out.tsv"}, Printer: testPrinter(t)}
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, "input.sqlite")
	for name, extra := range map[string]string{"multi": `,{"type":"table","name":"b"}`, "view": `,{"type":"view","name":"v"}`, "blob": ""} {
		t.Run(name, func(t *testing.T) {
			fixture(t, filepath.Join(os.Getenv("PATH"), "sqlite3"), `#!/bin/sh
case "$*" in
 *--version*) echo 3.55.0;;
 *sqlite_schema*) echo '[{"name":"t","type":"table","sql":"CREATE TABLE t(a)"}`+extra+`]';;
 *pragma_table_xinfo*) echo '[{"name":"a","hidden":0}]';;
 *json_array*) echo "JSON cannot hold BLOB values" >&2; exit 1;;
 *) exit 3;;
esac
`)
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, "input.sqlite")
		})
	}
}

func TestChangedOnReload(t *testing.T) {
	t.Chdir(t.TempDir())
	fixture(t, "d.csv", "a,b\nx,2\n")
	fake(t, `case "$*" in
 *"-of jsonla"*) echo '["a","b"]'; echo '["x","3"]';;
 *) printf 'a\tb\nx\t2\n';;
 esac`)
	out := invoke(t, "export", "d.csv", "out.tsv")
	if len(out.Errors) != 1 || out.Errors[0].Code != contract.UsageInvalid {
		t.Fatal(out)
	}
	if _, err := os.Stat("out.tsv"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
