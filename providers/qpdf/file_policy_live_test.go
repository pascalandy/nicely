package qpdf

import (
	"bytes"
	"testing"
)

func TestLivePageFilePolicy(t *testing.T) {
	l := newLive(t)
	// File lifetime controls intentionally preserve the document. Exercise both
	// policies above the selected threshold with distinct source files.
	rows := []map[string]string{}
	for _, name := range []string{"one.pdf", "two.pdf", "three.pdf"} {
		rows = append(rows, map[string]string{"file": l.file(name, fixturePDF()), "range": "1"})
	}
	sources := l.jsonFile("file-policy.json", rows)
	for _, policy := range []string{"y", "n"} {
		file := l.write("policy-"+policy+".pdf", "--pages-file", sources, "--keep-files-open", policy, "--keep-files-open-threshold", "1")
		l.count(file, 3)
		angles, _ := pdfStructure(l, file)
		if len(angles) != 3 || angles[0] != 90 || angles[1] != 90 || angles[2] != 90 {
			t.Fatal("file policy lost one of the three sources")
		}
	}
	// The threshold policy alone uses automatic handle management.
	automatic := l.write("policy-auto.pdf", "--pages-file", sources, "--keep-files-open-threshold", "1")
	if !bytes.Equal(l.content(automatic, "filtered"), bytes.Repeat([]byte("q\nQ\n"), 100)) {
		t.Fatal("automatic file policy changed content")
	}
}
