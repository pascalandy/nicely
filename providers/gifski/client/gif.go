package client

import (
	"bufio"
	"bytes"
	"compress/lzw"
	"encoding/binary"
	"errors"
	"io"
)

// longest is the longest frame that gifski writes, in hundredths of a second. It cuts the rest.
const longest = 30000

// Facts describes a complete GIF.
type Facts struct {
	Width, Height, Frames, Colors int
	Centiseconds                  int
	// Repeat is -1 for one play, 0 for no end, and else the stored count.
	Repeat int
	// FixedColor tells whether a palette holds the color of the request.
	FixedColor bool
	cut        bool
}

var errGIF = errors.New("gifski wrote a malformed GIF")

// blocks reads the data blocks of one part of a GIF, up to the empty block that ends it.
type blocks struct {
	in   *bufio.Reader
	left int
	done bool
}

func (b *blocks) Read(p []byte) (int, error) {
	if b.left == 0 && !b.done {
		n, err := b.in.ReadByte()
		if err != nil {
			return 0, errGIF
		}
		b.left, b.done = int(n), n == 0
	}
	if b.done {
		return 0, io.EOF
	}
	n, err := b.in.Read(p[:min(len(p), b.left)])
	b.left -= n
	if err == io.EOF {
		err = errGIF
	}
	return n, err
}

type gifReader struct {
	*Facts
	in    *bufio.Reader
	color []byte
}

// palette reads one color table, when the flags of a header announce one.
func (g gifReader) palette(flags byte) error {
	if flags&0x80 == 0 {
		return nil
	}
	table := make([]byte, 3*(2<<(flags&7)))
	if _, err := io.ReadFull(g.in, table); err != nil {
		return errGIF
	}
	g.Colors = max(g.Colors, len(table)/3)
	for i := 0; i < len(table) && g.color != nil; i += 3 {
		g.FixedColor = g.FixedColor || bytes.Equal(table[i:i+3], g.color)
	}
	return nil
}

func (g gifReader) extension() error {
	label, err := g.in.ReadByte()
	if err != nil {
		return errGIF
	}
	data, err := io.ReadAll(&blocks{in: g.in})
	switch {
	case err != nil:
		return err
	case label == 0xf9 && len(data) == 4:
		delay := int(binary.LittleEndian.Uint16(data[1:]))
		g.Centiseconds += delay
		g.cut = g.cut || delay == longest
	case label == 0xf9:
		return errGIF
	case label == 0xff && len(data) == 14 && string(data[:11]) == "NETSCAPE2.0" && data[11] == 1:
		g.Repeat = int(binary.LittleEndian.Uint16(data[12:]))
	}
	return nil
}

// frame decodes the pixels of one frame, and refuses a frame with too few or too many.
func (g gifReader) frame() error {
	head := make([]byte, 9)
	if _, err := io.ReadFull(g.in, head); err != nil {
		return errGIF
	}
	at := func(i int) int { return int(binary.LittleEndian.Uint16(head[i:])) }
	if at(4) == 0 || at(6) == 0 || at(0)+at(4) > g.Width || at(2)+at(6) > g.Height {
		return errGIF
	}
	if err := g.palette(head[8]); err != nil {
		return err
	}
	bits, err := g.in.ReadByte()
	if err != nil || bits < 2 || bits > 8 {
		return errGIF
	}
	data := &blocks{in: g.in}
	pixels := lzw.NewReader(data, lzw.LSB, int(bits))
	n, err := io.Copy(io.Discard, pixels)
	// gifski can leave out the end code after the last pixel, as other writers do.
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) || n != int64(at(4))*int64(at(6)) {
		return errGIF
	}
	if rest, err := io.Copy(io.Discard, data); err != nil || rest > 0 {
		return errGIF
	}
	g.Frames++
	return pixels.Close()
}

// readGIF decodes a whole GIF without keeping its pixels.
func readGIF(file io.Reader, color []byte) (Facts, error) {
	f := Facts{Repeat: once}
	g := gifReader{Facts: &f, in: bufio.NewReader(file), color: color}
	head := make([]byte, 13)
	if _, err := io.ReadFull(g.in, head); err != nil || string(head[:6]) != "GIF89a" {
		return f, errGIF
	}
	f.Width, f.Height = int(binary.LittleEndian.Uint16(head[6:])), int(binary.LittleEndian.Uint16(head[8:]))
	if err := g.palette(head[10]); err != nil {
		return f, err
	}
	for {
		kind, err := g.in.ReadByte()
		if err != nil {
			return f, errGIF
		}
		switch kind {
		case 0x21:
			err = g.extension()
		case 0x2c:
			err = g.frame()
		case 0x3b:
			if _, err := g.in.ReadByte(); err != io.EOF || f.Frames == 0 {
				return f, errGIF
			}
			return f, nil
		default:
			err = errGIF
		}
		if err != nil {
			return f, err
		}
	}
}
