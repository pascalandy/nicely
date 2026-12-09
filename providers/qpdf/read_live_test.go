package qpdf

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestLiveReadJobs(t *testing.T) {
	l := newLive(t)
	source := l.path("source.pdf")
	l.count(source, 3)
	for _, row := range []struct{ verb, expected string }{{"check", "No syntax or stream encoding errors found"}, {"linearization", "not linearized"}, {"pages", "page 3:"}, {"xref", "1/0: uncompressed; offset ="}, {"encryption", "File is not encrypted"}} {
		verb := row.verb
		t.Run(verb, func(t *testing.T) {
			l := l
			l.t = t
			data := l.call(0, "qpdf", "pdf", verb, "--input", source)
			if !bytes.Contains(data, []byte(row.expected)) || (verb == "encryption" && !bytes.Equal(bytes.TrimSpace(data), []byte(row.expected))) {
				t.Fatalf("unexpected %s diagnostic: %s", verb, data)
			}
		})
	}
	for _, verb := range []string{"encrypted", "password"} {
		data := l.call(0, "qpdf", "pdf", verb, "--input", source)
		var result struct {
			Encrypted bool `json:"encrypted"`
			Required  bool `json:"requires_password"`
		}
		if json.Unmarshal(data, &result) != nil || result.Encrypted || result.Required {
			t.Fatalf("wrong status %s", data)
		}
	}
	data := l.call(0, "qpdf", "pdf", "inspect", "--input", source, "--validate-schema")
	var result struct {
		SchemaValidated bool `json:"schema_validated"`
		Document        struct {
			Version int               `json:"version"`
			Pages   []json.RawMessage `json:"pages"`
		} `json:"document"`
	}
	if json.Unmarshal(data, &result) != nil || !result.SchemaValidated || result.Document.Version != 2 || len(result.Document.Pages) != 3 {
		t.Fatalf("wrong JSON %s", data)
	}
	object := l.call(0, "qpdf", "pdf", "object", "--input", source, "--object", "trailer")
	if !bytes.Contains(object, []byte("/Root")) {
		t.Fatalf("wrong trailer %s", object)
	}
	for _, mode := range []string{"raw", "filtered"} {
		stream := l.call(0, "qpdf", "pdf", "object", "--input", source, "--object", "6", "--stream", mode)
		if !bytes.Equal(stream, bytes.Repeat([]byte("q\nQ\n"), 100)) {
			t.Fatalf("wrong stream %q", stream)
		}
	}
	images := l.call(0, "qpdf", "pdf", "pages", "--input", source, "--with-images")
	if !bytes.Contains(images, []byte("/Im1:")) {
		t.Fatalf("wrong pages %s", images)
	}
	linear := l.write("linear.pdf", "--linearize")
	hints := l.call(0, "qpdf", "pdf", "hints", "--input", linear)
	if !bytes.Contains(hints, []byte("linearization data:")) {
		t.Fatalf("wrong hints %s", hints)
	}
}
