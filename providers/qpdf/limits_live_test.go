package qpdf

import (
	"bytes"
	"encoding/ascii85"
	"strings"
	"testing"
)

func limitsPDF(value string) []byte {
	return buildPDF([]string{"<< /Type /Catalog /Pages 2 0 R /Test 5 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << >> /Contents 4 0 R >>", pdfStream("q Q\n", ""), value})
}

func TestLiveParserLimits(t *testing.T) {
	l := newLive(t)
	for _, row := range []struct {
		flag, value string
		damaged     bool
	}{{"parser-max-container-size", "[" + strings.Repeat("(x) ", 20) + "]", false}, {"parser-max-container-size-damaged", "[" + strings.Repeat("(x) ", 20) + "]", true}, {"parser-max-errors", "[x x x x]", false}, {"parser-max-nesting", "[[[[1]]]]", false}} {
		t.Run(row.flag, func(t *testing.T) {
			l := l
			l.t = t
			data := limitsPDF(row.value)
			if row.damaged {
				data = bytes.Replace(data, []byte("startxref\n"), []byte("startxref\n999999"), 1)
			}
			source := l.file(row.flag+".pdf", data)
			result := l.failure("QPDF_WARNINGS", 1, "qpdf", "pdf", "write", "--input", source, "--output", l.path(row.flag+"-out.pdf"), "--"+row.flag, "1")
			marker := row.flag
			if row.damaged {
				marker = "parser-max-container-size"
			}
			if !bytes.Contains(result, []byte("limits error("+marker+")")) {
				t.Fatalf("limit was not applied: %s", result)
			}
		})
	}
}

func filterPDF(count int) []byte {
	raw := []byte("q Q\n")
	for range count {
		encoded := make([]byte, ascii85.MaxEncodedLen(len(raw)))
		n := ascii85.Encode(encoded, raw)
		raw = append(encoded[:n], []byte("~>")...)
	}
	return smallPDF(pdfStream(string(raw), "/Filter ["+strings.Repeat("/ASCII85Decode ", count)+"]"), "")
}

func TestLiveFilterLimits(t *testing.T) {
	l := newLive(t)
	many := l.file("many-filters.pdf", filterPDF(26))
	limited := l.failure("QPDF_WARNINGS", 1, "qpdf", "pdf", "write", "--input", many, "--output", l.path("filters-default.pdf"), "--stream-data", "uncompress")
	if !bytes.Contains(limited, []byte("max-stream-filters")) {
		t.Fatal("default filter limit was not reached")
	}
	unlimited := l.from(many, "filters-unlimited.pdf", "--no-default-limits", "--stream-data", "uncompress")
	if !bytes.Equal(l.content(unlimited, "raw"), []byte("q Q\n")) {
		t.Fatal("no-default-limits did not permit decoding 26 filters")
	}
	two := l.file("two-filters.pdf", filterPDF(2))
	data := l.failure("QPDF_WARNINGS", 1, "qpdf", "pdf", "write", "--input", two, "--output", l.path("filters-one.pdf"), "--max-stream-filters", "1", "--stream-data", "uncompress")
	if !bytes.Contains(data, []byte("max-stream-filters")) {
		t.Fatal("explicit stream filter limit was not applied")
	}
	decoded := l.from(two, "filters-two.pdf", "--max-stream-filters", "2", "--stream-data", "uncompress")
	if !bytes.Equal(l.content(decoded, "raw"), []byte("q Q\n")) {
		t.Fatal("explicit stream filter bound rejected two filters")
	}
}
