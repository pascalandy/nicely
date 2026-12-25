package duckdb

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fake answers as duckdb does for one small database. An extra script can act before it.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo 'v2.0.1 (Cyanoptera) 8d78114e90'; exit 0; fi
all="$*"; db= last= script=
for a; do [ "$a" = -c ] && [ -z "$db" ] && db="$last"; [ "$last" = -f ] && script="$a"; last="$a"; done
save() { [ -e "$db" ] && [ "$(/bin/cat "$db")" = new ] || printf new > "$db"; }
EXTRA
case "$all" in
*json_serialize_sql*) echo '[{"J":{"error":false,"statements":[{"node":{"type":"SELECT_NODE"}}]}}]';;
*json_execute_serialized_sql*) echo '[{"N":0}]';;
*sniff_csv*) echo '[{"Delimiter":",","Quote":"\"","Comment":"(empty)","SkipRows":0}]';;
*current_database*) echo '[{"S":"a"}]';;
*'.import'*) save
  case "$all" in *'SELECT count(*) AS n'*'.import'*) echo '[{"n":1}]';; esac; echo '[{"n":3}]';;
*'COPY "ncly rows"'*) f="${all##* TO \'}"; printf PAR1 > "${f%%\'*}";;
*read_parquet*) echo '[{"N":2}]';;
*' -f '*) save; w=$(/usr/bin/tail -n 1 "$script"); echo "${w#.print }"
  case "$all" in *'.mode json'*) echo '[{"tables":1,"rows":2}]';; esac;;
