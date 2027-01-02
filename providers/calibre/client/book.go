package client

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"strings"

	"github.com/pascalandy/nicely/sdk/pdf"
)

const maxBook = 128 << 20

func readBook(name, format string) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBook {
		return nil, ErrInput
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBook+1))
	if err != nil || len(data) > maxBook {
		return nil, ErrInput
	}
	if format == "pdf" {
		if pdf.Verify(data) != nil {
			return nil, ErrInput
		}
	} else if !validEPUB(data) {
		return nil, ErrInput
	}
	return data, nil
}

type container struct {
	XMLName xml.Name `xml:"container"`
	Root    struct {
		Path string `xml:"full-path,attr"`
	} `xml:"rootfiles>rootfile"`
}
type item struct {
	ID    string `xml:"id,attr"`
	Href  string `xml:"href,attr"`
	Media string `xml:"media-type,attr"`
}
type bookPackage struct {
	XMLName xml.Name `xml:"package"`
	Items   []item   `xml:"manifest>item"`
	Spine   []struct {
		ID string `xml:"idref,attr"`
	} `xml:"spine>itemref"`
}
type chapter struct {
	XMLName xml.Name `xml:"html"`
	Body    *struct {
		Content string `xml:",innerxml"`
	} `xml:"body"`
}

func decode(data []byte, dst any) bool {
	d := xml.NewDecoder(bytes.NewReader(data))
	if _, ok := dst.(*chapter); ok {
		d.Entity = xml.HTMLEntity
	}
	if d.Decode(dst) != nil {
		return false
	}
	for {
		token, err := d.Token()
		if err != nil {
			return errors.Is(err, io.EOF)
		}
		switch v := token.(type) {
		case xml.Comment, xml.ProcInst:
		case xml.CharData:
			if len(bytes.TrimSpace(v)) != 0 {
				return false
			}
		default:
			return false
		}
	}
}

func validChapter(data []byte, media string) bool {
	if media == "text/html" {
		data = closeVoidElements(data)
	}
	var ch chapter
	return decode(data, &ch) && ch.Body != nil && strings.TrimSpace(ch.Body.Content) != ""
}

// Insert only the missing slashes on HTML void elements. A permissive
// decoder would silently repair missing end tags in truncated chapters.
func closeVoidElements(data []byte) []byte {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Entity = xml.HTMLEntity
	var out bytes.Buffer
	var last int64
	for {
		tok, err := d.RawToken()
		if errors.Is(err, io.EOF) {
			if last == 0 {
				return data
			}
			out.Write(data[last:])
			return out.Bytes()
		}
		if err != nil {
			return nil
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Space != "" {
			continue
		}
		switch strings.ToLower(start.Name.Local) {
		case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr":
			end := d.InputOffset() - 1
			if data[end-1] != '/' {
				out.Write(data[last:end])
				out.WriteByte('/')
				last = end
			}
		}
	}
}

func validEPUB(data []byte) bool {
	files, ok := members(data)
	if !ok || string(files["mimetype"]) != "application/epub+zip" {
		return false
	}
	var c container
	var pkg bookPackage
	if !decode(files["META-INF/container.xml"], &c) || !decode(files[c.Root.Path], &pkg) || len(pkg.Spine) == 0 {
		return false
	}
	chapters := map[string]bool{}
	for _, entry := range pkg.Items {
		u, err := url.Parse(entry.Href)
		if _, dup := chapters[entry.ID]; dup || entry.ID == "" || err != nil || u.IsAbs() || u.Host != "" || u.Path == "" || path.IsAbs(u.Path) {
			return false
		}
		content, exists := files[path.Join(path.Dir(c.Root.Path), u.Path)]
		if !exists {
			return false
		}
		chapters[entry.ID] = entry.Media == "application/xhtml+xml" || entry.Media == "text/html"
		if chapters[entry.ID] && !validChapter(content, entry.Media) {
			return false
		}
	}
	for _, ref := range pkg.Spine {
		if !chapters[ref.ID] {
			return false
		}
	}
	return true
}

// Read through EOF for each CRC. Bound the aggregate before decompression.
func members(data []byte) (map[string][]byte, bool) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	end := bytes.LastIndex(data, []byte("PK\x05\x06"))
	if err != nil || !bytes.HasPrefix(data, []byte("PK\x03\x04")) || end < 0 || len(data)-end < 22 || len(data)-end != 22+int(binary.LittleEndian.Uint16(data[end+20:])) {
		return nil, false
	}
	files := map[string][]byte{}
	budget := int64(512 << 20)
	for _, f := range z.File {
		name := strings.TrimSuffix(f.Name, "/")
		if _, dup := files[name]; dup || !fs.ValidPath(name) || strings.Contains(name, "\\") || f.Mode()&os.ModeSymlink != 0 || f.UncompressedSize64 > uint64(budget) {
			return nil, false
		}
		r, err := f.Open()
		if err != nil {
			return nil, false
		}
		b, err := io.ReadAll(io.LimitReader(r, budget+1))
		if r.Close() != nil || err != nil || uint64(len(b)) != f.UncompressedSize64 {
			return nil, false
		}
		files[name] = b
		budget -= int64(len(b))
	}
	return files, true
}

// Calibre uses the absolute PDF path as an HTML title even when the OPF
// already has a title. Strip only the private prefix from generated markup.
func cleanTitles(data []byte, dir string) ([]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	prefix := []byte(dir + "/")
	w := zip.NewWriter(&out)
	changed := false
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		switch strings.ToLower(path.Ext(f.Name)) {
		case ".html", ".xhtml", ".htm", ".opf", ".ncx":
			r, err := f.Open()
			if err != nil {
				return nil, err
			}
			b, err := io.ReadAll(r)
			if r.Close() != nil || err != nil {
				return nil, errConversion
			}
			clean, err := stripTitlePrefix(b, prefix)
			if err != nil {
				return nil, err
			}
			changed = changed || !bytes.Equal(clean, b)
			dst, err := w.CreateHeader(&zip.FileHeader{Name: f.Name, Method: f.Method})
			if err != nil {
				return nil, err
			}
			if _, err = dst.Write(clean); err != nil {
				return nil, err
			}
		default:
			if err = w.Copy(f); err != nil {
				return nil, err
			}
		}
	}
	if !changed {
		_ = w.Close()
		return data, nil
	}
	if w.Close() != nil || out.Len() > maxBook || !validEPUB(out.Bytes()) {
		return nil, errConversion
	}
	return out.Bytes(), nil
}

// Compare decoded text so literal quotes and numeric references match alike.
// Keep the original bytes outside the affected title nodes.
func stripTitlePrefix(data, prefix []byte) ([]byte, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Entity = xml.HTMLEntity
	var out bytes.Buffer
	var last int64
	title := false
	for {
		offset := d.InputOffset()
		tok, err := d.RawToken()
		if errors.Is(err, io.EOF) {
			if last == 0 {
				return data, nil
			}
			out.Write(data[last:])
			return out.Bytes(), nil
		}
		if err != nil {
			return nil, err
		}
		switch v := tok.(type) {
		case xml.StartElement:
			title = strings.EqualFold(v.Name.Local, "title")
		case xml.EndElement:
			title = false
		case xml.CharData:
			if title && bytes.HasPrefix(v, prefix) {
				out.Write(data[last:offset])
				if err := xml.EscapeText(&out, v[len(prefix):]); err != nil {
					return nil, err
				}
				last = d.InputOffset()
			}
		}
	}
}
