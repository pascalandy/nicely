package specdoc

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestExamples(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spec.md")
	const doc = "## Items\n~~~~\n## Hidden\n| A |\n| example |\n~~~\n~~~~\n| A |\n|---|\n| real |\n"
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	if rows, err := Tables(path, "Items"); err != nil || !reflect.DeepEqual(rows, [][][]string{{{"real"}}}) {
		t.Fatal(rows, err)
	}
	if lines, err := Block(path, "Items"); err != nil || !reflect.DeepEqual(lines, []string{"## Hidden", "| A |", "| example |", "~~~"}) {
		t.Fatal(lines, err)
	}
}
