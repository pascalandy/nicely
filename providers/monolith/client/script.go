package client

import (
	"bytes"
	"os"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

var (
	scriptEnd   = regexp.MustCompile(`^(?i)</script[\t\n\f\r />]`)
	scriptStart = regexp.MustCompile(`^(?i)<script[\t\n\f\r />]`)
	// changed matches what monolith can write in another way than the file: spaces, and other characters than ASCII.
	// It also matches \ and ~, because Japanese encodings write the yen sign and the overline as these bytes.
	changed = regexp.MustCompile(`&#[0-9]+;|[^!-\[\]-}]+`)
	// charsetName finds the encoding of the page. monolith reads each script as UTF-8, and writes it in this encoding.
	charsetName = regexp.MustCompile(`(?i)charset\s*=\s*["']?\s*([\w-]+)`)
)

// whole reports whether an HTML page that holds the script ends it where the file ends. It follows the script data
// states of the HTML standard: </script> does not count after <!-- <script> and before the next </script> or -->.
func whole(script []byte) bool {
	text := append(bytes.Clone(script), "</script>"...)
	comment, inner := false, false
	for i := 0; i < len(text); i++ {
		rest := text[i:min(i+9, len(text))]
		switch {
		case !comment && bytes.HasPrefix(rest, []byte("<!--")):
			// The same two dashes can also start the end of the comment, as in <!-->.
			comment, i = true, i+1
		case comment && bytes.HasPrefix(rest, []byte("-->")):
			comment, inner = false, false
		case inner && scriptEnd.Match(rest):
			inner = false
		case scriptEnd.Match(rest):
			return i == len(script)
		case comment && scriptStart.Match(rest):
			inner = true
		}
	}
	return false
}

// suspects returns the files that break a page when they are a script in it, with their text without the changes of monolith.
func suspects(files map[string]bool) (map[string]string, error) {
	found := map[string]string{}
	for path := range files {
		text, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if !whole(text) {
			found[path] = changed.ReplaceAllString(string(text), "")
		}
	}
	return found, nil
}

// findBroken looks for a suspect that monolith wrote as a script. It writes any other file, such as an image, as data.
func (c *Contents) findBroken(page []byte) {
	if len(c.suspects) == 0 || c.broken != "" {
		return
	}
	for _, name := range charsetName.FindAllSubmatch(page, -1) {
		if label := strings.ToLower(string(name[1])); !slices.Contains(c.charsets, label) {
			c.charsets = append(c.charsets, label)
		}
	}
	// A frame can lack the name of its encoding, so try those of the pages around it too.
	for _, name := range append([]string{"utf-8"}, c.charsets...) {
		encoding, _ := charset.Lookup(name)
		if encoding == nil {
			continue
		}
		text, err := encoding.NewDecoder().Bytes(page)
		if err != nil {
			continue
		}
		text = changed.ReplaceAll(text, nil)
		for path, script := range c.suspects {
			if bytes.Contains(text, []byte(script+"</script>")) {
				c.broken = path
				return
			}
		}
	}
}

// cut reports a page that is empty, or that ends inside a tag, a comment, or an element that holds only text.
// HTML lets an author leave out the last end tags, so nothing shows another cut.
func cut(page []byte) bool {
	z := html.NewTokenizer(bytes.NewReader(page))
	read, open, unclosed := 0, "", false
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return len(bytes.TrimSpace(page)) == 0 || open != "" || unclosed || read < len(page)
		}
		raw := z.Raw()
		read += len(raw)
		unclosed = (kind == html.CommentToken || kind == html.DoctypeToken) && !bytes.HasSuffix(raw, []byte(">")) ||
			bytes.HasPrefix(raw, []byte("<!--")) && !bytes.HasSuffix(raw, []byte("-->")) && !bytes.HasSuffix(raw, []byte("--!>"))
		switch kind {
		case html.StartTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "script", "style", "title", "textarea":
				open = string(name)
			}
		case html.EndTagToken:
			if name, _ := z.TagName(); string(name) == open {
				open = ""
			}
		}
	}
}
