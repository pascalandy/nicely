package client

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	plain   = "Left café\nRight\n\n\fSecond page\n\n\f"
	page    = "<!DOCTYPE html PUBLIC \"-//W3C//DTD XHTML 1.0 Transitional//EN\" \"x\"><html xmlns=\"http://www.w3.org/1999/xhtml\">\n<head>\n<title>A&amp;B \x01\f</title>\n</head>\n<body>\n"
	wrapped = page + "<pre>\n<script>R&D</script>\n\f</pre>\n</body>\n</html>\n"
	boxes   = page + "<doc>\n<page width=\"4\"><flow><block><line><word xMin=\"1\">A&lt;\x02</word>\n<word>b</word></line></block></flow></page>\n</doc>\n</body>\n</html>\n"
	table   = tableHead + "1\t1\t0\t0\t0\t0\t0\t0\t4\t3\t-1\t###PAGE###\n3\t1\t0\t0\t0\t0\t0\t0\t4\t3\t-1\t###FLOW###\n4\t1\t0\t0\t0\t0\t0\t0\t4\t3\t-1\t###LINE###\n5\t1\t0\t0\t0\t0\t0\t0\t4\t3\t100\tcafé\n"
)

func TestInspect(t *testing.T) {
	for _, tc := range []struct {
		verb, data string
		want       Counts
	}{
		{"text", plain, Counts{Pages: 2, Lines: 3, Words: 5, Characters: 23}},
		{"raw", "\f", Counts{Pages: 1}},
		{"html", wrapped, Counts{Pages: 1, Lines: 1, Words: 1, Characters: 20}},
		{"words", boxes, Counts{Pages: 1, Blocks: 1, Lines: 1, Words: 2, Characters: 3}},
		{"table", table, Counts{Pages: 1, Blocks: 1, Lines: 1, Words: 1, Characters: 4}},
	} {
		data, got, err := inspect(tc.verb, []byte(tc.data))
		got.text = ""
		if err != nil || got != tc.want {
			t.Errorf("%s: %+v %v", tc.verb, got, err)
		}
		breaks := map[string]int{"text": 2, "raw": 1, "html": 1}[tc.verb]
		if strings.ContainsAny(string(data), "\x01\x02") || strings.Count(string(data), "\f") != breaks {
			t.Errorf("%s keeps a control character", tc.verb)
		}
	}
	data, _, err := inspect("html", []byte(wrapped))
	if err != nil || !strings.Contains(string(data), "&lt;script&gt;R&amp;D&lt;/script&gt;") || !strings.Contains(string(data), `<meta charset="utf-8"/>`) {
		t.Errorf("unsafe page: %s", data)
	}
}

// TestCutOutput cuts each output at every length. A cut table can end after any row, and a cut text after any page.
func TestCutOutput(t *testing.T) {
	for verb, data := range map[string]string{"text": plain, "html": wrapped, "blocks": boxes, "table": table} {
		for n := range len(data) {
			_, _, err := inspect(verb, []byte(data[:n]))
			whole := verb == "text" && strings.HasSuffix(data[:n], "\f") || verb == "table" && n > len(tableHead) && data[n-1] == '\n' ||
				verb == "blocks" && strings.HasSuffix(data[:n], "</html>")
			if (err == nil) != whole {
				t.Errorf("%s cut at %d of %d: %v", verb, n, len(data), err)
			}
		}
	}
	if _, _, err := inspect("table", []byte(table+"9\t1\t0\t0\t0\t0\t0\t0\t4\t3\t100\tx\n")); err == nil {
		t.Error("an unknown level passes")
	}
}

func TestSame(t *testing.T) {
	const want = "é😀\n\f"
	const wide = "\x00\xe9\xd8\x3d\xde\x00\x00\n\x00\f"
	for _, tc := range []struct {
		encoding, data string
		want           bool
	}{
		{"UTF-8", want, true},
		{"UTF-8", want + "x", false},
		{"UTF-16", wide, true},
		{"UTF-16", wide[:8], false},
		{"UTF-16", wide[:9], false},
		{"Latin1", "\xe9\n\f", true},
		{"Latin1", "\xe9\n", false},
		{"ASCII7", "e\f", false},
		{"ASCII7", "", false},
	} {
		if got := same(tc.encoding, []byte(tc.data), want); got != tc.want {
			t.Errorf("%s %q: %v", tc.encoding, tc.data, got)
		}
	}
	for encoding, count := range map[string]int{"": 0, "UTF-8": 0, "UTF-16": 0, "Latin1": 1, "ASCII7": 2} {
		if got := unencoded(encoding, want); got != count {
			t.Errorf("%s: %d", encoding, got)
		}
	}
}

func TestMapOutput(t *testing.T) {
	var conflict *ConflictError
	var occupied *OverwriteRequiredError
	if err := mapOutput("x", platform.ErrOutputChanged); !errors.As(err, &conflict) {
		t.Error(err)
	}
	if err := mapOutput("x", fs.ErrExist); !errors.As(err, &occupied) {
		t.Error(err)
	}
	if err := mapOutput("x", fs.ErrPermission); !errors.Is(err, fs.ErrPermission) {
		t.Error(err)
	}
}
