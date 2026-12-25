package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

var manifestText []byte

// manifest reads the file once, because a test can change the current folder.
func manifest(t *testing.T) []byte {
	t.Helper()
	if manifestText == nil {
		data, err := os.ReadFile("../manifest.toml")
		if err != nil {
			t.Fatal(err)
		}
		manifestText = data
	}
	return manifestText
}

func fake(t *testing.T, body string) Client {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo qsv 30.0.0; exit 0; fi\nfor a in \"$@\"; do case \"$a\" in --output=*) OUT=${a#--output=};; esac; done\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "qsv"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return Client{Manifest: manifest(t)}
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestArgumentsAndEnvironment checks that no word of the caller reads as a flag, and that no variable of the caller reaches qsv.
func TestArgumentsAndEnvironment(t *testing.T) {
	c := fake(t, `{ for a in "$@"; do echo "$a"; done; echo "$QSV_NO_HEADERS|$QSV_DOTENV_PATH|$HTTPS_PROXY|$HOME"; } > "$OUT"`)
	t.Setenv("QSV_NO_HEADERS", "1")
	t.Chdir(t.TempDir())
	put(t, "-in.csv", "a\n1\n")
	put(t, "-re.txt", "x\n")
	_, err := c.Run(t.Context(), provider.Call{Path: "qsv searchset"}, Request{
		Op: "searchset", Args: map[string]string{"patterns": "-re.txt", "in": "-in.csv", "out": "-out.csv"}, Flags: map[string]string{"select": "--x", "ignore-case": "true"},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("./-out.csv")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{"searchset", "--not-one", "--ignore-case", "--select=--x", "", "--", "./-re.txt", "", ""}
	if len(got) != len(want) {
		t.Fatalf("got %q", got)
	}
	for i, word := range want {
		if word != "" && got[i] != word {
			t.Errorf("word %d: got %q, want %q", i, got[i], word)
		}
	}
	last := strings.Split(got[8], "|")
	if last[0] != "" || last[1] != "<NONE>" || last[2] != deadProxy || !strings.Contains(last[3], "ncly-qsv-") {
		t.Errorf("environment %q", last)
	}
	if !strings.Contains(got[7], "ncly-qsv-") || !strings.HasSuffix(got[7], "/-in.csv") {
		t.Errorf("input %q is no private copy", got[7])
	}
}

func TestLinkedPathsKeepTheirMeaning(t *testing.T) {
	c := fake(t, `printf 'a\n1\n' > "$OUT"`)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "real/deep"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "real/in"), "a\n1\n")
	t.Chdir(dir)
	if _, err := c.Run(t.Context(), provider.Call{Path: "qsv sort"}, Request{Op: "sort", Args: map[string]string{"in": "link/../in", "out": "link/../out"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("real/out"); err != nil {
		t.Fatal(err)
	}
}

func TestNewFileFollowsUmaskAndLosesTheRace(t *testing.T) {
	old := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(old) })
	c := fake(t, `printf 'a\n1\n' > "$OUT"`)
	t.Chdir(t.TempDir())
	put(t, "in", "a\n1\n")
	req := func(out string) Request { return Request{Op: "sort", Args: map[string]string{"in": "in", "out": out}} }
	if _, err := c.Run(t.Context(), provider.Call{Path: "qsv sort"}, req("out")); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat("out"); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v", info.Mode(), err)
	}
	c = fake(t, `printf 'a\n1\n' > "$OUT"; echo first > raced`)
	_, err := c.Run(t.Context(), provider.Call{Path: "qsv sort"}, req("raced"))
	var occupied *OverwriteRequiredError
	if !errors.As(err, &occupied) {
		t.Fatalf("got %v", err)
	}
	if text, _ := os.ReadFile("raced"); string(text) != "first\n" {
		t.Fatalf("raced file holds %q", text)
	}
}

// TestDamagedFormats cuts each format or gives it a wrong size.
func TestDamagedFormats(t *testing.T) {
	dir := t.TempDir()
	page := "SQLite format 3\x00\x10\x00" + strings.Repeat("\x00", 10) + "\x00\x00\x00\x01"
	for name, tc := range map[string]struct {
		text string
		read func(string) (facts, error)
	}{
		"index":      {strings.Repeat("\x00", 15), indexFile},
		"index size": {strings.Repeat("\x00", 16), indexFile},
		"sqlite":     {page + strings.Repeat("\x00", 200), sqliteFile},
		"json lines": {"{\"a\":1}\n{\"a\":", jsonLines},
		"json":       {"[1", jsonFile},
		"chart":      {`<!doctype html>{"data":[{}]</html>`, chartFile},
	} {
		path := filepath.Join(dir, "file")
		put(t, path, tc.text)
		var runtime *RuntimeError
		if _, err := tc.read(path); !errors.As(err, &runtime) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// TestScriptsNameTheFileOfTheCaller checks that no private path stays in a load script.
func TestScriptsNameTheFileOfTheCaller(t *testing.T) {
	c := fake(t, `for a in "$@"; do last=$a; case "$a" in */out/*) OUT=$a;; esac; done; echo "copy from '$last' or '../..$last'" > "$OUT"`)
	t.Chdir(t.TempDir())
	put(t, "it's.csv", "a\n1\n")
	if _, err := c.Run(t.Context(), provider.Call{Path: "qsv to postgresdump"}, Request{Op: "to postgresdump", Args: map[string]string{"out": "out.sql"}, Inputs: []string{"it's.csv"}}); err != nil {
		t.Fatal(err)
	}
	if text, err := os.ReadFile("out.sql"); err != nil || string(text) != "copy from 'it''s.csv' or 'it''s.csv'\n" {
		t.Fatalf("got %q, %v", text, err)
	}
}
