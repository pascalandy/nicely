package client

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"io"
	"math"
	"strconv"
	"strings"
)

var errImage = errors.New("the image differs from the requested symbol")

// checkImage compares a whole image with the modules, the sizes, and the colors of the request.
func (s symbol) checkImage(raw []byte, m matrix) error {
	switch s.Format {
	case "svg":
		return s.checkSVG(raw, m)
	case "eps":
		return same(raw, s.eps(m))
	case "xpm":
		return same(raw, s.xpm(m))
	}
	return s.checkPNG(raw, m)
}

func same(raw []byte, want string) error {
	if string(raw) != want {
		return errImage
	}
	return nil
}

func (s symbol) checkPNG(raw []byte, m matrix) error {
	r := bytes.NewReader(raw)
	img, err := png.Decode(r)
	if err != nil {
		return err
	}
	edge := (len(m) + 2*s.margin) * s.size
	if b := img.Bounds(); r.Len() != 0 || b.Dx() != edge || b.Dy() != edge || pngDPI(raw) != s.dpi {
		return errImage
	}
	for y := range edge {
		for x := range edge {
			want := s.back
			if m.dark(x/s.size, y/s.size, s.margin) {
				want = s.fore
			}
			if color.NRGBAModel.Convert(img.At(x, y)) != want {
				return errImage
			}
		}
	}
	return nil
}

// pngDPI reads the pixels per metre of the pHYs chunk. The decoder checked the chunks already.
func pngDPI(raw []byte) int {
	for at := 8; at+17 <= len(raw); at += 12 + int(binary.BigEndian.Uint32(raw[at:])) {
		if string(raw[at+4:at+8]) == "pHYs" {
			return int(math.Round(float64(binary.BigEndian.Uint32(raw[at+8:])) * 0.0254))
		}
	}
	return 0
}

type svgRect struct {
	X       int    `xml:"x,attr"`
	Y       int    `xml:"y,attr"`
	Width   int    `xml:"width,attr"`
	Height  int    `xml:"height,attr"`
	Fill    string `xml:"fill,attr"`
	Opacity string `xml:"fill-opacity,attr"`
}

type svgImage struct {
	XMLName xml.Name `xml:"http://www.w3.org/2000/svg svg"`
	Width   string   `xml:"width,attr"`
	Height  string   `xml:"height,attr"`
	ViewBox string   `xml:"viewBox,attr"`
	Group   struct {
		Back    []svgRect `xml:"rect"`
		Pattern struct {
			Transform string    `xml:"transform,attr"`
			Rects     []svgRect `xml:"rect"`
		} `xml:"g"`
	} `xml:"g"`
}

// share writes a channel as qrencode does. It divides in 32 bits, which changes the last digit of 50, 83, and b6.
func share(channel uint8) string { return fmt.Sprintf("%f", float32(channel)/255) }

func (r svgRect) has(c color.NRGBA) bool {
	opacity := ""
	if c.A != 0xff {
		opacity = share(c.A)
	}
	return r.Fill == fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) && r.Opacity == opacity
}

// isLength allows the rounding of qrencode to two decimals, which can go either way.
func isLength(value string, want float64) bool {
	number, ok := strings.CutSuffix(value, "cm")
	got, err := strconv.ParseFloat(number, 64)
	return ok && err == nil && math.Abs(got-want) < 0.0051
}

func (s symbol) checkSVG(raw []byte, m matrix) error {
	var img svgImage
	d := xml.NewDecoder(bytes.NewReader(raw))
	if err := d.Decode(&img); err != nil {
		return err
	}
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if text, ok := token.(xml.CharData); err != nil || !ok || len(bytes.TrimSpace(text)) != 0 {
			return errImage
		}
	}
	side := len(m) + 2*s.margin
	edge := float64(side*s.size) / float64(s.dpi) * 2.54
	back, pattern := img.Group.Back, img.Group.Pattern
	if !isLength(img.Width, edge) || img.Height != img.Width || img.ViewBox != fmt.Sprintf("0 0 %d %d", side, side) ||
		pattern.Transform != fmt.Sprintf("translate(%d,%d)", s.margin, s.margin) ||
		len(back) != 1 || back[0].Width != side || back[0].Height != side || back[0].X != 0 || back[0].Y != 0 || !back[0].has(s.back) {
		return errImage
	}
	rects := pattern.Rects
	for y := range m {
		for x := range m {
			if !m[y][x] {
				continue
			}
			if len(rects) == 0 || rects[0].X != x || rects[0].Y != y || rects[0].Width != 1 || rects[0].Height != 1 || !rects[0].has(s.fore) {
				return errImage
			}
			rects = rects[1:]
		}
	}
	if len(rects) != 0 {
		return errImage
	}
	return nil
}

// eps writes the file that qrencode 4.1.1 writes for the symbol.
func (s symbol) eps(m matrix) string {
	var b strings.Builder
	side := len(m) + 2*s.margin
	edge := side * s.size
	paint := func(c color.NRGBA) {
		fmt.Fprintf(&b, "%s %s %s setrgbcolor\n", share(c.R), share(c.G), share(c.B))
	}
	fmt.Fprintf(&b, "%%!PS-Adobe-2.0 EPSF-1.2\n%%%%BoundingBox: 0 0 %d %d\n%%%%Pages: 1 1\n%%%%EndComments\n", edge, edge)
	b.WriteString("/p { moveto 0 1 rlineto 1 0 rlineto 0 -1 rlineto fill } bind def\ngsave\n")
	paint(s.back)
	fmt.Fprintf(&b, "%d %d scale\n0 0 p\ngrestore\n", edge, edge)
	paint(s.fore)
	fmt.Fprintf(&b, "%d %d scale\n", s.size, s.size)
	for y := range m {
		for x := range m {
			if m[y][x] {
				fmt.Fprintf(&b, "%d %d p ", s.margin+x, s.margin+len(m)-1-y)
			}
		}
	}
	b.WriteString("\n%%EOF\n")
	return b.String()
}

// repairXPM closes the array of an XPM image once, after its last row. qrencode 4.1.1 closes it
// after each pixel row of the lower margin, and never without a margin.
func repairXPM(raw []byte) []byte {
	raw = bytes.ReplaceAll(raw, []byte("\"};\n"), []byte("\",\n"))
	if body, ok := bytes.CutSuffix(raw, []byte("\",\n")); ok {
		return append(body, "\"};\n"...)
	}
	return raw
}

// xpm writes the repaired image of the symbol.
func (s symbol) xpm(m matrix) string {
	var b strings.Builder
	side := len(m) + 2*s.margin
	edge := side * s.size
	b.WriteString("/* XPM */\nstatic const char *const qrcode_xpm[] = {\n/* width height ncolors chars_per_pixel */\n")
	fmt.Fprintf(&b, "\"%d %d 2 1\",\n/* colors */\n\"F c #000000\",\n\"B c #ffffff\",\n/* pixels */\n", edge, edge)
	for y := range edge {
		b.WriteByte('"')
		for x := range side {
			cell := "B"
			if m.dark(x, y/s.size, s.margin) {
				cell = "F"
			}
			b.WriteString(strings.Repeat(cell, s.size))
		}
		if y < edge-1 {
			b.WriteString("\",\n")
		}
	}
	b.WriteString("\"};\n")
	return b.String()
}
