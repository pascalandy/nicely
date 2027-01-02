package main

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestCheckLayout(t *testing.T) {
	root := repository(t)
	page := func(rel string) {
		t.Helper()
		write(t, filepath.Join(root, filepath.FromSlash(rel)), "# Page\n")
	}
	page("docs/stray.md")
	if problems, err := checkLayout(root); err != nil || len(problems) != 0 {
		t.Fatalf("a repository without the index has no layout: %q, %v", problems, err)
	}
	page("docs/INDEX.md")
	page("docs/how-to/keys.md")
	page("docs/north-star/2-vision.md")
	page("docs/north-star/decisions/D068-verification-map.md")
	page("docs/explanation/rules/new.md")
	for _, rel := range redirectPages {
		page(rel)
	}
	want := []string{
		"docs/stray.md: move the page to the folder of its type, as docs/INDEX.md#place-a-page says",
		"docs/explanation/rules/new.md: move the page to the folder of its type, as docs/INDEX.md#place-a-page says",
	}
	if problems, err := checkLayout(root); err != nil || !slices.Equal(problems, want) {
		t.Fatalf("got %q, %v, want %q", problems, err, want)
	}
}
