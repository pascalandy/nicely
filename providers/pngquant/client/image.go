package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image/png"
	"slices"
)

const signature = "\x89PNG\r\n\x1a\n"

// picture holds what the chunks of a PNG say about it.
type picture struct {
	width, height int
	colors        int // The entries of the palette, or 0 without one.
	metadata      int // The chunks that change no pixel.
	animated      bool
}

// pixelChunks lists the chunks that a viewer needs to draw the pixels. The color chunks belong
// here, because pngquant converts the pixels when it drops one of them.
var pixelChunks = []string{"IHDR", "PLTE", "tRNS", "IDAT", "IEND", "gAMA", "cHRM", "sRGB", "iCCP", "sBIT"}

// scan walks the chunks of a PNG up to its end chunk, and returns the bytes after it.
func scan(raw []byte) (picture, []byte, error) {
	rest, ok := bytes.CutPrefix(raw, []byte(signature))
	if !ok {
		return picture{}, nil, errors.New("no PNG signature")
	}
	var p picture
	for len(rest) >= 12 {
		size := uint64(binary.BigEndian.Uint32(rest))
		if size > uint64(len(rest)-12) {
			break
		}
		name, data := string(rest[4:8]), rest[8:8+size]
		rest = rest[12+size:]
		switch name {
		case "IHDR":
			if len(data) != 13 {
				return picture{}, nil, errors.New("invalid PNG header")
			}
			p.width, p.height = int(binary.BigEndian.Uint32(data)), int(binary.BigEndian.Uint32(data[4:]))
		case "PLTE":
			p.colors = len(data) / 3
		case "acTL":
			p.animated = true
		case "IEND":
			if p.width < 1 || p.height < 1 {
				return picture{}, nil, errors.New("PNG without a size")
			}
			return p, rest, nil
		}
		if !slices.Contains(pixelChunks, name) && name != "acTL" && name != "fcTL" && name != "fdAT" {
			p.metadata++
		}
	}
	return picture{}, nil, errors.New("truncated PNG")
}

// check decodes a whole result, and compares it with the input and with the request.
func (r Request) check(raw []byte, in picture, colors int) (picture, error) {
	out, rest, err := scan(raw)
	switch {
	case err != nil:
		return picture{}, err
	case len(rest) != 0:
		return picture{}, errors.New("data after the end of the PNG")
	case out.width != in.width || out.height != in.height:
		return picture{}, fmt.Errorf("result of %dx%d from an input of %dx%d", out.width, out.height, in.width, in.height)
	case out.colors < 1 || out.colors > colors:
		return picture{}, fmt.Errorf("result has %d colors, not 1 to %d", out.colors, colors)
	case r.Strip && out.metadata != 0:
		return picture{}, errors.New("result still holds metadata")
	}
	if _, err := png.Decode(bytes.NewReader(raw)); err != nil {
		return picture{}, err
	}
	return out, nil
}
