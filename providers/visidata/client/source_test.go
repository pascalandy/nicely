package client

import (
	"strings"
	"testing"
)

func TestSourceShape(t *testing.T) {
	rows := [][]string{{"a", "b"}, {"x", "1"}, {"y", ""}}
	for _, tc := range []struct{ format, input string }{
		{"fixed", "a b\nx 1\ny\n"},
		{"fixed", "a b\nx 1\ny 2 3\n"},
		{"lsv", "a: x\nb: 1\n\na: y\n"},
		{"lsv", "a: x\nb: 1\n\nnot_a_kv_line\n"},
		{"rec", "%rec: t\na: x\nb: 1\n\n%rec: u\na: y\nb: \n"},
		{"toml", "a='x'\nb=1\nc=3\n"},
		{"json", "[{\"a\":\"x\",\"b\":null}]"},
		{"json", "[{\"a\":\"x\",\"b\":{\"n\":1}}]"},
		{"jsonl", "{\"a\":\"x\",\"b\":[1]}\n"},
		{"jsonla", "[\"a\",\"b\"]\n[\"x\",null]\n"},
	} {
		t.Run(tc.format, func(t *testing.T) {
			loaded := rows
			if strings.HasPrefix(tc.format, "json") || tc.format == "toml" {
				loaded = rows[:2]
			}
			if matchesSource(tc.format, []byte(tc.input), loaded) {
				t.Fatal(tc.input)
			}
		})
	}
}

func TestSaveRefusals(t *testing.T) {
	for _, tc := range []struct{ format, key, val string }{
		{"unknown", "a", "x"},
		{"psv", "a", "x|y"},
		{"md", "a_href", "x"},
		{"jira", "a_href", "x"},
		{"md", "a", "x "},
		{"jira", "a", " x"},
		{"md", "a", "|"},
		{"jira", "a", "|"},
		{"usv", "a", "␟"},
		{"usv", "a", "␞"},
		{"fixed", "a", ""},
		{"fixed", "a", "a b"},
		{"fixed", "a", "\t"},
		{"fixed", "a", "é"},
		{"rec", "#a", "x"},
		{"rec", "%a", "x"},
		{"rec", "a:b", "x"},
		{"rec", "a", " x"},
		{"lsv", "#a", "x"},
		{"lsv", "%a", "x"},
		{"lsv", "a:b", "x"},
		{"lsv", "a", "x "},
		{"sqlite", "a\"", "x"},
		{"sqlite", "a[", "x"},
		{"sqlite", "a]", "x"},
		{"sqlite", "a\x60", "x"},
	} {
		t.Run(tc.format, func(t *testing.T) {
			r := Request{Format: tc.format, Rows: [][]string{{tc.key}, {tc.val}}}
			if r.canSave() {
				t.Fatal(tc)
			}
		})
	}
}

func TestPresentationCells(t *testing.T) {
	for _, format := range []string{"html", "md", "jira"} {
		for _, v := range []string{"", "007", "#", "%", ":", "é", "\"", "*x*", "x\\y", "<text>"} {
			r := Request{Format: format, Rows: [][]string{{"a", "b"}, {v, "2"}}}
			lines := strings.Split(strings.TrimSuffix(r.render(), "\n"), "\n")
			if !displayMatches(format, lines, r.Rows) {
				t.Fatalf("%s lost %q", format, v)
			}
			r.Rows[1][0] = "changed"
			if displayMatches(format, lines, r.Rows) {
				t.Fatal("accepted changed cell")
			}
		}
	}
}
