package sqlite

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

// fake answers as sqlite3 does for one small database. An extra script can act before it.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo '3.54.1 2026-10-16'; exit 0; fi
[ "$LC_ALL" = C ] || exit 9
all="$*"; db= last= safe=no
for a; do [ "$last" = '.timeout 5000' ] && db="$a"; [ "$a" = -safe ] && safe=yes; last="$a"; done
EXTRA
file() { f="${all##*$1 \"}"; f="${f%%\"*}"; }
case "$all" in
*'.backup "'*) file .backup; echo copy > "$f";;
*'.clone "'*) file .clone; echo copy > "$f";;
*'.session ncly changeset'*) file changeset; printf T1 > "$f"; echo ncly-value:0;;
*'.session ncly patchset'*) file patchset; printf P1 > "$f"; echo ncly-value:0;;
*'.archive --create'*) echo copy > "$db";;
*'.archive --extract'*) f="${all##*--directory \"}"; f="${f%%\"*}"; printf abc > "$f/a.txt";;
*integrity_check*) echo ok;;
*ncly-value*) echo copy > "$db"; echo ncly-value:1;;
*'.open --hexdb'*|*.sha3sum*) h=0123456789abcdef; case "$all" in *' "t"') n='|t';; *) n=;; esac; echo "$h$h$h$h$n";;
*'FROM dbstat'*) echo '[{"name":"t","pages":1,"bytes":512,"payload_bytes":9,"unused_bytes":3}]';;
*'FROM sqlar'*) echo '[{"name":"a.txt","mode":33188,"modified":1,"size":3}]';;
*coalesce*) echo '[{"name":"t","sql":"x"}]';;
*pragma_table_info*) ;;
*pragma_table_list*) echo '[{"name":"t","type":"table","columns":1}]';;
*'AS n FROM'*) echo '[{"n":1}]';;
*'SELECT count('*) echo 0;;
*'AS "table"'*) echo '[{"name":"i","table":"t","sql":"CREATE INDEX i ON t(a)"}]';;
*'EXPLAIN QUERY PLAN'*) printf 'QUERY PLAN\n|--SCAN t\n|  ` + "`" + `--LEFT\n` + "`" + `--END\n';;
*.expert*) printf 'CREATE INDEX x ON t(a);\n\nSEARCH t\n\n';;
*.dbinfo*) printf 'database page size:  512\ndatabase page count: 2\nfreelist page count: 0\nwrite format:        1\nread format:         1\nschema format:       4\nschema cookie:       5\ntext encoding:       1 (utf8)\nuser version:        0\napplication id:      0\nnumber of tables:    1\nnumber of indexes:   1\nnumber of triggers:  0\nnumber of views:     0\nschema size:         35\n';;
*.diskused*) printf 'Page size in bytes................................ 512\nPages in the database............................. 2\nPages that store data............................. 2           100.0%%\nPages on the freelist............................. 0             0.0%%\nPages of auto-vacuum overhead..................... 0             0.0%%\nSize of the database in bytes..................... 1024\nBytes of payload.................................. 9           0.83%%\n\n*** x\n';;
*.intck*) echo '9 steps, 0 errors';;
*.lint*) echo "CREATE INDEX 'x' ON 't'('a'); --> p(id)";;
*.dbtotxt*) printf '| size 512 pagesize 512 filename a\n| end a\n';;
*.dump*|*.recover*) echo 'CREATE TABLE t(a);';;
*schema*) printf 'CREATE TABLE t(a);\n';;
*'.mode csv'*) printf 'a\r\n1\r\n';;
*'.mode tabs'*) printf 'a\n1\n';;
*'.mode markdown'*) printf '| a |\n|---|\n| 1 |\n';;
*'.mode html'*) printf '<tr>\n<th>a\n</tr>\n<tr>\n<td>1\n</tr>\n';;
*) [ $safe = yes ] || exit 8; echo '[{"a":1}]';;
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
	{"query", []string{"$D/a.db", "SELECT a FROM t"}, nil, "", "a\n1\nTotal: 1\n"},
	{"explain", []string{"$D/a.db", "SELECT a FROM t"}, nil, "", "SCAN t\n  LEFT\nEND\n"},
	{"advise", []string{"$D/a.db", "SELECT a FROM t"}, nil, "", "CREATE INDEX x ON t(a);\nSEARCH t\n"},
	{"schema", []string{"$D/a.db"}, flags{"like": "t", "indent": "true"}, "", "CREATE TABLE t(a);\n"},
	{"tables", []string{"$D/a.db"}, nil, "", "t | table\nTotal: 1\n"},
	{"indexes", []string{"$D/a.db"}, nil, "", "i | t\nTotal: 1\n"},
	{"info", []string{"$D/a.db"}, nil, "", "encoding | utf8\n"},
	{"usage", []string{"$D/a.db"}, nil, "", "database_bytes | 1024\n"},
	{"check", []string{"$D/a.db"}, nil, "", "The database is valid.\n"},
	{"lint", []string{"$D/a.db"}, nil, "", "CREATE INDEX 'x' ON 't'('a'); | p(id)\nTotal: 1\n"},
	{"hash", []string{"$D/a.db"}, flags{"table": "t"}, "", "0123456789abcdef"},
	{"archive list", []string{"$D/a.db"}, nil, "", "a.txt | 3 B\nTotal: 1\n"},
	{"export", []string{"$D/a.db", "SELECT a FROM t", "$D/x"}, nil, "x", ""},
	{"export", []string{"$D/a.db", "SELECT a FROM t", "$D/x"}, flags{"format": "json"}, "x", ""},
	{"export", []string{"$D/a.db", "SELECT a FROM t", "$D/x"}, flags{"format": "tabs"}, "x", ""},
	{"export", []string{"$D/a.db", "SELECT a FROM t", "$D/x"}, flags{"format": "markdown"}, "x", ""},
	{"export", []string{"$D/a.db", "SELECT a FROM t", "$D/x"}, flags{"format": "html"}, "x", ""},
	{"build", []string{"$D/s.sql", "$D/x"}, nil, "x", ""},
	{"dump", []string{"$D/a.db", "$D/x"}, nil, "x", ""},
	{"dump", []string{"$D/a.db", "$D/x"}, flags{"table": "t"}, "x", ""},
	{"recover", []string{"$D/a.db", "$D/x"}, nil, "x", ""},
	{"backup", []string{"$D/a.db", "$D/x"}, nil, "x", ""},
	{"clone", []string{"$D/a.db", "$D/x"}, nil, "x", ""},
	{"hexdump", []string{"$D/a.db", "$D/x"}, nil, "x", ""},
	{"changeset", []string{"$D/a.db", "$D/x"}, flags{"script": "$D/s.sql"}, "x", ""},
	{"changeset", []string{"$D/a.db", "$D/x"}, flags{"sql": "DELETE FROM t", "patchset": "true"}, "x", ""},
	{"archive create", []string{"$D/x", "a.txt"}, nil, "x", ""},
	{"archive extract", []string{"$D/a.db", "a.txt", "$D/x"}, nil, "x", ""},
	{"import", []string{"$D/x", "$D/s.sql", "t"}, flags{"skip": "1", "format": "tabs"}, "x", ""},
	{"import", []string{"$D/a.db", "$D/s.sql", "t"}, nil, "a.db", ""},
	{"execute", []string{"$D/a.db"}, flags{"sql": "DELETE FROM t", "force": "true"}, "a.db", ""},
	{"execute", []string{"$D/a.db"}, flags{"script": "$D/s.sql", "force": "true", "no-transaction": "true"}, "a.db", ""},
	{"restore", []string{"$D/a.db", "$D/b.db"}, flags{"force": "true"}, "a.db", ""},
	{"archive add", []string{"$D/a.db", "a.txt"}, flags{"force": "true"}, "a.db", ""},
	{"archive remove", []string{"$D/a.db", "a.txt"}, flags{"force": "true"}, "a.db", ""},
}

func tool(t *testing.T, extra string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "sqlite3"), []byte(strings.Replace(fake, "EXTRA", extra, 1)), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

// folder holds the inputs of each example, and becomes the current folder.
func folder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"a.db", "b.db", "s.sql", "a.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("old"), 0o600); err != nil {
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
	call := provider.Call{Path: "sqlite " + e.path, Flags: flags{}, JSON: true, Printer: bundle.Printer("en")}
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
		if raw, err := os.ReadFile(filepath.Join(dir, e.out)); err != nil || string(raw) == "old" {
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
