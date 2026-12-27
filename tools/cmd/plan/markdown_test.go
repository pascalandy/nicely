package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestExampleBoundaries(t *testing.T) {
	for _, marker := range []string{"```", "~~~"} {
		for _, newline := range []string{"\n", "\r\n"} {
			root := t.TempDir()
			block := marker + marker[:1]
			table := "## Error codes\n\n| Code | Exit |\n|---|---|\n| `DEMO_@VALUE@` | 1 |\n"
			body := block + "markdown\n" + marker + "\n# Hidden\n[hidden](gone.md)\n" +
				strings.ReplaceAll(table, "@VALUE@", "HIDDEN") + block + "\n\n" +
				"### Visible\n[visible](#visible)\n\n" + strings.ReplaceAll(table, "@VALUE@", "VISIBLE")
			text := strings.ReplaceAll(body, "\n", newline)
			file := filepath.Join(root, "providers", "demo", "spec.md")
			write(t, file, text)
			if got := anchors(file); !slices.Equal(got, []string{"visible", "error-codes"}) {
				t.Errorf("%q: headings %v", text, got)
			}
			if got := links(text); len(got) != 1 || got[0].target != "#visible" {
				t.Errorf("%q: links %v", text, got)
			}
			codes, err := knownCodes(root)
			if err != nil || codes["DEMO_HIDDEN"] || !codes["DEMO_VISIBLE"] {
				t.Errorf("%q: codes %v, %v", text, codes, err)
			}
		}
	}
}

func TestIndentedMarkerKeepsHeading(t *testing.T) {
	for _, marker := range []string{"```", "~~~"} {
		file := filepath.Join(t.TempDir(), "doc.md")
		write(t, file, "    "+marker+"\n\n## Outside\n")
		if got := anchors(file); !slices.Equal(got, []string{"outside"}) {
			t.Errorf("indented %s hid a heading: %v", marker, got)
		}
	}
}
