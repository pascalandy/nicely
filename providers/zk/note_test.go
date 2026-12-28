package zk

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func writeFixture(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
}

func notebook(t *testing.T) provider.Call {
	t.Helper()
	base, resolveErr := filepath.EvalSymlinks(t.TempDir())
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	dir := base + "/book"
	writeFixture(t, base+"/outside.md", "outside")
	if err := os.MkdirAll(dir+"/.zk/templates", 0o700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, dir+"/.zk/config.toml", "[note]\nunknown = true\n")
	bin := t.TempDir()
	writeFixture(t, bin+"/zk", `#!/bin/sh
set -eu
if [ "$1" = --version ]; then echo 0.15.7; exit; fi
if [ -n "${MUST_NOT_RUN:-}" ]; then echo invoked > "$BOOK/started"; exit 9; fi
if [ "$4" != new ]; then exit 9; fi
test "$2" != "$BOOK"
test ! -e "$2/.zk/notebook.db"
test ! -e "$2/private.md"
test ! -L "$2/.zk/templates/default.md"
path="$2/demo.md"
case "$6" in
 --title=nested) path="$2/sub/demo.md";;
 --title=race) echo concurrent > "$BOOK/demo.md";;
 --title=truncated) printf '%s/' "$2"; exit 0;;
 --title=overflow) /usr/bin/head -c 1000001 /dev/zero; exit 0;;
esac
if [ "$5" = --dry-run ]; then
 /bin/cat "$2/.zk/templates/default.md"
 echo "$path" >&2
else
 /bin/mkdir -p "$2/sub"
 /bin/cat "$2/.zk/templates/default.md" > "$path"
 echo "$path"
fi
`)
	t.Setenv("PATH", bin)
	t.Setenv("BOOK", dir)
	return provider.Call{Path: "zk preview", Args: []string{dir}, Flags: map[string]string{"title": "Demo"}, Printer: testPrinter(t), JSON: true, Stdout: io.Discard}
}

func refuseNotebook(t *testing.T, c provider.Call) {
	t.Helper()
	t.Setenv("MUST_NOT_RUN", "1")
	want := contract.Verdict{Lead: "ZK_INVALID_NOTEBOOK", Exit: contract.ExitUsage}
	if c.Path != "zk preview" {
		providertest.Refuses(t, Provider, c, want, c.Args[0])
		return
	}
	// Preview has no CLI dry-run flag. Exercise both handler paths directly.
	for _, dry := range []string{"true", "false"} {
		c.Flags = map[string]string{"title": "Demo", "dry-run": dry}
		if got := registry(t).Decide(run(t.Context(), c)); got.Lead != want.Lead || got.Exit != want.Exit {
			t.Fatal(got)
		}
		if _, err := os.Stat(c.Args[0] + "/started"); !os.IsNotExist(err) {
			t.Fatal("ran zk before validation")
		}
	}
}

func TestInvalidTOML(t *testing.T) {
	c := notebook(t)
	dir := c.Args[0]
	writeFixture(t, dir+"/.zk/config.toml", "[note\n")
	for _, cmd := range []string{"new", "preview", "list", "graph", "index", "tags", "config"} {
		t.Run(cmd, func(t *testing.T) {
			call := c
			call.Path = "zk " + cmd
			if cmd != "new" && cmd != "preview" {
				call.Flags = nil
			}
			if cmd == "config" {
				call.Args = []string{dir, "aliases"}
			}
			refuseNotebook(t, call)
		})
	}
}

func TestLinkedTemplate(t *testing.T) {
	old := syscall.Umask(0o77)
	defer syscall.Umask(old)
	c := notebook(t)
	dir := c.Args[0]
	const text = "# Démo\n\n"
	writeFixture(t, dir+"/.zk/real.md", text)
	writeFixture(t, dir+"/.zk/notebook.db", "private")
	writeFixture(t, dir+"/private.md", "private")
	if err := os.Symlink("../real.md", dir+"/.zk/templates/default.md"); err != nil {
		t.Fatal(err)
	}
	dest := dir + "/demo.md"
	out := run(t.Context(), c)
	if len(out.Errors) > 0 || out.Data.(map[string]any)["content"] != text || out.Data.(map[string]any)["path"] != dest || out.Data.(map[string]any)["bytes"] != len(text) {
		t.Fatalf("%+v", out)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("preview published")
	}
	c.Path = "zk new"
	if out = run(t.Context(), c); len(out.Errors) > 0 || out.Data.(map[string]any)["path"] != dest {
		t.Fatalf("%+v", out)
	}
	if data, err := os.ReadFile(dest); err != nil || string(data) != text {
		t.Fatalf("%q %v", data, err)
	}
	if info, err := os.Stat(dest); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
}

func TestUnsafeTemplates(t *testing.T) {
	for _, target := range []string{"default.md", "..", "../notebook.db", "../../../outside.md"} {
		t.Run(target, func(t *testing.T) {
			c := notebook(t)
			dir := c.Args[0]
			writeFixture(t, dir+"/.zk/notebook.db", "private")
			if err := os.Symlink(target, dir+"/.zk/templates/default.md"); err != nil {
				t.Fatal(err)
			}
			for _, cmd := range []string{"zk preview", "zk new"} {
				c.Path = cmd
				refuseNotebook(t, c)
			}
		})
	}
}

func TestNoteResults(t *testing.T) {
	for _, tc := range []struct{ cmd, title string }{
		{"preview", "nested"}, {"new", "nested"}, {"preview", "empty"}, {"new", "empty"}, {"new", "truncated"}, {"new", "overflow"}, {"new", "race"},
	} {
		t.Run(tc.cmd+"-"+tc.title, func(t *testing.T) {
			c := notebook(t)
			dir := c.Args[0]
			c.Path = "zk " + tc.cmd
			c.Flags["title"] = tc.title
			text := "note"
			if tc.title == "empty" {
				text = ""
			}
			writeFixture(t, dir+"/.zk/templates/default.md", text)
			out := run(t.Context(), c)
			got := registry(t).Decide(out)
			if tc.title == "race" {
				if got.Lead != "ZK_OCCUPIED" || got.Exit != 2 {
					t.Fatal(got)
				}
				if data, err := os.ReadFile(dir + "/demo.md"); err != nil || string(data) != "concurrent\n" {
					t.Fatalf("%q %v", data, err)
				}
				return
			}
			if tc.cmd == "preview" && tc.title == "empty" {
				if got.Exit != 0 || out.Data.(map[string]any)["content"] != "" || out.Data.(map[string]any)["bytes"] != 0 {
					t.Fatalf("%+v", out)
				}
			} else {
				if got.Lead != contract.Runtime || got.Exit != 1 {
					t.Fatal(got)
				}
				if strings.Contains(out.Errors[0].Hint, "notebook root") != (tc.title == "nested") {
					t.Fatal(out.Errors)
				}
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
				t.Fatalf("%v %v", files, err)
			}
		})
	}
}
