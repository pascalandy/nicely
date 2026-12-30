package client

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestLocalRSS(t *testing.T) {
	const start = `<rss version="2.0"><channel><title>Reader's choice</title>`
	const end = `</channel></rss>`
	const entry = `<item><title>Story %d</title><description>Body %d</description></item>`
	src := t.TempDir() + "/feed.xml"
	for _, count := range []int{1, 2, 105} {
		var b strings.Builder
		b.WriteString(start)
		for i := range count {
			fmt.Fprintf(&b, entry, i, i)
		}
		b.WriteString(end)
		if err := os.WriteFile(src, []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		n, err := readNews(src)
		if err != nil || len(n.Items) != count {
			t.Fatal(count, err)
		}
		for i, a := range n.Items {
			if a.Title != fmt.Sprintf("Story %d", i) || a.Body != fmt.Sprintf("Body %d", i) || a.Link != "about:blank" {
				t.Fatal(a)
			}
		}
	}
	for _, raw := range []string{
		strings.Replace(start, "<rss", `<rss version="2.0"`, 1) + entry + end,
		start + strings.Replace(entry, "<title>", "<title>x</title><title>", 1) + end,
		start + strings.Replace(entry, "Body", "<title>Mixed</title>", 1) + end,
		start + entry + end + start + entry + end,
		start + entry + end + strings.Repeat(" ", 8<<20),
	} {
		if err := os.WriteFile(src, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := readNews(src); err == nil {
			t.Fatal("accepted malformed or oversized feed")
		}
	}
}

func TestFeedTargets(t *testing.T) {
	for _, target := range []string{"file:///tmp/local", "https://example.com", "//example.com", "http&#58;//example.com", "/absolute"} {
		if localLinks([]byte(`<a href="` + target + `">text</a>`)) {
			t.Error(target)
		}
	}
	body, links, err := articleText(`<p>Keep <a href='file:///tmp/local'>one</a> &amp; <a HREF=https://example.com>two</a></p>`)
	if err != nil || links != 2 || body != "Keep one & two" {
		t.Fatal(body, links, err)
	}
}

func TestFeedText(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"5 < 6 &amp; 7 &gt; 4", "5 < 6 & 7 > 4"},
		{"keep <!-- complete --> this", "keep this"},
		{"hi 😀 ﬁ soft&shy;hyphen zero&#8203;width &amp;copy;", "hi 😀 ﬁ softhyphen zerowidth &copy;"},
		{strings.Repeat("<p>word</p>", 60000), strings.TrimSpace(strings.Repeat("word ", 60000))},
	} {
		body, links, err := articleText(tc.raw)
		if err != nil || links != 0 || body != tc.want {
			t.Errorf("got %d bytes, %d links, %v, want %d bytes", len(body), links, err, len(tc.want))
		}
	}
}
