package kepubify

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

// TestFolderAfterLink checks the write permission of the folder that a symlink and ".." really name.
func TestFolderAfterLink(t *testing.T) {
	tool(t, "")
	input := book(t, filepath.Join(t.TempDir(), "a.epub"))
	for name, tc := range map[string]struct {
		here, there os.FileMode
		code        contract.Code
		exit        contract.ExitCode
	}{
		"closed target": {0o700, 0o500, contract.UsageInvalid, contract.ExitUsage},
		"open target":   {0o500, 0o700, "", 0},
	} {
		t.Run(name, func(t *testing.T) {
			here, there := t.TempDir(), t.TempDir()
			if err := os.Mkdir(filepath.Join(there, "sub"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(there, "sub"), filepath.Join(here, "link")); err != nil {
				t.Fatal(err)
			}
			for path, mode := range map[string]os.FileMode{here: tc.here, there: tc.there} {
				if err := os.Chmod(path, mode); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(path, 0o700) }) //nolint:gosec // A test folder must open again before its removal.
			}
			t.Chdir(here)
			for _, dry := range []string{"true", "false"} {
				if v, _ := run(t, newCall(t, flags{"dry-run": dry}, nil, input, "link/../x.kepub.epub")); v.Lead != tc.code || v.Exit != tc.exit {
					t.Errorf("dry run %s: %+v", dry, v)
				}
			}
		})
	}
}
