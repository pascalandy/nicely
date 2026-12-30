package client

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// Only provider-generated XML crosses the recipe boundary.
const localRecipe = `from calibre.web.feeds.news import BasicNewsRecipe
from pathlib import Path
from xml.etree import ElementTree
source = Path.home() / 'news.xml'
class Local(BasicNewsRecipe):
    title = ElementTree.parse(source).findtext('channel/title')
    feeds = [(title, source.as_uri())]
    encoding = 'utf-8'
    use_embedded_content = True
    auto_cleanup = False
    no_stylesheets = True
    oldest_article = 365000
    max_articles_per_feed = 100000
`

type news struct {
	Title string    `xml:"title"`
	Items []article `xml:"item"`
	Links int       `xml:"-"`
}
type article struct {
	Title string `xml:"title"`
	Body  string `xml:"description"`
	Link  string `xml:"link"`
}
type sourceItem struct {
	Titles    []string `xml:"title"`
	Summaries []string `xml:"description"`
	Contents  []string `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
}

func compact(s string) string { return strings.Join(strings.Fields(s), " ") }

// Calibre removes discretionary hyphens and zero-width spaces from visible text.
var invisible = strings.NewReplacer("\u00ad", "", "\u200b", "")

func feedText(s string) string {
	return compact(invisible.Replace(s))
}

func readNews(name string) (news, error) {
	var n news
	f, err := os.Open(name)
	if err != nil {
		return n, err
	}
	defer func() { _ = f.Close() }()
	const limit = 8 << 20
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(b) > limit {
		return n, ErrInput
	}
	var rss struct {
		XMLName  xml.Name `xml:"rss"`
		Channels []struct {
			Titles []string     `xml:"title"`
			Items  []sourceItem `xml:"item"`
		} `xml:"channel"`
	}
	if !validRSS(b) || !decode(b, &rss) || len(rss.Channels) != 1 {
		return n, ErrInput
	}
	ch := rss.Channels[0]
	if len(ch.Titles) != 1 || len(ch.Items) == 0 || len(ch.Items) > 100000 {
		return n, ErrInput
	}
	n.Title = feedText(ch.Titles[0])
	if n.Title == "" || strings.ContainsAny(n.Title, "<>") {
		return n, ErrInput
	}
	for _, it := range ch.Items {
		if len(it.Titles) != 1 || len(it.Summaries) > 1 || len(it.Contents) > 1 {
			return n, ErrInput
		}
		a := article{Title: feedText(it.Titles[0]), Link: "about:blank"}
		if a.Title == "" || strings.ContainsAny(a.Title, "<>") {
			return n, ErrInput
		}
		for _, raw := range append(it.Summaries, it.Contents...) {
			if strings.TrimSpace(raw) == "" {
				continue
			}
			body, count, err := articleText(raw)
			if err != nil {
				return n, err
			}
			n.Links += count
			a.Body = body
		}
		if a.Body == "" {
			return n, ErrInput
		}
		n.Items = append(n.Items, a)
	}
	return n, nil
}

// Reject XML extensions that could hide resources or truncate mixed content.
func validRSS(b []byte) bool {
	d := xml.NewDecoder(bytes.NewReader(b))
	depth := 0
	inItem := false
	for {
		tok, err := d.Token()
		if err != nil {
			return errors.Is(err, io.EOF)
		}
		switch v := tok.(type) {
		case xml.Directive:
			return false
		case xml.ProcInst:
			if v.Target != "xml" || depth != 0 {
				return false
			}
		case xml.StartElement:
			attrs := map[xml.Name]bool{}
			for _, attr := range v.Attr {
				if attrs[attr.Name] {
					return false
				}
				attrs[attr.Name] = true
			}
			depth++
			if depth > 4 || depth == 4 && !inItem {
				return false
			}
			encoded := depth == 4 && v.Name.Local == "encoded" && v.Name.Space == "http://purl.org/rss/1.0/modules/content/"
			if v.Name.Space != "" && !encoded {
				return false
			}
			switch depth {
			case 1:
				if v.Name.Local != "rss" {
					return false
				}
			case 2:
				if v.Name.Local != "channel" {
					return false
				}
			default:
				switch v.Name.Local {
				case "item":
					inItem = true
					if depth != 3 {
						return false
					}
				case "title", "description", "link", "guid", "pubDate", "author", "category", "language", "lastBuildDate", "generator", "copyright", "ttl", "docs", "managingEditor", "webMaster", "comments", "source":
				case "encoded":
					if v.Name.Space == "" {
						return false
					}
				default:
					return false
				}
			}
		case xml.EndElement:
			if depth == 3 {
				inItem = false
			}
			depth--
		case xml.CharData:
			if (depth < 3 || depth == 3 && inItem) && len(bytes.TrimSpace(v)) != 0 {
				return false
			}
		}
	}
}

// Rebuild from text alone. Never forward user markup, URLs or attributes.
func articleText(raw string) (string, int, error) {
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "@import") || strings.Contains(lower, "url(") {
		return "", 0, ErrInput
	}
	z := html.NewTokenizer(strings.NewReader(raw))
	var b strings.Builder
	count := 0
	for {
		kind := z.Next()
		switch kind {
		case html.ErrorToken:
			s := feedText(b.String())
			if !errors.Is(z.Err(), io.EOF) || s == "" || len(z.Raw()) != 0 || strings.IndexFunc(s, unicode.IsControl) >= 0 {
				return "", 0, ErrInput
			}
			return s, count, nil
		case html.TextToken:
			b.Write(z.Text())
		case html.CommentToken:
			// The tokenizer also emits a comment token at EOF without a terminator.
			if !bytes.HasPrefix(z.Raw(), []byte("<!--")) || !bytes.HasSuffix(z.Raw(), []byte("-->")) {
				return "", 0, ErrInput
			}
		case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
			tok := z.Token()
			switch tok.Data {
			case "p", "div", "br", "li", "ul", "ol", "blockquote", "pre", "h1", "h2", "h3", "h4", "h5", "h6":
				b.WriteByte(' ')
			case "a", "em", "strong", "i", "b", "span", "code", "u", "s", "small", "sub", "sup":
			default:
				return "", 0, ErrInput
			}
			for _, attr := range tok.Attr {
				switch attr.Key {
				case "href":
					if tok.Data != "a" {
						return "", 0, ErrInput
					}
					count++
				case "title", "class", "id", "lang", "dir", "rel", "target":
				default:
					return "", 0, ErrInput
				}
			}
		default:
			return "", 0, ErrInput
		}
	}
}

func (n news) stage(dir, recipe string) error {
	doc := struct {
		XMLName xml.Name `xml:"rss"`
		Version string   `xml:"version,attr"`
		Channel news     `xml:"channel"`
	}{Version: "2.0", Channel: n}
	// Feed readers interpret item fields as HTML after decoding the XML.
	doc.Channel.Items = make([]article, len(n.Items))
	for i, item := range n.Items {
		item.Title = html.EscapeString(item.Title)
		item.Body = html.EscapeString(item.Body)
		doc.Channel.Items[i] = item
	}
	b, err := xml.Marshal(doc)
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "news.xml"), b, 0o600); err != nil {
		return err
	}
	return os.WriteFile(recipe, []byte(localRecipe), 0o600)
}

// Match separate article pages in reading order. The index repeats summaries.
func (n news) matches(data []byte) bool {
	files, ok := members(data)
	var c container
	var pkg bookPackage
	if !ok || !decode(files["META-INF/container.xml"], &c) || !decode(files[c.Root.Path], &pkg) {
		return false
	}
	names := map[string]string{}
	for _, it := range pkg.Items {
		u, err := url.Parse(it.Href)
		if err != nil {
			return false
		}
		name := path.Join(path.Dir(c.Root.Path), u.Path)
		names[it.ID] = name
		if it.Media == "application/xhtml+xml" || it.Media == "text/html" {
			if !localLinks(files[name]) {
				return false
			}
		}
	}
	seen := 0
	for _, ref := range pkg.Spine {
		name := names[ref.ID]
		if !strings.HasPrefix(path.Base(path.Dir(name)), "article_") {
			continue
		}
		if seen >= len(n.Items) || path.Base(path.Dir(name)) != "article_"+strconv.Itoa(seen) {
			return false
		}
		a := n.Items[seen]
		doc, err := html.Parse(bytes.NewReader(files[name]))
		if err != nil {
			return false
		}
		var b strings.Builder
		for node := range doc.Descendants() {
			if node.Type == html.ElementNode && node.Data == "body" {
				visibleText(node, &b)
			}
		}
		if compact(b.String()) != a.Title+" "+a.Body {
			return false
		}
		seen++
	}
	return seen == len(n.Items)
}

func visibleText(node *html.Node, b *strings.Builder) {
	for _, a := range node.Attr {
		if a.Key == "class" && a.Val == "calibre_navbar" {
			return
		}
	}
	if node.Type == html.TextNode {
		b.WriteString(node.Data)
		b.WriteByte(' ')
	}
	for child := range node.ChildNodes() {
		visibleText(child, b)
	}
}

func localLinks(data []byte) bool {
	z := html.NewTokenizer(bytes.NewReader(data))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return errors.Is(z.Err(), io.EOF)
		case html.StartTagToken, html.SelfClosingTagToken:
			for _, attr := range z.Token().Attr {
				if (attr.Key == "href" || attr.Key == "src" || attr.Key == "xlink:href") && attr.Val != "about:blank" {
					u, err := url.Parse(strings.TrimSpace(attr.Val))
					if err != nil || u.IsAbs() || u.Host != "" || path.IsAbs(u.Path) || strings.Contains(u.Path, "\\") {
						return false
					}
				}
			}
		}
	}
}
