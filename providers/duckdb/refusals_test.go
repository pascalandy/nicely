package duckdb

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/duckdb/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func refusal(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

func broken(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitRuntime}
}

// TestCallerRefusals needs no answer of duckdb beyond the healthy one.
func TestCallerRefusals(t *testing.T) {
	tool(t, "")
	invalid, force := contract.UsageInvalid, flags{"force": "true"}
	sql := []string{"$D/a.db", "SELECT 1", "$D/x"}
	for name, tc := range map[string]struct {
		example
		code contract.Code
	}{
		"missing database":  {example{path: "query", args: []string{"$D/none", "SELECT 1"}}, client.CodeFileNotFound},
		"folder":            {example{path: "tables", args: []string{"$D"}}, invalid},
		"no database":       {example{path: "tables", args: []string{"$D/p.csv"}}, client.CodeDatabaseInvalid},
		"dot-command":       {example{path: "query", args: []string{"$D/a.db", " .tables"}}, invalid},
		"empty SQL":         {example{path: "export", args: []string{"$D/a.db", " ", "$D/x"}}, invalid},
		"empty script":      {example{path: "execute", args: []string{"$D/a.db"}, opts: flags{"sql": " ", "force": "true"}}, invalid},
		"missing script":    {example{path: "build", args: []string{"$D/none", "$D/x"}}, client.CodeFileNotFound},
		"no confirmation":   {example{path: "execute", args: []string{"$D/a.db"}, opts: flags{"sql": "DELETE FROM t"}}, contract.ConfirmationRequired},
		"occupied":          {example{path: "dump", args: []string{"$D/a.db", "$D/b.db"}}, contract.ConfirmationRequired},
		"input as output":   {example{path: "dump", args: []string{"$D/a.db", "$D/a.db"}, opts: force}, invalid},
		"no folder":         {example{path: "dump", args: []string{"$D/a.db", "$D/none/x"}}, invalid},
		"header of json":    {example{path: "export", args: sql, opts: flags{"format": "json", "no-header": "true"}}, invalid},
		"null of parquet":   {example{path: "export", args: sql, opts: flags{"format": "parquet", "null": "NA"}}, invalid},
		"option as table":   {example{path: "import", args: []string{"$D/a.db", "$D/s.sql", "-v"}}, invalid},
		"pattern as file":   {example{path: "import", args: []string{"$D/a.db", "$D/p*.csv", "t"}}, invalid},
		"empty import":      {example{path: "import", args: []string{"$D/a.db", "$D/empty.csv", "t"}}, client.CodeImportInvalid},
		"missing import":    {example{path: "import", args: []string{"$D/x", "$D/none", "t"}}, client.CodeFileNotFound},
		"option as pattern": {example{path: "schema", args: []string{"$D/a.db"}, opts: flags{"like": "--indent"}}, invalid},
		"no name":           {example{path: "manual", args: []string{""}}, invalid},
	} {
		t.Run(name, func(t *testing.T) {
			dir := folder(t)
			for file, content := range map[string]string{"p.csv": "a\n1\n", "p*.csv": "a\n1\n", "empty.csv": ""} {
				if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			refuses(t, tc.call(t, dir), refusal(tc.code), dir)
		})
	}
}

// TestNamedFiles checks the files of a query, and that only these files stay readable.
func TestNamedFiles(t *testing.T) {
	tool(t, `case "$all" in *json_*) ;; *"$PWD/s.sql']"*.safe_mode*"SELECT a"*) ;; *) echo 'odd' >&2; exit 1;; esac`)
	dir := folder(t)
	call := find(t, "query").call(t, dir)
	call.Args[0], call.Lists = client.Memory, map[string][]string{"file": {dir + "/s.sql"}}
	if v, data := run(t, call); v.Exit != 0 || data["row_count"] != 2.0 {
		t.Errorf("%+v %v", v, data)
	}
	call.Lists["file"] = []string{dir + "/none"}
	refuses(t, call, refusal(client.CodeFileNotFound), dir)
}

// TestToolRefusals gives each message of the saved runs in sources, and each answer whose shape drifted.
func TestToolRefusals(t *testing.T) {
	say := func(line string) string { return `echo '` + line + `' >&2; exit 1` }
	on := func(pattern, script string) string { return `case "$all" in ` + pattern + `) ` + script + `;; esac` }
	runtime, db, bad := broken(contract.Runtime), refusal(client.CodeDatabaseInvalid), refusal(client.CodeSQLInvalid)
	unsafe, load := refusal(client.CodeSQLUnsafe), "Failed To Import Error: Failed to import from file\n\n"
	for name, tc := range map[string]struct {
		path, script string
		want         contract.Verdict
	}{
		"no database":      {"query", say(`IO Error: The file "/a.db" exists, but it is not a valid DuckDB database file!`), db},
		"cut database":     {"tables", say(`IO Error: Could not read enough bytes from file "/a.db": attempted to read 254432 bytes from location 20000`), db},
		"damaged":          {"dump", say("Data Corruption Error: Corrupt database file: computed checksum 1 does not match"), db},
		"locked":           {"execute", say(`IO Error: Could not set lock on file "/a.db": Conflicting lock is held`), broken(client.CodeDatabaseLocked)},
		"write in a query": {"query", say(`Invalid Input Error: Cannot execute statement of type "DELETE" on database "a" which is attached in read-only mode!`), refusal(client.CodeSQLWrites)},
		"other file":       {"query", say(`Permission Error: Cannot access file "p.csv" - file system operations are disabled by configuration`), unsafe},
		"setting":          {"export", say(`Invalid Input Error: Cannot change configuration option "x" - the configuration has been locked`), unsafe},
		"dot-command":      {"build", say(".sh/.system cannot be used in -safe mode"), unsafe},
		"extension":        {"query", say(`Catalog Error: Table Function with name "read_xlsx" is not in the catalog, but it exists in the excel extension.`), refusal(client.CodeExtensionMissing)},
		"bad SQL":          {"query", say(`Parser Error: syntax error at or near "Permission Error: x"`), bad},
		"user error":       {"export", on("*.safe_mode*", say("Invalid Input Error: Data Corruption Error: x")), bad},
		"other kind":       {"query", say("Out of Range Error: Value out of range"), bad},
		"transaction":      {"execute", on("*' -f '*", say("TransactionContext Error: cannot commit - no transaction is active")), bad},
		"hidden failure":   {"build", "echo 'Catalog Error: Table with name x does not exist!' >&2; exit 0", bad},
		"script stops":     {"execute", on("*' -f '*", "exit 0"), bad},
		"no result set":    {"query", "echo '+--+'; exit 0", refusal(contract.UsageInvalid)},
		"two results":      {"query", `echo '[{"a":1}]'; echo '[]'; exit 0`, refusal(contract.UsageInvalid)},
		"same names":       {"query", `echo '[{"a":1,"a":2}]'; exit 0`, refusal(contract.UsageInvalid)},
		"bad import":       {"import", on("*.import*", "printf '"+load+"Conversion Error: CSV Error on Line: 2\n' >&2; exit 1"), refusal(client.CodeImportInvalid)},
		"damaged import":   {"import", on("*.import*", "printf '"+load+"Data Corruption Error: Footer length error in file x\n' >&2; exit 1"), refusal(client.CodeImportInvalid)},
		"no schema":        {"schema", "exit 0", refusal(client.CodeNotFound)},
		"no function":      {"manual", "echo '[]'; exit 0", refusal(client.CodeNotFound)},
		"dump fails":       {"dump", on("*' -f '*", say(`Binder Error: Referenced column "nan" was not found`)), refusal(client.CodeDumpIncomplete)},
		"dump differs":     {"dump", on(`*"'rows' AS"*`, `case "$db" in */ncly-duckdb-*) echo '[{"Kind":"rows","S":"main","T":"t","SQL":"78","N":2}]'; exit 0;; esac`), refusal(client.CodeDumpIncomplete)},
		"unknown message":  {"query", say("odd"), runtime},
		"silent failure":   {"query", "exit 3", runtime},
		"own SQL fails":    {"tables", say("Binder Error: x"), runtime},
		"no JSON":          {"tables", "echo t; exit 0", runtime},
		"cut JSON":         {"query", `echo '[{"a":1'; exit 0`, runtime},
		"empty dump":       {"dump", on("*.dump*", "exit 0"), runtime},
		"cut import":       {"import", on("*.import*", "exit 0"), runtime},
		"log stays":        {"build", on("*' -f '*", `: > "$db.wal"`), runtime},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			dir := folder(t)
			refuses(t, find(t, tc.path).call(t, dir), tc.want, dir)
		})
	}
}

// refuses checks both modes of a command that writes, and the one mode of a command that reads.
func refuses(t *testing.T, call provider.Call, want contract.Verdict, dir string) {
	t.Helper()
	for _, e := range examples {
		if "duckdb "+e.path == call.Path && e.out != "" {
			providertest.Refuses(t, Provider, call, want, dir)
			return
		}
	}
	before := state(t, dir)
	if v, _ := run(t, call); v != want || state(t, dir) != before {
		t.Errorf("%s: %+v, want %+v", call.Path, v, want)
	}
}

func find(t *testing.T, path string) example {
	t.Helper()
	for _, e := range examples {
		if e.path == path {
			return e
		}
	}
	t.Fatalf("no example of %s", path)
	return example{}
}

func TestDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a normal user")
	}
	tool(t, "")
	dir := folder(t)
	if err := os.Chmod("a.db", 0); err != nil {
		t.Fatal(err)
	}
	if v, _ := run(t, find(t, "tables").call(t, dir)); v != refusal(client.CodePermissionDenied) {
		t.Errorf("%+v", v)
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for _, e := range examples {
		dir := folder(t)
		refuses(t, e.call(t, dir), want, dir)
	}
}
