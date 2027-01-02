package buku

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/buku/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// fake answers as buku does. Its database holds the schema line, then the records as JSON.
// A write stores $AFTER, and the read of an input stores $CONTENTS. EXTRA runs first, and $db is the database.
const fake = `#!/bin/sh
BEFORE_PROBE
[ "$1" = --version ] && { echo 5.1; exit; }
[ "$1$2$3$4" = --nostdin--np--nc--tacit ] && [ "$LC_ALL" = C ] || exit 9
db="${5#--db=}"; shift 5; for last; do :; done
[ -z "$LOG" ] || printf '%s\n' "$*" >> "$LOG"
save() { printf 'CREATE TABLE bookmarks\n%s\n' "$1" > "$db"; }
EXTRA
case "$1" in
-p) { read -r _; read -r all; } < "$db"; [ "$all" = '[]' ] && { echo '[ERROR] 0 records' >&2; exit; }; printf '%s\n' "$all";;
--import=*) case "$db" in */contents.db) save "$CONTENTS";; *) save "$AFTER";; esac;;
--export=*) printf '%b' "$EXPORT" > "${1#--export=}"; echo '1 exported';;
--sany*|--sall*|--sreg*|--stag*) printf '%s\n' "$MATCHES";;
*) save "$AFTER";;
esac
`

const (
	one     = `{"index":1,"uri":"https://example.com/a","title":"A","tags":"old","description":"n"}`
	two     = `{"index":2,"uri":"https://example.com/b","title":"B","tags":"","description":""}`
	schema  = "CREATE TABLE bookmarks\n"
	markOne = `- [A](https://example.com/a) <!-- TAGS: old -->\n`
)

type flags = map[string]string

// fakeTool installs the fake and what its answers hold.
func fakeTool(t *testing.T, extra string, env flags) {
	t.Helper()
	fakeToolWithProbe(t, "", extra, env)
}

func fakeToolWithProbe(t *testing.T, before, extra string, env flags) {
	t.Helper()
	script := strings.NewReplacer("BEFORE_PROBE", before, "EXTRA", extra).Replace(fake)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "buku"), []byte(script), 0o700); err != nil { //nolint:gosec // The fake program must run.
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("BUKU_DEFAULT_DBDIR", "")
	for name, value := range (flags{"AFTER": "[]", "CONTENTS": "[]", "EXPORT": markOne, "MATCHES": "", "LOG": ""}) {
		if given, ok := env[name]; ok {
			value = given
		}
		t.Setenv(name, value)
	}
}

func put(t *testing.T, dir, name, text string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// folder holds a database with the record one, an empty one, and inputs.
func folder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	put(t, dir, "b.db", schema+"["+one+"]\n")
	put(t, dir, "empty.db", schema+"[]\n")
	put(t, dir, "other.db", "SQLite format 3 of another program")
	put(t, dir, "in.html", "x")
	put(t, dir, "kept.md", "kept\n")
	put(t, dir, "locked.db.enc", "x")
	return dir
}

func printer(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// request makes a call. $D stands for the folder.
func request(t *testing.T, dir, path string, args []string, opts flags) provider.Call {
	t.Helper()
	call := provider.Call{Path: "buku " + path, JSON: true, Printer: printer(t), Flags: flags{"database": filepath.Join(dir, "b.db")}, Lists: map[string][]string{}}
	for _, a := range args {
		call.Args = append(call.Args, strings.ReplaceAll(a, "$D", dir))
	}
	for name, value := range opts {
		value = strings.ReplaceAll(value, "$D", dir)
		if name == "tag" || strings.HasSuffix(name, "-tag") {
			call.Lists[name] = strings.Split(value, "|")
			continue
		}
		call.Flags[name] = value
	}
	return call
}

func run(t *testing.T, call provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := Provider.Handlers[call.Path](t.Context(), call)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
}

func verdict(code contract.Code) contract.Verdict {
	switch code {
	case contract.Runtime, client.CodeDatabaseLocked, client.CodeConflict:
		return contract.Verdict{Lead: code, Exit: contract.ExitRuntime}
	case contract.PrereqMissing, client.CodeDatabaseEncrypted:
		return contract.Verdict{Lead: code, Exit: contract.ExitHuman}
	}
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

// refuses checks both modes of a write, and the one mode of a read. No file may change.
func refuses(t *testing.T, call provider.Call, code contract.Code, dir string) {
	t.Helper()
	switch call.Path {
	case "buku random", "buku tag list", "buku list", "buku search", "buku tagged":
		before := state(t, dir)
		if v, _ := run(t, call); v != verdict(code) || state(t, dir) != before {
			t.Errorf("%+v, want %s", v, code)
		}
	default:
		providertest.Refuses(t, Provider, call, verdict(code), dir)
	}
}

// state gives the content of each readable file of a folder.
func state(t *testing.T, dir string) string {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	text := ""
	for _, file := range files {
		raw, _ := os.ReadFile(filepath.Join(dir, file.Name()))
		text += file.Name() + "=" + string(raw) + ";"
	}
	return text
}

func holds(t *testing.T, path, want string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Errorf("%s holds %q, %v, want %q", path, got, err, want)
	}
}
