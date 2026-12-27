package sqliteutils

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDependencies(t *testing.T) {
	db := fixture(t)
	for _, job := range []string{"add-foreign-key", "add-foreign-keys", "execute", "bulk"} {
		fakeSchema(t, catalog+`
 "query "*"select type kind"*) if [ -e "$2.changed" ];then echo '[]';else echo '[{"kind":"trigger","name":"log_child","owner":"items"}]';fi;;
 "query -- "*)  : >"$3.changed";echo '[{"rows_affected":1}]';;
 *) : >"$3.changed";; esac`)
		c := call(t, job, db, "items", "id", "parents", "id")
		if job == "execute" || job == "bulk" {
			c.Args = []string{db, "delete from items"}
		}
		if job == "bulk" {
			path := db + ".json"
			write(t, path, []byte(`{"id":1}`))
			c.Args = append(c.Args, path)
		}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "SQLITEUTILS_OPERATION_FAILED", Exit: 2}, filepath.Dir(db))
		got := handle(t.Context(), c)
		if len(got.Errors) != 1 || !strings.Contains(got.Errors[0].Message, "log_child") {
			t.Fatal(job, got)
		}
	}
	fake(t, `echo '[{"name":"items","type":"table","col":"id"},{"name":"sqlite_autoindex_items_1","type":"index","owner":"items"}]'`)
	providertest.Refuses(t, Provider, call(t, "drop-index", db, "items", "sqlite_autoindex_items_1"), contract.Verdict{Lead: "SQLITEUTILS_OPERATION_FAILED", Exit: 2}, filepath.Dir(db))
	c := call(t, "transform", db, "items")
	c.Flags["rename"] = "id:Title"
	c.Flags["pk"] = "ID"
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "SQLITEUTILS_INPUT_INVALID", Exit: 2}, filepath.Dir(db))
}

func TestCanonicalOperands(t *testing.T) {
	db := fixture(t)
	fake(t, catalog+`
 "add-foreign-keys -- "*" items id parents id items name parents id"|"duplicate -- "*" items CopyName"|"drop-view -- "*" fruits") exit 0;;
 "rows --column name -- "*" items") echo '[{"name":"Apple"}]';;
 *) exit 7;; esac`)
	for _, args := range [][]string{{"add-foreign-keys", db, "ITEMS", "ID", "Parents", "Id", "Items", "NAME", "PARENTS", "ID"}, {"duplicate", db, "ITEMS", "CopyName"}, {"drop-view", db, "FRUITS"}, {"rows", db, "ITEMS"}} {
		c := call(t, args[0], args[1:]...)
		if args[0] == "rows" {
			c.Lists = map[string][]string{"column": {"NAME"}}
		} else {
			c.Flags["dry-run"] = "true"
		}
		got := handle(t.Context(), c)
		if len(got.Errors) != 0 || c.Args[1] != args[2] {
			t.Fatal(args, got)
		}
	}
}

func TestBrokenViewAndForeignKeys(t *testing.T) {
	db := fixture(t)
	for _, tc := range []struct{ kind, first, second string }{
		{"view", "echo '[]'", "echo 'Error: no such column: name' >&2; exit 1"},
		{"virtual", "echo '[]'", "echo 'Error: no such table: items' >&2; exit 1"},
		{"key", "echo '[]'", "echo 'Error: foreign key mismatch' >&2; exit 1"},
		{"key", `echo '[{"kind":"violations","name":"child","src":"1"}]'`, `echo '[{"kind":"violations","name":"child","src":"2"}]'`},
	} {
		fakeSchema(t, `case "$3" in
 "select type kind"*) echo '[{"kind":"`+tc.kind+`","name":"child","owner":"items"}]';;
 "select "*) if [ -e "$2.changed" ];then `+tc.second+`;else `+tc.first+`;fi;;
 *) : >"$3.changed";; esac`)
		providertest.Refuses(t, Provider, call(t, "vacuum", db), contract.Verdict{Lead: "SQLITEUTILS_OPERATION_FAILED", Exit: 2}, filepath.Dir(db))
	}
}

func TestExternalSearchRebuildFailure(t *testing.T) {
	db := fixture(t)
	fakeSchema(t, `case "$3" in
 "select type kind"*) echo '[{"kind":"virtual","name":"custom","owner":"custom","src":"CREATE VIRTUAL TABLE custom USING fts5(name, CONTENT = items)"}]';;
 "insert into "*custom*"rebuild"*) if [ -e "$2.changed" ]; then exit 1; fi;;
 "select "*) echo '[]';;
 *) : >"$3.changed";; esac`)
	c := call(t, "vacuum", db)
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "SQLITEUTILS_OPERATION_FAILED", Exit: 2}, filepath.Dir(db))
	if got := handle(t.Context(), c); len(got.Errors) != 1 || !strings.Contains(got.Errors[0].Message, "custom") {
		t.Fatal(got)
	}
}
