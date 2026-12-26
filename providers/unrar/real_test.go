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
