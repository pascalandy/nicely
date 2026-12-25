package client

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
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

// Each format passes whole. Each cut of it, other data after it, another size, and another page count fail.
func TestVerify(t *testing.T) {
	for _, tc := range []struct {
		file, format string
		pages        int
		width        float64
		unit         string
	}{
		{"draw.png.real", "png", 1, 40, "px"},
		{"white.png.real", "png", 1, 40, "px"},
		{"draw.pdf.real", "pdf", 1, 30, "pt"},
		{"draw.pdf1.4.real", "pdf1.4", 1, 30, "pt"},
		{"two.pdf.real", "pdf", 2, 30, "pt"},
		{"draw.ps.real", "ps", 1, 30, "pt"},
		{"two.ps.real", "ps", 2, 30, "pt"},
		{"draw.eps.real", "eps", 1, 24, "pt"},
		{"draw.svg.real", "svg", 1, 40, "px"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			t.Parallel()
			raw := data(t, tc.file)
			l := layout{format: tc.format, dpi: 96, want: [2]float64{40, 20}}
			d, err := l.verify(bytes.NewReader(raw), tc.pages)
			if err != nil || d.Width != tc.width || d.Unit != tc.unit || d.Pages != tc.pages {
				t.Fatalf("%+v %v", d, err)
			}
			for n := range raw {
				if _, err := l.verify(bytes.NewReader(raw[:n]), tc.pages); err == nil {
					t.Fatalf("a cut at byte %d of %d passes", n, len(raw))
				}
			}
			if _, err := l.verify(bytes.NewReader(append(bytes.Clone(raw), "junk\n"...)), tc.pages); err == nil {
				t.Error("trailing data passes")
			}
			if _, err := l.verify(bytes.NewReader(raw), tc.pages+1); err == nil {
				t.Error("a missing page passes")
			}
			l.want[1] = 30
			if _, err := l.verify(bytes.NewReader(raw), tc.pages); (err == nil) != (tc.format == "eps") {
				t.Errorf("another size: %v", err)
			}
		})
	}
	other := layout{format: "pdf1.4", dpi: 96}
	if _, err := other.verify(bytes.NewReader(data(t, "draw.pdf.real")), 1); err == nil {
		t.Error("another PDF version passes")
	}
}

func TestDamage(t *testing.T) {
	for _, tc := range []struct{ file, format, old, new string }{
		{"draw.png.real", "png", "IDAT", "IDAU"},
		{"draw.pdf.real", "pdf", "stream\nx", "stream\ny"},
		{"two.ps.real", "ps", "%%Page: 2 2", "%%Page: 3 3"},
		{"two.ps.real", "ps", "%%Pages: 2", "%%Pages: 1"},
		{"draw.svg.real", "svg", "<path", "<g><path"},
		{"draw.svg.real", "svg", `height="20"`, `height="20in"`},
	} {
		raw := data(t, tc.file)
		bad := bytes.Replace(raw, []byte(tc.old), []byte(tc.new), 1)
		if bytes.Equal(raw, bad) {
			t.Fatalf("%s holds no %q", tc.file, tc.old)
		}
		l := layout{format: tc.format, dpi: 96}
		if _, err := l.verify(bytes.NewReader(bad), max(1, strings.Count(tc.file, "two")*2)); err == nil {
			t.Errorf("%s with %q passes", tc.file, tc.new)
		}
	}
}

// The encoder of Go picks among all five row filters, so the count of visible pixels tests each of them.
func TestReadPNGFilters(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 97, 61))
	visible := 0
	for y := range 61 {
		for x := range 97 {
			alpha := uint8(0)
			if (x*y+x/3)%7 > 2 {
				alpha = uint8(1 + (x*5+y*3)%255)
				visible++
			}
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 2), uint8(y * 3), uint8(x + y), alpha})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	d, err := readPNG(&out)
	if err != nil || d.Visible != visible || !d.Transparent || d.sizes[0] != [2]float64{97, 61} {
		t.Errorf("%+v %v, want %d", d, err, visible)
	}
}

func TestArguments(t *testing.T) {
	for want, tc := range map[string]struct {
		verb, output string
		options      Options
		sides        [2]float64
	}{
		"--format=png":                                          {"render", "x.PNG", Options{}, [2]float64{}},
		"--format=png --width=100":                              {"render", "x.png", Options{Width: "100"}, [2]float64{100, 0}},
		"--format=svg --height=1in":                             {"flatten", "x.svg", Options{Height: "1in"}, [2]float64{0, 96}},
		"--format=pdf1.5 --width=5cm":                           {"pages", "x", Options{Format: "pdf1.5", Width: "5cm"}, [2]float64{5 / 2.54 * 96, 0}},
		"--format=png --width=9 --height=8 --keep-aspect-ratio": {"render", "x.png", Options{Width: "9", Height: "8", KeepAspect: true}, [2]float64{}},
		"--format=png --zoom=2 --width=9":                       {"render", "x.png", Options{Width: "9", Zoom: "2"}, [2]float64{}},
		"--format=ps --dpi-x=192 --dpi-y=192 --x-zoom=2 --y-zoom=3 --width=1in --height=2pc --page-width=72pt --page-height=50.8mm --top=0 --left=3px " +
			"--background-color=white --accept-language=es --export-id=r --stylesheet=./-s.css --keep-aspect-ratio --unlimited": {"pages", "x.ps", Options{
			DPI: "192", XZoom: "2", YZoom: "3", Width: "1in", Height: "2pc", PageWidth: "72pt", PageHeight: "50.8mm", Top: "0", Left: "3px",
			Background: "white", Language: "es", Object: "r", Stylesheet: "-s.css", KeepAspect: true, Unlimited: true,
		}, [2]float64{192, 384}},
	} {
		l, err := tc.options.prepare(tc.verb, tc.output)
		if got := strings.Join(l.args, " "); err != nil || got != want {
			t.Errorf("got  %s\nwant %s: %v", got, want, err)
		}
		for i, side := range tc.sides {
			if diff := l.want[i] - side; diff > 0.001 || diff < -0.001 {
				t.Errorf("%s: sides %v, want %v", want, l.want, tc.sides)
			}
		}
	}
}

