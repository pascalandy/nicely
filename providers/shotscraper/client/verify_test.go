package client

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"
)

func TestDimensionsAndTruncation(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 320, 180))); err != nil {
		t.Fatal(err)
	}
	b := data.Bytes()
	if imageSize(b, 320, 180) != nil || imageSize(b, 640, 360) == nil || imageSize(b[:len(b)-1], 320, 180) == nil || imageSize(append(b, 0), 320, 180) == nil {
		t.Fatal("image validation")
	}
}

func TestMalformedResults(t *testing.T) {
	for cmd, s := range map[string]string{"html": "<html>", "accessibility": "{}", "javascript": "[", "har": "{\"log\":{}}", "requests": "{}", "video": "webm", "multi": "PK", "extract": "PK", "pdf": "%PDF-"} {
		if verify("shotscraper "+cmd, strings.NewReader(s)) == nil {
			t.Error(cmd)
		}
	}
}
