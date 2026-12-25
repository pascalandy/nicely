package sqlite

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/sqlite/client"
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

// TestCallerRefusals needs no answer of sqlite3 beyond the healthy one.
func TestCallerRefusals(t *testing.T) {
	tool(t, "")
	invalid, force := contract.UsageInvalid, flags{"force": "true"}
	for name, tc := range map[string]struct {
		example
		code contract.Code
	}{
		"missing database":  {example{path: "query", args: []string{"$D/none", "SELECT 1"}}, client.CodeFileNotFound},
		"folder":            {example{path: "tables", args: []string{"$D"}}, invalid},
		"dot-command":       {example{path: "query", args: []string{"$D/a.db", " .tables"}}, invalid},
		"empty SQL":         {example{path: "explain", args: []string{"$D/a.db", " "}}, invalid},
		"empty script":      {example{path: "execute", args: []string{"$D/a.db"}, opts: flags{"sql": " ", "force": "true"}}, invalid},
		"missing script":    {example{path: "execute", args: []string{"$D/a.db"}, opts: flags{"script": "$D/none", "force": "true"}}, client.CodeFileNotFound},
		"no confirmation":   {example{path: "execute", args: []string{"$D/a.db"}, opts: flags{"sql": "DELETE FROM t"}}, contract.ConfirmationRequired},
		"restore asks":      {example{path: "restore", args: []string{"$D/a.db", "$D/b.db"}}, contract.ConfirmationRequired},
		"restore itself":    {example{path: "restore", args: []string{"$D/a.db", "$D/a.db"}, opts: force}, invalid},
		"restore of none":   {example{path: "restore", args: []string{"$D/a.db", "$D/none"}, opts: force}, client.CodeFileNotFound},
		"occupied":          {example{path: "backup", args: []string{"$D/a.db", "$D/b.db"}}, contract.ConfirmationRequired},
		"input as output":   {example{path: "backup", args: []string{"$D/a.db", "$D/a.db"}, opts: force}, invalid},
		"no folder":         {example{path: "backup", args: []string{"$D/a.db", "$D/none/x"}}, invalid},
		"header of json":    {example{path: "export", args: []string{"$D/a.db", "SELECT 1", "$D/x"}, opts: flags{"format": "json", "no-header": "true"}}, invalid},
		"option as table":   {example{path: "import", args: []string{"$D/a.db", "$D/s.sql", "-v"}}, invalid},
		"negative skip":     {example{path: "import", args: []string{"$D/a.db", "$D/s.sql", "t"}, opts: flags{"skip": "-1"}}, invalid},
		"option as pattern": {example{path: "schema", args: []string{"$D/a.db"}, opts: flags{"like": "--indent"}}, invalid},
		"escape":            {example{path: "archive extract", args: []string{"$D/a.db", "../a.txt", "$D/x"}}, invalid},
		"absolute file":     {example{path: "archive create", args: []string{"$D/x", "$D/a.txt"}}, invalid},
		"missing file":      {example{path: "archive add", args: []string{"$D/a.db", "none"}, opts: force}, client.CodeFileNotFound},
		"absent member":     {example{path: "archive extract", args: []string{"$D/a.db", "b.txt", "$D/x"}}, client.CodeNotFound},
		"remove of none":    {example{path: "archive remove", args: []string{"$D/a.db", "b.txt"}, opts: force}, client.CodeNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			dir := folder(t)
			refuses(t, tc.call(t, dir), refusal(tc.code), dir)
		})
	}
}

