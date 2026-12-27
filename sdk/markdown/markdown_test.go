package markdown

import (
	"slices"
	"testing"
)

func TestLines(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		kinds      []Kind
		headings   []string
	}{
		{"short close", "\x60\x60\x60\x60md\n\x60\x60\x60\n## Hidden\n\x60\x60\x60\x60\n## Real", []Kind{Open, Body, Body, Close, Prose}, []string{"Real"}},
		{"wrong mark and suffix", "  ~~~sh\r\n```\r\n~~~sh\n  ~~~~ \t\r\n# A", []Kind{Open, Body, Body, Close, Prose}, []string{"A"}},
		{"literal", "    ~~~\n\n## Visible\n    ```\n# Next", []Kind{Prose, Prose, Prose, Prose, Prose}, []string{"Visible", "Next"}},
		{"at EOF", "   ```json\n###### Hidden\n    ```", []Kind{Open, Body, Body}, nil},
		{"examples", "> ## Quoted\n####### Too deep\n#word\n###\tItem\r\n###### Last", []Kind{Prose, Prose, Prose, Prose, Prose}, []string{"Item", "Last"}},
		{"inline", "```a```\n## Real", []Kind{Prose, Prose}, []string{"Real"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var kinds []Kind
			var titles []string
			var raw string
			for l := range Lines(tc.text) {
				raw += l.Raw
				kinds = append(kinds, l.Kind)
				if l.Number != len(kinds) {
					t.Fatal(l)
				}
				if l.Level != 0 {
					titles = append(titles, l.Title)
				}
			}
			if raw != tc.text || !slices.Equal(kinds, tc.kinds) || !slices.Equal(titles, tc.headings) {
				t.Fatal(raw, kinds, titles)
			}
		})
	}
}

func TestFields(t *testing.T) {
	var r Reader
	if l := r.Next("  ## Intake"); !l.Section(2) || l.Section(1) || l.Title != "Intake" {
		t.Fatal(l)
	}
	if l := r.Next("~~~sh\r\n"); l.Info != "sh" {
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
