package qpdf

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func (l live) imageBytes(file string) []byte {
	l.t.Helper()
	data := l.call(0, "qpdf", "pdf", "inspect", "--input", file, "--key", "qpdf")
	var result struct {
		Document struct {
			Objects []json.RawMessage `json:"qpdf"`
		} `json:"document"`
	}
	if json.Unmarshal(data, &result) != nil || len(result.Document.Objects) != 2 {
		l.t.Fatal("missing image object table")
	}
	var objects map[string]struct {
		Stream *struct {
			Dict struct {
				Subtype string `json:"/Subtype"`
				Filter  string `json:"/Filter"`
			} `json:"dict"`
		} `json:"stream"`
	}
	if json.Unmarshal(result.Document.Objects[1], &objects) != nil {
		l.t.Fatal("bad image object table")
	}
	for key, obj := range objects {
		if obj.Stream != nil && obj.Stream.Dict.Subtype == "/Image" && obj.Stream.Dict.Filter == "/DCTDecode" {
			return l.call(0, "qpdf", "pdf", "object", "--input", file, "--object", strings.Fields(strings.TrimPrefix(key, "obj:"))[0], "--stream", "raw")
		}
	}
	l.t.Fatal("no JPEG image")
	return nil
}

func TestLiveImageControls(t *testing.T) {
	l := newLive(t)
	pixels := make([]byte, 0, 7500)
	for y := range 50 {
		for x := range 50 {
			pixels = append(pixels, byte(x*5), byte(y*5), byte((x+y)*2))
		}
	}
	pixels[len(pixels)-1] = 10
	contents := "q\nBI /W 50 /H 50 /CS /RGB /BPC 8 ID " + string(pixels) + "EI\nQ\n"
	input := l.file("inline.pdf", smallPDF(pdfStream(contents, ""), ""))
	options := []string{"--optimize-images", "--ii-min-bytes", "0", "--oi-min-width", "0", "--oi-min-height", "0", "--oi-min-area", "0"}
	low := l.from(input, "low-quality.pdf", append(options, "--jpeg-quality", "10")...)
	high := l.from(input, "high-quality.pdf", append(options, "--jpeg-quality", "95")...)
	if len(l.imageBytes(low)) >= len(l.imageBytes(high)) {
		t.Fatal("JPEG quality did not affect encoded image size")
	}
	kept := l.from(input, "inline-kept.pdf", append(options, "--keep-inline-images")...)
	if !bytes.Contains(l.content(kept, "filtered"), []byte("BI")) || bytes.Contains(l.content(low, "filtered"), []byte("BI")) {
		t.Fatal("inline-image preservation did not distinguish optimization")
	}
}
