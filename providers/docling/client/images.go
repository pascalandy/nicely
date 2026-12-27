package client

import (
	"bytes"
	"encoding/base64"
	"errors"
	"html"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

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
	defer func() { _ = root.Close() }()
	f, err := root.Open(name)
	if err != nil {
		return nil, ErrInput
	}
	defer func() { _ = f.Close() }()
	limited := &io.LimitedReader{R: f, N: (4 << 20) + 1}
	z := parser.NewTokenizer(limited)
	var out bytes.Buffer
	count := 0
	for {
		kind := z.Next()
		if limited.N == 0 || out.Len() > 32<<20 {
			return nil, ErrInput
		}
		if kind == parser.ErrorToken {
			if !errors.Is(z.Err(), io.EOF) || count == 0 {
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
				if err != nil || !info.Mode().IsRegular() || info.Size() > 8<<20 {
					return nil, ErrInput
				}
				file, err := root.Open(src)
				if err != nil {
					return nil, ErrInput
				}
				data, err := io.ReadAll(io.LimitReader(file, (8<<20)+1))
				_ = file.Close()
				if err != nil {
					return nil, ErrInput
				}
				if !validPNG(data) {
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

func validPNG(data []byte) bool {
	if len(data) > 8<<20 {
		return false
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || int64(cfg.Width)*int64(cfg.Height) > 16000000 {
		return false
	}
	r := bytes.NewReader(data)
	_, err = png.Decode(r)
	return err == nil && r.Len() == 0
}

func embeddedPNG(uri string) bool {
	encoded, ok := strings.CutPrefix(uri, "data:image/png;base64,")
	if !ok || len(encoded) > base64.StdEncoding.EncodedLen(8<<20) {
		return false
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	return err == nil && validPNG(data)
}
