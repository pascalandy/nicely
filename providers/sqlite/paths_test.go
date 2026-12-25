package sqlite

import (
	"os"
	"path/filepath"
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

// TestCutText gives a text column, whose second read finds a NUL character. A statement that has no second read passes.
func TestCutText(t *testing.T) {
	const row = `*"SELECT a FROM t") echo '[{"a":"x"}]'; exit 0;; `
	for script, want := range map[string]contract.Verdict{
		`echo '[{"n":1}]'; exit 0`: refusal(contract.UsageInvalid),
		`echo '[{"n":0}]'; exit 0`: {},
		`echo 'Parse error in 5th command line argument: near "PRAGMA": syntax error' >&2; exit 1`: {},
		`echo odd >&2; exit 1`: broken(contract.Runtime),
	} {
		for _, path := range []string{"query", "export"} {
			tool(t, `case "$all" in *'AS BLOB'*) `+script+`;; *.mode*) ;; `+row+`esac`)
			dir := folder(t)
			call := find(t, path).call(t, dir)
			if want.Lead != "" {
				refuses(t, call, want, dir)
			} else if v, _ := run(t, call); v != want {
				t.Errorf("%s: %+v", path, v)
			}
		}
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
