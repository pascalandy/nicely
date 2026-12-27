package oxipng

import (
	"os"
	"testing"
)

func TestHardLinkedDestinations(t *testing.T) {
	tool(t, "work")
	folder(t)
	first, second := "empty/a-min.png", "empty/c-min.PNG"
	if err := os.WriteFile(first, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(first, second); err != nil {
		t.Fatal(err)
	}
	v, _, _ := run(t, newCall(t, "export", flags{"force": "true", "recursive": "true", "output-dir": "empty", "suffix": "-min"}, "a.png", "sub/"))
	if v.Exit != 0 {
		t.Fatal(v)
	}
	if shade(t, first) != 100 || shade(t, second) != 70 {
		t.Fatal("wrong output images")
	}
}
