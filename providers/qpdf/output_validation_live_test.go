package qpdf

import (
	"bytes"
	"os"
	"testing"
)

func TestLiveOutputValidation(t *testing.T) {
	l := newLive(t)
	input := l.file("badstream.pdf", smallPDF(pdfStream("not flate", "/Filter /FlateDecode"), ""))
	for _, extra := range [][]string{nil, {"--warning-exit-0"}} {
		args := append([]string{"qpdf", "pdf", "write", "--input", input, "--output", l.path("invalid.pdf")}, extra...)
		data := l.failure("QPDF_INVALID_OUTPUT", 1, args...)
		if !bytes.Contains(data, []byte("decoding stream")) {
			t.Fatalf("validation diagnostic was lost: %s", data)
		}
		if _, err := os.Stat(l.path("invalid.pdf")); !os.IsNotExist(err) {
			t.Fatal("invalid output was published")
		}
	}
	report := l.failure("QPDF_FAILED", 1, "qpdf", "pdf", "check", "--input", input)
	if !bytes.Contains(report, []byte("page 1")) || !bytes.Contains(report, []byte("decoding stream")) {
		t.Fatal("failed check lost its report")
	}
	payload := l.file("large.bin", bytes.Repeat([]byte("x"), 17_000_000))
	rows := l.jsonFile("large.json", []map[string]string{{"file": payload, "key": "large"}})
	attached := l.write("large.pdf", "--attachments-file", rows)
	l.call(0, "qpdf", "attachment", "extract", "--input", attached, "--key", "large", "--output", l.path("large-out.bin"))
	if !bytes.Equal(l.body(l.path("large-out.bin")), l.body(payload)) {
		t.Fatal("large attachment did not round trip")
	}
}
