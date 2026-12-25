package client

import (
	"bytes"
	"compress/zlib"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
)

var (
	errPDF        = errors.New("malformed PDF file")
	errPostScript = errors.New("malformed PostScript file")
	errSVG        = errors.New("malformed SVG file")
)

var (
	objectStart = regexp.MustCompile(`^([0-9]+) 0 obj\n`)
	streamStart = regexp.MustCompile(`^<<[^\x00-\x08\x80-\xff]*?>>\nstream\n`)
	streamEnd   = []byte("\nendstream\nendobj\n")
	objectEnd   = []byte("endobj\n")
	pageCount   = regexp.MustCompile(`<< /Type /Pages\n\s+/Kids \[[ 0-9R\n]*\]\n\s+/Count ([0-9]+)\n`)
	pageBox     = regexp.MustCompile(`<< /Type /Page %[ 0-9]+\n\s+/Parent [0-9]+ 0 R\n\s+/MediaBox \[ 0 0 ([0-9.]+) ([0-9.]+) \]\n`)
)

// parsePDF walks over each object of a cairo PDF file up to its cross-reference section, without a gap.
// It inflates each compressed stream, and reads the pages from the plain objects and the object streams.
func parsePDF(raw []byte, format string) (drawing, error) {
	d := drawing{Unit: "pt"}
	version := "1.7"
	if format != "pdf" {
		version = format[len("pdf"):]
	}
	at := bytes.LastIndex(raw, []byte("startxref\n"))
	body, found := bytes.CutPrefix(raw, []byte("%PDF-"+version+"\n%\xb5\xed\xae\xfb\n"))
	if !found || at < 0 {
		return d, errPDF
	}
	var start int
	if _, err := fmt.Sscanf(string(raw[at:]), "startxref\n%d\n", &start); err != nil || !only(raw[at:], fmt.Sprintf("startxref\n%d\n%%%%EOF\n", start)) {
		return d, errPDF
	}
	body = body[:len(body)-(len(raw)-at)]
	var objects []byte
	for len(body) > 0 {
		offset := at - len(body)
		if offset == start && bytes.HasPrefix(body, []byte("xref\n0 ")) {
			if !bytes.Contains(body, []byte("\ntrailer\n<< /Size ")) || !bytes.HasSuffix(body, []byte("\n>>\n")) {
				return d, errPDF
			}
			break
		}
		head := objectStart.Find(body)
		if head == nil {
			return d, errPDF
		}
		text, rest, err := pdfObject(body[len(head):])
		if err != nil {
			return d, err
		}
		if offset == start && len(rest) > 0 || offset > start {
			return d, errPDF
		}
		objects, body = append(append(objects, text...), '\n'), rest
	}
	count := pageCount.FindSubmatch(objects)
	for _, box := range pageBox.FindAllSubmatch(objects, -1) {
		width, errW := strconv.ParseFloat(string(box[1]), 64)
		height, errH := strconv.ParseFloat(string(box[2]), 64)
		if errW != nil || errH != nil {
			return d, errPDF
		}
		d.sizes = append(d.sizes, [2]float64{width, height})
	}
	if count == nil || string(count[1]) != strconv.Itoa(len(d.sizes)) {
		return d, errPDF
	}
	return d, nil
}

// pdfObject returns the text of one object, and the bytes after it. The text of a stream is its content
// for an object stream, and its dictionary otherwise.
func pdfObject(body []byte) ([]byte, []byte, error) {
	head := streamStart.Find(body)
	// A dictionary before the next endobj belongs to this object.
	if plain := bytes.Index(body, objectEnd); head == nil || plain >= 0 && plain < len(head) {
		if plain < 0 {
			return nil, nil, errPDF
		}
		return body[:plain], body[plain+len(objectEnd):], nil
	}
	data := body[len(head):]
	// Binary data can hold the end mark by chance, so an object, the table, or nothing must follow it.
	for from := 0; ; {
		n := bytes.Index(data[from:], streamEnd)
		if n < 0 {
			return nil, nil, errPDF
		}
		end := from + n
		rest := data[end+len(streamEnd):]
		if from = end + 1; len(rest) > 0 && !objectStart.Match(rest) && !bytes.HasPrefix(rest, []byte("xref\n0 ")) {
			continue
		}
		if !bytes.Contains(head, []byte("/Filter /FlateDecode")) {
			return head, rest, nil
		}
		source := bytes.NewReader(data[:end])
		inflated, err := zlib.NewReader(source)
		if err != nil {
			return nil, nil, errPDF
		}
		if !bytes.HasPrefix(head, []byte("<< /Type /ObjStm\n")) {
			_, err = io.Copy(io.Discard, inflated)
			return head, rest, err
		}
		text, err := io.ReadAll(inflated)
		return text, rest, err
	}
}

