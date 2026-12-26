package unrar

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/unrar/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// useReal runs a test against the installed unrar, on the fixtures of the live plan.
func useReal(t *testing.T) map[string][]byte {
	t.Helper()
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		t.Skip("set NCLY_DISTILL_LIVE=1 to run the installed unrar")
	}
	if _, err := exec.LookPath("unrar"); err != nil {
		t.Fatal("unrar is not installed")
	}
	var plan struct{ Fixtures map[string][]byte }
	if err := json.Unmarshal([]byte(read(t, "live.json")), &plan); err != nil {
		t.Fatal(err)
	}
	return plan.Fixtures
}

// TestRealCuts cuts one archive at each length. unrar itself exits 0 between two blocks.
func TestRealCuts(t *testing.T) {
	notes := useReal(t)["notes.rar"]
	dir := t.TempDir()
	for i := range notes {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			name := filepath.Join(dir, t.Name()[len("TestRealCuts/"):]+".rar")
			fails(t, call(t, "test", nil, put(t, name, string(notes[:i]))), client.CodeInvalidArchive, contract.ExitUsage)
		})
	}
}

// TestRealSettings proves that the settings of the caller change nothing.
func TestRealSettings(t *testing.T) {
	notes := useReal(t)["notes.rar"]
	home := t.TempDir()
	put(t, filepath.Join(home, ".rarrc"), "switches=-inul -xdocs\n")
	t.Setenv("HOME", home)
	t.Setenv("RARINISWITCHES", "-inul -xdocs")
	if got := done(t, call(t, "list", nil, put(t, filepath.Join(home, "n.rar"), string(notes)))); got["entry_count"] != 4.0 {
		t.Errorf("%v", got)
	}
}

// TestRealNames covers the file names that the live plan cannot hold.
func TestRealNames(t *testing.T) {
	fixtures := useReal(t)
	for name, tc := range map[string]struct {
		set  flags
		want map[string]string
	}{
		"versions.rar": {flags{"versions": "true"}, map[string]string{"a.txt": "now..\n", "a.txt;1": "v1\n", "a.txt;2": "v2.\n"}},
		"dup.rar":      {nil, map[string]string{"a.txt": "one\n", "a(1).txt": "two2\n"}},
		"flat.rar":     {flags{"flat": "true"}, map[string]string{"a.txt": "one\n", "a(1).txt": "two2\n"}},
	} {
		dir := t.TempDir()
		done(t, call(t, "extract", tc.set, put(t, filepath.Join(dir, name), string(fixtures[name])), filepath.Join(dir, "o")))
		for file, want := range tc.want {
			if got := read(t, filepath.Join(dir, "o", file)); got != want {
				t.Errorf("%s: %s holds %q", name, file, got)
			}
		}
	}
}

// TestRealFilters covers filters that work together, a self-extracting file, and a run with nothing to write.
func TestRealFilters(t *testing.T) {
	fixtures := useReal(t)
	dir := t.TempDir()
	notes := put(t, filepath.Join(dir, "n.rar"), string(fixtures["notes.rar"]))
	program := put(t, filepath.Join(dir, "sfx"), "#!/bin/sh\nexit 0\n"+string(fixtures["notes.rar"]))
	for i, tc := range []struct {
		archive string
		set     flags
		lists   map[string][]string
		want    []string
	}{
		{program, nil, nil, []string{"a.txt", "big.log", "docs/c.txt"}},
		{notes, nil, map[string][]string{"entry": {"a.txt", "*.log"}}, []string{"a.txt", "big.log"}},
		{notes, nil, map[string][]string{"exclude": {"?.txt", "docs"}}, []string{"big.log"}},
		{notes, flags{"uppercase": "true"}, map[string][]string{"exclude": {"*.LOG"}}, []string{"A.TXT", "DOCS/C.TXT"}},
		{notes, flags{"uppercase": "true", "strip": "DOCS"}, map[string][]string{"entry": {"DOCS/C.TXT"}}, []string{"C.TXT"}},
	} {
		out := filepath.Join(dir, "o", string(rune('a'+i)))
		if err := os.MkdirAll(filepath.Dir(out), 0o700); err != nil {
			t.Fatal(err)
		}
		c := call(t, "extract", tc.set, tc.archive, out)
		c.Lists = tc.lists
		if got := done(t, c); got["files"] != float64(len(tc.want)) {
			t.Errorf("%d: %v", i, got)
		}
		for _, name := range tc.want {
			read(t, filepath.Join(out, name))
		}
	}
	damaged := put(t, filepath.Join(dir, "d.rar"), string(fixtures["badcrc.rar"]))
	fails(t, call(t, "extract", flags{"dry-run": "true"}, damaged, filepath.Join(dir, "p")), client.CodeInvalidArchive, contract.ExitUsage)
	put(t, filepath.Join(dir, "new/docs/c.txt"), "newer")
	for _, existing := range []string{"freshen", "skip", "skip"} {
		got := done(t, call(t, "extract", flags{"existing": existing}, notes, filepath.Join(dir, "new")))
		if got["folders"] != 0.0 || read(t, filepath.Join(dir, "new/docs/c.txt")) != "newer" {
			t.Errorf("%s: %v", existing, got)
		}
	}
	// Only the folder is new enough, so unrar has no file to write.
	if got := done(t, call(t, "extract", flags{"larger-than": "100000"}, notes, filepath.Join(dir, "none"))); got["files"] != 0.0 {
		t.Errorf("%v", got)
	}
}
