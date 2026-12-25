package client

import (
	"bytes"
	"os"
	"regexp"

	"golang.org/x/net/html"
)

var scriptEnd = regexp.MustCompile(`(?i)</script`)

// plain keeps what monolith never changes in a script: the ASCII text without the ends of lines of Windows.
func plain(text []byte) string {
	return string(bytes.TrimSpace(bytes.Map(func(r rune) rune {
		if r == '\r' || r > 0x7e {
			return -1
		}
		return r
	}, text)))
}

// brokenScript finds a file that ends its own script element early, because it holds the text </script. The page then
// has a script that stops there. The name of the file says nothing, because monolith writes any file inline.
func (c Contents) brokenScript(files map[string]bool) error {
	if len(c.inline) == 0 {
		return nil
	}
	for path := range files {
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if at := scriptEnd.FindIndex(text); at != nil && c.inline[plain(text[:at[0]])] {
			return &PageError{path, "script"}
		}
	}
	return nil
}

// cut reports a page that is empty, or that ends inside a tag, a comment, or an element that holds only text.
// HTML lets an author leave out the last end tags, so nothing shows another cut.
func cut(page []byte) bool {
	z := html.NewTokenizer(bytes.NewReader(page))
	read, open, comment := 0, "", false
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return len(bytes.TrimSpace(page)) == 0 || open != "" || comment || read < len(page)
		}
		raw := z.Raw()
		read += len(raw)
		comment = kind == html.CommentToken && !bytes.HasSuffix(raw, []byte(">"))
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
