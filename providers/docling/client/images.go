package client

import (
	"bytes"
	"encoding/base64"
	"html"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"

	parser "golang.org/x/net/html"
)

var imageName = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]*\.png$`)

// Rebuild a small HTML subset. Docling receives only inline data, never a
// document-controlled filesystem path or a base URL.
func inlineImages(input string) ([]byte, error) {
	dir, name := filepath.Split(input)
	if dir == "" {
		dir = "."
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, ErrInput
	}
	defer root.Close()
	f, err := root.Open(name)
	if err != nil {
		return nil, ErrInput
	}
	defer f.Close()
	z := parser.NewTokenizer(f)
	var out bytes.Buffer
	count := 0
	for {
		kind := z.Next()
		if kind == parser.ErrorToken {
			if z.Err() != io.EOF || count == 0 {
				return nil, ErrInput
			}
			return out.Bytes(), nil
		}
		tok := z.Token()
		switch kind {
		case parser.TextToken:
			out.WriteString(html.EscapeString(tok.Data))
		case parser.CommentToken, parser.DoctypeToken:
			continue
		default:
			switch tok.Data {
			case "html", "head", "title", "body", "div", "span", "p", "h1", "h2", "h3", "h4", "h5", "h6", "ul", "ol", "li", "em", "strong", "br", "b", "i":
				if len(tok.Attr) != 0 {
					return nil, ErrInput
				}
				out.WriteString(tok.String())
			case "img":
				if len(tok.Attr) != 1 || tok.Attr[0].Key != "src" {
					return nil, ErrInput
				}
				src := tok.Attr[0].Val
				if !imageName.MatchString(src) {
					return nil, ErrInput
				}
				info, err := root.Lstat(src)
				if err != nil || !info.Mode().IsRegular() {
					return nil, ErrInput
				}
				data, err := root.ReadFile(src)
				if err != nil {
					return nil, ErrInput
				}
				if _, err = png.DecodeConfig(bytes.NewReader(data)); err != nil {
					return nil, ErrInput
				}
				out.WriteString(`<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(data) + `">`)
				count++
			default:
				return nil, ErrInput
			}
		}
	}
}
