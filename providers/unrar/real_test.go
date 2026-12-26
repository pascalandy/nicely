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
