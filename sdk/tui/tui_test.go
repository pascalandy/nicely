package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestHelpPreservesHeadingCase(t *testing.T) {
	got := ansi.Strip(Help(HelpPage{
		Summary:    "Summary",
		UsageTitle: "Kullanım",
		Usage:      "ncly test",
		Sections: []Section{{
			Title:   "İçerik",
			Entries: []Entry{{Name: "run", Summary: "Run it"}},
			Colon:   true,
		}},
		ExamplesTitle: "Örnekler",
		Examples:      []string{"ncly test"},
	}))
	for _, want := range []string{"\nKullanım\n", "\nİçerik\n", "\nÖrnekler\n"} {
		if !strings.Contains(got, want) {
			t.Fatalf("Help altered heading case; missing %q in:\n%s", want, got)
		}
	}
}

func TestHelpAndNamesAlignDoubleWidth(t *testing.T) {
	entries := []Entry{
		{Name: "日本語", Summary: "S1"},
		{Name: "ab", Summary: "S2"},
	}
	assertAligned := func(name, rendered string) {
		t.Helper()
		lines := strings.Split(strings.TrimRight(ansi.Strip(rendered), "\n"), "\n")
		wantCol := -1
		for i, marker := range []string{"S1", "S2"} {
			before, _, found := strings.Cut(lines[i], marker)
			if !found {
				t.Fatalf("%s: line %q missing %s", name, lines[i], marker)
			}
			col := ansi.StringWidth(before)
			if wantCol < 0 {
				wantCol = col
			} else if col != wantCol {
				t.Fatalf("%s: row %d summary at column %d, want %d\n%s", name, i, col, wantCol, rendered)
			}
		}
	}

	assertAligned("Names", Names(entries))
	help := ansi.Strip(Help(HelpPage{
		Summary: "S",
		Sections: []Section{{
			Title:   "COMMANDS",
			Entries: entries,
			Colon:   true,
		}},
	}))
	_, after, found := strings.Cut(help, "COMMANDS\n")
	if !found {
		t.Fatalf("missing COMMANDS section in:\n%s", help)
	}
	assertAligned("Help", after)
}

func TestChecksAlignsDoubleWidth(t *testing.T) {
	rendered := ansi.Strip(Checks([]Check{
		{Status: "pass", Label: "通過", ID: "core.config", Message: "M1"},
		{Status: "fail", Label: "ok", ID: "auth.key", Message: "M2", Code: "AUTH_MISSING", Hint: "H2"},
	}, "ヒント:"))
	lines := strings.Split(strings.TrimRight(rendered, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3:\n%s", len(lines), rendered)
	}
	colOf := func(line, sub string) int {
		t.Helper()
		before, _, found := strings.Cut(line, sub)
		if !found {
			t.Fatalf("line %q missing %q", line, sub)
		}
		return ansi.StringWidth(before)
	}
	if c1, c2, c3 := colOf(lines[0], "core.config"), colOf(lines[1], "auth.key"), colOf(lines[2], "AUTH_MISSING"); c1 != c2 || c2 != c3 {
		t.Fatalf("ID/code columns differ: %d, %d, %d\n%s", c1, c2, c3, rendered)
	}
	if m1, m2, h2 := colOf(lines[0], "M1"), colOf(lines[1], "M2"), colOf(lines[2], "ヒント:"); m1 != m2 || m2 != h2 {
		t.Fatalf("message/hint columns differ: %d, %d, %d\n%s", m1, m2, h2, rendered)
	}
}
