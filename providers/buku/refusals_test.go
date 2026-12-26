package buku

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/buku/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

const usage = contract.UsageInvalid

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestPrerequisite(t *testing.T) {
	fakeTool(t, "", nil)
	t.Setenv("PATH", t.TempDir())
	args := map[string][]string{
		"list": nil, "search": {"a"}, "tagged": {"old"}, "add": {"https://example.com/b"}, "update": {"1"},
		"remove": {"1"}, "tag rename": {"old", "new"}, "import": {"$D/in.html"}, "export": {"$D/out.md"},
	}
	if len(args) != len(Provider.Handlers) {
		t.Fatal("a command has no case")
	}
	for path, words := range args {
		dir, opts := folder(t), flags{}
		if path == "update" {
			opts["title"] = "x"
		}
		refuses(t, request(t, dir, path, words, opts), contract.PrereqMissing, dir)
	}
}

// says makes buku end a write or a search with a message, as sources/buku-runs.txt shows.
func says(text, exit string) string {
	return `[ "$1" = -p ] || { echo '[ERROR] ` + text + `' >&2; exit ` + exit + `; }`
}

func TestRefusals(t *testing.T) {
	b := []string{"https://example.com/b"}
	index, words := []string{"1"}, []string{"a"}
	both := flags{"AFTER": "[" + one + "," + two + "]"}
	for name, tc := range map[string]struct {
		path  string
		args  []string
		opts  flags
		extra string
		env   flags
		code  contract.Code
	}{
		"no database":         {"list", nil, flags{"database": "$D/none.db"}, "", nil, client.CodeDatabaseNotFound},
		"no database to edit": {"remove", index, flags{"database": "$D/none.db", "force": "true"}, "", nil, client.CodeDatabaseNotFound},
		"no folder":           {"add", b, flags{"database": "$D/none/x.db"}, "", both, usage},
		"folder as database":  {"add", b, flags{"database": "$D"}, "", both, usage},
		"encrypted":           {"add", b, flags{"database": "$D/locked.db"}, "", both, client.CodeDatabaseEncrypted},
		"encrypted read":      {"list", nil, flags{"database": "$D/locked.db"}, "", nil, client.CodeDatabaseEncrypted},
		"other database":      {"list", nil, flags{"database": "$D/other.db"}, "", nil, client.CodeDatabaseInvalid},
		"other to change":     {"add", b, flags{"database": "$D/other.db"}, "", both, client.CodeDatabaseInvalid},
		"damaged":             {"list", nil, nil, `echo '[ERROR] database disk image is malformed' >&2; exit`, nil, client.CodeDatabaseInvalid},
		"no SQLite file":      {"list", nil, nil, `echo '[ERROR] initdb(): file is not a database' >&2; exit 1`, nil, client.CodeDatabaseInvalid},
		"locked":              {"add", b, nil, says("initdb(): database is locked", "1"), both, client.CodeDatabaseLocked},
		"read-only":           {"update", index, flags{"title": "x"}, says("attempt to write a readonly database", "0"), nil, client.CodePermissionDenied},
		"closed folder":       {"add", b, nil, says("initdb(): unable to open database file", "1"), both, client.CodePermissionDenied},
		"index zero":          {"list", []string{"0"}, nil, "", nil, usage},
		"index range":         {"remove", []string{"1-3"}, flags{"force": "true"}, "", nil, usage},
		"unknown index":       {"list", []string{"1", "9"}, nil, "", nil, client.CodeBookmarkNotFound},
		"unknown to update":   {"update", []string{"9"}, flags{"title": "x"}, "", nil, client.CodeBookmarkNotFound},
		"unknown to remove":   {"remove", []string{"9"}, flags{"force": "true"}, "", nil, client.CodeBookmarkNotFound},
		"limit":               {"list", nil, flags{"limit": "0"}, "", nil, usage},
		"blank word":          {"search", []string{" "}, nil, "", nil, usage},
		"dash among words":    {"search", []string{"a", "-x"}, nil, "", nil, usage},
		"bad expression":      {"search", []string{"["}, flags{"regex": "true"}, says("user-defined function raised exception", "0"), nil, usage},
		"comma in tag":        {"tagged", []string{"a,b"}, nil, "", nil, usage},
		"operator in tag":     {"tagged", []string{"a - b"}, nil, "", nil, usage},
		"drifted search":      {"search", words, nil, "", flags{"MATCHES": "drift"}, contract.Runtime},
		"drifted record":      {"search", words, nil, "", flags{"MATCHES": `[{"index":1}]`}, contract.Runtime},
		"silent list":         {"list", nil, nil, "exit 0", nil, contract.Runtime},
		"unmatched message":   {"add", b, nil, says("something new", "0"), both, contract.Runtime},
		"unmatched exit":      {"list", nil, nil, "exit 75", nil, contract.Runtime},
		"known address":       {"add", []string{"https://example.com/a"}, nil, "", both, client.CodeURLExists},
		"address with space":  {"add", []string{"a b"}, nil, "", both, usage},
		"empty address":       {"add", []string{""}, nil, "", both, usage},
		"title with a zero":   {"add", b, flags{"title": "a\x00"}, "", both, usage},
		"note of other bytes": {"add", b, flags{"note": "\xff"}, "", both, usage},
		"empty tag":           {"add", b, flags{"tag": ""}, "", both, usage},
		"nothing added":       {"add", b, nil, "", flags{"AFTER": "[" + one + "]"}, contract.Runtime},
		"title lost":          {"add", b, flags{"title": "Other"}, "", both, contract.Runtime},
		"no field":            {"update", index, nil, "", nil, usage},
		"empty tag to set":    {"update", index, flags{"tag": ""}, "", nil, usage},
		"empty tag to add":    {"update", index, flags{"add-tag": " "}, "", nil, usage},
		"update did nothing":  {"update", index, flags{"title": "New"}, "", flags{"AFTER": "[" + one + "]"}, contract.Runtime},
		"remove asks":         {"remove", index, nil, "", nil, contract.ConfirmationRequired},
		"remove did nothing":  {"remove", index, flags{"force": "true"}, "", flags{"AFTER": "[" + one + "]"}, contract.Runtime},
		"unknown tag":         {"tag rename", []string{"none", "x"}, nil, "", nil, client.CodeTagNotFound},
		"same tag":            {"tag rename", []string{"old", "OLD"}, nil, "", nil, usage},
		"old tag with a dash": {"tag rename", []string{"-x", "y"}, nil, "", nil, usage},
		"new tag with comma":  {"tag rename", []string{"old", "a,b"}, nil, "", nil, usage},
		"no input":            {"import", []string{"$D/none.html"}, nil, "", nil, client.CodeFileNotFound},
		"folder as input":     {"import", []string{"$D"}, flags{"format": "html"}, "", nil, usage},
		"unknown input":       {"import", []string{"$D/locked.db.enc"}, nil, "", nil, usage},
		"database as input":   {"import", []string{"$D/b.db"}, nil, "", nil, usage},
		"nothing to import":   {"import", []string{"$D/in.html"}, nil, "", nil, client.CodeNoBookmarks},
		"cut input":           {"import", []string{"$D/in.html"}, nil, says("ff_json: JSON Decode Error", "0"), nil, client.CodeInputInvalid},
		"input that crashes":  {"import", []string{"$D/in.html"}, nil, `[ "$1" = -p ] || exit 1`, nil, client.CodeInputInvalid},
		"import lost one":     {"import", []string{"$D/in.html"}, nil, "", flags{"CONTENTS": "[" + two + "]", "AFTER": "[" + one + "]"}, contract.Runtime},
		"occupied output":     {"export", []string{"$D/kept.md"}, nil, "", nil, contract.ConfirmationRequired},
		"export to JSON":      {"export", []string{"$D/out.json"}, nil, "", nil, usage},
		"unknown output":      {"export", []string{"$D/out"}, nil, "", nil, usage},
		"output in no folder": {"export", []string{"$D/none/out.md"}, nil, "", nil, usage},
		"over the database":   {"export", []string{"$D/b.db"}, flags{"force": "true"}, "", nil, usage},
		"nothing to export":   {"export", []string{"$D/out.md"}, flags{"database": "$D/empty.db"}, "", nil, client.CodeNoBookmarks},
		"cut export":          {"export", []string{"$D/out.xbel"}, nil, "", flags{"EXPORT": `<bookmark href="https://example.com/a">`}, contract.Runtime},
		"short export":        {"export", []string{"$D/kept.md"}, flags{"force": "true"}, "", flags{"EXPORT": "# nothing"}, contract.Runtime},
		"changed copy":        {"export", []string{"$D/out.db"}, nil, "", flags{"CONTENTS": "[" + two + "]"}, contract.Runtime},
		"broken RSS":          {"export", []string{"$D/out.rss"}, nil, `case "$1" in --import=*) exit 1;; esac`, flags{"EXPORT": `<link href=></feed>`}, client.CodeFormatUnfit},
	} {
		t.Run(name, func(t *testing.T) {
			fakeTool(t, tc.extra, tc.env)
			dir := folder(t)
			refuses(t, request(t, dir, tc.path, tc.args, tc.opts), tc.code, dir)
		})
	}
}

