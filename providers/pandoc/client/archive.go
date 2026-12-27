package client

import (
	"archive/zip"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"io/fs"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/pdf"
)

func safeName(name string) bool {
	return fs.ValidPath(name) && name != "." && !strings.ContainsAny(name, "\\:\x00\r\n")
}

// A single ZIP gives all assets the same publication boundary.
func bundle(raw []byte) ([]byte, bool) {
	var rows []struct{ Name, Mime, Hex string }
	if json.Unmarshal(raw, &rows) != nil || len(rows) == 0 {
		return nil, false
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	seen := map[string]bool{}
	for _, r := range rows {
		key := strings.ToLower(r.Name)
		if !safeName(r.Name) || seen[key] || r.Mime == "" {
			return nil, false
		}
		seen[key] = true
		b, err := hex.DecodeString(r.Hex)
		if err != nil || len(b) == 0 {
			return nil, false
		}
		f, err := w.Create(r.Name)
		if err != nil {
			return nil, false
		}
		if _, err = f.Write(b); err != nil {
			return nil, false
		}
	}
	if w.Close() != nil {
		return nil, false
	}
	return buf.Bytes(), true
}

func validate(format string, b []byte) (int, error) {
	var required []string
	switch format {
	case "pdf":
		return 0, pdf.Verify(b)
	case "docx":
		required = []string{"[Content_Types].xml", "word/document.xml"}
	case "pptx":
		required = []string{"[Content_Types].xml", "ppt/presentation.xml"}
	case "odt":
		required = []string{"content.xml", "META-INF/manifest.xml", "mimetype"}
	case "epub", "epub2", "epub3":
		required = []string{"META-INF/container.xml", "EPUB/content.opf", "mimetype"}
	case "chunkedhtml":
		required = []string{"index.html", "sitemap.json"}
	case "media":
	default:
		if len(b) == 0 || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 || format == "json" && !json.Valid(b) {
			return 0, fs.ErrInvalid
		}
		return 0, nil
	}
	seen := map[string]bool{}
	_, err := checkZIP(b, func(name string, data []byte) error {
		if !safeName(name) || seen[name] {
			return fs.ErrInvalid
		}
		seen[name] = true
		if format == "media" {
			return nil
		}
		if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") || strings.HasSuffix(name, ".opf") {
			var root struct{ XMLName xml.Name }
			if xml.Unmarshal(data, &root) != nil {
				return fs.ErrInvalid
			}
		}
		if name == "mimetype" {
			want := "application/epub+zip"
			if format == "odt" {
				want = "application/vnd.oasis.opendocument.text"
			}
			if string(data) != want {
				return fs.ErrInvalid
			}
		}
		if name == "sitemap.json" && !json.Valid(data) {
			return fs.ErrInvalid
		}
		if name == "index.html" && !bytes.Contains(data, []byte("</html>")) {
			return fs.ErrInvalid
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, name := range required {
		if !seen[name] {
			return 0, fs.ErrInvalid
		}
	}
	return len(seen), nil
}