// TestToolRefusals gives each message of sources/sqlite3-runs.txt, and each answer whose shape drifted.
func TestToolRefusals(t *testing.T) {
	const arg = "Parse error in 5th command line argument: "
	say := func(line string) string { return `echo "` + line + `" >&2; exit 1` }
	on := func(pattern, script string) string { return `case "$all" in ` + pattern + `) ` + script + `;; esac` }
	runtime := broken(contract.Runtime)
	db := refusal(client.CodeDatabaseInvalid)
	for name, tc := range map[string]struct {
		path, script string
		want         contract.Verdict
	}{
		"no database":       {"query", say(arg + "file is not a database (26)"), db},
		"damaged":           {"tables", say(arg + "database disk image is malformed (11)"), db},
		"damaged source":    {"backup", say("Error: file is not a database"), db},
		"damaged copy":      {"backup", on("*integrity_check*", "echo '*** in database main ***'; exit 0"), db},
		"locked":            {"execute", say("Error in 7th command line argument: database is locked (5)"), broken(client.CodeDatabaseLocked)},
		"write in a query":  {"query", say("Error in 5th command line argument: attempt to write a readonly database"), refusal(client.CodeSQLWrites)},
		"damaged schema":    {"tables", say(arg + "malformed database schema (t) - invalid rootpage (11)"), db},
		"damaged schema 2":  {"query", say(arg + "malformed database schema (t) (11)"), db},
		"open a file":       {"execute", say("line 0: cannot open disk-based database files in safe mode"), refusal(client.CodeSQLUnsafe)},
		"attach":            {"query", say("line 0: cannot run ATTACH in safe mode"), refusal(client.CodeSQLUnsafe)},
		"file function":     {"explain", say("line 0: cannot use the readfile() function in safe mode"), refusal(client.CodeSQLUnsafe)},
		"bad SQL":           {"query", say(arg + "no such table: database is locked"), refusal(client.CodeSQLInvalid)},
		"bad script":        {"build", say("Parse error near line 3 of /tmp/a b/ncly-script.sql: no such table: x"), refusal(client.CodeSQLInvalid)},
		"open transaction":  {"build", say("Error in 10th command line argument: cannot start a transaction within a transaction"), refusal(client.CodeSQLInvalid)},
		"schema change":     {"changeset", on("*sqlite_schema*ORDER*", `echo "[{\"name\":\"$$\",\"sql\":\"\"}]"; exit 0`), refusal(client.CodeSQLInvalid)},
		"no change":         {"changeset", on("*.session*", `f="${all##*set \"}"; : > "${f%%\"*}"; echo ncly-value:0; exit 0`), refusal(client.CodeNoResult)},
		"no rows":           {"export", on("*SELECT\\ a*", "exit 0"), refusal(client.CodeNoResult)},
		"failed check":      {"check", on("*.intck*", `printf 'row 3 missing from index i\n9 steps, 1 errors\n'; exit 0`), broken(client.CodeIntegrityFailed)},
		"failed full check": {"check", on("*integrity_check*", `echo 'row 3 missing from index i'; exit 0`), broken(client.CodeIntegrityFailed)},
		"short row":         {"import", `case "$all" in *.import*) echo 's.sql:2: expected 2 columns but found 1 - filling the rest with NULL' >&2; exit 0;; esac`, refusal(client.CodeImportInvalid)},
		"empty import":      {"import", on("*.import*", say("s.sql: empty file")), refusal(client.CodeImportInvalid)},
		"no archive":        {"archive list", say(arg + "no such table: sqlar"), refusal(client.CodeNotArchive)},
		"clone skips":       {"clone", on("*.clone*", "echo \"Error 1: table g has 1 columns but 2 values were supplied\" >&2; exit 0"), refusal(client.CodeCopyIncomplete)},
		"dump differs":      {"dump", on("*again.db*.sha3sum*", `h=1111111111111111; echo "$h$h$h$h"; exit 0`), refusal(client.CodeCopyIncomplete)},
		"unknown message":   {"query", say("odd"), runtime},
		"silent failure":    {"query", "exit 3", runtime},
		"no JSON":           {"tables", "echo t; exit 0", runtime},
		"cut JSON":          {"query", `echo '[{"a":1'; exit 0`, runtime},
		"cut plan":          {"explain", "echo SCAN; exit 0", runtime},
		"cut advice":        {"advise", "echo SCAN; exit 0", runtime},
		"cut info":          {"info", on("*.dbinfo*", "echo 'database page size:  512'; exit 0"), runtime},
		"cut usage":         {"usage", on("*.diskused*", "exit 0"), runtime},
		"cut check":         {"check", on("*.intck*", "exit 0"), runtime},
		"cut lint":          {"lint", on("*.lint*", "echo x; exit 0"), runtime},
		"cut hash":          {"hash", on("*.sha3sum*", "echo 0123; exit 0"), runtime},
		"cut hexdump":       {"hexdump", on("*.dbtotxt*", "echo '| size 512'; exit 0"), runtime},
		"no later rows":     {"export", on("*.mode\\ csv*", "exit 0"), refusal(client.CodeNoResult)},
		"cut export":        {"export", on("*.mode\\ csv*", "printf 'a\\r\\nx'; exit 0"), runtime},
		"cut export 2":      {"export", on("*.mode\\ csv*", "printf 'a\\r\\n\"x\\r\\n'; exit 0"), runtime},
		"no last value":     {"execute", on("*ncly-value*", "exit 0"), runtime},
		"cut member":        {"archive extract", on("*--extract*", `f="${all##*--directory \"}"; echo > "${f%%\"*}/a.txt"; exit 0`), runtime},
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
		if "sqlite "+e.path == call.Path && e.out != "" {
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
