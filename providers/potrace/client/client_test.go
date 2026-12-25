package client

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

func data(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func plain(t *testing.T, name string) []page {
	t.Helper()
	pages, err := parsePDF(data(t, name+".plain"))
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

func prepared(t *testing.T, verb string, o Options) layout {
	t.Helper()
	l, err := o.prepare(verb, "x")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestMeasure(t *testing.T) {
	ring := page{width: 8, height: 8, shapes: 3, curves: 12}
	if got := plain(t, "ring"); len(got) != 1 || got[0] != ring {
		t.Errorf("ring: %+v", got)
	}
	if got := plain(t, "two"); len(got) != 2 || got[0] != ring || got[1] != (page{width: 8, height: 8, shapes: 1, curves: 4}) {
		t.Errorf("two: %+v", got)
	}
}

// Only --flat and a GIMP path write an empty path, alone and for a drawing without shapes.
func TestVerifyRefusesAStrayEmptyPath(t *testing.T) {
	flat, svg := Options{Format: "svg", Flat: true}, Options{Format: "svg"}
	empty := `<path d=""/>`
	for name, tc := range map[string]struct {
		source, file, old, new string
		options                Options
	}{
		"no data":            {"white", "white.flat", empty, "<path/>", flat},
		"no GIMP data":       {"white", "white.gimppath", empty, "<path/>", Options{Format: "gimppath"}},
		"two empty paths":    {"white", "white.flat", empty, empty + empty, flat},
		"without --flat":     {"white", "white.flat", "", "", svg},
		"beside the shapes":  {"ring", "ring.svg", "</g>", empty + "</g>", svg},
		"beside a GIMP path": {"ring", "ring.gimppath", "</g>", empty + "</g>", Options{Format: "gimppath"}},
	} {
		raw := bytes.Replace(data(t, tc.file), []byte(tc.old), []byte(tc.new), 1)
		if _, _, err := prepared(t, "trace", tc.options).verify(raw, plain(t, tc.source)); err == nil {
			t.Errorf("%s passed", name)
		}
	}
}

func TestXFigTakesThePapersThatItNames(t *testing.T) {
	refused := 0
	for size := range pageSizes {
		_, err := Options{Format: "xfig", PageSize: size}.prepare("pages", "x")
		var invalid *InvalidError
		if errors.As(err, &invalid) && invalid.Hint == "paper" {
			refused++
		} else if err != nil || !slices.Contains(xfigPapers, size) {
			t.Errorf("%s: %v", size, err)
		}
	}
	if refused != 5 {
		t.Errorf("refused %d sizes", refused)
	}
}

// Each format passes whole. Each cut of it, and each other shape count or size, fails.
func TestVerify(t *testing.T) {
	for _, tc := range []struct {
		verb, source, file string
		options            Options
	}{
		{"trace", "ring", "ring.svg", Options{Format: "svg"}},
		{"trace", "ring", "ring.painted", Options{Format: "svg", Color: "FF0000", Opaque: true}},
		{"trace", "ring", "ring.eps", Options{Format: "eps"}},
		{"trace", "ring", "ring.pdf", Options{Format: "pdf"}},
		{"trace", "ring", "ring.dxf", Options{Format: "dxf"}},
		{"trace", "ring", "ring.geojson", Options{Format: "geojson"}},
		{"trace", "ring", "ring.gimppath", Options{Format: "gimppath"}},
		{"trace", "white", "white.gimppath", Options{Format: "gimppath"}},
		{"trace", "white", "white.flat", Options{Format: "svg", Flat: true}},
		{"trace", "blob", "blob.eps", Options{Format: "eps", Compression: "level2"}},
		{"trace", "blob", "blob.eps3", Options{Format: "eps", Compression: "level3"}},
		{"trace", "blob", "blob.epsc", Options{Format: "eps", Compression: "none"}},
		{"pages", "two", "two.pdfpage", Options{Format: "pdf"}},
		{"pages", "two", "two.ps", Options{Format: "ps"}},
		{"pages", "ring", "ring.xfig", Options{Format: "xfig"}},
		{"smooth", "ring", "ring.pgm", Options{Format: "pgm"}},
	} {
		t.Run(tc.file, func(t *testing.T) {
			l, raw, source := prepared(t, tc.verb, tc.options), data(t, tc.file), plain(t, tc.source)
			if _, _, err := l.verify(raw, source); err != nil {
				t.Fatal(err)
			}
			for n := range raw {
				if _, _, err := l.verify(bytes.Clone(raw[:n]), source); err == nil {
					t.Fatalf("a cut at byte %d of %d passes", n, len(raw))
				}
			}
			if _, _, err := l.verify(append(bytes.Clone(raw), "junk\n"...), source); err == nil {
				t.Error("trailing data passes")
			}
			if tc.file != "ring.pgm" {
				other := bytes.Clone(raw)
				wrong := append([]page{}, source...)
				wrong[0].shapes++
				if _, _, err := l.verify(other, wrong); err == nil {
					t.Error("another shape count passes")
				}
			}
			if l.page[0] == 0 && tc.file != "ring.geojson" {
				wrong := append([]page{}, source...)
				wrong[0].width += 3
				if _, _, err := l.verify(raw, wrong); err == nil {
					t.Error("another size passes")
				}
			}
			if _, _, err := l.verify(raw, append(source, source[0])); err == nil {
				t.Error("a missing page passes")
			}
		})
	}
	l := prepared(t, "trace", Options{Format: "svg", Color: "00ff00"})
	if _, _, err := l.verify(data(t, "ring.svg"), plain(t, "ring")); err == nil {
		t.Error("another color passes")
	}
}

func TestArguments(t *testing.T) {
	for want, tc := range map[string]struct {
		verb    string
		options Options
	}{
		"-b svg": {"trace", Options{Format: "svg"}},
		"-b svg -W 144pt -H 72pt -M 36pt -A 90 --tight -C #1a2b3c --fillcolor #ffffff --opaque --group -u 100 -z black -t 4 -a 0 -O 0.5 -k 0.25 -i": {"trace", Options{
			Format: "svg", Width: "2in", Height: "1in", Margin: "0.5in", Rotate: "90", Tight: true, Color: "1A2B3C", Fill: "FFFFFF", Opaque: true,
			Group: true, Precision: "100", TurnPolicy: "black", Speckle: "4", Corner: "0", Tolerance: "0.5", Threshold: "0.25", Invert: true,
		}},
		"-b dxf -W 5 -n":               {"trace", Options{Format: "dxf", Width: "5", NoOptimize: true}},
		"-b eps -r 300 -3":             {"trace", Options{Format: "eps", Resolution: "300", Compression: "level3"}},
		"-b svg --flat":                {"trace", Options{Format: "svg", Flat: true}},
		"-b pdfpage -P letter":         {"pages", Options{Format: "pdf"}},
		"-b ps -P a4 -c":               {"pages", Options{Format: "ps", PageSize: "a4", Compression: "none"}},
		"-b pdf":                       {"pages", Options{Format: "pdf", PageSize: "image"}},
		"-b pgm -x 2 -G 1.5":           {"smooth", Options{Format: "pgm", Scale: "2", Gamma: "1.5"}},
		"-b gimppath -W 10 -C #000000": {"trace", Options{Format: "gimppath", Width: "10", Color: "000000"}},
	} {
		l := prepared(t, tc.verb, tc.options)
		if got := strings.Join(append(l.output, l.trace...), " "); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
}

func TestStderr(t *testing.T) {
	for text, cause := range map[string]string{
		"potrace: empty: empty file\n":                                 "empty",
		"potrace: empty: file format not recognized\nPossible input\n": "format",
		"potrace: empty: file format error: invalid pgm file\n":        "format",
		"potrace: warning: empty: premature end of file\n":             "truncated",
		"potrace: empty: warning: junk at end of file\n":               "trailing",
		"potrace: other: empty file\n":                                 "",
		"potrace: empty: Cannot allocate memory\n":                     "",
		"": "",
	} {
		var bitmap *BitmapError
		if found := errors.As(mapStderr("empty", []byte(text)), &bitmap); found != (cause != "") || found && bitmap.Cause != cause {
			t.Errorf("%q: %+v", text, bitmap)
		}
	}
}
