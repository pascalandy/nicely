package unrar

import (
	"os"
	"testing"
)

func TestHardLinkedDestinations(t *testing.T) {
	out := t.TempDir()
	if err := os.Mkdir(out+"/docs", 0o700); err != nil {
		t.Fatal(err)
	}
	archive := put(t, t.TempDir()+"/a.rar", whole)
	tool(t, "")
	first, second := out+"/a.txt", out+"/docs/c.txt"
	if err := os.WriteFile(first, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(first, second); err != nil {
		t.Fatal(err)
	}
	done(t, call(t, "extract", flags{"force": "true"}, archive, out))
	for _, name := range []string{first, second} {
		if data, err := os.ReadFile(name); err != nil || len(data) == 0 || string(data) == "old" {
			t.Fatalf("did not replace %s: %v", name, err)
		}
	}
}
