package sevenzip

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pascalandy/nicely/providers/sevenzip/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestLateWriterIsKept(t *testing.T) {
	dir := t.TempDir()
	in, archive := put(t, filepath.Join(dir, "in.txt"), "hello"), filepath.Join(dir, "x.7z")
	for name, tc := range map[string]struct {
		path, verb, out string
		args            []string
		exists          bool
	}{
		"create":            {"create", "a", "o.7z", []string{filepath.Join(dir, "o.7z"), in}, true},
		"create a new file": {"create", "a", "o.7z", []string{filepath.Join(dir, "o.7z"), in}, false},
		"checksums":         {"checksums", "a", "o.md5", []string{filepath.Join(dir, "o.md5"), in}, true},
		"delete in place":   {"delete", "d", "x.7z", []string{archive, "a.txt"}, true},
		"change of a list":  {"delete", "l", "x.7z", []string{archive, "a.txt"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			put(t, archive, "archive")
			out := filepath.Join(dir, tc.out)
			_ = os.Remove(out)
			if tc.exists {
				put(t, out, "first")
			}
			more := ""
			if tc.path == "checksums" {
				more = `if [ "$1" = a ]; then for out; do [ "$out" = -- ] && break; stage="$out"; done; echo '00000000000000000000000000000000  a' > "$stage"; printf '\nAdd new data to archive: 1 file, 1 bytes\n'; exit 0; fi`
			}
			if tc.path == "delete" {
				more = `[ -e "` + dir + `/deleted" ] && [ "$1" = l ] && { printf '\n--\nType = 7z\n\n----------\nPath = docs\nSize = 0\n\nPath = docs/c.txt\nSize = 7\n\n'; exit 0; }
[ "$1" = d ] && { : > "` + dir + `/deleted"; printf '\nAdd new data to archive: 0 files, 0 bytes\n'; exit 0; }`
			}
			once := filepath.Join(t.TempDir(), "once")
			tool(t, `[ "$1" = `+tc.verb+` ] && [ ! -e "`+once+`" ] && : > "`+once+`" && echo LATE > "`+out+`"
`+more)
			got := verdict(t, provider.Call{Path: "sevenzip " + tc.path, Args: tc.args, Flags: flags{"force": "true"}, JSON: true})
			_ = os.Remove(filepath.Join(dir, "deleted"))
			data, err := os.ReadFile(out)
			if got.Lead != client.CodeOutputConflict || got.Exit != contract.ExitRuntime || err != nil || string(data) != "LATE\n" {
				t.Errorf("%+v kept %q, %v", got, data, err)
			}
		})
	}
}

