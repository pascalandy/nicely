package main

import (
	"strings"
	"testing"
)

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

func TestHiddenLinks(t *testing.T) {
	for _, input := range []string{"<!-- [demo](missing) -->", "    [demo](missing)", "prefix <!-- [demo](missing) -->"} {
		if got := links(input); len(got) > 0 {
			t.Errorf("%s: %v", input, got)
		}
	}
}

func TestFrontmatterFence(t *testing.T) {
	doc := "---\nexample: |\n  ~~~\n---\n" + strings.Repeat("word ", 26) + "end.\n"
	got := extractSentences("page.md", []byte(doc))
	if len(got) != 1 || got[0].line != 5 || got[0].words != 27 {
		t.Fatal(got)
	}
}

func TestIndentedEnvelope(t *testing.T) {
	const input = "Example\n\n    {\"errors\":[{\"code\":\"INDENTED_UNKNOWN_CODE\"}]}\n    \u2014 [link](missing)\n"
	got := checkProse("page.md", input, nil)
	if len(got) != 1 || !strings.Contains(got[0], "page.md:3:") || !strings.Contains(got[0], "INDENTED_UNKNOWN_CODE") {
		t.Fatal(got)
	}
	if got := links(input); len(got) != 0 {
		t.Fatal(got)
	}
	if got := checkProse("page.md", input, map[string]bool{"INDENTED_UNKNOWN_CODE": true}); len(got) != 0 {
		t.Fatal(got)
	}
}
