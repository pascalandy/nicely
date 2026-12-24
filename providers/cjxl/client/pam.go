package client

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strconv"
	"strings"
)

const pamHeaderLimit = 4096

// decoded holds what a full decode of a staged JPEG XL file shows.
type decoded struct {
	width, height, channels, bitDepth, frames int
}

// pamReader reads the concatenated PAM frames that djxl writes on stdout. It keeps one row at a
// time, and compares the first frame with want when want is set.
type pamReader struct {
	info   decoded
	want   image.Image
	header []byte
	row    []byte
	maxval int
	left   int // Rows that the current frame still misses.
	err    error
}

// Write never returns an error, so djxl always ends by itself and finish reports the fault.
func (p *pamReader) Write(data []byte) (int, error) {
	n := len(data)
	for len(data) > 0 && p.err == nil {
		if p.left == 0 {
			data = p.readHeader(data)
			continue
		}
		take := min(cap(p.row)-len(p.row), len(data))
		p.row = append(p.row, data[:take]...)
		data = data[take:]
		if len(p.row) == cap(p.row) {
			p.endRow()
		}
	}
	return n, nil
}

func (p *pamReader) readHeader(data []byte) []byte {
	const end = "ENDHDR\n"
	before := len(p.header)
	p.header = append(p.header, data[:min(len(data), pamHeaderLimit)]...)
	i := bytes.Index(p.header, []byte(end))
	if i < 0 {
		if len(p.header) >= pamHeaderLimit {
			p.err = errors.New("djxl wrote no PAM header")
		}
		return data[len(p.header)-before:]
	}
	used := i + len(end) - before
	p.startFrame(string(p.header[:i]))
	p.header = p.header[:0]
	return data[used:]
}

func (p *pamReader) startFrame(header string) {
	lines := strings.Split(strings.TrimSuffix(header, "\n"), "\n")
	values := map[string]int{}
	for _, line := range lines[1:] {
		key, value, _ := strings.Cut(line, " ")
		if n, err := strconv.Atoi(value); err == nil {
			values[key] = n
		}
	}
	w, h, c, maxval := values["WIDTH"], values["HEIGHT"], values["DEPTH"], values["MAXVAL"]
	depth := bitLength(maxval)
	if lines[0] != "P7" || w < 1 || h < 1 || c < 1 || c > 4 || depth == 0 {
		p.err = errors.New("djxl wrote an invalid PAM header")
		return
	}
	next := decoded{width: w, height: h, channels: c, bitDepth: depth, frames: p.info.frames}
	if p.info.frames > 0 && next != p.info {
		p.err = errors.New("decoded frames differ in shape")
		return
	}
	p.info, p.maxval, p.left = next, maxval, h
	sample := 1
	if maxval > 255 {
		sample = 2
	}
	p.row = make([]byte, 0, w*c*sample)
}

// bitLength gives n for a maxval of 2^n-1 up to 16 bits, and 0 for any other value.
func bitLength(maxval int) int {
	for n := 1; n <= 16; n++ {
		if maxval == 1<<n-1 {
			return n
		}
	}
	return 0
}

func (p *pamReader) endRow() {
	if p.want != nil && p.info.frames == 0 {
		p.compareRow(p.info.height - p.left)
	}
	p.row = p.row[:0]
	if p.left--; p.left == 0 {
		p.info.frames++
	}
}

func (p *pamReader) compareRow(y int) {
	b := p.want.Bounds()
	if b.Dx() != p.info.width || b.Dy() != p.info.height {
		p.err = errors.New("lossless output has other dimensions than the input")
		return
	}
	for x := range p.info.width {
		if p.pixel(x) != unassociated(p.want.At(b.Min.X+x, b.Min.Y+y)) {
			p.err = fmt.Errorf("lossless output differs from the input at %d,%d", x, y)
			return
		}
	}
}

func (p *pamReader) pixel(x int) color.NRGBA64 {
	c := p.info.channels
	at := func(i int) uint16 {
		i += x * c
		v := 0
		if p.maxval > 255 {
			v = int(p.row[2*i])<<8 | int(p.row[2*i+1])
		} else {
			v = int(p.row[i])
		}
		return uint16(v * 0xffff / p.maxval)
	}
	switch c {
	case 1:
		return color.NRGBA64{R: at(0), G: at(0), B: at(0), A: 0xffff}
	case 2:
		return color.NRGBA64{R: at(0), G: at(0), B: at(0), A: at(1)}
	case 3:
		return color.NRGBA64{R: at(0), G: at(1), B: at(2), A: 0xffff}
	default:
		return color.NRGBA64{R: at(0), G: at(1), B: at(2), A: at(3)}
	}
}

// unassociated keeps the exact channels of a pixel, including the color under alpha zero.
func unassociated(c color.Color) color.NRGBA64 {
	switch v := c.(type) {
	case color.NRGBA64:
		return v
	case color.NRGBA:
		return color.NRGBA64{R: uint16(v.R) * 0x101, G: uint16(v.G) * 0x101, B: uint16(v.B) * 0x101, A: uint16(v.A) * 0x101}
	default: // image/png gives every other type only to opaque pixels.
		r, g, b, a := c.RGBA()
		return color.NRGBA64{R: uint16(r), G: uint16(g), B: uint16(b), A: uint16(a)}
	}
}

func (p *pamReader) finish() (decoded, error) {
	switch {
	case p.err != nil:
		return decoded{}, p.err
	case p.info.frames == 0 || p.left != 0 || len(p.header) != 0:
		return decoded{}, errors.New("djxl wrote truncated PAM data")
	}
	return p.info, nil
}

func readPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return png.Decode(f)
}