*"'table' AS \"Kind\""*) echo '[{"Kind":"table","S":"main","T":"t","SQL":"CREATE TABLE t(a INTEGER);","Note":null}]';;
*"'rows' AS "*) echo '[{"Kind":"rows","S":"main","T":"t","SQL":"77","N":2}]';;
*'.dump'*) printf 'BEGIN TRANSACTION;\nCREATE TABLE t(a INTEGER);;\nCOMMIT;\n';;
*'.schema'*) echo 'CREATE TABLE t(a INTEGER);';;
*'AS tables'*) echo '[{"tables":1,"rows":2}]';;
*'AS "S", table_name AS "T"'*) echo '[{"S":"main","T":"t"}]';;
*'count(*) AS n FROM duckdb_tables'*) echo '[{"n":1}]';;
*'FROM duckdb_tables'*) echo '[{"schema":"main","name":"t","type":"table","columns":1}]';;
*'FROM duckdb_indexes'*) echo '[{"schema":"main","name":"i","table":"t","unique":true,"sql":"CREATE INDEX i ON t(a);"}]';;
*'FROM duckdb_functions'*) echo '[{"Name":"f","Kind":"scalar","Varargs":"ANY","Returns":"VARCHAR","Description":"Joins.","Parameters":["a","b"],"Types":["INTEGER",null],"Examples":["f(1, 2)"]}]';;
*'.mode csv'*) case "$all" in *'.headers off'*) ;; *) printf 'a\r\n';; esac; printf '1\r\n"x\ny"\r\n';;
*'.mode markdown'*) printf '| a |\n|---|\n| 1 |\n| x |\n';;
*'.mode html'*) printf '<tr><th>a</th>\n</tr>\n<tr><td>1</td>\n</tr>\n<tr><td>x</td>\n</tr>\n';;
*'.mode tabs'*) printf 'a\n1\nx\n';;
*'.mode jsonlines'*) printf '{"a":1}\n{"a":"x"}\n';;
*'SELECT 1') echo '[{"1":1}]';;
*'AS (
'*) save;;
*'FROM "ncly rows"'* | *.safe_mode*) printf '[{"a":1},\n{"a":"x"}]\n';;
*) exit 8;;
esac
`

type flags = map[string]string

// example is one valid call of a command. In its arguments, $D names the folder.
type example struct {
	path string
	args []string
	opts flags
	out  string
	text string
}

var examples = []example{
	{"query", []string{"$D/a.db", "SELECT a FROM t"}, nil, "", "a\n1\nx\nTotal: 2\n"},
	{"schema", []string{"$D/a.db"}, flags{"like": "t"}, "", "CREATE TABLE t(a INTEGER);\n"},
	{"tables", []string{"$D/a.db"}, nil, "", "main.t | table\nTotal: 1\n"},
	{"indexes", []string{"$D/a.db"}, flags{"like": "t"}, "", "main.i | t\nTotal: 1\n"},
	{"manual", []string{"f"}, nil, "", "f(a INTEGER, b, ... ANY) -> VARCHAR | scalar\n  Joins.\n  f(1, 2)\nTotal: 1\n"},
	{"export", []string{"$D/a.db", "SELECT a FROM t", "$D/x"}, flags{"null": "NA"}, "x", ""},
	{"export", []string{"$D/a.db", "SELECT a FROM t", "$D/x"}, flags{"no-header": "true"}, "x", ""},
	{"export", []string{"$D/a.db", "SELECT a FROM t", "$D/x"}, flags{"format": "tabs"}, "x", ""},
	{"export", []string{"$D/a.db", "SELECT a FROM t", "$D/x"}, flags{"format": "json"}, "x", ""},
	{"export", []string{"$D/a.db", "SELECT a FROM t", "$D/x"}, flags{"format": "jsonlines"}, "x", ""},
	{"export", []string{"$D/a.db", "SELECT a FROM t", "$D/x"}, flags{"format": "markdown"}, "x", ""},
	{"export", []string{"$D/a.db", "SELECT a FROM t", "$D/x"}, flags{"format": "html"}, "x", ""},
	{"export", []string{"$D/a.db", "SELECT a FROM t", "$D/x"}, flags{"format": "parquet"}, "x", ""},
	{"build", []string{"$D/s.sql", "$D/x"}, nil, "x", ""},
	{"dump", []string{"$D/a.db", "$D/x"}, nil, "x", ""},
	{"dump", []string{"$D/a.db", "$D/x"}, flags{"like": "t"}, "x", ""},
	{"import", []string{"$D/x", "$D/s.sql", "t"}, flags{"format": "json"}, "x", ""},
	{"import", []string{"$D/a.db", "$D/s.sql", "t"}, nil, "a.db", ""},
	{"execute", []string{"$D/a.db"}, flags{"sql": "DELETE FROM t", "force": "true"}, "a.db", ""},
	{"execute", []string{"$D/a.db"}, flags{"script": "$D/s.sql", "force": "true"}, "a.db", ""},
}

func tool(t *testing.T, extra string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "duckdb"), []byte(strings.Replace(fake, "EXTRA", extra, 1)), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

// database starts with the mark of a DuckDB file.
const database = "checksumDUCKold"

// folder holds the inputs of each example, and becomes the current folder.
func folder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"a.db", "b.db", "s.sql"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(database), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	return dir
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func (e example) call(t *testing.T, dir string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	call := provider.Call{Path: "duckdb " + e.path, Flags: flags{}, JSON: true, Printer: bundle.Printer("en")}
	for _, a := range e.args {
		call.Args = append(call.Args, strings.ReplaceAll(a, "$D", dir))
	}
	for k, v := range e.opts {
		call.Flags[k] = strings.ReplaceAll(v, "$D", dir)
	}
	return call
}

func run(t *testing.T, c provider.Call) (contract.Verdict, map[string]any) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	raw, err := json.Marshal(out.Data)
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	return registry(t).Decide(out), data
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

// TestReads checks the human text, which holds what the JSON answer holds.
func TestReads(t *testing.T) {
	tool(t, "")
	for _, e := range examples {
		if e.out != "" {
			continue
		}
		call := e.call(t, folder(t))
		if v, _ := run(t, call); v.Exit != 0 {
			t.Errorf("%s: %+v", e.path, v)
		}
		var stdout bytes.Buffer
		call.JSON, call.Stdout = false, &stdout
		if v, _ := run(t, call); v.Exit != 0 || !strings.Contains(stdout.String(), e.text) {
			t.Errorf("%s: %+v %q", e.path, v, stdout.String())
		}
	}
}

// TestWrites checks that a dry run keeps each file, and that a run writes only its output.
func TestWrites(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	tool(t, "")
	for _, e := range examples {
		if e.out == "" {
			continue
		}
		dir := folder(t)
		before := state(t, dir)
		call := e.call(t, dir)
		call.Flags["dry-run"] = "true"
		v, data := run(t, call)
		if v.Exit != 0 || data["dry_run"] != true || data["pending_checks"] == nil || state(t, dir) != before {
			t.Errorf("dry run of %s %v: %+v %v", e.path, e.opts, v, data)
		}
		delete(call.Flags, "dry-run")
		var stdout bytes.Buffer
		call.JSON, call.Stdout = false, &stdout
		if v, data := run(t, call); v.Exit != 0 || !strings.Contains(stdout.String(), filepath.Join(dir, e.out)) {
			t.Errorf("%s %v: %+v %v %q", e.path, e.opts, v, data, stdout.String())
		}
		if raw, err := os.ReadFile(filepath.Join(dir, e.out)); err != nil || string(raw) == database {
			t.Errorf("%s: %q %v", e.path, raw, err)
		}
	}
	if left := state(t, os.Getenv("TMPDIR")); left != "" {
		t.Errorf("a private folder stays: %s", left)
	}
}

func state(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, e := range entries {
		raw, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		b.WriteString(e.Name() + "=" + string(raw) + ";")
	}
	return b.String()
}
