package client

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestCutFile(t *testing.T) {
	pages := func(count, kept int) string {
		head := append([]byte("SQLite format 3\x00"), make([]byte, 512*kept-16)...)
		binary.BigEndian.PutUint16(head[16:], 512)
		binary.BigEndian.PutUint32(head[28:], uint32(count))
		return string(head)
	}
	for name, tc := range map[string]struct {
		kind, text string
		want       bool
	}{
		"html":            {"html", "<DL><p>\n<DT><H3>a</H3><DL><p><DT><A HREF=\"b\">b</A></DL><p></DL><p>\n", false},
		"html, inner cut": {"html", "<DL><p>\n<DT><H3>a</H3><DL><p><DT><A HREF=\"b\">b</A></DL><p>", true},
		"html, cut":       {"html", "<dl><p><DT><A HREF=\"b\">b</A>", true},
		"html page, cut":  {"html", "<html><body><a href=\"b\">b</a>", true},
		"html, links":     {"html", "<a href=\"b\">b</a>", false},
		"html, cut links": {"html", "<a href=\"b\">b</a>\n<a href=\"https://e.exam", true},
		"md, no dash":     {"md", "[a](b)\n[d](e)", false},
		"md, no dash cut": {"md", "[a](b)\n[d](https://e.exam", true},
		"md, title":       {"md", "- [a](b)\n# end", false},
		"org, level 2":    {"org", "* a\n** [[b][a]] :c:\n** [[https://e.exam", true},
		"org, level 2 ok": {"org", "* a\n** [[b][a]] :c:", false},
		"org, folder":     {"org", "* [[b][a]]\n* folder", false},
		"xbel":            {"xbel", "<xbel><bookmark href=\"b\"/></xbel>\n", false},
		"xbel, cut":       {"xbel", "<xbel><bookmark href=\"b\"/>", true},
		"md":              {"md", "- [a](b) <!-- TAGS: c -->\n- [d](e)", false},
		"md, address":     {"md", "- <b>", false},
		"md, cut":         {"md", "- [a](b)\n- [d](https://e.exam", true},
		"md, cut tags":    {"md", "- [a](b)\n- [d](e) <!-- TAGS: f", true},
		"org":             {"org", "* [[b][a]] :c:\n* [[e]]", false},
		"org, cut":        {"org", "* [[b][a]]\n* [[https://e.exam", true},
		"org, cut tags":   {"org", "* [[b][a]] :c:\n* [[e][d]] :f:g", true},
		"db":              {"db", pages(3, 3), false},
		"db, cut":         {"db", pages(3, 2), true},
		"other db":        {"db", "text", false},
		"json":            {"json", "[", false},
	} {
		path := filepath.Join(t.TempDir(), "x")
		if err := os.WriteFile(path, []byte(tc.text), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := cutFile(tc.kind, path); got != tc.want || err != nil {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
}
