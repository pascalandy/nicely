package sqliteutils

import (
	"path/filepath"
	"strconv"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestMissingObjects(t *testing.T) {
	db := fixture(t)
	fake(t, "echo '[]'")
	for _, args := range [][]string{
		{"drop-table", db, "none"},
		{"drop-view", db, "none"},
		{"drop-index", db, "items", "none"},
		{"rename-table", db, "none", "next"},
		{"duplicate", db, "none", "next"},
		{"transform", db, "none"},
		{"extract", db, "none", "id"},
		{"create-index", db, "none", "id"},
		{"enable-fts", db, "none", "id"},
		{"disable-fts", db, "none"},
		{"rebuild-fts", db, "none"},
		{"populate-fts", db, "none", "id"},
		{"enable-counts", db, "none"},
	} {
		c := call(t, args[0], args[1:]...)
		if args[0] == "transform" {
			c.Flags["drop"] = "id"
		}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "SQLITEUTILS_OBJECT_MISSING", Exit: 2}, filepath.Dir(db))
	}
	got := handle(t.Context(), call(t, "search", db, "none", "Apple"))
	if v := registry(t).Decide(got); v.Lead != "SQLITEUTILS_OBJECT_MISSING" || v.Exit != 2 {
		t.Fatal(v)
	}
}

func TestOutputLimit(t *testing.T) {
	db := fixture(t)
	fake(t, "/usr/bin/head -c 8000001 /dev/zero")
	for _, a := range [][]string{{"query", db, "select * from items"}, {"dump", db}, {"rows", db, "items"}} {
		got := handle(t.Context(), call(t, a[0], a[1:]...))
		if v := registry(t).Decide(got); v.Lead != "SQLITEUTILS_RESULT_TOO_LARGE" || v.Exit != 2 {
			t.Fatal(v)
		}
	}
}

func TestUpstreamPaging(t *testing.T) {
	db := fixture(t)
	fake(t, `case "$*" in
 "query "*"sqlite_master"*) echo '[{"name":"items","type":"table","col":"id"},{"name":"items_fts","type":"table","col":"id"}]';;
 "rows --limit 2 --offset 1 -- "*) echo '[{"id":2},{"id":3}]';;
 "search --limit 3 -- "*) echo '[{"id":1},{"id":2},{"id":3}]';;
 *) exit 4;;
 esac`)
	for _, a := range [][]string{{"rows", db, "items"}, {"search", db, "items", "Apple"}} {
		c := call(t, a[0], a[1:]...)
		c.Flags["limit"] = "2"
		c.Flags["offset"] = "1"
		got := handle(t.Context(), c)
		if len(got.Errors) != 0 || got.Data.(map[string]any)["count"] != 2 {
			t.Fatal(got)
		}
	}
	c := call(t, "search", db, "items", "Apple")
	c.Flags["limit"] = strconv.Itoa(int(^uint(0) >> 1))
	c.Flags["offset"] = "1"
	if v := registry(t).Decide(handle(t.Context(), c)); v.Lead != "SQLITEUTILS_INPUT_INVALID" || v.Exit != 2 {
		t.Fatal(v)
	}
}

func TestImportFormats(t *testing.T) {
	db := fixture(t)
	path := db + ".txt"
	fake(t, `case "$*" in
 "query "*"sqlite_master"*) echo '[{"name":"items","type":"table","col":"id"},{"name":"items_fts","type":"table","col":"id"}]';;
 "query "*"count(*)"*) echo '[{"n":2}]';;
 "bulk --csv -- "*|"upsert --silent --no-detect-types --csv -- "*) exit 0;;
 *) exit 4;;
 esac`)
	for _, args := range [][]string{{"bulk", db, "insert into items values(:id,:name)", path}, {"upsert", db, "items", path}} {
		c := call(t, args[0], args[1:]...)
		write(t, path, []byte("id,name\n2,Apple\n"))
		c.Flags["csv"] = "true"
		c.Flags["dry-run"] = "true"
		got := handle(t.Context(), c)
		if len(got.Errors) > 0 {
			t.Fatal(got.Errors)
		}
		data := got.Data.(map[string]any)
		for _, k := range []string{"unique_indexes", "primary_keys", "required_columns", "columns"} {
			if _, ok := data[k]; ok {
				t.Fatalf("unexpected field %s", k)
			}
		}
		delete(c.Flags, "dry-run")
		c.Flags["tsv"] = "true"
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "SQLITEUTILS_INPUT_INVALID", Exit: 2}, filepath.Dir(db))
		for flag, bad := range map[string]string{"csv": "a,b\n1", "tsv": "a\tb\n1", "nl": "{"} {
			c.Flags = map[string]string{"force": "true", flag: "true"}
			write(t, path, []byte(bad))
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "SQLITEUTILS_INPUT_INVALID", Exit: 2}, filepath.Dir(db))
		}
	}
}
