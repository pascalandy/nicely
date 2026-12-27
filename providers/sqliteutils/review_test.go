package sqliteutils

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestCompetingCreate(t *testing.T) {
	db := fixture(t)
	out := db + ".new"
	fake(t, "/bin/cp '"+db+"' \"$3\"; echo existing > '"+out+"'")
	v := registry(t).Decide(handle(t.Context(), call(t, "create-database", out)))
	if v.Lead != "SQLITEUTILS_OUTPUT_OCCUPIED" || v.Exit != 2 {
		t.Fatal(v)
	}
}

func TestFault(t *testing.T) {
	db := fixture(t)
	for _, msg := range []string{"Error: database or disk is full", "sqlite3.OperationalError: disk I/O error"} {
		fake(t, "echo '"+msg+"' >&2; exit 1")
		providertest.Refuses(t, Provider, call(t, "vacuum", db), contract.Verdict{Lead: contract.Runtime, Exit: 1}, filepath.Dir(db))
	}
}

func TestConfirm(t *testing.T) {
	db := fixture(t)
	fake(t, "exit 1")
	c := call(t, "vacuum", db)
	c.Flags = nil
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}, filepath.Dir(db))
}

func TestInvalidInputs(t *testing.T) {
	db := fixture(t)
	dir := filepath.Dir(db)
	fake(t, "exit 1")
	test := func(c provider.Call) {
		t.Helper()
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "SQLITEUTILS_INPUT_INVALID", Exit: 2}, dir)
	}
	test(call(t, "transform", db, "items"))
	test(call(t, "create-table", db, "odd", "id"))
	test(call(t, "add-foreign-keys", db, "items", "id", "parent"))
	test(call(t, "save", dir+"/out", `["one.csv","two.csv"]`))
	p := dir + "/input"
	write(t, p, []byte("id\n1\n"))
	c := call(t, "insert", db, "items", p)
	c.Flags["csv"] = "true"
	c.Flags["tsv"] = "true"
	test(c)
	for _, v := range []string{`[{"a":1,"A":2}]`, `[{"a":9223372036854775808}]`, "[\x00]", `[{"a":[1,}]`} {
		write(t, p, []byte(v))
		test(call(t, "insert", db, "items", p))
	}
	for _, v := range []string{"a,A\n1,2", "a\n", "a\n\x00"} {
		write(t, p, []byte(v))
		delete(c.Flags, "tsv")
		test(c)
	}
	for _, n := range []int64{5000, 80} {
		if err := os.Truncate(db, n); err != nil {
			t.Fatal(err)
		}
		providertest.Refuses(t, Provider, call(t, "vacuum", db), contract.Verdict{Lead: "SQLITEUTILS_DATABASE_INVALID", Exit: 2}, dir)
	}
}

func TestReadPolicy(t *testing.T) {
	db := fixture(t)
	link := db + "-link"
	if err := os.Symlink(db, link); err != nil {
		t.Fatal(err)
	}
	fake(t, `echo '[{"v":1}]'`)
	for _, sql := range []string{"values(1);", "with x as (select 'with; love -- pragma') select * from x; -- tail", "/*quoted*/ select \"a;b\" from [ma table]"} {
		if got := handle(t.Context(), call(t, "query", link, sql)); len(got.Errors) > 0 {
			t.Fatal(got.Errors)
		}
	}
	for _, x := range []string{"bad", "a-b=v", "format", "limit", "offset", "column"} {
		c := call(t, "query", db, "select 1")
		switch x {
		case "format", "limit", "offset":
			c.Flags[x] = "bad"
		case "column":
			c.Lists = map[string][]string{"column": {"\n"}}
		default:
			c.Lists = map[string][]string{"param": {x}}
		}
		if v := registry(t).Decide(handle(t.Context(), c)); v.Lead != "SQLITEUTILS_INPUT_INVALID" || v.Exit != 2 {
			t.Fatal(x, v)
		}
	}
	fake(t, `echo x >> "$3"; echo '[{"v":1}]'`)
	if v := registry(t).Decide(handle(t.Context(), call(t, "query", db, "select 1"))); v.Lead != "SQLITEUTILS_SQL_INVALID" || v.Exit != 2 {
		t.Fatal(v)
	}
}

func TestAnalyzeData(t *testing.T) {
	db := fixture(t)
	fake(t, `case "$*" in
 "query "*"sqlite_master"*) echo '[{"name":"items","type":"table","col":"id"},{"name":"items_fts","type":"table","col":"id"}]';;
 analyze-tables*) echo 'not statistics';;
 *) echo '[{"column":"id","total_rows":1,"num_null":0,"num_blank":0,"num_distinct":1}]';; esac`)
	out := handle(t.Context(), call(t, "analyze-tables", db, "items"))
	if len(out.Errors) > 0 || out.Data.(map[string]any)["count"] != 1 {
		t.Fatal(out)
	}
}

func TestSQLDetails(t *testing.T) {
	db := fixture(t)
	fake(t, `echo 'Error: incomplete input' >&2; exit 1`)
	got := handle(t.Context(), call(t, "query", db, "select * from"))
	if v := registry(t).Decide(got); v.Lead != "SQLITEUTILS_SQL_INVALID" || v.Exit != 2 || !strings.Contains(got.Errors[0].Message, "incomplete input") {
		t.Fatal(got)
	}
}
