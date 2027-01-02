package trashcli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/trashcli/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestAmbiguousDataHome(t *testing.T) {
	dir := fake(t, "exit 9")
	for _, name := range []string{"physical/sub", "physical/data/Trash/files", "data/Trash/files"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink("physical/sub", alias); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_DATA_HOME", alias+"/../data")
	for _, name := range []string{"note", "physical/data/Trash/files/note", "data/Trash/files/note"} {
		path := write(t, filepath.Join(dir, name), name)
		call := put(t, path, "force")
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: client.CodeProtectedPath, Exit: contract.ExitUsage}, dir)
	}
}
