package client

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

const tsvHeader = "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext"

// checkImageMagic requires a Leptonica-supported image header on path.
// This blocks text files and symlinks that Tesseract would read as image lists.
func checkImageMagic(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	var head [64]byte
	n, readErr := io.ReadFull(f, head[:])
	_ = f.Close()
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		return readErr
	}
	if !isImageMagic(head[:n]) {
		return &InvalidImageError{Path: path}
	}
	return nil
}

func isImageMagic(b []byte) bool {
	switch {
	case len(b) >= 8 && bytes.Equal(b[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return true
	case len(b) >= 3 && b[0] == 0xff && b[1] == 0xd8 && b[2] == 0xff:
		return true
	case len(b) >= 6 && (string(b[:6]) == "GIF87a" || string(b[:6]) == "GIF89a"):
		return true
	case len(b) >= 4 && (bytes.Equal(b[:4], []byte{'I', 'I', 42, 0}) ||
		bytes.Equal(b[:4], []byte{'M', 'M', 0, 42}) ||
		bytes.Equal(b[:4], []byte{'I', 'I', 43, 0}) ||
		bytes.Equal(b[:4], []byte{'M', 'M', 0, 43})):
		return true
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return true
	case len(b) >= 12 && bytes.Equal(b[:12], []byte{0, 0, 0, 0x0c, 'j', 'P', ' ', ' ', '\r', '\n', 0x87, '\n'}):
		return true
	case len(b) >= 4 && bytes.Equal(b[:4], []byte{0xff, 0x4f, 0xff, 0x51}):
		return true
	case len(b) >= 26 && b[0] == 'B' && b[1] == 'M' && b[6] == 0 && b[7] == 0 && b[8] == 0 && b[9] == 0:
		return true
	case isPNMMagic(b):
		return true
	default:
		return false
	}
}

func isPNMMagic(b []byte) bool {
	if len(b) < 4 || b[0] != 'P' || b[1] < '1' || b[1] > '7' {
		return false
	}
	if b[2] != ' ' && b[2] != '\t' && b[2] != '\r' && b[2] != '\n' {
		return false
	}
	rest := strings.TrimLeft(string(b[3:]), " \t\r\n")
	for strings.HasPrefix(rest, "#") {
		_, after, ok := strings.Cut(rest, "\n")
		if !ok {
			return false
		}
		rest = strings.TrimLeft(after, " \t\r\n")
	}
	if rest == "" {
		return false
	}
	if b[1] == '7' {
		return strings.HasPrefix(rest, "WIDTH ") || strings.HasPrefix(rest, "HEIGHT ") || strings.HasPrefix(rest, "DEPTH ")
	}
	return rest[0] >= '0' && rest[0] <= '9'
}

// verifyOutput validates the full staged output structure before publication.
// Plain text checks only non-empty content; partial mid-stream text truncation is not
// independently detectable from stdout alone.
func verifyOutput(format Format, r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return &RuntimeError{Err: err}
	}
	if len(data) == 0 {
		return &RuntimeError{Err: fmt.Errorf("empty %s output", format)}
	}
	switch format {
	case FormatText:
		if len(bytes.TrimSpace(data)) == 0 {
			return &RuntimeError{Err: fmt.Errorf("blank text output")}
		}
		return nil
	case FormatHOCR:
		return verifyHOCR(data)
	case FormatALTO:
		return verifyALTO(data)
	case FormatTSV:
		return verifyTSV(data)
	case FormatPDF:
		return verifyPDF(data)
	default:
		return &RuntimeError{Err: fmt.Errorf("unknown format %s", format)}
	}
}

func verifyHOCR(data []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var root string
	var hasPage bool
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return &RuntimeError{Err: fmt.Errorf("malformed hOCR XML: %w", err)}
		}
		if se, ok := tok.(xml.StartElement); ok {
			if root == "" {
				root = se.Name.Local
			}
			for _, attr := range se.Attr {
				if attr.Name.Local == "class" && strings.Contains(attr.Value, "ocr_page") {
					hasPage = true
				}
			}
		}
	}
	if root != "html" || !hasPage {
		return &RuntimeError{Err: fmt.Errorf("incomplete hOCR document")}
	}
	return nil
}

func verifyALTO(data []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var root string
	var hasLayout, hasPage bool
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return &RuntimeError{Err: fmt.Errorf("malformed ALTO XML: %w", err)}
		}
		if se, ok := tok.(xml.StartElement); ok {
			if root == "" {
				root = se.Name.Local
			}
			switch se.Name.Local {
			case "Layout":
				hasLayout = true
			case "Page":
				hasPage = true
			}
		}
	}
	if root != "alto" || !hasLayout || !hasPage {
		return &RuntimeError{Err: fmt.Errorf("incomplete ALTO document")}
	}
	return nil
}

func verifyTSV(data []byte) error {
	text := strings.TrimRight(string(data), "\r\n")
	lines := strings.Split(text, "\n")
	if len(lines) < 2 || strings.TrimRight(lines[0], "\r") != tsvHeader {
		return &RuntimeError{Err: fmt.Errorf("incomplete TSV output")}
	}
	for _, raw := range lines[1:] {
		cols := strings.Split(strings.TrimRight(raw, "\r"), "\t")
		if len(cols) != 12 {
			return &RuntimeError{Err: fmt.Errorf("malformed TSV row: expected 12 columns, got %d", len(cols))}
		}
		for i := range 10 {
			if _, err := strconv.Atoi(cols[i]); err != nil {
				return &RuntimeError{Err: fmt.Errorf("invalid TSV integer column %d", i)}
			}
		}
		if _, err := strconv.ParseFloat(cols[10], 64); err != nil {
			return &RuntimeError{Err: fmt.Errorf("invalid TSV confidence value")}
		}
	}
	return nil
}

func verifyPDF(data []byte) error {
	trimmed := bytes.TrimRight(data, " \r\n\t")
	if !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.HasSuffix(trimmed, []byte("%%EOF")) {
		return &RuntimeError{Err: fmt.Errorf("truncated PDF output")}
	}
	for _, marker := range [][]byte{[]byte("/Type /Catalog"), []byte("/Type /Page"), []byte("trailer"), []byte("startxref")} {
		if !bytes.Contains(data, marker) {
			return &RuntimeError{Err: fmt.Errorf("incomplete PDF structure: missing %s", string(marker))}
		}
	}
	idx := bytes.LastIndex(trimmed, []byte("startxref"))
	after := strings.TrimSpace(string(trimmed[idx+len("startxref") : len(trimmed)-len("%%EOF")]))
	xrefOff, err := strconv.Atoi(after)
	if err != nil || xrefOff <= 0 || xrefOff+4 > len(data) || !bytes.HasPrefix(data[xrefOff:], []byte("xref")) {
		return &RuntimeError{Err: fmt.Errorf("invalid PDF startxref offset")}
	}
	return nil
}
