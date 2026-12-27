package client

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"
)

func TestVerifyVariants(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if validPNG(b.Bytes()[:33]) || validPNG(append(b.Bytes(), 0)) {
		t.Fatal("accepted incomplete or trailing PNG data")
	}
	for _, s := range []string{`{"chunk_index":1,"text":"x"}`, `{"chunk_index":0,"text":" "}`, `{"text":"x"}`, `{"chunk_index":0,"text":"x"}{}`} {
		if !errors.Is((Conversion{Format: "chunks"}).verify(strings.NewReader(s), 0), ErrRun) {
			t.Error(s)
		}
	}
	for _, pics := range []string{`[]`, `[{"image":{"uri":"https://example.com/a.png"}}]`, `[{"image":{"uri":"data:image/png;base64,iVBORw0KGgo="}}]`} {
		s := `{"schema_name":"DoclingDocument","version":"1","body":{},"pictures":` + pics + `}`
		if !errors.Is((Conversion{Format: "json", Fetch: "local"}).verify(strings.NewReader(s), 1), ErrRun) {
			t.Error(s)
		}
	}
}
