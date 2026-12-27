package specdoc

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/internal/markdowntest"
)

func TestReaderVisibility(t *testing.T) {
	path := filepath.Join(t.TempDir(), "page.md")
	save := func(s string) {
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	markdowntest.Cases{
		"Tables": {Item: "## Data\n\n| Item |\n|---|\n| row |", Sees: func(s string) bool {
			save(s)
			rows, err := Tables(path, "Data")
			return err == nil && len(rows) > 0 && len(rows[0]) > 0
		}},
		"Block": {Item: "## Data\n\n~~~sh\nexample\n~~~", Sees: func(s string) bool { save(s); lines, err := Block(path, "Data"); return err == nil && len(lines) > 0 }},
	}.Check(t)
}
