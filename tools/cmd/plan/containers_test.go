package main

import "testing"

func TestContainerLinks(t *testing.T) {
	for _, text := range []string{
		"1. First\n\n    ~~~md\n    [example](hidden)\n   ~~~\n\n[real](missing)\n",
		"> ~~~md\n> [example](hidden)\n> ~~~\n\n[real](missing)\n",
		"- ~~~md\n  [example](hidden)\n  ~~~\n\n[real](missing)\n",
	} {
		if got := links(text); len(got) != 1 || got[0].target != "missing" {
			t.Errorf("%q: %v", text, got)
		}
	}
}
