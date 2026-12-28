package buku

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/buku/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestConflicts covers another program that writes during the command.
func TestConflicts(t *testing.T) {
	add := []string{"https://example.com/b"}
	both := "[" + one + "," + two + "]"
	for name, extra := range map[string]string{
		"before the write": `case "$db$1" in */work.db--offline) echo >> "$REAL";; esac`,
		"during the write": `case "$db$1" in */work.db*|*/after.db*) ;; *--offline) save '[]'; exit;; esac`,
	} {
		t.Run(name, func(t *testing.T) {
			fakeTool(t, extra, flags{"AFTER": both})
			dir := folder(t)
			t.Setenv("REAL", filepath.Join(dir, "b.db"))
			if v, _ := run(t, request(t, dir, "add", add, flags{"title": "B"})); v != verdict(client.CodeConflict) {
				t.Errorf("%+v", v)
			}
		})
	}
	for _, name := range []string{"new.md", "kept.md"} {
		t.Run("output "+name, func(t *testing.T) {
			fakeTool(t, `case "$1" in --export=*) echo other > "$REAL";; esac`, flags{"CONTENTS": "[" + one + "]"})
			dir := folder(t)
			t.Setenv("REAL", filepath.Join(dir, name))
			if v, _ := run(t, request(t, dir, "export", []string{"$D/" + name}, flags{"force": "true"})); v != verdict(client.CodeConflict) {
				t.Errorf("%+v", v)
			}
			holds(t, filepath.Join(dir, name), "other\n")
		})
	}
}

func TestNewDatabase(t *testing.T) {
	fakeTool(t, "", flags{"AFTER": "[" + two + "]"})
	home, resolveErr := filepath.EvalSymlinks(t.TempDir())
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	t.Setenv("XDG_DATA_HOME", home)
	if err := os.Mkdir(filepath.Join(home, "buku"), 0o700); err != nil {
		t.Fatal(err)
	}
	call := request(t, home, "add", []string{"https://example.com/b"}, flags{"title": "B", "dry-run": "true"})
	delete(call.Flags, "database")
	path := filepath.Join(home, "buku", "bookmarks.db")
	for _, dry := range []bool{true, false} {
		v, data := run(t, call)
		if v.Exit != 0 || data["created"] != true || data["database"] != path {
			t.Fatalf("%+v %v", v, data)
		}
		if _, err := os.Stat(path); (err != nil) != dry {
			t.Errorf("dry %v: %v", dry, err)
		}
		delete(call.Flags, "dry-run")
	}
}

func TestSearches(t *testing.T) {
	under := strings.Replace(two, `"tags":""`, `"tags":"a_b"`, 1)
	for name, tc := range map[string]struct {
		path  string
		args  []string
		opts  flags
		calls string
		total int
	}{
		"any":          {"search", []string{"a", "b"}, nil, "--sany a b -j", 2},
		"all":          {"search", []string{"a", "b"}, flags{"all": "true", "deep": "true"}, "--sall a b --deep -j", 2},
		"all of one":   {"search", []string{"blank"}, flags{"all": "true"}, "--sany=blank -j", 2},
		"dash":         {"search", []string{"-x"}, nil, "--sany=-x -j", 2},
		"expression":   {"search", []string{"^a"}, flags{"regex": "true"}, "--sreg=^a -j", 2},
		"tag":          {"tagged", []string{"A_B"}, nil, "--stag=a_b -j", 1},
		"every tag":    {"tagged", []string{"old", "a_b"}, flags{"all": "true"}, "--stag=a_b + old -j", 0},
		"either tag":   {"tagged", []string{"old", "a_b"}, nil, "--stag=a_b,old -j", 2},
		"wildcard tag": {"tagged", []string{"o_d"}, nil, "--stag=o_d -j", 0},
	} {
		t.Run(name, func(t *testing.T) {
			log := filepath.Join(t.TempDir(), "log")
			fakeTool(t, "", flags{"MATCHES": "[" + one + "," + under + "]", "LOG": log})
			dir := folder(t)
			v, data := run(t, request(t, dir, tc.path, tc.args, tc.opts))
			if v.Exit != 0 || data["total"] != tc.total {
				t.Errorf("%+v %v", v, data)
			}
			holds(t, log, tc.calls+"\n")
		})
	}
}

func TestHumanText(t *testing.T) {
	fakeTool(t, "", nil)
	dir := folder(t)
	put(t, dir, "b.db", schema+`[{"index":1,"uri":"https://example.com/a","title":"A\u001b[31m","tags":"x,y","description":"n\nm"}]`)
	var stdout bytes.Buffer
	call := request(t, dir, "list", nil, nil)
	call.JSON, call.Stdout = false, &stdout
	if v, _ := run(t, call); v.Exit != 0 {
		t.Fatalf("%+v", v)
	}
	if want := "1. A [31m\n   > https://example.com/a\n   # x, y\n   + n\n   + m\nBookmarks shown: 1 of 1.\n"; stdout.String() != want {
		t.Errorf("got %q", stdout.String())
	}
}

func TestExport(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	fakeTool(t, "", flags{"CONTENTS": "[" + one + "]"})
	dir := folder(t)
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(markOne, `\n`, "\n")
	for output, file := range map[string]string{"-out.md": "-out.md", "link/../a.md": "real/a.md"} {
		out := Provider.Handlers["buku export"](t.Context(), request(t, dir, "export", []string{output}, nil))
		if v := registry(t).Decide(out); v.Exit != 0 {
			t.Fatalf("%s: %+v", output, v)
		}
		if len(out.Warnings) != 1 || out.Warnings[0].Code != client.CodeExportChanged {
			t.Errorf("no warning about the lost note: %+v", out.Warnings)
		}
		holds(t, file, text)
		if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s ignores the umask: %v", file, err)
		}
	}
	refuses(t, request(t, dir, "export", []string{"none/../b.md"}, nil), usage, dir)
	if v, _ := run(t, request(t, dir, "export", []string{"$D/kept.md"}, flags{"force": "true"})); v.Exit != 0 {
		t.Errorf("%+v", v)
	}
	holds(t, filepath.Join(dir, "kept.md"), text)
}

// TestLinkedDatabase keeps the link, and changes the file behind it.
func TestLinkedDatabase(t *testing.T) {
	fakeTool(t, "", nil)
	dir := folder(t)
	link := filepath.Join(dir, "link.db")
	if err := os.Symlink("b.db", link); err != nil {
		t.Fatal(err)
	}
	if v, _ := run(t, request(t, dir, "remove", []string{"1"}, flags{"database": link, "force": "true"})); v.Exit != 0 {
		t.Fatalf("%+v", v)
	}
	holds(t, filepath.Join(dir, "b.db"), schema+"[]\n")
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is gone: %v", err)
	}
}

func TestCancels(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "started")
	fakeTool(t, `[ "$1" = -p ] || { : > "$MARKER"; exec /bin/sleep 10; }`, nil)
	t.Setenv("MARKER", marker)
	dir := folder(t)
	call := request(t, dir, "add", []string{"https://example.com/b"}, nil)
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		_ = os.Remove(marker)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}},
			func(ctx context.Context) contract.Outcome { return Provider.Handlers["buku add"](ctx, call) })
	}
}
