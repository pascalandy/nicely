package client

import (
	"bytes"
	"errors"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/platform"
)

func read(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func modules(t *testing.T, name string) matrix {
	t.Helper()
	m, err := parseMatrix(read(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestCheckImage(t *testing.T) {
	m := modules(t, "modules.txt")
	paint := Options{Foreground: "11223380", Background: "FFEEDD", DPI: "300"}
	for _, tc := range []struct {
		file, format string
		options      Options
	}{
		{"micro.PNG", "png", Options{}},
		{"micro.PNG32", "png32", Options{}},
		{"micro.SVG", "svg", Options{}},
		{"micro.EPS", "eps", Options{}},
		{"micro.XPM", "xpm", Options{}},
		{"colored.PNG32", "png32", paint},
		{"colored.SVG", "svg", paint},
	} {
		t.Run(tc.file, func(t *testing.T) {
			o := tc.options
			o.Text, o.Micro, o.Margin, o.Format = "1", true, "1", tc.format
			if o.Size = "2"; tc.format == "xpm" {
				o.Size = "1"
			}
			s, err := o.prepareImage("out")
			if err != nil {
				t.Fatal(err)
			}
			raw := read(t, tc.file)
			if err := s.checkImage(raw, m); err != nil {
				t.Fatalf("real image refused: %v", err)
			}
			other := modules(t, "modules.txt")
			other[9][9] = !other[9][9]
			if s.checkImage(raw, other) == nil {
				t.Error("an image with a wrong module passed")
			}
			for _, cut := range []int{0, 1, 20, len(raw) / 2, len(raw) - 9} {
				if s.checkImage(raw[:cut], m) == nil {
					t.Errorf("an image cut to %d bytes passed", cut)
				}
			}
			for _, tail := range []string{"<x/>", "text", "<!-- x -->", "</svg>"} {
				if s.checkImage(append(bytes.Clone(raw), tail...), m) == nil {
					t.Errorf("a trailing %s passed", tail)
				}
			}
			wrong := s
			wrong.margin++
			if wrong.checkImage(raw, m) == nil {
				t.Error("a wrong margin passed")
			}
			if tc.format != "xpm" {
				wrong = s
				wrong.fore = color.NRGBA{R: 9, G: 9, B: 9, A: 0xff}
				if wrong.checkImage(raw, m) == nil {
					t.Error("a wrong color passed")
				}
			}
			if tc.format != "xpm" && tc.format != "eps" {
				wrong = s
				wrong.dpi = 1200
				if wrong.checkImage(raw, m) == nil {
					t.Error("a wrong DPI passed")
				}
			}
		})
	}
}

// The raw files close their array four times, and never.
func TestRepairXPM(t *testing.T) {
	m := modules(t, "modules.txt")
	for file, o := range map[string]Options{"margin.XPM": {Size: "2", Margin: "2"}, "bare.XPM": {Size: "2", Margin: "0"}} {
		o.Text, o.Micro, o.Format = "1", true, "xpm"
		s, err := o.prepareImage("out")
		if err != nil {
			t.Fatal(err)
		}
		raw := read(t, file)
		if s.checkImage(raw, m) == nil {
			t.Errorf("%s: the raw file passed", file)
		}
		fixed := repairXPM(raw)
		if err := s.checkImage(fixed, m); err != nil || bytes.Count(fixed, []byte("};")) != 1 {
			t.Errorf("%s: %v", file, err)
		}
	}
}

func TestParseMatrixRefusesDrift(t *testing.T) {
	for _, raw := range []string{"", "\n", "####\n", "##\n##\n", "#x\n"} {
		if m, err := parseMatrix([]byte(raw)); err == nil {
			if _, err = m.version(false); err == nil {
				t.Errorf("%q passed", raw)
			}
		}
	}
	if v, err := modules(t, "modules.txt").version(true); err != nil || v != 1 {
		t.Errorf("Micro QR version: %d, %v", v, err)
	}
	if v, err := modules(t, "show.txt").version(false); err != nil || v != 1 {
		t.Errorf("QR version: %d, %v", v, err)
	}
}

// The wanted values are those of sources/qrencode-limits.txt.
func TestShareRoundsLikeQrencode(t *testing.T) {
	for channel, want := range map[uint8]string{0: "0.000000", 0x50: "0.313726", 0x80: "0.501961", 0x83: "0.513726", 0xb6: "0.713726", 0xff: "1.000000"} {
		if got := share(channel); got != want {
			t.Errorf("%#x: got %s, want %s", channel, got, want)
		}
	}
}

func TestSVGLength(t *testing.T) {
	for value, want := range map[string]bool{"1.90cm": true, "1.91cm": true, "1.89cm": false, "1.92cm": false, "1.90": false, "cm": false} {
		if isLength(value, 1.905) != want {
			t.Errorf("%s: not %v", value, want)
		}
	}
}

func TestContrast(t *testing.T) {
	black, white := color.NRGBA{A: 0xff}, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	if got := contrast(black, white); got != 21 {
		t.Errorf("black on white: %g", got)
	}
	if got := contrast(color.NRGBA{}, white); got != 1 {
		t.Errorf("transparent on white: %g", got)
	}
}

func TestErrorMap(t *testing.T) {
	var large *TooLargeError
	for text, want := range map[string]bool{
		"Failed to encode the input data: Input data too large\n": true,
		"Input data is too large.\n":                              true,
		"Failed to encode the input data: Invalid argument\n":     false,
		"Cannot read input file Input data is too large..\n":      false,
		"": false,
	} {
		if got := errors.As(mapStderr([]byte(text)), &large); got != want {
			t.Errorf("%q: too large is %v", text, got)
		}
	}
	var conflict *ConflictError
	var occupied *OverwriteRequiredError
	if !errors.As(mapOutput("x", platform.ErrOutputChanged), &conflict) || !errors.As(mapOutput("x", fs.ErrExist), &occupied) || mapOutput("x", nil) != nil {
		t.Error("wrong output error")
	}
}
