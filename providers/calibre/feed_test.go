package calibre

import (
	"bytes"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const (
	rssStart = `<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/"><channel><title>Review</title>`
	rssEnd   = `</channel></rss>`
	rssEntry = `<item><title>Beacon</title><pubDate>Mon, 01 Jan 2001 00:00:00 GMT</pubDate><description>Summary</description><content:encoded><![CDATA[<p>The <a href="https://example.com">orange</a> lighthouse shines across the bay.</p>]]></content:encoded></item>`
)

func feedCall(t *testing.T, output, action string) provider.Call {
	t.Helper()
	src := writeFile(t, t.TempDir()+"/local.rss", rssStart+rssEntry+rssEnd)
	book := rewrite(t, strings.NewReplacer("page.xhtml", "feed_0/article_0/page.xhtml", "<body>", "<body><h2>Beacon</h2>"))
	result := writeFile(t, t.TempDir()+"/result", book)
	tool(t, action+"/bin/cp '"+result+"' \"$2\"")
	return newCall(t, "feed-to-epub", nil, src, output)
}

func TestFeedPublication(t *testing.T) {
	dir := t.TempDir()
	dst := dir + "/book.epub"
	c := feedCall(t, dst, `test "$1" = "$HOME/local.recipe" || exit 12
test "$3 $4 $5" = "--flow-size 0 --keep-ligatures" || exit 17
/bin/grep -q about:blank "$HOME/news.xml" || exit 13
/bin/grep -Fxq "    encoding = 'utf-8'" "$1" || exit 18
/bin/grep -q "max_articles_per_feed = 100000" "$1" || exit 16
/bin/grep -Eq 'example.com|Summary' "$HOME/news.xml" && exit 14
/bin/grep -Eq 'Review|Beacon' "$1" && exit 15
`)
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	c.Mode = contract.NonInteractive
	var buf bytes.Buffer
	c.JSON = false
	c.Stdout = &buf
	for _, dry := range []string{"true", "false"} {
		c.Flags["dry-run"] = dry
		data := check(t, c, "", 0).Data.(map[string]any)
		if data["articles"] != 1 || data["links_neutralized"] != 1 || !strings.Contains(buf.String(), "links neutralized: 1") {
			t.Fatal(data, buf.String())
		}
		if dry == "true" {
			if _, err := os.Stat(dst); !os.IsNotExist(err) {
				t.Fatal("preview wrote output")
			}
		}
	}
	info, err := os.Stat(dst)
	must(t, err)
	if info.Mode().Perm() != 0o600 {
		t.Fatal(info.Mode())
	}
	check(t, c, contract.ConfirmationRequired, 2)
	c.Flags["force"] = "true"
	check(t, c, "", 0)
	delete(c.Flags, "dry-run")
	c.JSON = true
	writeFile(t, c.Args[0], rssStart+rssEntry+rssEntry+rssEnd)
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
}

func TestFeedRefusals(t *testing.T) {
	dir := t.TempDir()
	marker := t.TempDir() + "/ran"
	tool(t, "touch '"+marker+"'")
	writeFile(t, os.Getenv("PATH")+"/ebook-convert", "#!/bin/sh\n: > '"+marker+"'\nexit 1\n")
	canary := writeFile(t, dir+"/canary.svg", "PRIVATE")
	bad := []string{rssStart + rssEnd, rssStart + "<item>", rssStart + rssEntry + rssEnd + "junk", rssStart + "<item><title>Link only</title><link>https://example.com</link></item>" + rssEnd, "<!DOCTYPE rss>" + rssStart + rssEntry + rssEnd}
	for _, s := range []string{"", "keep <b lost forever", "keep <!-- lost", "keep <b title='lost>", "<b unknown='x'>text</b>", "a&#7;b", "<img src='file://" + canary + "'>", "<IMG SRC=https://example.com>", "<img src='http://example.com'>", "<iframe src='page'>", "<video poster='x'>", "<style>@import 'x'</style>", "<div style='background:url(x)'>x</div>", "<script>x</script>", "<audio src='a'>", "<svg><use href='#x'/></svg>"} {
		bad = append(bad, rssStart+"<item><title>Invalid</title><description><![CDATA["+s+"]]></description></item>"+rssEnd)
	}
	for _, doc := range bad {
		c := newCall(t, "feed-to-epub", nil, writeFile(t, dir+"/feed.xml", doc), dir+"/out.epub")
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "CALIBRE_INPUT_INVALID", Exit: 2}, dir)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("launched on invalid feed")
	}
}

func TestFeedBoundaries(t *testing.T) {
	const item = "<item><title>T</title><description>x</description></item>"
	dir := t.TempDir()
	tool(t, "exit 99")
	for name, doc := range map[string]string{
		"too many":        rssStart + strings.Repeat(item, 100001) + rssEnd,
		"channel":         strings.Replace(rssStart, "Review", " ", 1) + item + rssEnd,
		"title":           rssStart + strings.Replace(item, ">T<", "> <", 1) + rssEnd,
		"channel bracket": strings.Replace(rssStart, "Review", "A &lt; B", 1) + item + rssEnd,
		"title bracket":   rssStart + strings.Replace(item, ">T<", ">A &gt; B<", 1) + rssEnd,
		"extension":       rssStart + `<atom:link xmlns:atom="http://www.w3.org/2005/Atom"/>` + item + rssEnd,
	} {
		t.Run(name, func(t *testing.T) {
			if len(doc) > 8<<20 {
				t.Fatal("fixture exceeds byte limit")
			}
			c := newCall(t, "feed-to-epub", nil, writeFile(t, dir+"/feed.xml", doc), dir+"/out.epub")
			check(t, c, "CALIBRE_INPUT_INVALID", 2)
		})
	}
}
