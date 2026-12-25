package client

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHolds(t *testing.T) {
	entry := Entry{Title: "A", Body: "# Head\nPart\n===\nlast @x\n@x", Date: "2026-01-02", Time: "09:00", Tags: []string{"@x"}}
	xml := "<?xml version=\"1.0\" ?>\n<journal><entries><entry date=\"2026-01-02T09:00:00\" starred=\"\"><tag name=\"@x\"/>\nA # Head\nPart\n===\nlast @x\n@x\n</entry></entries></journal>\n"
	for _, tc := range []struct {
		name, format, content string
		want                  bool
	}{
		{"text", "text", "[2026-01-02 09:00] A\n# Head\nPart\n===\nlast @x\n@x\n", true},
		{"one text", "one-text", "[2026-01-02 09:00] A\n# Head\nPart\n===\nlast @x\n@x\n", true},
		{"text without the last line", "text", "[2026-01-02 09:00] A\n# Head\nPart\n===\nlast @x\n", false},
		{"markdown", "markdown", "### 2026-01-02 09:00 A\n\n#### Head\n#### Part\nlast @x\n@x\n", true},
		{"markdown without a heading", "markdown", "### 2026-01-02 09:00 A\n\n#### Head\nlast @x\n@x\n", false},
		{"yaml", "one-yaml", "---\ntitle: A\ntags: x\nbody: |\n\t## Head\n\t## Part\n\tlast @x\n...", true},
		{"yaml without the line before the tags", "one-yaml", "---\ntitle: A\ntags: x\nbody: |\n\t## Head\n\t## Part\n...", false},
		{"xml", "xml", xml, true},
		{"xml with a tag first in the title", "xml", strings.Replace(xml, "\nA #", "\n#A #", 1), true},
		{"xml cut", "xml", xml[:len(xml)-12], false},
		{"xml with a tail", "xml", xml + "<more/>", false},
		{"json cut", "one-json", `{"title":"A"`, false},
	} {
		entry := entry
		if strings.Contains(tc.name, "first in the title") {
			entry.Title = "#A"
		}
		if got := holds(tc.format, []byte(tc.content), []Entry{entry}); got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
	}
}

func TestReadConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", "/home/me")
	t.Setenv("NOTES", "/notes")
	path := filepath.Join(dir, "jrnl.yaml")
	for _, tc := range []struct {
		name, text, path string
		encrypted        bool
	}{
		{"home", "journals: {default: ~/a.txt}", "/home/me/a.txt", false},
		{"variables", "journals: {default: '$NOTES/${NOTES}/$NONE_SUCH'}", "/notes//notes/$NONE_SUCH", false},
		{"shared encryption", "encrypt: true\njournals: {default: a.txt}", "a.txt", true},
		{"own encryption", "encrypt: true\njournals: {default: {journal: a.txt, encrypt: false}}", "a.txt", false},
		{"named encryption", "encrypt: jrnlv1\njournals: {default: a.txt}", "a.txt", true},
		{"no path", "journals: {default: {encrypt: false}}", "", false},
		{"wrong type", "default_hour: nine\njournals: {default: a.txt}", "", false},
		{"no yaml", "journals: [", "", false},
	} {
		if err := os.WriteFile(path, []byte(tc.text), 0o600); err != nil {
			t.Fatal(err)
		}
		found, err := readConfig(path)
		if tc.path == "" {
			if err == nil {
				t.Errorf("%s: no refusal", tc.name)
			}
			continue
		}
		if err != nil || len(found) != 1 || found[0].Path != tc.path || found[0].Encrypted != tc.encrypted {
			t.Errorf("%s: got %+v, %v", tc.name, found, err)
		}
	}
}

func TestMidnight(t *testing.T) {
	for date, want := range map[string]bool{
		"2026-01-07 00:00": true, "2026-01-07 0:00": true, "2026-01-07 12am": true, "2026-01-07T00:00": true, "2026-01-07T00:00:00": true, "00:00": true, "2026-01-07 12:00 AM": true, "2026-01-07 12:00:00 a.m.": true,
		"2026-01-07 10:00": false, "2026-01-07T20:00:00": false, "2026-01-07 20:00:00": false, "2026-01-07 12pm": false, "2026-01-07 12:30am": false, "2026-12-12": false, "": false,
	} {
		if got := midnight.MatchString(date); got != want {
			t.Errorf("%q: %v", date, got)
		}
	}
}
