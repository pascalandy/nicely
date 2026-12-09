package qpdf

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

func buildPDF(objects []string) []byte {
	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n")
	offsets := []int{0}
	for i, object := range objects {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, offset := range offsets[1:] {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info 11 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	return out.Bytes()
}

func smallPDF(contents, extra string) []byte {
	return buildPDF([]string{
		"<< /Type /Catalog /Pages 2 0 R " + extra + " >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << >> /Contents 4 0 R >>",
		contents,
	})
}

func (l live) from(input, name string, options ...string) string {
	l.t.Helper()
	args := []string{"qpdf", "pdf", "write", "--input", input, "--output", l.path(name)}
	args = append(args, options...)
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	return l.path(name)
}

func (l live) body(file string) []byte {
	l.t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		l.t.Fatal(err)
	}
	return data
}

func (l live) content(file, mode string) []byte {
	l.t.Helper()
	data := l.call(0, "qpdf", "pdf", "inspect", "--input", file, "--key", "pages")
	var answer struct {
		Document struct {
			Pages []struct {
				Contents []string `json:"contents"`
			} `json:"pages"`
		} `json:"document"`
	}
	if json.Unmarshal(data, &answer) != nil || len(answer.Document.Pages) == 0 || len(answer.Document.Pages[0].Contents) == 0 {
		l.t.Fatal("missing first content stream")
	}
	object := strings.Fields(answer.Document.Pages[0].Contents[0])[0]
	return l.call(0, "qpdf", "pdf", "object", "--input", file, "--object", object, "--stream", mode)
}
