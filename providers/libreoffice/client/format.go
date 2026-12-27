package client

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// A ZIP signature alone cannot distinguish a spreadsheet from a document.
var packages = map[string]string{
	"docx": "word/document.xml", "xlsx": "xl/workbook.xml", "pptx": "ppt/presentation.xml",
	"odt": "application/vnd.oasis.opendocument.text", "ods": "application/vnd.oasis.opendocument.spreadsheet",
	"odp": "application/vnd.oasis.opendocument.presentation", "epub": "application/epub+zip",
}

func validInput(path string) bool {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	if packages[ext] == "" {
		return true
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	return err == nil && validPackage(f, info.Size(), ext)
}

func validPackage(r io.ReaderAt, size int64, ext string) bool {
	var sig [4]byte
	if _, err := r.ReadAt(sig[:], 0); err != nil || string(sig[:]) != "PK\x03\x04" {
		return false
	}
	z, err := zip.NewReader(r, size)
	if err != nil {
		return false
	}
	// archive/zip tolerates data after the end record. Preserve legitimate comments.
	if _, err = r.ReadAt(sig[:], size-22-int64(len(z.Comment))); err != nil || string(sig[:]) != "PK\x05\x06" {
		return false
	}
	required := packages[ext]
	metadata := "[Content_Types].xml"
	if strings.HasPrefix(required, "application/") {
		mime, err := z.Open("mimetype")
		if err != nil {
			return false
		}
		b, err := io.ReadAll(io.LimitReader(mime, int64(len(required)+1)))
		_ = mime.Close()
		if err != nil || string(b) != required {
			return false
		}
		required, metadata = "content.xml", "META-INF/manifest.xml"
		if ext == "epub" {
			required, metadata = "META-INF/container.xml", "mimetype"
		}
	}
	var main, meta bool
	for _, entry := range z.File {
		src, err := entry.Open()
		if err != nil {
			return false
		}
		n, err := io.Copy(io.Discard, src)
		_ = src.Close()
		if err != nil {
			return false
		}
		if n > 0 {
			main = main || entry.Name == required
			meta = meta || entry.Name == metadata
		}
	}
	return main && meta
}

func verifyOutput(reader io.Reader, ext string) error {
	b, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	if len(b) == 0 || !validOutput(b, ext) {
		return fs.ErrInvalid
	}
	return nil
}

func validOutput(b []byte, ext string) bool {
	if packages[ext] != "" {
		return validPackage(bytes.NewReader(b), int64(len(b)), ext)
	}
	trimmed := bytes.TrimSpace(b)
	switch ext {
	case "pdf":
		return bytes.HasPrefix(b, []byte("%PDF-")) && bytes.HasSuffix(trimmed, []byte("%%EOF"))
	case "png":
		return bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) && bytes.HasSuffix(b, []byte("IEND\xaeB\x60\x82"))
	case "jpg":
		return bytes.HasPrefix(b, []byte("\xff\xd8\xff")) && bytes.HasSuffix(b, []byte("\xff\xd9"))
	case "rtf":
		return bytes.HasPrefix(b, []byte("{\\rtf")) && bytes.HasSuffix(trimmed, []byte("}"))
	case "html":
		html := bytes.ToLower(trimmed)
		return bytes.Contains(html, []byte("<html")) && bytes.HasSuffix(html, []byte("</html>"))
	case "svg":
		var root struct {
			XMLName xml.Name `xml:"svg"`
		}
		return xml.Unmarshal(b, &root) == nil && bytes.HasSuffix(trimmed, []byte("</svg>"))
	case "txt", "csv":
		if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
			return false
		}
		if ext == "csv" {
			records := csv.NewReader(bytes.NewReader(b))
			records.FieldsPerRecord = -1
			for {
				_, err := records.Read()
				if err != nil {
					return err == io.EOF
				}
			}
		}
		return true
	}
	return false
}