var (
	pageSize = regexp.MustCompile(`^([0-9]+) ([0-9]+) cairo_set_page_size$`)
	drawnBox = regexp.MustCompile(`(?m)^%%BoundingBox: (-?[0-9]+) (-?[0-9]+) (-?[0-9]+) (-?[0-9]+)$`)
)

// parsePostScript reads the structure comments of a cairo file. An EPS file gives the box around its drawing,
// and a PostScript file sets the size of each page. Its paper names are not exact, so they are not read.
func parsePostScript(raw []byte, eps bool) (drawing, error) {
	d := drawing{Unit: "pt"}
	first := "%!PS-Adobe-3.0\n"
	if eps {
		first = "%!PS-Adobe-3.0 EPSF-3.0\n"
	}
	header, _, found := bytes.Cut(raw, []byte("\n%%EndComments\n"))
	if !found || !bytes.HasPrefix(raw, []byte(first)) || !bytes.HasSuffix(raw, []byte("\n%%Trailer\nend\n%%EOF\n")) && !bytes.HasSuffix(raw, []byte("\n%%Trailer\n%%EOF\n")) {
		return d, errPostScript
	}
	pages := 0
	for line := range bytes.Lines(raw) {
		line = bytes.TrimSuffix(line, []byte("\n"))
		if bytes.HasPrefix(line, []byte("%%Page: ")) {
			pages++
			if !only(line, fmt.Sprintf("%%%%Page: %d %d", pages, pages)) {
				return d, errPostScript
			}
		}
		if m := pageSize.FindSubmatch(line); m != nil && !eps {
			d.sizes = append(d.sizes, [2]float64{whole(m[1]), whole(m[2])})
		}
	}
	if eps {
		box := drawnBox.FindSubmatch(header)
		if box == nil {
			return d, errPostScript
		}
		d.sizes = [][2]float64{{whole(box[3]) - whole(box[1]), whole(box[4]) - whole(box[2])}}
	}
	if len(d.sizes) != pages || !bytes.Contains(header, fmt.Appendf(nil, "\n%%%%Pages: %d\n", pages)) {
		return d, errPostScript
	}
	return d, nil
}

// only reports whether the text is the whole rest of a file.
func only(rest []byte, text string) bool { return bytes.Equal(rest, []byte(text)) }

// whole reads digits that a pattern already checked.
func whole(text []byte) float64 {
	n, _ := strconv.ParseFloat(string(text), 64)
	return n
}

// parseSVG reads an SVG file whole, and counts the elements inside its root.
func parseSVG(raw []byte) (drawing, error) {
	var d drawing
	if !bytes.HasSuffix(raw, []byte("\n</svg>\n")) {
		return d, errSVG
	}
	decoder := xml.NewDecoder(bytes.NewReader(raw))
	depth := 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return d, err
		}
		switch t := token.(type) {
		case xml.EndElement:
			depth--
		case xml.StartElement:
			depth++
			if depth > 1 {
				d.Elements++
				continue
			}
			if d.sizes != nil || t.Name.Local != "svg" {
				return d, errSVG
			}
			size, err := svgSize(&d, t.Attr)
			if err != nil {
				return d, err
			}
			d.sizes = [][2]float64{size}
		}
	}
	if d.sizes == nil {
		return d, errSVG
	}
	return d, nil
}

// svgSize reads the width and height of the root, which share one unit.
func svgSize(d *drawing, attributes []xml.Attr) ([2]float64, error) {
	var size [2]float64
	for i, name := range []string{"width", "height"} {
		var parts []string
		for _, a := range attributes {
			if a.Name.Local == name {
				parts = lengthForm.FindStringSubmatch(a.Value)
			}
		}
		if parts == nil {
			return size, errSVG
		}
		unit := parts[2]
		if unit == "" {
			unit = "px"
		}
		if i == 1 && unit != d.Unit {
			return size, errSVG
		}
		d.Unit, size[i] = unit, whole([]byte(parts[1]))
	}
	return size, nil
}
