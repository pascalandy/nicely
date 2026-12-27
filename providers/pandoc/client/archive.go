package client

import (
	"archive/zip"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"io"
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
	if len(b) < 22 || !bytes.HasPrefix(b, []byte("PK\x03\x04")) || !bytes.Equal(b[len(b)-22:len(b)-18], []byte("PK\x05\x06")) {
		return 0, fs.ErrInvalid
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(z.File) == 0 || len(z.File) > 10000 {
		return 0, fs.ErrInvalid
	}
	seen := map[string]bool{}
	remaining := int64(limit)
	for _, f := range z.File {
		if !safeName(f.Name) || seen[f.Name] || !f.Mode().IsRegular() {
			return 0, fs.ErrInvalid
		}
		seen[f.Name] = true
		r, err := f.Open()
		if err != nil {
			return 0, err
		}
		data, err := io.ReadAll(io.LimitReader(r, remaining+1))
		closeErr := r.Close()
		remaining -= int64(len(data))
		if remaining < 0 || err != nil || closeErr != nil {
			return 0, fs.ErrInvalid
		}
		if format == "media" {
			continue
		}
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels") || strings.HasSuffix(f.Name, ".opf") {
			var root struct{ XMLName xml.Name }
			if xml.Unmarshal(data, &root) != nil {
				return 0, fs.ErrInvalid
			}
		}
		if f.Name == "mimetype" {
			want := "application/epub+zip"
			if format == "odt" {
				want = "application/vnd.oasis.opendocument.text"
			}
			if string(data) != want {
				return 0, fs.ErrInvalid
			}
		}
		if f.Name == "sitemap.json" && !json.Valid(data) {
			return 0, fs.ErrInvalid
		}
		if f.Name == "index.html" && !bytes.Contains(data, []byte("</html>")) {
			return 0, fs.ErrInvalid
		}
	}
	for _, name := range required {
		if !seen[name] {
			return 0, fs.ErrInvalid
		}
	}
	return len(seen), nil
}
