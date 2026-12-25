package client

import (
	"errors"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Options holds the flags as the caller wrote them. An empty value keeps the default.
type Options struct {
	Format, DPI, Zoom, XZoom, YZoom          string
	Width, Height, PageWidth, PageHeight     string
	Top, Left                                string
	Background, Stylesheet, Language, Object string
	KeepAspect, Unlimited, AllowMissing      bool
}

// layout holds the checked options. A side of want is 0 when only the drawing decides it. The sides are in pixels.
type layout struct {
	format string
	args   []string
	dpi    float64
	want   [2]float64
}

var formats = map[string]map[string]string{
	"render":  {".png": "png"},
	"flatten": {".svg": "svg"},
	"pages":   {".pdf": "pdf", ".ps": "ps", ".eps": "eps"},
}

const (
	defaultDPI = 96
	// maxLength keeps each length within the range that the program computes exactly.
	maxLength = 1_000_000
	// maxSide is the largest side of a PNG image, as sources/rsvg-convert-experiments.txt shows.
	maxSide = 32_767
)

var lengthForm = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)(px|in|cm|mm|pt|pc)?$`)

// perInch gives how many of each unit make one inch. Pixels depend on the resolution.
var perInch = map[string]float64{"in": 1, "cm": 2.54, "mm": 25.4, "pt": 72, "pc": 6}

func toPixels(n float64, unit string, dpi float64) float64 {
	if per, physical := perInch[unit]; physical {
		return n / per * dpi
	}
	return n
}

func number(name, value string, low, high float64) (float64, error) {
	n, err := strconv.ParseFloat(value, 64)
	if err != nil || !(n >= low && n <= high) {
		return 0, invalid("range", "--%s must be from %.10g to %.10g", name, low, high)
	}
	return n, nil
}

// length checks a length, and gives it in pixels. Only an offset can be 0.
func (l layout) length(name, value string, offset bool) (float64, error) {
	parts := lengthForm.FindStringSubmatch(value)
	if parts == nil {
		return 0, invalid("length", "--%s is no length", name)
	}
	n, err := strconv.ParseFloat(parts[1], 64)
	if err != nil || n > maxLength || n == 0 && !offset {
		return 0, invalid("length", "--%s is out of range", name)
	}
	pixels := toPixels(n, parts[2], l.dpi)
	if l.format == "png" && !offset && math.Ceil(pixels) > maxSide {
		return 0, invalid("side", "--%s gives more than %d pixels", name, maxSide)
	}
	return pixels, nil
}

func (o Options) pickFormat(verb, output string) (string, error) {
	format := o.Format
	if format == "" {
		format = formats[verb][strings.ToLower(filepath.Ext(output))]
	}
	switch format {
	case "":
		return "", invalid("format."+verb, "the output extension names no %s format", verb)
	case "pdf", "pdf1.4", "pdf1.5", "pdf1.6", "pdf1.7", "ps", "eps":
		if verb == "pages" {
			return format, nil
		}
	default:
		if verb != "pages" && o.Format == "" {
			return format, nil
		}
	}
	return "", invalid("format."+verb, "unknown format")
}

func (o Options) prepare(verb, output string) (layout, error) {
	format, err := o.pickFormat(verb, output)
	if err != nil {
		return layout{}, err
	}
	l := layout{format: format, dpi: defaultDPI, args: []string{"--format=" + format}}
	if o.DPI != "" {
		if l.dpi, err = number("dpi", o.DPI, 1, 10_000); err != nil {
			return l, err
		}
		l.args = append(l.args, "--dpi-x="+o.DPI, "--dpi-y="+o.DPI)
	}
	switch {
	case o.Zoom != "" && (o.XZoom != "" || o.YZoom != ""):
		return l, invalid("zoom", "--zoom replaces --x-zoom and --y-zoom")
	case (o.PageWidth == "") != (o.PageHeight == ""):
		return l, invalid("page", "--page-width and --page-height go together")
	case (o.Top != "" || o.Left != "") && o.PageWidth == "":
		return l, invalid("page", "--top and --left need a page size")
	case strings.EqualFold(strings.TrimSpace(o.Background), "currentcolor"):
		return l, invalid("color", "currentColor names no color here")
	}
	for _, f := range []struct{ name, value string }{{"zoom", o.Zoom}, {"x-zoom", o.XZoom}, {"y-zoom", o.YZoom}} {
		if f.value == "" {
			continue
		}
		if _, err := number(f.name, f.value, 0.0001, 10_000); err != nil {
			return l, err
		}
		l.args = append(l.args, "--"+f.name+"="+f.value)
	}
	var width, height, unused float64
	for _, f := range []struct {
		name, value string
		to          *float64
	}{
		{"width", o.Width, &width},
		{"height", o.Height, &height},
		{"page-width", o.PageWidth, &l.want[0]},
		{"page-height", o.PageHeight, &l.want[1]},
		{"top", o.Top, &unused},
		{"left", o.Left, &unused},
	} {
		if f.value == "" {
			continue
		}
		if *f.to, err = l.length(f.name, f.value, f.to == &unused); err != nil {
			return l, err
		}
		l.args = append(l.args, "--"+f.name+"="+f.value)
	}
	// Two sides with --keep-aspect-ratio, and any side with a zoom, are only limits.
	limits := o.KeepAspect && width > 0 && height > 0 || o.Zoom+o.XZoom+o.YZoom != ""
	if o.PageWidth == "" && !limits {
		l.want = [2]float64{width, height}
	}
	l.setStyle(o)
	return l, nil
}

func (l *layout) setStyle(o Options) {
	for _, f := range []struct{ name, value string }{
		{"background-color", o.Background}, {"accept-language", o.Language}, {"export-id", o.Object},
	} {
		if f.value != "" {
			l.args = append(l.args, "--"+f.name+"="+f.value)
		}
	}
	if o.Stylesheet != "" {
		l.args = append(l.args, "--stylesheet="+local(o.Stylesheet))
	}
	if o.KeepAspect {
		l.args = append(l.args, "--keep-aspect-ratio")
	}
	if o.Unlimited {
		l.args = append(l.args, "--unlimited")
	}
}

// compareSize refuses a page whose size differs from the request. An EPS file does not give its page.
func (l layout) compareSize(size [2]float64, unit string) error {
	if l.format == "eps" {
		return nil
	}
	for i, want := range l.want {
		slack := 0.01 + want/1e5
		switch l.format {
		case "png":
			slack = 1.01
		case "ps":
			slack = 1.01 * l.dpi / perInch["pt"]
		}
		if want > 0 && math.Abs(toPixels(size[i], unit, l.dpi)-want) > slack {
			return errors.New("the page has another size")
		}
	}
	return nil
}
