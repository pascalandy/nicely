package client

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
)

// page describes one drawing. A format that does not show a value leaves it 0.
type page struct {
	width, height         float64
	shapes, lines, curves int
}

var errPDF = errors.New("malformed PDF file")

// pdfObject returns the bytes from the content of object n, through the cross-reference table.
func pdfObject(raw, table []byte, n int) ([]byte, error) {
	var offset int
	if n < 1 || 20*(n+1) > len(table) {
		return nil, errPDF
	}
	if _, err := fmt.Sscanf(string(table[20*n:20*(n+1)]), "%d 00000 n", &offset); err != nil || offset < 0 || offset > len(raw) {
		return nil, errPDF
	}
	body, found := bytes.CutPrefix(raw[offset:], fmt.Appendf(nil, "%d 0 obj\n", n))
	if !found {
		return nil, errPDF
	}
	return body, nil
}

// parsePDF reads each page of a potrace PDF file, and decodes each content stream whole.
func parsePDF(raw []byte) ([]page, error) {
	at := bytes.LastIndex(raw, []byte("startxref\n"))
	if !bytes.HasPrefix(raw, []byte("%PDF-1.")) || at < 0 {
		return nil, errPDF
	}
	var start, size, pages, count int
	if _, err := fmt.Sscanf(string(raw[at:]), "startxref\n%d\n", &start); err != nil || start < 0 || start > at {
		return nil, errPDF
	}
	if string(raw[at:]) != fmt.Sprintf("startxref\n%d\n%%%%EOF\n", start) {
		return nil, errPDF
	}
	head, table, found := bytes.Cut(raw[start:at], []byte(" \n"))
	if !found {
		return nil, errPDF
	}
	if _, err := fmt.Sscanf(string(head), "xref\n0 %d\n", &size); err != nil {
		return nil, errPDF
	}
	table = append([]byte("0000000000 65535 f \n"), table...)
	if size < 1 || 20*size > len(table) || !bytes.HasPrefix(table[20*size:], []byte("trailer\n")) {
		return nil, errPDF
	}
	table = table[:20*size]
	root, err := pdfObject(raw, table, 1)
	if err != nil {
		return nil, err
	}
	if _, err := fmt.Sscanf(string(root[:min(80, len(root))]), "<</Type/Catalog/Pages %d 0 R>>", &pages); err != nil {
		return nil, errPDF
	}
	tree, err := pdfObject(raw, table, pages)
	if err != nil {
		return nil, err
	}
	kids, _, found := bytes.Cut(tree, []byte("\n]>>\nendobj\n"))
	lines := bytes.Split(kids, []byte("\n"))
	if _, err := fmt.Sscanf(string(lines[0]), "<</Type/Pages/Count %d/Kids[", &count); err != nil || !found || count != len(lines)-1 {
		return nil, errPDF
	}
	list := make([]page, count)
	for i, line := range lines[1:] {
		var kid int
		if _, err := fmt.Sscanf(string(line), "%d 0 R", &kid); err != nil {
			return nil, errPDF
		}
		if list[i], err = pdfPage(raw, table, kid); err != nil {
			return nil, err
		}
	}
	return list, nil
}

func pdfPage(raw, table []byte, kid int) (page, error) {
	var p page
	var parent, contents, length int
	body, err := pdfObject(raw, table, kid)
	if err != nil {
		return p, err
	}
	const form = "<</Type/Page/Parent %d 0 R/Resources<</ProcSet[/PDF]>>/MediaBox[0 0 %f %f]/Contents %d 0 R>>"
	if _, err := fmt.Sscanf(string(body[:min(250, len(body))]), form, &parent, &p.width, &p.height, &contents); err != nil {
		return p, errPDF
	}
	if body, err = pdfObject(raw, table, contents); err != nil {
		return p, err
	}
	head, data, found := bytes.Cut(body, []byte("\nstream\n"))
	head, compressed := bytes.CutPrefix(head, []byte("<</Filter/FlateDecode"))
	if !compressed {
		head = bytes.TrimPrefix(head, []byte("<<"))
	}
	var ref int
	if _, err := fmt.Sscanf(string(head), "/Length %d 0 R>>", &ref); err != nil || !found {
		return p, errPDF
	}
	if body, err = pdfObject(raw, table, ref); err != nil {
		return p, err
	}
	if _, err := fmt.Sscanf(string(body[:min(30, len(body))]), "%d", &length); err != nil || length < 0 || length > len(data) {
		return p, errPDF
	}
	if !bytes.HasPrefix(bytes.TrimPrefix(data[length:], []byte("\n")), []byte("endstream\nendobj\n")) {
		return p, errPDF
	}
	data = data[:length]
	if compressed {
		r, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			return p, err
		}
		if data, err = io.ReadAll(r); err != nil {
			return p, err
		}
	}
	closed := 0
	for line := range bytes.Lines(data) {
		words := bytes.Fields(line)
		if len(words) == 0 {
			continue
		}
		switch string(words[len(words)-1]) {
		case "m":
			p.shapes++
		case "l":
			p.lines++
		case "c":
			p.curves++
		case "h":
			closed++
		}
	}
	if closed != p.shapes {
		return p, errPDF
	}
	return p, nil
}