func TestModesTimesAndUmask(t *testing.T) {
	dir := t.TempDir()
	in, archive := put(t, filepath.Join(dir, "in.txt"), "hello"), put(t, filepath.Join(dir, "x.7z"), "archive")
	tool(t, strings.Replace(extracts, "MORE", `/bin/chmod 777 "$d/a.txt"; /bin/touch -d '2001-02-03 04:05:06Z' "$d/docs"; /bin/chmod 500 "$d/docs";`, 1))
	mode := func(name string, want os.FileMode) os.FileInfo {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Mode().Perm() != want {
			t.Fatalf("%s: %v %v, want %o", name, info, err, want)
		}
		return info
	}
	run := func(path string, args ...string) {
		if got := verdict(t, provider.Call{Path: "sevenzip " + path, Args: args, JSON: true}); got.Exit != 0 {
			t.Fatalf("%s: %+v", path, got)
		}
	}
	run("extract", archive, filepath.Join(dir, "new"))
	if info := mode("new/docs", 0o500); !info.ModTime().Equal(time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)) {
		t.Errorf("time of the folder: %v", info.ModTime())
	}
	if entries, err := os.ReadDir(filepath.Join(dir, "new")); err != nil || len(entries) != 2 {
		t.Errorf("a folder that refuses writes left the private one: %v %v", entries, err)
	}
	if err := os.Chmod(filepath.Join(dir, "new", "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	defer syscall.Umask(syscall.Umask(0o077))
	run("create", filepath.Join(dir, "o.7z"), in)
	mode("o.7z", 0o600)
}

func TestFormatsThatCannotChange(t *testing.T) {
	archive := put(t, filepath.Join(t.TempDir(), "x"), "archive")
	for _, head := range []string{`Type = gzip`, `Type = bzip2`, `Type = xz`, `Type = 7z\nOffset = 400000`} {
		tool(t, `if [ "$1" = l ]; then printf '\n--\n`+head+`\n\n----------\nPath = a\nSize = 1\n\n'; exit 0; fi`)
		for path, args := range map[string][]string{"update": {archive, archive}, "delete": {archive, "a"}, "rename": {archive, "a", "b"}} {
			got := verdict(t, provider.Call{Path: "sevenzip " + path, Args: args, Flags: flags{"force": "true"}, JSON: true})
			if got.Lead != client.CodeUnsupportedChange {
				t.Errorf("%s of %s: %+v", path, head, got)
			}
		}
	}
	tool(t, `if [ "$1" = l ]; then printf '\n--\nType = tar\n\n----------\nPath = a\nSize = 1\n\nPath = a\nSize = 2\n\n'; exit 0; fi`)
	if got := verdict(t, provider.Call{Path: "sevenzip entry", Args: []string{archive, "a", archive + ".out"}, JSON: true}); got.Lead != contract.UsageInvalid {
		t.Errorf("a path that the archive holds twice: %+v", got)
	}
}

// The header of a compressed stream proves nothing, so an answer about it comes from its content.
func TestStreamsAreDecoded(t *testing.T) {
	dir := t.TempDir()
	archive := put(t, filepath.Join(dir, "x.bz2"), "archive")
	head := `[ "$1" != l ] || { printf '\n--\nType = bzip2\n\n----------\nSize = \nPacked Size = \n\nWarnings: 1\n'; exit 0; }
`
	tool(t, head+`[ "$1" != x ] || { echo 'ERROR: Unexpected end of data : x' >&2; exit 2; }`)
	for _, path := range []string{"list", "test", "extract"} {
		for _, dry := range []string{"true", "false"} {
			got := verdict(t, provider.Call{Path: "sevenzip " + path, Args: []string{archive, filepath.Join(dir, "new")}, Flags: flags{"dry-run": dry}, JSON: true})
			if got.Lead != client.CodeInvalidArchive {
				t.Errorf("%s dry=%s of a cut stream: %+v", path, dry, got)
			}
		}
	}
	tool(t, head+`[ "$1" != x ] || { echo hello; exit 0; }`)
	out := Provider.Handlers["sevenzip list"](t.Context(), provider.Call{Path: "sevenzip list", Args: []string{archive}, JSON: true, Printer: printer(t)})
	data, _ := out.Data.(map[string]any)
	if data["total_bytes"] != int64(6) || data["tool_warnings"] != true {
		t.Errorf("list: %+v", data)
	}
}

func TestWritesAndLocalizedText(t *testing.T) {
	dir := t.TempDir()
	in, archive := put(t, filepath.Join(dir, "in.txt"), "hello"), put(t, filepath.Join(dir, "x.7z"), "archive")
	tool(t, strings.Replace(extracts, "MORE", "", 1))
	for _, tc := range []struct {
		path string
		args []string
		dry  string
		want string
	}{
		{"create", []string{filepath.Join(dir, "o.7z"), in}, "true", "Would create"},
		{"create", []string{filepath.Join(dir, "o.7z"), in}, "false", "with 2 file(s)"},
		{"extract", []string{archive, filepath.Join(dir, "new")}, "true", "Would extract 2 file(s)"},
		{"extract", []string{archive, filepath.Join(dir, "new")}, "false", "Extracted 2 file(s)"},
		{"list", []string{archive}, "false", `"docs/c.txt"`},
	} {
		var stdout bytes.Buffer
		call := provider.Call{Path: "sevenzip " + tc.path, Args: tc.args, Flags: flags{"dry-run": tc.dry}, Stdout: &stdout, Printer: printer(t)}
		out := Provider.Handlers[call.Path](t.Context(), call)
		if len(out.Errors) != 0 || !strings.Contains(stdout.String(), tc.want) {
			t.Errorf("%s: %+v %q", tc.path, out.Errors, stdout.String())
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, "new", "docs", "c.txt")); err != nil || string(data) != "nested\n" {
		t.Errorf("extracted file: %q %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "o.7z")); err != nil || string(data) != "archive\n" {
		t.Errorf("created file: %q %v", data, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*", ".ncly-*")); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

// A set of one volume cannot change. A wim in one file can, although 7z gives it the volume number 1.
func TestWimChangesAndTarTakesNoPassword(t *testing.T) {
	dir := t.TempDir()
	archive, secret := put(t, filepath.Join(dir, "x"), "archive"), put(t, filepath.Join(dir, "secret"), "word\n")
	list := func(head string) string {
		return `if [ "$1" = l ]; then printf '\n--\n` + head + `\n\n----------\nPath = a\nSize = 0\n\n'; exit 0; fi`
	}
	dry := flags{"force": "true", "dry-run": "true"}
	for head, want := range map[string]contract.Code{`Type = wim\nVolumes = 1`: "", `Type = Split\nVolumes = 1\n--\nType = 7z`: client.CodeUnsupportedChange, `Type = wim\nVolumes = 2`: client.CodeUnsupportedChange} {
		tool(t, list(head))
		if got := verdict(t, provider.Call{Path: "sevenzip delete", Args: []string{archive, "a"}, Flags: dry, JSON: true}); got.Lead != want {
			t.Errorf("%s: %+v", head, got)
		}
	}
	tool(t, list(`Type = tar`))
	for _, value := range []string{"true", "false"} {
		call := provider.Call{Path: "sevenzip update", Args: []string{archive, secret}, Flags: flags{"force": "true", "password-file": secret, "dry-run": value}, JSON: true}
		if got := verdict(t, call); got.Lead != contract.UsageInvalid {
			t.Errorf("a password for a tar, dry=%s: %+v", value, got)
		}
	}
}

// 7z gives a wim one entry for each folder above a new name, also for a folder that the rename took away.
func TestWimRenamePlansTheNewFolders(t *testing.T) {
	archive := put(t, filepath.Join(t.TempDir(), "x"), "archive")
	tool(t, `if [ "$1" = l ]; then printf '\n--\nType = wim\nVolumes = 1\n\n----------\nPath = d\nSize = 0\nFolder = +\n\nPath = d/f\nSize = 1\nFolder = -\n\n'; exit 0; fi`)
	for to, want := range map[string]int{"d/sub": 3, "e": 2, "n/m/e": 4, "d2/sub": 3} {
		call := provider.Call{Path: "sevenzip rename", Args: []string{archive, "d", to}, Flags: flags{"force": "true", "dry-run": "true"}, JSON: true, Printer: printer(t)}
		data, _ := Provider.Handlers[call.Path](t.Context(), call).Data.(map[string]any)
		if data["entries_after"] != want {
			t.Errorf("%s: %v entries, want %d", to, data["entries_after"], want)
		}
	}
}
