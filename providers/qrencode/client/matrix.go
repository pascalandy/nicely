package client

import (
	"errors"
	"fmt"
	"image/color"
	"math"
	"strings"
)

// matrix holds the dark modules of one symbol, without its margin.
type matrix [][]bool

// parseMatrix reads the ASCII drawing of qrencode without a margin, where ## is a dark module.
func parseMatrix(raw []byte) (matrix, error) {
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	m := make(matrix, len(lines))
	for y, line := range lines {
		if len(line) != 2*len(lines) {
			return nil, errors.New("the ASCII drawing is not square")
		}
		m[y] = make([]bool, len(lines))
		for x := range m[y] {
			switch line[2*x : 2*x+2] {
			case "##":
				m[y][x] = true
			case "  ":
			default:
				return nil, errors.New("unknown module in the ASCII drawing")
			}
		}
	}
	return m, nil
}

// version derives the symbol version from the number of modules on a side.
func (m matrix) version(micro bool) (int, error) {
	base, step, last := 17, 4, 40
	if micro {
		base, step, last = 9, 2, 4
	}
	v := (len(m) - base) / step
	if (len(m)-base)%step != 0 || v < 1 || v > last {
		return 0, fmt.Errorf("no symbol version has %d modules", len(m))
	}
	return v, nil
}

// dark reads a module by its place in an image. The margin and all beyond it are light.
func (m matrix) dark(x, y, margin int) bool {
	x, y = x-margin, y-margin
	return x >= 0 && y >= 0 && x < len(m) && y < len(m) && m[y][x]
}

// contrast gives the WCAG contrast ratio of two colors over white paper, from 1 to 21.
func contrast(a, b color.NRGBA) float64 {
	light := func(c color.NRGBA) float64 {
		alpha := float64(c.A) / 255
		part := func(v uint8) float64 {
			f := float64(v)/255*alpha + 1 - alpha
			if f <= 0.04045 {
				return f / 12.92
			}
			return math.Pow((f+0.055)/1.055, 2.4)
		}
		return 0.2126*part(c.R) + 0.7152*part(c.G) + 0.0722*part(c.B)
	}
	x, y := light(a), light(b)
	return math.Round((max(x, y)+0.05)/(min(x, y)+0.05)*100) / 100
}