func TestLocalPaths(t *testing.T) {
	for path, want := range map[string]string{"-a.svg": "./-a.svg", "file:/a.svg": "./file:/a.svg", "/tmp/a.svg": "/tmp/a.svg", "b/../a.svg": "./b/../a.svg"} {
		if got := local(path); got != want {
			t.Errorf("%s: %s", path, got)
		}
	}
}

func TestStderr(t *testing.T) {
	for text, want := range map[string]string{
		"Error reading SVG ./a.svg: XML parse error: Input file is too short\n":                                     "read",
		"Error reading SVG ./b.svg: I/O error: Need more input\n":                                                   "read",
		"Error reading SVG ./a.svg: Excessive depth in document: 257 use XML_PARSE_HUGE option\n":                   "huge",
		"Error rendering SVG ./a.svg: exceeded more than 500000 referenced elements\n":                              "limit",
		"The SVG ./a.svg has no dimensions\n":                                                                       "size",
		"File ./a.svg does not have an object with id \"#nope\")\n":                                                 "object",
		"error: Invalid value: The argument 'x' can not be parsed as a CSS color value: parse error\n":              "color",
		"error: invalid language tag: the given language subtag is invalid\n":                                       "language",
		"Error reading stylesheet: stream did not contain valid UTF-8\n":                                            "stylesheet",
		"The resulting image would be larger than 32767 pixels on either dimension.\n":                              "side",
		"Error rendering SVG ./a.svg: rendering error: InvalidMatrix\n":                                             "scale",
		"Error rendering SVG ./a.svg: rendering error: InvalidSize\n":                                               "scale",
		"Error rendering SVG ./a.svg: No Memory\n":                                                                  "scale",
		"Error rendering SVG ./a.svg: The resulting image would be larger than 32767 pixels on either dimension.\n": "scale",
		"Pango-WARNING: failed to create cairo scaled font\nError rendering SVG ./a.svg: other\n":                   "scale",
		"Error rendering SVG ./a.svg: other\n":                                                                      "",
		"Error reading SVG ./c.svg: XML parse error\n":                                                              "",
		"Error saving output stdout: No space left on device\n":                                                     "",
		"": "",
	} {
		err := mapStderr([]string{"a.svg", "b.svg"}, []byte(text))
		var bad *DrawingError
		var object *ObjectError
		var refused *InvalidError
		got := ""
		switch {
		case errors.As(err, &bad):
			got = bad.Cause
		case errors.As(err, &object):
			got = "object"
		case errors.As(err, &refused):
			got = refused.Hint
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

// The log arrives in pieces of any length, and a line can hold a whole image.
func TestLog(t *testing.T) {
	text := "(svg id=None\ncould not load image \"" + strings.Repeat("A", 5000) + "\": bad\ncould not acquire \"b\": gone\n" +
		"Not loading stylesheet from \"c.css\": gone\nreference \"#d\" does not exist\n could not load image \"e\"\nInvalid rule; ignoring: (x)\n" +
		"f.css not allowed for xml-stylesheet in XML processing instruction\n" + strings.Repeat("g", 5000) + ".css not allowed for xml-stylesheet in XML processing instruction\n" +
		"could not create stylesheet from h.css in XML processing instruction\nCould not load stylesheet from \"i.css\": invalid CSS\n" +
		"Could not load stylesheet from \"j.css\": I/O error: Error opening file /j.css: Permission denied\n" +
		" not allowed for xml-stylesheet in XML processing instruction, not at the end\ncircular reference for use id=None\n"
	for size := 1; size < 100; size++ {
		var r logReader
		for rest := []byte(text); len(rest) > 0; {
			n := min(size, len(rest))
			if wrote, err := r.Write(rest[:n]); wrote != n || err != nil {
				t.Fatal(wrote, err)
			}
			rest = rest[n:]
		}
		if r.losses != (losses{Missing: 8, Broken: 2, Ignored: 1}) || cap(r.line)+cap(r.end) > 1000 {
			t.Fatalf("pieces of %d: %+v", size, r.losses)
		}
	}
}
