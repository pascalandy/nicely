package client

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// layout holds the checked flags as arguments. A side of page is 0 when the caller leaves it open.
type layout struct {
	flags map[string]string
	args  []string
	// reading holds only the arguments that change how img2pdf reads one image.
	reading []string
	page    [2]float64
	boxes   map[string][2]float64
}

func (l layout) on(name string) bool { return l.flags[name] == "true" }

const (
	// maxLength keeps a length far from the limits of a PDF number.
	maxLength = 1_000_000
	slack     = 0.05
)

var (
	lengthForm = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)(pt|cm|mm|in|dpi|%)?$`)
	points     = map[string]float64{"": 1, "pt": 1, "cm": 72 / 2.54, "mm": 72 / 25.4, "in": 72}
	// papers holds the names of the part Paper sizes of the help.
	papers = map[string]string{
		"letter": "8.5inx11in", "legal": "8.5inx14in", "tabloid": "11inx17in",
		"a0": "841mmx1189mm", "a1": "594mmx841mm", "a2": "420mmx594mm", "a3": "297mmx420mm",
		"a4": "210mmx297mm", "a5": "148mmx210mm", "a6": "105mmx148mm",
		"b0": "1000mmx1414mm", "b1": "707mmx1000mm", "b2": "500mmx707mm", "b3": "353mmx500mm",
		"b4": "250mmx353mm", "b5": "176mmx250mm", "b6": "125mmx176mm",
		"jb0": "1030mmx1456mm", "jb1": "728mmx1030mm", "jb2": "515mmx728mm", "jb3": "364mmx515mm",
		"jb4": "257mmx364mm", "jb5": "182mmx257mm", "jb6": "128mmx182mm",
	}
	dateForms = []string{"2006-01-02", "2006-01-02T15:04", "2006-01-02T15:04:05"}
	boxNames  = []string{"crop", "bleed", "trim", "art"}
)

// valueFlags lists each flag with a value, in the order of the call, with the check of its value.
var valueFlags = []struct{ name, check string }{
	{"pagesize", "pagesize"},
	{"imgsize", "imgsize"},
	{"border", "border"},
	{"fit", ""},
	{"rotation", ""},
	{"crop-border", "border"},
	{"bleed-border", "border"},
	{"trim-border", "border"},
	{"art-border", "border"},
	{"colorspace", ""},
	{"title", "text"},
	{"author", "text"},
	{"creator", "text"},
	{"producer", "text"},
	{"subject", "text"},
	{"keywords", "text"},
	{"creationdate", "date"},
	{"moddate", "date"},
	{"viewer-panes", ""},
	{"viewer-initial-page", "page"},
	{"viewer-magnification", "magnification"},
	{"viewer-page-layout", ""},
}

var switches = []string{
	"auto-orient", "nodate", "first-frame-only", "include-thumbnails", "pillow-limit-break",
	"viewer-fit-window", "viewer-center-window", "viewer-fullscreen",
}

var readingFlags = map[string]bool{"rotation": true, "colorspace": true, "first-frame-only": true, "include-thumbnails": true, "pillow-limit-break": true}

func prepare(flags map[string]string, inputs int) (layout, error) {
	l := layout{flags: flags, args: []string{"--engine=internal"}, boxes: map[string][2]float64{}}
	l.reading = append(l.reading, l.args...)
	add := func(name, arg string) {
		l.args = append(l.args, arg)
		if readingFlags[name] {
			l.reading = append(l.reading, arg)
		}
	}
	for _, f := range valueFlags {
		value, given := flags[f.name]
		if !given {
			continue
		}
		if value == "" {
			return l, invalid("empty", "--%s is empty", f.name)
		}
		if err := l.check(f.name, f.check, value, inputs); err != nil {
			return l, err
		}
		add(f.name, "--"+f.name+"="+value)
	}
	for _, name := range switches {
		if l.on(name) {
			add(name, "--"+name)
		}
	}
	return l, nil
}

func (l *layout) check(name, check, value string, inputs int) error {
	switch check {
	case "pagesize":
		page, ok := parseSize(value, false)
		if !ok {
			return invalid("pagesize", "--pagesize is no page size")
		}
		l.page = page
	case "imgsize":
		if _, ok := parseSize(value, true); !ok {
			return invalid("imgsize", "--imgsize is no image size")
		}
	case "border":
		sides, ok := parseBorder(value)
		if !ok {
			return invalid("border", "--%s is no border", name)
		}
		if box, found := strings.CutSuffix(name, "-border"); found {
			l.boxes[box] = sides
		}
	case "text":
		if !utf8.ValidString(value) || strings.ContainsFunc(value, unicode.IsControl) {
			return invalid("text", "--%s holds a control character or no UTF-8", name)
		}
	case "date":
		if _, ok := parseDate(value); !ok {
			return invalid("date", "--%s is no date", name)
		}
	case "page":
		if n, err := strconv.Atoi(value); err != nil || n < 1 || n > inputs {
			return invalid("page", "--%s must be from 1 to %d", name, inputs)
		}
	case "magnification":
		if n, err := strconv.ParseFloat(value, 64); !fits[value] && (err != nil || !(n >= 0.01 && n <= 100)) {
			return invalid("magnification", "--%s is no magnification", name)
		}
	}
	return nil
}

var fits = map[string]bool{"fit": true, "fith": true, "fitbh": true}

// parseLength gives a length in points. A resolution and a percentage give 0 points, because only the image decides them.
func parseLength(value string, image, zero bool) (float64, bool) {
	parts := lengthForm.FindStringSubmatch(value)
	if parts == nil {
		return 0, false
	}
	n, err := strconv.ParseFloat(parts[1], 64)
	per, absolute := points[parts[2]]
	return n * per, err == nil && n <= maxLength && (absolute || image) && (n > 0 || zero)
}

// parseSize reads WxH, W, Wx, xH, or a paper name, each with an optional ^T.
func parseSize(value string, image bool) ([2]float64, bool) {
	value, swapped := strings.CutSuffix(value, "^T")
	if paper, known := papers[strings.ToLower(value)]; known {
		value = paper
	}
	width, height, _ := strings.Cut(value, "x")
	var size [2]float64
	for i, side := range []string{width, height} {
		if side == "" {
			continue
		}
		n, ok := parseLength(side, image, false)
		if !ok {
			return size, false
		}
		size[i] = n
	}
	if swapped {
		size[0], size[1] = size[1], size[0]
	}
	return size, width != "" || height != ""
}

// parseBorder gives the border at the top and bottom, then at the left and right.
func parseBorder(value string) ([2]float64, bool) {
	first, second, two := strings.Cut(value, ":")
	if !two {
		second = first
	}
	a, okA := parseLength(first, false, true)
	b, okB := parseLength(second, false, true)
	return [2]float64{a, b}, okA && okB
}

func parseDate(value string) (time.Time, bool) {
	for _, form := range dateForms {
		if t, err := time.Parse(form, value); err == nil && t.Year() > 0 {
			return t, true
		}
	}
	return time.Time{}, false
}

// sizeFlag names the flag that can shrink a page or an image to nothing.
func (l layout) sizeFlag() string {
	for _, name := range []string{"border", "imgsize", "pagesize"} {
		if l.flags[name] != "" {
			return name
		}
	}
	return ""
}

func near(a, b float64) bool { return math.Abs(a-b) <= slack }

// comparePages refuses a page whose size, rotation, box, or color differs from the request.
func (l layout) comparePages(pages []page) error {
	for i, p := range pages {
		if len(l.boxes) > 0 && p.unit != 1 {
			return invalid("oversize", "page %d is longer than 200 inches", i+1)
		}
		fits := func(w, h float64) bool {
			return (l.page[0] == 0 || near(w, l.page[0])) && (l.page[1] == 0 || near(h, l.page[1]))
		}
		if !fits(p.size[0], p.size[1]) && (!l.on("auto-orient") || !fits(p.size[1], p.size[0])) {
			return fmt.Errorf("page %d has another size than the request", i+1)
		}
		for name, border := range l.boxes {
			box := p.boxes[name]
			if !near(box[0], p.size[0]-2*border[1]) || !near(box[1], p.size[1]-2*border[0]) {
				return fmt.Errorf("page %d has another %s box than the request", i+1, name)
			}
		}
		if angle, err := strconv.Atoi(l.flags["rotation"]); err == nil && p.rotation != angle || l.flags["rotation"] == "none" && p.rotation != 0 {
			return fmt.Errorf("page %d has another rotation than the request", i+1)
		}
		if want := channelsOf[l.flags["colorspace"]]; want > 0 && (p.channels != want || want == 4 && p.inverted != strings.HasSuffix(l.flags["colorspace"], ";I")) {
			return invalid("colorspace", "page %d has other colors than %s", i+1, l.flags["colorspace"])
		}
	}
	return nil
}

var channelsOf = map[string]int{"1": 1, "L": 1, "RGB": 3, "CMYK": 4, "CMYK;I": 4}
