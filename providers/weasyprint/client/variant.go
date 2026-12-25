package client

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path/filepath"
	"strings"
)

// variant is what a PDF file of one --pdf-variant holds, as sources/weasyprint-variant-experiments.txt shows.
// declares joins the standard, the part, and the conformance of its metadata.
type variant struct {
	version, declares string
	tagged            bool
}

// variants lacks debug, which fails on every page in version 70.0.
var variants = map[string]variant{
	"":         {"1.7", "", false},
	"pdf/a-1a": {"1.4", "pdfa 1 A", true},
	"pdf/a-1b": {"1.4", "pdfa 1 B", false},
	"pdf/a-2a": {"1.7", "pdfa 2 A", true},
	"pdf/a-2b": {"1.7", "pdfa 2 B", false},
	"pdf/a-2u": {"1.7", "pdfa 2 U", false},
	"pdf/a-3a": {"1.7", "pdfa 3 A", true},
	"pdf/a-3b": {"1.7", "pdfa 3 B", false},
	"pdf/a-3u": {"1.7", "pdfa 3 U", false},
	"pdf/a-4e": {"2.0", "pdfa 4 E", false},
	"pdf/a-4f": {"2.0", "pdfa 4 F", false},
	"pdf/a-4u": {"2.0", "pdfa 4 U", false},
	"pdf/ua-1": {"1.7", "pdfua 1", true},
	"pdf/ua-2": {"2.0", "pdfua 2 PDF/UA-2", true},
	"pdf/x-1a": {"1.4", "pdfx PDF/X-1a:2003", false},
	"pdf/x-3":  {"1.4", "pdfx PDF/X-3:2003", false},
	"pdf/x-4":  {"1.6", "pdfx PDF/X-4", false},
	"pdf/x-5g": {"1.6", "pdfx PDF/X-5g", false},
}

// attaches reports whether weasyprint keeps the attachment. PDF/A-1 drops each one, and PDF/A-2 each one but a PDF file.
func (v variant) attaches(path string) bool {
	switch {
	case strings.HasPrefix(v.declares, "pdfa 1 "):
		return false
	case strings.HasPrefix(v.declares, "pdfa 2 "):
		return strings.EqualFold(filepath.Ext(path), ".pdf")
	}
	return true
}

var standards = map[string]string{
	"http://www.aiim.org/pdfa/ns/id/":  "pdfa",
	"http://www.aiim.org/pdfua/ns/id/": "pdfua",
	"http://www.npes.org/pdfx/ns/id/":  "pdfx",
}

// readMetadata returns the variant that the XMP metadata of a PDF file declares.
func readMetadata(raw []byte) (string, error) {
	var parts []string
	decoder := xml.NewDecoder(bytes.NewReader(raw))
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return strings.Join(parts, " "), nil
		}
		if err != nil {
			return "", err
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		for _, a := range start.Attr {
			standard := standards[a.Name.Space]
			switch {
			// The metadata of PDF/X names the variant in an element instead.
			case standard == "" || standard == "pdfx":
			case a.Name.Local == "part":
				parts = append(parts, standard, a.Value)
			case a.Name.Local == "conformance":
				parts = append(parts, a.Value)
			}
		}
		if standards[start.Name.Space] == "pdfx" && start.Name.Local == "GTS_PDFXVersion" {
			var text string
			if err := decoder.DecodeElement(&text, &start); err != nil {
				return "", err
			}
			parts = append(parts, "pdfx", text)
		}
	}
}
