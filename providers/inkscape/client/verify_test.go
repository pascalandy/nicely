package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"testing"
)

func sample(t *testing.T, format string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/drawing." + format)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestFormats(t *testing.T) {
	for _, f := range []string{"svg", "pdf", "png", "eps", "ps", "emf", "wmf"} {
		b := sample(t, f)
		r := Result{Format: f}
		if err := r.verify(b, "", nil); err != nil {
			t.Errorf("%s: %v", f, err)
		}
		if r.verify(b[:len(b)-12], "", nil) == nil || r.verify(append(b, 1), "", nil) == nil {
			t.Errorf("accepted damaged %s", f)
		}
	}
}

func TestLengths(t *testing.T) {
	for _, tc := range []struct {
		format string
		offset int
	}{{"emf", 48}, {"emf", 52}, {"wmf", 28}} {
		b := bytes.Clone(sample(t, tc.format))
		binary.LittleEndian.PutUint32(b[tc.offset:], binary.LittleEndian.Uint32(b[tc.offset:])+1)
		if (&Result{Format: tc.format}).verify(b, "", nil) == nil {
			t.Errorf("accepted %s with a wrong length at %d", tc.format, tc.offset)
		}
	}
	r := Result{Format: "png"}
	if r.verify(sample(t, "png"), "render", map[string]string{"width": "7"}) == nil || r.verify(sample(t, "png"), "render", map[string]string{"height": "7"}) == nil {
		t.Error("accepted a PNG of another size")
	}
	pdf := bytes.Replace(sample(t, "pdf"), []byte("%PDF-1.4"), []byte("%PDF-1.5"), 1)
	if (&Result{Format: "pdf"}).verify(pdf, "vector", nil) == nil {
		t.Error("accepted another PDF version")
	}
}

func TestResult(t *testing.T) {
	r := Result{Format: "svg"}
	if r.verify(sample(t, "svg"), "plain", nil) == nil {
		t.Error("accepted editor metadata in a plain SVG")
	}
	text := []byte(`<svg><text>unconverted</text></svg>`)
	if r.verify(text, "plain", nil) != nil || r.verify(text, "outline", nil) == nil {
		t.Error("text belongs in a plain SVG, not in outlines")
	}
}

func TestRefusedDrawings(t *testing.T) {
	for s, cause := range map[string]string{
		`<rect width="x" height="20"/>`: Broken, `<rect>`: Broken, `<rect height="-2"/>`: Broken,
		`<image href="a.png"/>`: External, `<use href="http://127.0.0.1/a"/>`: External, `<image absref="/a.png"/>`: External,
		`<style>@import 'a'</style>`: External, `<style>rect{fill:url(a.svg#g)}</style>`: External, `<rect fill="url(file:///a)"/>`: External,
		`<g xml:base="file:///"/>`: External, `<rect style="fill:\75rl(a)"/>`: Unsupported,
		`<image href="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk"/>`: Broken, `<image href="data:image/png"/>`: Broken, `<image href="data:image/png;base64,?"/>`: Broken,
		`<image href="data:image/svg+xml,%3Csvg%3E%3Cimage href='a.png'/%3E%3C/svg%3E"/>`: External, `<image href="data:image/webp;base64,AAAA"/>`: Unsupported,
		`<foreignObject/>`: Unsupported, `<video/>`: Unsupported,
	} {
		var got *Drawing
		if err := checkSVG([]byte("<svg>" + s + "</svg>")); !errors.As(err, &got) || got.Cause != cause {
			t.Errorf("%s: %v, not %s", s, err, cause)
		}
	}
	for s, cause := range map[string]string{
		``: Broken, `<html/>`: Broken, `<svg/><svg/>`: Broken, `<svg/>text`: Broken,
		`<?xml-stylesheet href="a.css"?><svg/>`: External, `<!DOCTYPE svg [<!ENTITY a SYSTEM "file:///a">]><svg/>`: Unsupported,
	} {
		var got *Drawing
		if err := checkSVG([]byte(s)); !errors.As(err, &got) || got.Cause != cause {
			t.Errorf("%s: %v, not %s", s, err, cause)
		}
	}
}

// Each of these is common in real drawings, and Inkscape reads it.
func TestAcceptedDrawings(t *testing.T) {
	for _, s := range []string{
		`<defs><linearGradient id="g"/></defs><rect x="-1.2" width="10%" height="2cm" fill="url(#g)"/>`,
		`<style type="text/css"><![CDATA[/* a */ .a{fill:url("#g b")} @font-face{src:url(data:font/woff;base64,AA==)}]]></style>`,
		`<image xmlns:xlink="http://www.w3.org/1999/xlink" xlink:href="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAf
FcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="/>`,
		`<image href="data:image/svg+xml,%3Csvg/%3E"/>`,
		`<a href="https://example.com/"><rect id="a"/></a><rect id="a"/>`, `<use href="#lost"/><rect fill="url(#lost)"/>`,
		`<switch><foreignObject/><text>a</text></switch>`, `<g xmlns:i="http://www.inkscape.org/namespaces/inkscape" i:export-filename="C:\a.png"/>`,
	} {
		if err := checkSVG([]byte(`<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd" [ <!ATTLIST svg a CDATA #FIXED "b"> ]><svg width="1e2" height="50px">` + s + `</svg>`)); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
}

func TestBoxes(t *testing.T) {
	for text, count := range map[string]int{"\n": 0, "": 0, "a,1,2,3,4\n\n\nb,-1,2e1,0,4\n": 2} {
		if boxes, err := parseBoxes(text); err != nil || boxes == nil || len(boxes) != count {
			t.Errorf("%q: %v %v", text, boxes, err)
		}
	}
	for _, s := range []string{"a,1,2,3", "a,NaN,0,0,1", "b,1,2,-1,4", ",1,2,3,4"} {
		if _, err := parseBoxes(s); err == nil {
			t.Error(s)
		}
	}
}

func TestDiagnostics(t *testing.T) {
	for _, p := range patterns {
		var got *Drawing
		if err := diagnostics("** WARNING **: " + p.text + ": x\n"); !errors.As(err, &got) || got.Cause != p.cause {
			t.Errorf("%s: %v", p.text, err)
		}
	}
	for _, text := range harmless {
		if err := diagnostics("** " + text + ". Hint\n\n"); err != nil {
			t.Error(text, err)
		}
	}
	if err := diagnostics("something new"); !errors.Is(err, ErrResult) {
		t.Error(err)
	}
}
