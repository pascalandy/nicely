package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"slices"
)

const signature = "\x89PNG\r\n\x1a\n"

var (
	errPNG      = errors.New("not a complete PNG file")
	errChecksum = errors.New("a chunk has a wrong checksum")
	errLarge    = errors.New("the image passes the size limit")
)

type chunk struct {
	name string
	data []byte
}

// frame is one image of the file. control holds its fcTL chunk without the sequence number.
type frame struct {
	header, control []byte
	pixels          []byte
}

// picture holds the parts of a PNG file. frames starts with the image that every reader shows.
type picture struct {
	width, height, depth int
	interlaced, animated bool
	trailing             int // bytes after the end of the image
	plays                []byte
	metadata             []string
	extra, shared        []chunk
	frames               []frame
}

// chunks splits a file up to its end chunk, and counts the bytes after it. With fix, it accepts a wrong checksum.
func chunks(data []byte, fix bool) ([]chunk, int, error) {
	rest, ok := bytes.CutPrefix(data, []byte(signature))
	if !ok {
		return nil, 0, errPNG
	}
	var list []chunk
	wrong := false
	for {
		if len(rest) < 12 {
			return nil, 0, errPNG
		}
		size := uint64(binary.BigEndian.Uint32(rest))
		if size > uint64(len(rest)-12) {
			return nil, 0, errPNG
		}
		body, sum := rest[4:8+size], binary.BigEndian.Uint32(rest[8+size:])
		wrong = wrong || crc32.ChecksumIEEE(body) != sum
		list = append(list, chunk{string(body[:4]), body[4:]})
		rest = rest[12+size:]
		if list[len(list)-1].name == "IEND" {
			if size != 0 {
				return nil, 0, errPNG
			}
			break
		}
	}
	if wrong && !fix {
		return nil, 0, errChecksum
	}
	return list, len(rest), nil
}

// read parses a file and checks its size before it decodes any pixel.
func read(data []byte, fix bool, limit int64) (*picture, error) {
	list, trailing, err := chunks(data, fix)
	if err != nil {
		return nil, err
	}
	if list[0].name != "IHDR" || len(list[0].data) != 13 {
		return nil, errPNG
	}
	header := list[0].data
	p := &picture{
		width: int(binary.BigEndian.Uint32(header)), height: int(binary.BigEndian.Uint32(header[4:])),
		depth: int(header[8]), interlaced: header[12] == 1, trailing: trailing, frames: []frame{{header: header}},
	}
	channels := map[byte]int64{0: 1, 2: 3, 3: 1, 4: 2, 6: 4}[header[9]]
	if p.width < 1 || p.height < 1 || p.width > 1<<31-1 || p.height > 1<<31-1 || channels == 0 {
		return nil, errPNG
	}
	if row := (int64(p.width)*channels*int64(p.depth) + 7) / 8; row > limit/int64(p.height) {
		return nil, errLarge
	}
	shown := false
	for _, c := range list[1:] {
		if err := p.add(c, header, &shown); err != nil {
			return nil, err
		}
	}
	for i := range p.frames {
		if _, err := p.decode(i); err != nil {
			return nil, errPNG
		}
	}
	return p, nil
}

func (p *picture) add(c chunk, header []byte, shown *bool) error {
	switch c.name {
	case "IDAT":
		*shown = true
		p.frames[0].pixels = append(p.frames[0].pixels, c.data...)
	case "PLTE", "tRNS":
		p.shared = append(p.shared, c)
	case "IEND":
	case "acTL":
		if *shown || len(c.data) != 8 {
			return errPNG
		}
		p.animated, p.plays = true, c.data
	case "fcTL":
		if !p.animated || len(c.data) != 26 {
			return errPNG
		}
		control := c.data[4:]
		if !*shown {
			p.frames[0].control = control
			return nil
		}
		width, height := binary.BigEndian.Uint32(control), binary.BigEndian.Uint32(control[4:])
		if uint64(width) > uint64(p.width) || uint64(height) > uint64(p.height) {
			return errPNG
		}
		p.frames = append(p.frames, frame{header: slices.Concat(control[:8], header[8:]), control: control})
	case "fdAT":
		last := &p.frames[len(p.frames)-1]
		if len(p.frames) == 1 || len(c.data) < 4 {
			return errPNG
		}
		last.pixels = append(last.pixels, c.data[4:]...)
	default:
		if c.name[0] < 'a' {
			return nil
		}
		p.extra = append(p.extra, c)
		if !slices.Contains(p.metadata, c.name) {
			p.metadata = append(p.metadata, c.name)
		}
	}
	return nil
}

// decode makes a still file of one frame, so that the Go decoder checks and reads every frame.
func (p *picture) decode(i int) (image.Image, error) {
	file := []byte(signature)
	list := append([]chunk{{"IHDR", p.frames[i].header}}, p.shared...)
	for _, c := range append(list, chunk{"IDAT", p.frames[i].pixels}, chunk{"IEND", nil}) {
		file = binary.BigEndian.AppendUint32(file, uint32(len(c.data)))
		start := len(file)
		file = append(append(file, c.name...), c.data...)
		file = binary.BigEndian.AppendUint32(file, crc32.ChecksumIEEE(file[start:]))
	}
	return png.Decode(bytes.NewReader(file))
}

// pixel reads the exact stored values as 16 bits, without the rounding of premultiplied colors.
func pixel(img image.Image, x, y int) color.NRGBA64 {
	wide := func(r, g, b, a uint8) color.NRGBA64 {
		return color.NRGBA64{R: uint16(r) * 257, G: uint16(g) * 257, B: uint16(b) * 257, A: uint16(a) * 257}
	}
	of := func(c color.Color) color.NRGBA64 {
		switch c := c.(type) {
		case color.NRGBA:
			return wide(c.R, c.G, c.B, c.A)
		case color.RGBA:
			return wide(c.R, c.G, c.B, c.A)
		}
		return color.NRGBA64Model.Convert(c).(color.NRGBA64)
	}
	switch img := img.(type) {
	case *image.NRGBA:
		return of(img.NRGBAAt(x, y))
	case *image.RGBA:
		return of(img.RGBAAt(x, y))
	case *image.NRGBA64:
		return img.NRGBA64At(x, y)
	case *image.RGBA64:
		c := img.RGBA64At(x, y)
		return color.NRGBA64(c)
	case *image.Gray:
		v := img.GrayAt(x, y).Y
		return wide(v, v, v, 255)
	case *image.Gray16:
		v := img.Gray16At(x, y).Y
		return color.NRGBA64{R: v, G: v, B: v, A: 65535}
	}
	return of(img.At(x, y))
}

// compare checks two decoded images. same means equal values. close means equal under the losses that the call asked for.
func compare(before, after image.Image, o Options) (same, close bool) {
	if before.Bounds() != after.Bounds() {
		return false, false
	}
	same = true
	size := before.Bounds()
	for y := range size.Dy() {
		for x := range size.Dx() {
			a, b := pixel(before, x, y), pixel(after, x, y)
			if a == b {
				continue
			}
			same = false
			near := func(v, w uint16) bool {
				d := int(v) - int(w)
				return d == 0 || o.Scale16 && d >= -129 && d <= 129
			}
			hidden := o.Alpha && a.A == 0 && b.A == 0
			if !near(a.A, b.A) || !hidden && (!near(a.R, b.R) || !near(a.G, b.G) || !near(a.B, b.B)) {
				return false, false
			}
		}
	}
	return same, true
}
