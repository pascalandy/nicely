package client

import (
	"errors"
	"math"
	"slices"
)

// maxPixels bounds the memory of an antialiased image, and of its check.
const maxPixels = 100_000_000

// setPlacement fills the arguments of the size, the page, and the margins.
func (l *layout) setPlacement(verb string) error {
	l.output = []string{"-b", l.backend}
	unit := "pt"
	if l.pixels {
		unit = ""
	}
	var err error
	for _, f := range []struct {
		name, flag, value string
		low               float64
		to                *float64
	}{{"width", "-W", l.Width, 0.01, &l.width}, {"height", "-H", l.Height, 0.01, &l.height}, {"margin", "-M", l.Margin, 0, &l.margin}} {
		if f.value == "" {
			continue
		}
		if *f.to, err = l.length(f.name, f.value, f.low); err != nil {
			return err
		}
		l.output = append(l.output, f.flag, decimal(*f.to)+unit)
	}
	if l.Resolution != "" {
		n, err := number("resolution", l.Resolution, 1, 100_000)
		if err != nil {
			return err
		}
		l.perPixel, l.output = 72/n, append(l.output, "-r", decimal(n))
	}
	if l.Scale != "" {
		if l.perPixel, err = number("scale", l.Scale, 0.001, 1000); err != nil {
			return err
		}
		l.output = append(l.output, "-x", decimal(l.perPixel))
	}
	if l.Rotate != "" {
		if l.rotate, err = number("rotate", l.Rotate, -360, 360); err != nil {
			return err
		}
		l.output = append(l.output, "-A", decimal(l.rotate))
	}
	if l.Tight {
		l.output = append(l.output, "--tight")
	}
	// The height of a cropped image is unknown before the trace, so one length would leave the memory unbounded.
	if l.backend == "pgm" && l.Tight && (l.width > 0) != (l.height > 0) {
		return invalid("tight", "--tight needs both --width and --height, or none")
	}
	if verb != "pages" || l.PageSize == "image" {
		return nil
	}
	if l.PageSize == "" {
		l.PageSize = "letter"
	}
	var known bool
	if l.page, known = pageSizes[l.PageSize]; !known {
		return invalid("page", "unknown page size")
	}
	if l.backend == "xfig" && !slices.Contains(xfigPapers, l.PageSize) {
		return invalid("paper", "an XFig file cannot name the page size %s", l.PageSize)
	}
	if 2*l.margin >= min(l.page[0], l.page[1]) {
		return invalid("margin", "the margins leave no room on the page")
	}
	l.output = append(l.output, "-P", l.PageSize)
	return nil
}

// setStyle fills the arguments of the colors and of the file encoding.
func (l *layout) setStyle() error {
	var err error
	l.color = "#000000"
	if l.Color != "" {
		if l.color, err = parseColor("color", l.Color); err != nil {
			return err
		}
		l.output = append(l.output, "-C", l.color)
	}
	if l.Opaque || l.Fill != "" {
		l.fill = "#ffffff"
	}
	if l.Fill != "" {
		if l.fill, err = parseColor("fill-color", l.Fill); err != nil {
			return err
		}
		l.output = append(l.output, "--fillcolor", l.fill)
	}
	if l.Opaque {
		l.output = append(l.output, "--opaque")
	}
	if l.Group {
		l.output = append(l.output, "--group")
	}
	if l.Flat {
		l.output = append(l.output, "--flat")
	}
	if l.Precision != "" {
		n, err := number("precision", l.Precision, 1, 1000)
		if err != nil {
			return err
		}
		l.output = append(l.output, "-u", decimal(n))
	}
	if l.Gamma != "" {
		n, err := number("gamma", l.Gamma, 0.1, 10)
		if err != nil {
			return err
		}
		l.output = append(l.output, "-G", decimal(n))
	}
	switch l.Compression {
	case "", "level2":
	case "none":
		l.output = append(l.output, "-c")
	case "level3":
		if l.Format == "pdf" {
			return invalid("unused", "--compression level3 does not change a PDF file")
		}
		l.output = append(l.output, "-3")
	default:
		return invalid("compression", "unknown compression")
	}
	return nil
}

// size gives the expected size of one drawing, in points or pixels. It ignores --tight.
func (l layout) size(p page) (float64, float64) {
	if l.page[0] > 0 {
		return l.page[0], l.page[1]
	}
	w, h := p.width*l.perPixel, p.height*l.perPixel
	switch {
	case l.width > 0 && l.height > 0:
		w, h = l.width, l.height
	case l.width > 0:
		w, h = l.width, l.width*p.height/p.width
	case l.height > 0:
		w, h = l.height*p.width/p.height, l.height
	}
	sin, cos := math.Sincos(l.rotate * math.Pi / 180)
	sin, cos = math.Abs(sin), math.Abs(cos)
	return w*cos + h*sin + 2*l.margin, w*sin + h*cos + 2*l.margin
}

func (l layout) checkPixels(p page) error {
	w, h := l.size(p)
	if l.backend == "pgm" && w*h > maxPixels {
		return invalid("pixels", "the image would hold more than %d pixels", maxPixels)
	}
	return nil
}

// compareSize refuses a drawing whose size differs from the request.
func (l layout) compareSize(source, got page) error {
	if l.Tight && l.page[0] == 0 {
		return nil
	}
	w, h := l.size(source)
	// potrace rounds a PGM image up to whole pixels.
	slack := 0.01
	if l.backend == "pgm" {
		slack = 1.01
	}
	if math.Abs(w-got.width) > slack+w/1e5 || math.Abs(h-got.height) > slack+h/1e5 {
		return errors.New("the drawing has another size")
	}
	return nil
}
