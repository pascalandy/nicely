package sqlite

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/sqlite/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestArchiveAsks(t *testing.T) {
	tool(t, "")
	for _, path := range []string{"archive add", "archive remove"} {
		dir := folder(t)
		call := find(t, path).call(t, dir)
		call.Flags["force"] = "false"
		refuses(t, call, refusal(contract.ConfirmationRequired), dir)
	}
}

func TestEmptyDatabase(t *testing.T) {
	tool(t, "")
	for _, path := range []string{"info", "usage"} {
		dir := folder(t)
		if err := os.Truncate("a.db", 0); err != nil {
			t.Fatal(err)
		}
		refuses(t, find(t, path).call(t, dir), refusal(client.CodeNoResult), dir)
	}
}

// TestCutText runs the check inside the statement that gives the rows. The answer holds the checked rows, not the first ones.
func TestCutText(t *testing.T) {
	for script, want := range map[string]contract.Verdict{
		`echo "Error in 8th command line argument: bad JSON path: 'ncly: NUL in a text'" >&2; exit 1`:             refusal(contract.UsageInvalid),
		`echo "Error in 8th command line argument: bad JSON path: 'other'" >&2; exit 1`:                           refusal(client.CodeSQLInvalid),
		`case "$all" in *'.mode csv'*) printf 'a\r\ny\r\nz\r\n';; *) echo '[{"a":"y"},{"a":"z"}]';; esac; exit 0`: {},
		`echo odd >&2; exit 1`: broken(contract.Runtime),
	} {
		for _, path := range []string{"query", "export"} {
			tool(t, `case "$all" in *' AS MATERIALIZED '*) `+script+`;; *"SELECT a FROM t"*) echo '[{"a":"x"}]'; exit 0;; esac`)
			dir := folder(t)
			call := find(t, path).call(t, dir)
			if want.Lead != "" {
				refuses(t, call, want, dir)
				continue
			}
			v, data := run(t, call)
			if raw, _ := json.Marshal(data); v != want || !strings.Contains(string(raw), `"row_count":2`) || path == "query" && !strings.Contains(string(raw), `[{"a":"y"},{"a":"z"}]`) {
				t.Errorf("%s: %+v %s", path, v, raw)
			}
		}
	}
}

// TestLineNames gives a column name with a line break. The JSON answer and the text answer both keep its value.
func TestLineNames(t *testing.T) {
	tool(t, `printf %s '[{"1 +\n2":3}]'; exit 0`)
	v, data := run(t, find(t, "query").call(t, folder(t)))
	if raw, _ := json.Marshal(data); v.Exit != 0 || !strings.Contains(string(raw), `"columns":["1 +\n2"]`) {
		t.Errorf("%+v %s", v, raw)
	}
}

func TestScriptGuard(t *testing.T) {
	tool(t, "")
	for _, path := range []string{"execute", "changeset"} {
		dir := folder(t)
		if err := os.WriteFile("s.sql", []byte("SELECT 1;\n.dbconfig defensive off\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		call := find(t, path).call(t, dir)
		delete(call.Flags, "sql")
		call.Flags["script"] = dir + "/s.sql"
		refuses(t, call, refusal(client.CodeSQLUnsafe), dir)
	}
}

// TestDamagingChange finds the private copy damaged after the change. The database of the caller must not see the SQL.
func TestDamagingChange(t *testing.T) {
	for _, answer := range []string{"echo 'Tree 2: page 3 is never used'; exit 0", "echo 'Parse error in 5th command line argument: malformed database schema (t) (11)' >&2; exit 1"} {
		tool(t, `case "$all" in *integrity_check*) `+answer+`;; *ncly-value*) case "$db" in *rehearsal.db) ;; *) echo touched > a.db;; esac;; esac`)
		for _, path := range []string{"execute", "archive add"} {
			dir := folder(t)
			refuses(t, find(t, path).call(t, dir), refusal(client.CodeDatabaseInvalid), dir)
		}
	}
}

func TestLongAnswer(t *testing.T) {
	dir := folder(t)
	tool(t, `printf '[{"a":"'; /usr/bin/head -c 8000001 /dev/zero | /usr/bin/tr '\0' x; printf '"}]'; exit 0`)
	refuses(t, find(t, "query").call(t, dir), broken(contract.Runtime), dir)
}

// TestImportRace lets another program make the missing database during the import, which has no --force.
func TestImportRace(t *testing.T) {
	dir := folder(t)
	tool(t, `[ -e x ] || echo other > x`)
	if v, _ := run(t, find(t, "import").call(t, dir)); v != broken(client.CodeOutputConflict) {
		t.Errorf("%+v", v)
	}
	if raw, _ := os.ReadFile("x"); string(raw) != "other\n" {
		t.Errorf("the other writer lost its file: %q", raw)
	}
}

func TestPaths(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	tool(t, "")
	dir := folder(t)
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"real/a.db", "-a.db"} {
		if err := os.WriteFile(name, []byte("old"), 0o644); err != nil { //nolint:gosec // The copy must not take this mode.
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ input, output, file string }{{"link/../a.db", "link/../x", "real/x"}, {"-a.db", "-x", "-x"}} {
		for _, dry := range []string{"true", "false"} {
			call := find(t, "backup").call(t, dir)
			call.Args, call.Flags = []string{tc.input, tc.output}, flags{"dry-run": dry}
			if v, _ := run(t, call); v != (contract.Verdict{}) {
				t.Errorf("%s dry=%s: %+v", tc.output, dry, v)
			}
			info, err := os.Stat(tc.file)
			if (err == nil) != (dry == "false") || err == nil && info.Mode().Perm() != 0o600 {
				t.Errorf("%s dry=%s: %v %v", tc.output, dry, info, err)
			}
		}
	}
	for _, args := range [][]string{{"none/../a.db", "y"}, {"a.db", "none/../y"}} {
		call := find(t, "backup").call(t, dir)
		call.Args = args
		code := client.CodeFileNotFound
		if args[1] != "y" {
			code = contract.UsageInvalid
		}
		refuses(t, call, refusal(code), filepath.Join(dir, "real"))
	}
}
