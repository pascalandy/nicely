package qpdf

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestLiveJSONSchemaFailure(t *testing.T) {
	l := newLive(t)
	for _, mode := range []string{"none", "inline", "file"} {
		dest := l.path("schema-" + mode)
		flag := "--output"
		if mode == "file" {
			flag = "--output-dir"
		}
		args := []string{"qpdf", "pdf", "write", "--input", l.path("source.pdf"), flag, dest, "--export-json", "--test-json-schema", "--json-stream-data", mode}
		l.call(0, append(args, "--dry-run")...)
		data := l.failure("QPDF_FAILED", 1, args...)
		if !bytes.Contains(data, []byte("didn't create JSON that complies with its own rules")) {
			t.Fatal("schema failure diagnostic was lost")
		}
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Fatal("JSON that failed its requested schema test was published")
		}
	}
}

func TestLiveWarningOnlyCheck(t *testing.T) {
	l := newLive(t)
	source := l.file("warning-only.pdf", buildPDF([]string{
		"<< /Type /Catalog /Pages 2 0 R /Extra 5 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << >> /Contents 4 0 R >>", pdfStream("q Q\n", ""), pdfStream("not flate", "/Filter /FlateDecode"),
	}))
	args := []string{"qpdf", "pdf", "write", "--input", source, "--output", l.path("warning-output.pdf")}
	data := l.failure("QPDF_WARNINGS", 1, args...)
	if !bytes.Contains(data, []byte("--warning-exit-0")) {
		t.Fatal("warning-only verification did not name the flag that allows warnings")
	}
	if _, err := os.Stat(l.path("warning-output.pdf")); !os.IsNotExist(err) {
		t.Fatal("warnings were published without consent")
	}
	allowed := append(args[:len(args):len(args)], "--warning-exit-0")
	result := l.call(0, allowed...)
	var answer struct {
		Diagnostics string `json:"diagnostics"`
	}
	if json.Unmarshal(result, &answer) != nil || !bytes.Contains([]byte(answer.Diagnostics), []byte("WARNING:")) {
		t.Fatal("allowed verification warning was not reported")
	}
	l.count(l.path("warning-output.pdf"), 1)
	answer.Diagnostics = ""
	quiet := l.call(0, append(allowed, "--no-warn", "--force")...)
	if json.Unmarshal(quiet, &answer) != nil || answer.Diagnostics != "" {
		t.Fatal("no-warn did not silence verification warnings")
	}
}