func TestPermissions(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	for name, tc := range map[string]struct {
		file, path string
		args       []string
		mode       os.FileMode
	}{
		"read":   {"b.db", "list", nil, 0},
		"write":  {"b.db", "add", []string{"https://example.com/b"}, 0o400},
		"input":  {"in.html", "import", []string{"$D/in.html"}, 0},
		"output": {"", "export", []string{"$D/closed/out.md"}, 0o500},
	} {
		t.Run(name, func(t *testing.T) {
			fakeTool(t, "", nil)
			dir := folder(t)
			at := filepath.Join(dir, tc.file)
			if tc.file == "" {
				at = filepath.Join(dir, "closed")
				if err := os.Mkdir(at, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Chmod(at, tc.mode); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = os.Chmod(at, 0o700) }() //nolint:gosec // The cleanup needs the folder.
			call := request(t, dir, tc.path, tc.args, nil)
			if name == "output" {
				// Only the publication meets the closed folder.
				t.Setenv("CONTENTS", "["+one+"]")
				if v, _ := run(t, call); v != verdict(client.CodePermissionDenied) {
					t.Errorf("%+v", v)
				}
				return
			}
			if name == "input" {
				// The helper reads each protected file, so the closed one stays out of its folder.
				refuses(t, call, client.CodePermissionDenied, filepath.Join(dir, "b.db"))
				return
			}
			refuses(t, call, client.CodePermissionDenied, dir)
		})
	}
}
