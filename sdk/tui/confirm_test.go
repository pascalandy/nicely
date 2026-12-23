package tui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestConfirmAnswers(t *testing.T) {
	cases := []struct {
		name    string
		choices string
		yes     string
		input   string
		want    bool
	}{
		// English and empty Yes list.
		{name: "en y", choices: "[y/N]", yes: "y, yes", input: "y\n", want: true},
		{name: "en Y", choices: "[y/N]", yes: "y, yes", input: "Y\n", want: true},
		{name: "en yes", choices: "[y/N]", yes: "y, yes", input: "yes\n", want: true},
		{name: "en YES", choices: "[y/N]", yes: "y, yes", input: "YES\n", want: true},
		{name: "en padded", choices: "[y/N]", yes: "y, yes", input: "  Yes \t\n", want: true},
		{name: "en n", choices: "[y/N]", yes: "y, yes", input: "n\n", want: false},
		{name: "en empty line", choices: "[y/N]", yes: "y, yes", input: "\n", want: false},
		{name: "en eof", choices: "[y/N]", yes: "y, yes", input: "", want: false},
		{name: "en extra words", choices: "[y/N]", yes: "y, yes", input: "yes please\n", want: false},
		{name: "empty catalog accepts y", choices: "[y/N]", yes: "", input: "y\n", want: true},
		{name: "empty catalog accepts YES", choices: "[y/N]", yes: "", input: "YES\n", want: true},
		{name: "empty catalog refuses n", choices: "[y/N]", yes: "", input: "n\n", want: false},

		// French.
		{name: "fr o", choices: "[o/N]", yes: "o, oui", input: "o\n", want: true},
		{name: "fr O", choices: "[o/N]", yes: "o, oui", input: "O\n", want: true},
		{name: "fr oui", choices: "[o/N]", yes: "o, oui", input: "oui\n", want: true},
		{name: "fr OUI", choices: "[o/N]", yes: "o, oui", input: "OUI\n", want: true},
		{name: "fr fallback y", choices: "[o/N]", yes: "o, oui", input: "y\n", want: true},
		{name: "fr fallback yes", choices: "[o/N]", yes: "o, oui", input: "yes\n", want: true},
		{name: "fr refuses non", choices: "[o/N]", yes: "o, oui", input: "non\n", want: false},
		{name: "fr refuses dotless i", choices: "[o/N]", yes: "o, oui", input: "ou\u0131\n", want: false},

		// Turkish, including dotted İ and dotless ı.
		{name: "tr e", choices: "[e/H]", yes: "e, evet", input: "e\n", want: true},
		{name: "tr E", choices: "[e/H]", yes: "e, evet", input: "E\n", want: true},
		{name: "tr evet", choices: "[e/H]", yes: "e, evet", input: "evet\n", want: true},
		{name: "tr EVET", choices: "[e/H]", yes: "e, evet", input: "EVET\n", want: true},
		{name: "tr fallback y", choices: "[e/H]", yes: "e, evet", input: "y\n", want: true},
		{name: "tr refuses hayir", choices: "[e/H]", yes: "e, evet", input: "hay\u0131r\n", want: false},
		{name: "tr dotted I NFC", choices: "[i/H]", yes: "i, iyi", input: "\u0130Y\u0130\n", want: true},
		{name: "tr dotted I NFD", choices: "[i/H]", yes: "i, iyi", input: "I\u0307YI\u0307\n", want: true},
		{name: "tr dotted rejects dotless", choices: "[i/H]", yes: "i, iyi", input: "iy\u0131\n", want: false},
		{name: "tr dotless lower", choices: "[\u0131/H]", yes: "\u0131, t\u0131k", input: "t\u0131k\n", want: true},
		{name: "tr dotless upper I", choices: "[\u0131/H]", yes: "\u0131, t\u0131k", input: "TIK\n", want: true},
		{name: "tr dotless rejects dotted i", choices: "[\u0131/H]", yes: "\u0131, t\u0131k", input: "tik\n", want: false},
		{name: "tr dotless rejects dotted I", choices: "[\u0131/H]", yes: "\u0131, t\u0131k", input: "T\u0130K\n", want: false},
		{name: "tr mixed dotted and dotless", choices: "[i/H]", yes: "il\u0131k", input: "\u0130LIK\n", want: true},
		{name: "tr mixed rejects wrong case", choices: "[i/H]", yes: "il\u0131k", input: "ILIK\n", want: false},

		// Russian.
		{name: "ru lower d", choices: "[д/Н]", yes: "д, да", input: "д\n", want: true},
		{name: "ru upper D", choices: "[д/Н]", yes: "д, да", input: "Д\n", want: true},
		{name: "ru lower da", choices: "[д/Н]", yes: "д, да", input: "да\n", want: true},
		{name: "ru upper DA", choices: "[д/Н]", yes: "д, да", input: "ДА\n", want: true},
		{name: "ru fallback y", choices: "[д/Н]", yes: "д, да", input: "y\n", want: true},
		{name: "ru refuses net", choices: "[д/Н]", yes: "д, да", input: "нет\n", want: false},

		// Accented Spanish and Italian in NFC and NFD.
		{name: "es si NFC", choices: "[s/N]", yes: "s, s\u00ed", input: "s\u00ed\n", want: true},
		{name: "es si NFD", choices: "[s/N]", yes: "s, s\u00ed", input: "si\u0301\n", want: true},
		{name: "es SI NFC", choices: "[s/N]", yes: "s, s\u00ed", input: "S\u00cd\n", want: true},
		{name: "es SI NFD", choices: "[s/N]", yes: "s, s\u00ed", input: "SI\u0301\n", want: true},
		{name: "es catalog NFD input NFC", choices: "[s/N]", yes: "s, si\u0301", input: "S\u00cd\n", want: true},
		{name: "es refuses unaccented", choices: "[s/N]", yes: "s, s\u00ed", input: "si\n", want: false},
		{name: "it si NFC", choices: "[s/N]", yes: "s, s\u00ec", input: "s\u00ec\n", want: true},
		{name: "it si NFD", choices: "[s/N]", yes: "s, s\u00ec", input: "si\u0300\n", want: true},
		{name: "it SI NFC", choices: "[s/N]", yes: "s, s\u00ec", input: "S\u00cc\n", want: true},
		{name: "it SI NFD", choices: "[s/N]", yes: "s, s\u00ec", input: "SI\u0300\n", want: true},
		{name: "it fallback yes", choices: "[s/N]", yes: "s, s\u00ec", input: "YES\n", want: true},

		// CJK.
		{name: "zh local", choices: "[是/N]", yes: "是", input: "是\n", want: true},
		{name: "zh fallback y", choices: "[是/N]", yes: "是", input: "y\n", want: true},
		{name: "zh refuses no", choices: "[是/N]", yes: "是", input: "否\n", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			got, err := Confirm(t.Context(), strings.NewReader(tc.input), &out, true, Confirmation{
				Question: "Proceed?",
				Choices:  tc.choices,
				Yes:      tc.yes,
			})
			if err != nil {
				t.Fatalf("Confirm returned error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("Confirm(%q) = %v, want %v", tc.input, got, tc.want)
			}
			if !strings.Contains(out.String(), tc.choices) {
				t.Fatalf("prompt %q does not show choices %q", out.String(), tc.choices)
			}
		})
	}
}

func TestConfirmPromptAlignsDoubleWidthFacts(t *testing.T) {
	got := ansi.Strip(prompt(Confirmation{
		Question: "Replace?",
		Facts: []Fact{
			{Label: "出力", Value: "/a"},
			{Label: "新しいパス", Value: "/b"},
			{Label: "Path", Value: "/c"},
		},
		Choices: "[y/N]",
		Yes:     "y, yes",
	}))
	lines := strings.Split(got, "\n")
	if len(lines) < 4 {
		t.Fatalf("unexpected prompt lines: %q", got)
	}
	wantCol := -1
	for i, marker := range []string{"/a", "/b", "/c"} {
		before, _, found := strings.Cut(lines[i+1], marker)
		if !found {
			t.Fatalf("line %q missing %s", lines[i+1], marker)
		}
		col := ansi.StringWidth(before)
		if wantCol < 0 {
			wantCol = col
		} else if col != wantCol {
			t.Fatalf("fact %d value starts at display column %d, want %d\n%s", i, col, wantCol, got)
		}
	}
}
