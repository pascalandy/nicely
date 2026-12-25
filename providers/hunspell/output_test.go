package hunspell

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/hunspell/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const corrects = `echo world; echo 'Line 1: wrld -> world' >&2`

// TestCompetingWriter lets another program write the output while hunspell works. Its file must stay.
func TestCompetingWriter(t *testing.T) {
	dir := t.TempDir()
	text, output := write(t, filepath.Join(dir, "in.txt"), "wrld\n"), filepath.Join(dir, "out.txt")
	conflict := contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}
	for _, tc := range []struct {
		name, path, mode string
		args             []string
		old, force       bool
		want             contract.Verdict
	}{
		{"new file", "hunspell fix", corrects, []string{text, output}, false, false, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}},
		{"new file with force", "hunspell fix", corrects, []string{text, output}, false, true, conflict},
		{"replaced file", "hunspell fix", corrects, []string{text, output}, true, true, conflict},
		{"new list", "hunspell learn", saves, []string{output, "word"}, false, true, conflict},
		{"longer list", "hunspell learn", saves, []string{output, "word"}, true, true, conflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_ = os.Remove(output)
			if tc.old {
				write(t, output, "old\n")
			}
			fake(t, versionLine, loaded, "echo other >> '"+output+"'; "+tc.mode)
			call := provider.Call{Path: tc.path, Args: tc.args, Flags: map[string]string{}, JSON: true, Printer: testPrinter(t)}
			if tc.force {
				call.Flags["force"] = "true"
			}
			if v := registry(t).Decide(Provider.Handlers[tc.path](t.Context(), call)); v != tc.want {
				t.Errorf("got %+v", v)
			}
			if tc.old {
				holds(t, output, "old\nother\n")
			} else {
				holds(t, output, "other\n")
			}
		})
	}
}

// TestPaths writes through a folder link followed by .., and to a name that starts with a hyphen, with a private umask.
func TestPaths(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	write(t, "-in.txt", "wrld\n")
	if err := os.Chmod("-in.txt", 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, mode, output, file string
		args                     []string
	}{
		{"hunspell fix", corrects, "link/../a.txt", "real/a.txt", []string{"-in.txt", "link/../a.txt"}},
		{"hunspell fix", corrects, "-out.txt", "-out.txt", []string{"-in.txt", "-out.txt"}},
		{"hunspell learn", saves, "link/../b.txt", "real/b.txt", []string{"link/../b.txt", "world"}},
		{"hunspell learn", saves, "-list.txt", "-list.txt", []string{"-list.txt", "world"}},
	} {
		fake(t, versionLine, loaded, tc.mode)
		call := provider.Call{Path: tc.path, Args: tc.args, Flags: map[string]string{"dry-run": "true"}, JSON: true, Printer: testPrinter(t)}
		if out := Provider.Handlers[tc.path](t.Context(), call); len(out.Errors) != 0 {
			t.Errorf("dry run of %s: %+v", tc.output, out)
		}
		missing(t, tc.file)
		call.Flags = nil
		if out := Provider.Handlers[tc.path](t.Context(), call); len(out.Errors) != 0 {
			t.Errorf("%s: %+v", tc.output, out)
		}
		holds(t, tc.file, "world\n")
		if info, err := os.Stat(tc.file); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", tc.file, info, err)
		}
	}
}

// TestLimits refuses inputs and destinations that hunspell itself would read or ignore.
func TestLimits(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	text := write(t, at("in.txt"), "hello\n")
	large := write(t, at("large.txt"), "")
	if err := os.Truncate(large, 64_000_001); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(at("absent"), at("broken")); err != nil {
		t.Fatal(err)
	}
	archive := zippedDocument(t, "x")
	other := write(t, at("other.odt"), strings.ReplaceAll(archive, "content.xml", "picture.xml"))
	usage := contract.UsageInvalid
	for name, tc := range map[string]struct {
		path string
		args []string
		code contract.Code
	}{
		"over 64 MB":        {"hunspell fix", []string{large, at("out.txt")}, usage},
		"zero byte":         {"hunspell fix", []string{write(t, at("zero.txt"), "a\x00b\n"), at("out.txt")}, client.CodeInvalidText},
		"no content.xml":    {"hunspell fix", []string{other, at("out.txt")}, client.CodeInvalidDocument},
		"link as output":    {"hunspell fix", []string{text, at("broken")}, usage},
		"learn empty word":  {"hunspell learn", []string{at("list"), ""}, usage},
		"learn a control":   {"hunspell learn", []string{at("list"), "a\x07b"}, usage},
		"learn to a link":   {"hunspell learn", []string{at("broken"), "word"}, usage},
		"learn to a folder": {"hunspell learn", []string{dir, "word"}, usage},
	} {
		t.Run(name, func(t *testing.T) {
			fake(t, versionLine, loaded, "exit 9")
			call := provider.Call{Path: tc.path, Args: tc.args, Flags: map[string]string{"force": "true"}, Printer: testPrinter(t)}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
	fake(t, versionLine, loaded, saves+"; echo 'error - iconv: UTF-8 -> X' >&2")
	call := provider.Call{Path: "hunspell learn", Args: []string{at("list"), "word"}, Printer: testPrinter(t)}
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: usage, Exit: contract.ExitUsage}, dir)
}

// TestOwnWordsOnly checks that no word list of the user reaches hunspell without --personal.
func TestOwnWordsOnly(t *testing.T) {
	t.Setenv("DICTIONARY", "other")
	t.Setenv("WORDLIST", "other")
	text := write(t, filepath.Join(t.TempDir(), "in.txt"), "hello\n")
	fake(t, versionLine, loaded, `case "$DICTIONARY$WORDLIST $*" in ' '*' --no-default-personal '*) echo clean ;; esac`)
	out := Provider.Handlers["hunspell list"](t.Context(), provider.Call{Path: "hunspell list", Args: []string{text}, JSON: true, Printer: testPrinter(t)})
	if data, ok := out.Data.(fields); !ok || data["count"] != 1 {
		t.Fatalf("%+v", out)
	}
}
