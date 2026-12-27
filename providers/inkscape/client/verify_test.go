package client

import (
	"bytes"
	"encoding/base64"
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
	for _, unseen := range []string{`<text> </text>`, `<g display="none"><text>a</text></g>`, `<text style="display: none">a</text>`, `<defs><text>a</text></defs>`} {
		if err := r.verify([]byte(`<svg>`+unseen+`<path/></svg>`), "outline", nil); err != nil {
			t.Error(unseen, err)
		}
	}
	if r.verify([]byte(`<svg><defs/><text><tspan>a</tspan></text></svg>`), "outline", nil) == nil {
		t.Error("accepted a visible text")
	}
	const hiddenText = `<text class="h">a</text>`
	const rule = `<style>.h{display:none}</style>`
	for _, body := range []string{rule + hiddenText, hiddenText + rule, hiddenText + `<style>.h{DISPLAY : none}</style>`} {
		var got *Drawing
		if err := r.verify([]byte("<svg>"+body+"</svg>"), "outline", nil); !errors.As(err, &got) || got.Cause != Hidden {
			t.Errorf("%s: %v, want hidden text", body, err)
		}
	}
	for _, body := range []string{
		hiddenText + rule + `<g>`, hiddenText + `<style>.h{display:block}</style>`,
		hiddenText, `<style>.display{fill:red} /* .h{display:none} */</style>` + hiddenText,
		hiddenText + rule + `<g xmlns:i="http://www.inkscape.org/namespaces/inkscape" i:label="editor"/>`,
	} {
		if err := r.verify([]byte("<svg>"+body+"</svg>"), "outline", nil); !errors.Is(err, ErrResult) {
			t.Errorf("%s: %v, want incomplete result", body, err)
		}
	}
}

func TestRefusedDrawings(t *testing.T) {
	for _, attrs := range []string{
		`viewBox="NaN 0 10 10"`, `viewBox="0 -Inf 10 10"`, `viewBox="0 0 Inf 10"`, `viewBox="0 0 10 +Inf"`,
		`viewBox="bad bad 10 10"`, `x:viewBox="0 0 10 10"`, `x:width="10" height="10"`, `width="10" x:height="10"`,
	} {
		data := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns:x="urn:test" ` + attrs + `/>`))
		var got *Drawing
		if err := checkSVG([]byte(`<svg><image href="data:image/svg+xml;base64,` + data + `"/></svg>`)); !errors.As(err, &got) || got.Cause != Broken {
			t.Errorf("embedded %s: %v, want broken drawing", attrs, err)
		}
	}
	for s, cause := range map[string]string{
		`<rect width="x" height="20"/>`: Broken, `<rect>`: Broken, `<rect height="-2"/>`: Broken,
		`<image href="a.png"/>`: External, `<use href="http://127.0.0.1/a"/>`: External, `<image absref="/a.png"/>`: External,
		`<style>@import 'a'</style>`: External, `<style>rect{fill:url(a.svg#g)}</style>`: External, `<rect fill="url(file:///a)"/>`: External,
		`<g xml:base="file:///"/>`: External, `<rect style="fill:\75rl(a)"/>`: Unsupported,
		`<image href="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk"/>`: Broken, `<image href="data:image/png"/>`: Unsupported, `<image href="data:image/png;base64,iVBOR=w0KGgo"/>`: Broken,
		`<image href=""/>`: Broken, `<image href="#a"/>`: Broken, `<image width="-1"/>`: Broken, `<image href="DATA:image/PNG;base64,AAAA"/>`: Broken,
		`<image href="" absref="/a.png"/>`: Broken, `<use href="#a" absref="/a.png"/>`: External, `<switch><foreignObject/></switch>`: Unsupported,
		`<style>/* url("# */ @import '/a.css'; /* ") */</style>`: External, `<rect style="/* url('# */ fill:url(/a.svg#g); /* ') */"/>`: External,
		`<style>a{b:"x'"}@import 'a';c{d:'"'}</style>`: External, `<style>/* open</style>`: Broken, `<style>a{fill:url("#a"</style>`: Broken,
		`<style>@font-face{src:url(data:font/woff;base64,AA==)}</style>`: Font, `<image href="data:image/png;base64,?"/>`: Broken,
		`<image href="data:image/svg+xml;base64,PHN2ZyB3aWR0aD0iMSIgaGVpZ2h0PSIxIj48aW1hZ2UgaHJlZj0iYS5wbmciLz48L3N2Zz4="/>`: External, `<image href="data:image/svg+xml,%3Csvg/%3E"/>`: Unsupported, `<image href="data:image/webp;base64,AAAA"/>`: Unsupported,
		`<foreignObject/>`: Unsupported, `<video/>`: Unsupported, `<switch><foreignObject/><title>a</title><desc/><metadata/><defs/></switch>`: Unsupported,
		`<image href="data:image/svg+xml;base64,PHN2Zy8+"/>`:                                     Broken,
		`<image href="data:image/svg+xml;base64,PHN2ZyB3aWR0aD0iNSIvPg=="/>`:                     Broken,
		`<image href="data:image/svg+xml;base64,PHN2ZyB3aWR0aD0iNTAlIiBoZWlnaHQ9IjUwJSIvPg=="/>`: Broken,
		`<image href="data:image/svg+xml;base64,PHN2ZyB2aWV3Qm94PSIwIDAgMCAwIi8+"/>`:             Broken,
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
		`<style type="text/css"><![CDATA[/* a */ .a{fill:url("#g b")} /* C:\a url("# */ .b{fill:red;content:"@import"} /* ") */]]></style>`,
		`<image xmlns:xlink="http://www.w3.org/1999/xlink" xlink:href="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAf
FcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="/>`,
		`<image href="data:image/svg+xml;base64,PHN2ZyB3aWR0aD0iMSIgaGVpZ2h0PSIxIi8+"/>`, `<image href="data:image/svg+xml;base64,PHN2ZyB2aWV3Qm94PSIwIDAgNSw1Ii8+"/>`,
		`<a href="https://example.com/"><rect id="a"/></a><rect id="a"/>`, `<use href="#lost"/><rect fill="url(#lost)"/>`,
		`<switch><foreignObject/><text>a</text></switch>`, `<rect rx="auto"/>`,
		`<style>a{b:"x'}@import 'a';c{d:'"}</style>`, `<g xmlns:i="http://www.inkscape.org/namespaces/inkscape" i:export-filename="C:\a.png"/>`,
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

func TestAdobeMetadata(t *testing.T) {
	const warning = "WARNING: unknown type: i:pgf\nAn Adobe proprietary tag was found which is known to cause issues. It was removed before saving.\n"
	if err := diagnostics(warning); err != nil {
		t.Fatal(err)
	}
	if err := diagnostics(warning + "Malformed SVG path"); !errors.Is(err, ErrDrawing) {
		t.Errorf("Adobe warning masked a malformed path: %v", err)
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
	if err := diagnostics("WARNING: unknown type: x:xmpmeta\nWARNING: unknown type: bar\n"); err != nil {
		t.Error("another vocabulary:", err)
	}
	if err := diagnostics("WARNING: unknown type: svg:foo"); !errors.Is(err, ErrDrawing) {
		t.Error("unknown SVG element:", err)
	}
	if err := diagnostics("something new"); !errors.Is(err, ErrResult) {
		t.Error(err)
	}
}
