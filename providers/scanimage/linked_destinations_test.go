package scanimage

import (
	"os"
	"testing"
)

func TestHardLinkedDestinations(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	first, second := dir+"/p-001.png", dir+"/p-002.png"
	if err := os.WriteFile(first, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(first, second); err != nil {
		t.Fatal(err)
	}
	v, _ := run(t, newCall(t, "batch", flags{"force": "true", "count": "2"}, nil, dir+"/p.png"))
	if v.Exit != 0 {
		t.Fatal(v)
	}
	for _, name := range []string{first, second} {
		if data, err := os.ReadFile(name); err != nil || len(data) == 0 || string(data) == "old" {
			t.Fatalf("did not replace %s: %v", name, err)
		}
	}
}
