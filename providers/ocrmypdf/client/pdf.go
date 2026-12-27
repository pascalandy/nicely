package client

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
)

// OCRmyPDF writes either a classic cross-reference table or a PDF stream.
func validPDF(raw []byte) bool {
	if !bytes.HasPrefix(raw, []byte("%PDF-")) {
		return false
	}
	index := bytes.LastIndex(raw, []byte("startxref"))
	if index < 8 {
		return false
	}
	tail := bytes.Fields(raw[index:])
	if len(tail) != 3 || string(tail[2]) != "%%EOF" {
		return false
	}
	offset, err := strconv.Atoi(string(tail[1]))
	if err != nil || offset < 8 || offset >= index {
		return false
	}
	table := raw[offset:index]
	return bytes.HasPrefix(table, []byte("xref")) || bytes.Contains(table, []byte("/XRef"))
}

// Inspect the XMP emitted by OCRmyPDF. A PDF/A identifier describes the
// writer's claim, not an independent conformance audit.
func inspectXMP(raw []byte, flags map[string]string) (int, int, error) {
	start := bytes.LastIndex(raw, []byte("<rdf:RDF"))
	end := bytes.LastIndex(raw, []byte("</rdf:RDF>"))
	fields := map[string]string{"title": "title", "creator": "author", "description": "subject", "Keywords": "keywords"}
	found := map[string]bool{}
	part := 0
	if start >= 0 && end > start {
		dec := xml.NewDecoder(bytes.NewReader(raw[start : end+len("</rdf:RDF>")]))
		var field string
		for {
			tok, err := dec.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return 0, 0, err
			}
			switch v := tok.(type) {
			case xml.StartElement:
				if _, ok := fields[v.Name.Local]; ok || v.Name.Local == "part" {
					field = v.Name.Local
				}
			case xml.EndElement:
				if v.Name.Local == field {
					field = ""
				}
			case xml.CharData:
				if field == "part" {
					part, _ = strconv.Atoi(strings.TrimSpace(string(v)))
				}
				if k := fields[field]; k != "" && flags[k] != "" && string(v) == flags[k] {
					found[k] = true
				}
			}
		}
	}
	for _, k := range fields {
		if flags[k] != "" && !found[k] {
			return 0, 0, errors.New("missing document metadata")
		}
	}
	if format := flags["output-type"]; strings.HasPrefix(format, "pdfa") {
		if format == "pdfa" {
			format = "pdfa-2"
		}
		if format != "pdfa-"+strconv.Itoa(part) {
			return 0, 0, errors.New("unexpected PDF/A identifier")
		}
	}
	return part, len(found), nil
}
