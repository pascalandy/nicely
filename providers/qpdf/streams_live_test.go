package qpdf

import (
	"bytes"
	"testing"
)

func TestLiveStreamControls(t *testing.T) {
	l := newLive(t)
	original := bytes.Repeat([]byte("q 1 0 0 1 0 0 cm Q\n"), 10000)
	source := l.file("stream-source.pdf", smallPDF(pdfStream(string(original), ""), ""))
	uncompressed := l.from(source, "plain.pdf", "--compress-streams", "n", "--decode-level", "none", "--stream-data", "preserve")
	if !bytes.Equal(l.content(uncompressed, "raw"), original) {
		t.Fatal("compress-streams n did not preserve raw content")
	}
	level1 := l.from(source, "level1.pdf", "--compress-streams", "y", "--compression-level", "1", "--stream-data", "compress")
	low := l.content(level1, "raw")
	if bytes.Equal(low, original) || !bytes.Equal(l.content(level1, "filtered"), original) {
		t.Fatal("stream-data compress did not encode content")
	}
	high := l.from(level1, "level9.pdf", "--recompress-flate", "--compression-level", "9")
	if len(l.content(high, "raw")) >= len(low) {
		t.Fatal("recompression at level 9 did not improve level 1")
	}
	preserved := l.from(level1, "preserved.pdf", "--compression-level", "9")
	if !bytes.Equal(l.content(preserved, "raw"), low) {
		t.Fatal("existing flate stream was recompressed without request")
	}
	decoded := l.from(level1, "decoded.pdf", "--decode-level", "generalized", "--compress-streams", "n")
	if !bytes.Equal(l.content(decoded, "raw"), original) {
		t.Fatal("generalized decoding did not remove flate encoding")
	}
	retained := l.from(level1, "retained.pdf", "--decode-level", "none", "--compress-streams", "n")
	if !bytes.Equal(l.content(retained, "raw"), low) {
		t.Fatal("decode-level none decoded a stream")
	}
	expanded := l.from(level1, "expanded.pdf", "--stream-data", "uncompress")
	if !bytes.Equal(l.content(expanded, "raw"), original) {
		t.Fatal("stream-data uncompress left encoded content")
	}
	input := l.file("no-newline.pdf", smallPDF(pdfStream("q Q", ""), ""))
	normal := l.from(input, "normal-newline.pdf", "--compress-streams", "n")
	newline := l.from(input, "newline.pdf", "--compress-streams", "n", "--newline-before-endstream")
	if bytes.Contains(l.body(normal), []byte("q Q\nendstream")) || !bytes.Contains(l.body(newline), []byte("q Q\nendstream")) {
		t.Fatal("newline-before-endstream did not insert the separator")
	}
}
