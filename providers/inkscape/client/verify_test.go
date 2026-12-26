package client

import (
	"os"
	"testing"
)

func TestFormats(t *testing.T) {
	for _, f := range []string{"svg", "pdf", "png", "eps", "ps", "emf", "wmf"} {
		b, err := os.ReadFile("testdata/drawing." + f)
		if err != nil {
			t.Fatal(err)
		}
		r := Result{Format: f}
		if err := r.verify(b, "", nil); err != nil {
			t.Errorf("%s: %v", f, err)
		}
		if r.verify(b[:len(b)-12], "", nil) == nil || r.verify(append(b, 1), "", nil) == nil {
			t.Errorf("accepted damaged %s", f)
		}
	}
}

func TestResources(t *testing.T) {
	for _, s := range []string{`<rect width="x" height="20"/>`, `<image href="a.png"/>`, `<use href="http://127.0.0.1/a"/>`, `<style>@import 'a'</style>`, `<use href="#lost"/>`, `<rect fill="url(file:///a)"/>`, `<g xml:base="file:///"/>`, `<script/>`, `<rect>`} {
		if checkSVG([]byte("<svg>"+s+"</svg>"), true, false) == nil {
			t.Error(s)
		}
	}
	for _, s := range []string{"", "a,1,2,3", "a,NaN,0,0,1", "b,1,2,-1,4"} {
		if _, err := parseBoxes(s); err == nil {
			t.Error(s)
		}
	}
}

func TestGeometry(t *testing.T) {
	if checkSVG([]byte(`<svg width="1e2" height="50px"><defs><linearGradient id="g"/></defs><rect x="-1.2" width="10%" height="2cm" fill="url(#g)"/></svg>`), true, false) != nil {
		t.Fatal("valid drawing refused")
	}
	if diagnostics("Malformed SVG path, truncated path up to where error was found.") == nil {
		t.Fatal("accepted a partial drawing")
	}
	if checkSVG([]byte(`<svg><text>unconverted</text></svg>`), false, true) == nil {
		t.Fatal("accepted text as outlines")
	}
}
