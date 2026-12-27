package sqliteutils

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const catalog = `case "$*" in
 "query "*"select m.name,m.type"*) echo '[{"name":"items","type":"table","col":"id"},{"name":"items","type":"table","col":"name"},{"name":"items_fts","type":"table","col":"name"},{"name":"parents","type":"table","col":"id"},{"name":"fruits","type":"view","col":"name"}]';;
`

func TestSchemaRefusals(t *testing.T) {
	db := fixture(t)
	path := db + ".json"
	write(t, path, []byte(`{"id":1}`))
	fake(t, catalog+"*) exit 7;; esac")
	for _, tc := range []struct{ args, flag, value, code string }{
		{"transform items", "type", "name:int", "INPUT_INVALID"},
		{"transform items", "type", "name:badtype", "INPUT_INVALID"},
		{"transform items", "rename", "name:id", "OPERATION_FAILED"},
		{"transform items", "drop", "wrong", "OBJECT_MISSING"},
		{"add-column items c badtype", "", "", "INPUT_INVALID"},
		{"add-column items name text", "", "", "OPERATION_FAILED"},
		{"create-table t a text A text", "", "", "INPUT_INVALID"},
		{"create-table t a text", "pk", "other", "INPUT_INVALID"},
		{"create-table t a bad", "", "", "INPUT_INVALID"},
		{"rename-table items parents", "", "", "OPERATION_FAILED"},
		{"create-index items wrong", "", "", "OBJECT_MISSING"},
		{"extract items wrong", "", "", "OBJECT_MISSING"},
		{"add-foreign-key items id none id", "", "", "OBJECT_MISSING"},
		{"add-foreign-key items bad parents id", "", "", "OBJECT_MISSING"},
		{"add-foreign-keys items id parents id none id parents id", "", "", "OBJECT_MISSING"},
		{"add-foreign-keys items id parents none", "", "", "OBJECT_MISSING"},
		{"search items Apple", "column", "none", "OBJECT_MISSING"},
		{"rows items", "column", "none", "OBJECT_MISSING"},
		{"insert new " + path, "pk", "bad", "INPUT_INVALID"},
		{"insert fruits " + path, "", "", "OPERATION_FAILED"},
		{"analyze-tables fruits", "", "", "OBJECT_MISSING"},
	} {
		args := strings.Fields(tc.args)
		c := call(t, args[0], append([]string{db}, args[1:]...)...)
		if tc.flag == "column" {
			c.Lists = map[string][]string{"column": {tc.value}}
		} else if tc.flag != "" {
			c.Flags[tc.flag] = tc.value
		}
		want := contract.Verdict{Lead: contract.Code("SQLITEUTILS_" + tc.code), Exit: 2}
		switch args[0] {
		case "rows", "search", "analyze-tables":
			if v := registry(t).Decide(handle(t.Context(), c)); v.Lead != want.Lead || v.Exit != 2 {
				t.Fatal(tc, v)
			}
		default:
			providertest.Refuses(t, Provider, c, want, filepath.Dir(db))
		}
	}
}

func TestDiagnostics(t *testing.T) {
	db := fixture(t)
	for _, tc := range []struct{ message, code string }{
		{"foreign key mismatch", "SQL_INVALID"},
		{"view loop is circularly defined", "SQL_INVALID"},
		{"ambiguous column name", "SQL_INVALID"},
		{"datatype mismatch", "SQL_INVALID"},
		{"malformed json", "SQL_INVALID"},
		{"do not have the same number of result columns", "SQL_INVALID"},
		{"order by term out of range", "SQL_INVALID"},
		{"unterminated string", "SQL_INVALID"},
		{"unknown special query:", "SQL_INVALID"},
		{"fts5: syntax error", "SQL_INVALID"},
		{"No such table: missing", "OBJECT_MISSING"},
		{"table items has no column named bad", "OBJECT_MISSING"},
		{"duplicate column name: name", "OPERATION_FAILED"},
		{"cannot modify fruits because it is a view", "OPERATION_FAILED"},
		{"wrong number of arguments to function abs()", "SQL_INVALID"},
		{"Binding 1 has no name, but you supplied a dictionary", "SQL_INVALID"},
		{"2 columns but 1 values were supplied", "SQL_INVALID"},
		{"upsert() requires a value for the primary key column: none", "INPUT_INVALID"},
		{"not_null set includes items not in columns", "INPUT_INVALID"},
	} {
		fake(t, "echo 'Error: "+tc.message+"' >&2; exit 1")
		if v := registry(t).Decide(handle(t.Context(), call(t, "query", db, "select 1"))); v.Lead != contract.Code("SQLITEUTILS_"+tc.code) || v.Exit != 2 {
			t.Fatal(tc, v)
		}
	}
}

func TestStagedColumns(t *testing.T) {
	db := fixture(t)
	fake(t, catalog+`
 transform*) exit 0;;
 "query "*"pragma_table_info"*) echo '[{"name":"id","type":"INTEGER","pk":1,"required":0},{"name":"title","type":"TEXT","pk":0,"required":1}]';;
 *) exit 7;; esac`)
	c := call(t, "transform", db, "items")
	c.Flags["pk"] = "id"
	c.Flags["rename"] = "name:title"
	c.Flags["dry-run"] = "true"
	got := handle(t.Context(), c)
	if len(got.Errors) > 0 {
		t.Fatal(got.Errors)
	}
	b, _ := json.Marshal(got.Data.(map[string]any)["columns"])
	if string(b) != `[{"name":"id","type":"INTEGER","primary_key":true,"required":false},{"name":"title","type":"TEXT","primary_key":false,"required":true}]` {
		t.Fatal(string(b))
	}
}

func TestEmptyPages(t *testing.T) {
	db := fixture(t)
	fake(t, catalog+`rows*) echo '[]';;
 search*) echo '[{"name":"Apple"}]';;
 *) exit 7;; esac`)
	for _, a := range [][]string{{"rows", db, "items"}, {"search", db, "items", "Apple"}} {
		for _, format := range []string{"csv", "tsv", "json"} {
			c := call(t, a[0], a[1:]...)
			c.Lists = map[string][]string{"column": {"name"}}
			c.Flags["offset"] = "99"
			c.Flags["format"] = format
			got := handle(t.Context(), c)
			if len(got.Errors) > 0 {
				t.Fatal(got.Errors)
			}
			data := got.Data.(map[string]any)
			if data["count"] != 0 {
				t.Fatal(data)
			}
			if format == "json" {
				b, _ := json.Marshal(data["rows"])
				if string(b) != "[]" || data["columns"] != 0 {
					t.Fatal(data)
				}
			} else if data["result"] != "name\n" || data["columns"] != 1 {
				t.Fatal(data)
			}
		}
	}
}
