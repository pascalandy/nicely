package markdown

import (
	"slices"
	"testing"
)

func TestLines(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		kinds      []Marker
		headings   []string
	}{
		{"short close", "\x60\x60\x60\x60md\n\x60\x60\x60\n## Hidden\n\x60\x60\x60\x60\n## Real", []Marker{Open, Body, Body, Close, Unfenced}, []string{"Real"}},
		{"wrong mark and suffix", "  ~~~sh\r\n```\r\n~~~sh\n  ~~~~ \t\r\n# A", []Marker{Open, Body, Body, Close, Unfenced}, []string{"A"}},
		{"literal", "    ~~~\n\n## Visible\n    ```\n# Next", []Marker{Unfenced, Unfenced, Unfenced, Unfenced, Unfenced}, []string{"Visible", "Next"}},
		{"at EOF", "   ```json\n###### Hidden\n    ```", []Marker{Open, Body, Body}, nil},
		{"examples", "> ## Quoted\n####### Too deep\n#word\n###\tItem\r\n###### Last", []Marker{Unfenced, Unfenced, Unfenced, Unfenced, Unfenced}, []string{"Item", "Last"}},
		{"inline", "```a```\n## Real", []Marker{Unfenced, Unfenced}, []string{"Real"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var kinds []Marker
			var titles []string
			var raw string
			for l := range Lines(Parse(tc.text), Code) {
				if l.Text == "" {
					continue
				}
				raw += l.Text
				kinds = append(kinds, l.Fence)
				if l.Number != len(kinds) {
					t.Fatal(l)
				}
				if l.Level != 0 {
					titles = append(titles, l.Title)
				}
			}
			if raw == "" || !slices.Equal(kinds, tc.kinds) || !slices.Equal(titles, tc.headings) {
				t.Fatal(raw, kinds, titles)
			}
		})
	}
}

func TestFields(t *testing.T) {
	lines := slices.Collect(Lines(Parse("  ## Intake\n~~~sh\r\n"), Code))
	if l := lines[0]; !l.Section(2) || l.Section(1) || l.Title != "Intake" {
		t.Fatal(l)
	}
	if l := lines[1]; l.Info != "sh" {
		t.Fatal(l)
	}
	if got := Cells("| one || three |"); !slices.Equal(got, []string{"one", "", "three"}) {
		t.Fatal(got)
	}
	if got := Codes("plain `one`, `two`"); !slices.Equal(got, []string{"one", "two"}) {
		t.Fatal(got)
	}
}

func TestInlineCode(t *testing.T) {
	const text = "``one `two` three`` and `four` plus ```unclosed"
	if got := WithoutCode(text); got != " and  plus ```unclosed" {
		t.Fatal(got)
	}
	if got := Codes(text); !slices.Equal(got, []string{"one `two` three", "four"}) {
		t.Fatal(got)
	}
}

func TestTableSource(t *testing.T) {
	for row, want := range map[string][]string{
		"| a \\| b | c |": {"a \\| b", "c"},
		"| left ||":       {"left", ""},
		"| | x |":         {"", "x"},
		"| a | b \\|":     {"a", "b \\|"},
		"| `a\\|b` | c |": {"`a\\|b`", "c"},
	} {
		if got := Cells(row); !slices.Equal(got, want) {
			t.Errorf("%s: %q want %q", row, got, want)
		}
	}
}

func TestDocumentKinds(t *testing.T) {
	const src = "---\nkey: value\n---\n# Title\n\n| Name |\n|---|\n| value |\n\n<!-- hidden -->\n\n    code\n\nVisible"
	doc := Parse(src)
	for _, l := range slices.Collect(Lines(doc)) {
		if !l.Visible() && l.Text != "" {
			t.Fatal(l)
		}
	}
	lines := slices.Collect(Lines(doc, HTML, Code, Frontmatter))
	for i, k := range map[int]Kind{1: Frontmatter, 2: Frontmatter, 3: Frontmatter, 4: Heading, 6: TableRow, 7: TableRow, 8: TableRow, 10: HTML, 12: Code, 14: Prose} {
		if l := lines[i-1]; l.Number != i || l.Kind != k || l.Text == "" {
			t.Errorf("line %d: %+v want kind %d", i, l, k)
		}
	}
}
