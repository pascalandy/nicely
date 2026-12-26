package gifsicle

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

// TestNewOutputDuringTheWork creates the second output of explode while gifsicle runs. Nothing is written then.
func TestNewOutputDuringTheWork(t *testing.T) {
	for force, want := range map[string]contract.Code{"true": "GIFSICLE_OUTPUT_CONFLICT", "false": contract.ConfirmationRequired} {
		dir := t.TempDir()
		in, target := put(t, filepath.Join(dir, "in.gif"), animation(t, 5, 1, 1)), filepath.Join(dir, "o-001.gif")
		made := "for last; do :; done\nfor n in 000 001; do /bin/cat \"$MADE\" > \"$last.$n\"; done\n"
		tool(t, "echo late > '"+target+"'\n"+made, animation(t, 5, 1))
		if v, _ := run(t, call(t, "explode", map[string]string{"force": force}, in, filepath.Join(dir, "o.gif"))); v.Lead != want {
			t.Errorf("force %s: got %+v", force, v)
		}
		if got, _ := os.ReadFile(target); string(got) != "late\n" {
			t.Errorf("force %s: output holds %q", force, got)
		}
		if _, err := os.Stat(filepath.Join(dir, "o-000.gif")); err == nil {
			t.Errorf("force %s: wrote a file before it saw the other one", force)
		}
	}
}
