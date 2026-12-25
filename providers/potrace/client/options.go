package client

import (
	"encoding/hex"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Options holds the flags as the caller wrote them. An empty value keeps the default.
type Options struct {
	Format                                              string
	TurnPolicy, Speckle, Corner, Tolerance, Threshold   string
	NoOptimize, Invert                                  bool
	Precision, Width, Height, Resolution, Scale, Rotate string
	Margin, Color, Fill, Compression, PageSize, Gamma   string
	Tight, Opaque, Group, Flat                          bool
}

// format describes one output format of a command. Pixels marks a format without physical units.
type format struct {
	backend string
	pixels  bool
	takes   []string
}

const (
	curves = "no-curve-optimization curve-tolerance "
	paint  = "resolution precision color fill-color opaque "
)

// formats lists the flags that change each format, as sources/potrace-experiments.txt shows.
var formats = map[string]format{
	"trace svg":      {"svg", false, strings.Fields(curves + paint + "group flat")},
	"trace eps":      {"eps", false, strings.Fields(curves + paint + "compression")},
	"trace pdf":      {"pdf", false, strings.Fields(curves + paint + "compression")},
	"trace dxf":      {"dxf", true, strings.Fields(curves + "scale")},
	"trace geojson":  {"geojson", true, strings.Fields(curves + "scale precision")},
	"trace gimppath": {"gimppath", true, strings.Fields(curves + "scale precision color")},
	"pages pdf":      {"pdfpage", false, strings.Fields(curves + paint + "compression")},
	"pages ps":       {"ps", false, strings.Fields(curves + paint + "compression")},
	"pages xfig":     {"xfig", false, strings.Fields("resolution color fill-color")},
	"smooth pgm":     {"pgm", true, []string{"scale"}},
}

var extensions = map[string]string{
	".svg": "svg", ".eps": "eps", ".pdf": "pdf", ".dxf": "dxf", ".geojson": "geojson", ".ps": "ps", ".fig": "xfig", ".pgm": "pgm",
}

// pageSizes gives each page in points, as sources/potrace-experiments.txt measures it.
var pageSizes = map[string][2]float64{
	"a3": {842, 1191}, "a4": {595, 842}, "a5": {421, 595}, "b5": {516, 729}, "letter": {612, 792}, "legal": {612, 1008},
	"tabloid": {792, 1224}, "statement": {396, 612}, "executive": {540, 720}, "folio": {612, 936}, "quarto": {610, 780}, "10x14": {720, 1008},
}

// xfigPapers lists the page sizes that potrace names in an XFig file. For any other size it writes the name
// of another paper, as sources/potrace-papers.txt shows.
var xfigPapers = []string{"a3", "a4", "a5", "b5", "letter", "legal", "tabloid"}

// points gives the length of each unit of potrace in points.
var points = map[string]float64{"in": 72, "cm": 72 / 2.54, "mm": 72 / 25.4, "pt": 1}

// maxLength is 200 inches, the largest page of a PDF reader, and also bounds pixel lengths.
const maxLength = 14_400

// layout holds the checked options.
type layout struct {
	Options
	format
	page                          [2]float64
	width, height, margin, rotate float64
	perPixel                      float64
	color, fill                   string
	trace, output                 []string
}

func number(name, value string, low, high float64) (float64, error) {
	n, err := strconv.ParseFloat(value, 64)
	if err != nil || !(n >= low && n <= high) {
		return 0, invalid("range", "--%s must be from %.10g to %.10g", name, low, high)
	}
	return n, nil
}

func decimal(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

func parseColor(name, value string) (string, error) {
	if raw, err := hex.DecodeString(value); err != nil || len(raw) != 3 {
		return "", invalid("color", "--%s must be RRGGBB", name)
	}
	return "#" + strings.ToLower(value), nil
}

// length reads a length in points, or in pixels for a format without physical units.
func (l layout) length(name, value string, low float64) (float64, error) {
	if l.pixels {
		return number(name, value, low, maxLength)
	}
	for unit, size := range points {
		if text, found := strings.CutSuffix(value, unit); found {
			n, err := number(name, text, low, maxLength/size)
			return n * size, err
		}
	}
	return 0, invalid("unit", "--%s needs a unit for this format", name)
}

func (o Options) prepare(verb, output string) (layout, error) {
	l := layout{Options: o, perPixel: 1}
	if l.Format == "" {
		l.Format = extensions[strings.ToLower(filepath.Ext(output))]
	}
	var known bool
	if l.format, known = formats[verb+" "+l.Format]; !known {
		return l, invalid("format."+verb, "no %s format for this output", verb)
	}
	set := []struct {
		name string
		on   bool
	}{
		{"no-curve-optimization", o.NoOptimize},
		{"curve-tolerance", o.Tolerance != ""},
		{"resolution", o.Resolution != ""},
		{"scale", o.Scale != ""},
		{"precision", o.Precision != ""},
		{"color", o.Color != ""},
		{"fill-color", o.Fill != ""},
		{"opaque", o.Opaque},
		{"group", o.Group},
		{"flat", o.Flat},
		{"compression", o.Compression != ""},
	}
	for _, f := range set {
		if f.on && !slices.Contains(l.takes, f.name) {
			return l, invalid("unused", "--%s does not change this format", f.name)
		}
	}
	switch {
	case (o.Width != "" || o.Height != "") && (o.Resolution != "" || o.Scale != ""):
		return l, invalid("size", "--width and --height replace --resolution and --scale")
	case o.Flat && (o.Group || o.Opaque || o.Fill != ""):
		return l, invalid("flat", "--flat makes one path, without groups or fills")
	case o.NoOptimize && o.Tolerance != "":
		return l, invalid("tolerance", "--curve-tolerance needs the curve optimization")
	case l.backend == "pdfpage" && o.PageSize == "image":
		l.backend = "pdf"
	case o.PageSize == "image":
		return l, invalid("page", "only a PDF file takes the page size of each image")
	}
	if err := l.setTrace(); err != nil {
		return l, err
	}
	if err := l.setPlacement(verb); err != nil {
		return l, err
	}
	return l, l.setStyle()
}

// setTrace fills the arguments that shape the curves. The first trace and the output share them.
func (l *layout) setTrace() error {
	l.trace = []string{}
	if l.TurnPolicy != "" {
		l.trace = append(l.trace, "-z", l.TurnPolicy)
	}
	for _, f := range []struct {
		name, flag, value string
		high              float64
	}{
		{"speckle", "-t", l.Speckle, 1e9}, {"corner", "-a", l.Corner, 2}, {"curve-tolerance", "-O", l.Tolerance, 100}, {"threshold", "-k", l.Threshold, 1},
	} {
		if f.value == "" {
			continue
		}
		n, err := number(f.name, f.value, 0, f.high)
		if err != nil {
			return err
		}
		l.trace = append(l.trace, f.flag, decimal(n))
	}
	if l.NoOptimize {
		l.trace = append(l.trace, "-n")
	}
	if l.Invert {
		l.trace = append(l.trace, "-i")
	}
	return nil
}
