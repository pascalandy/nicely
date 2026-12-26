package client

import (
	"bytes"
	"os"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var (
	scriptEnd   = regexp.MustCompile(`^(?i)</script[\t\n\f\r />]`)
	scriptStart = regexp.MustCompile(`^(?i)<script[\t\n\f\r />]`)
	// changed matches what monolith can write in another way than the file: spaces, and other characters than ASCII.
	changed = regexp.MustCompile(`&#[0-9]+;|[^!-~]+`)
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
	text := changed.ReplaceAllString(string(page), "")
	for path, script := range c.suspects {
		if strings.Contains(text, script+"</script>") {
			c.broken = path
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
