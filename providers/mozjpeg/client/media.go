package client

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"strconv"
)

// Stop each read at a possible EOI. jpeg.Decode buffers ahead and could
// otherwise consume a trailer. A marker inside metadata just splits a read.
type jpegStream struct{ *bufio.Reader }

func (s jpegStream) Read(p []byte) (int, error) {
	n := min(len(p), 4096)
	b, err := s.Peek(n)
	if len(b) == 0 {
		return 0, err
	}
	if i := bytes.Index(b, []byte{255, 217}); i >= 0 {
		b = b[:i+2]
	} else if len(b) > 1 && b[len(b)-1] == 255 {
		b = b[:len(b)-1]
	}
	return s.Reader.Read(p[:len(b)])
}

func decodeJPEG(r io.Reader) (image.Image, error) {
	s := jpegStream{bufio.NewReader(r)}
	img, err := jpeg.Decode(s)
	if err == nil && !atEnd(s.Reader) {
		err = io.ErrUnexpectedEOF
	}
	return img, err
}
func atEnd(r *bufio.Reader) bool { _, err := r.ReadByte(); return errors.Is(err, io.EOF) }

// MozJPEG -strict checks decoding but some readers stop after the last row.
func (r Request) source() (image.Rectangle, image.Image, error) {
	f, err := os.Open(r.Input)
	if err != nil {
		return image.Rectangle{}, nil, err
	}
	defer func() { _ = f.Close() }()
	if r.Verb != "encode" {
		img, err := decodeJPEG(f)
		if err == nil {
			return img.Bounds(), img, nil
		}
	} else if bounds, ok := raster(bufio.NewReader(f)); ok {
		return bounds, nil, nil
	}
	return image.Rectangle{}, nil, &InvalidMediaError{r.Input}
}

func raster(r *bufio.Reader) (image.Rectangle, bool) {
	h, err := r.Peek(2)
	if err != nil {
		return image.Rectangle{}, false
	}
	switch string(h) {
	case "\x89P":
		img, err := png.Decode(r)
		if err == nil && atEnd(r) {
			return img.Bounds(), true
		}
	case "BM":
		h, err := r.Peek(26)
		if err == nil {
			le := binary.LittleEndian
			size := int64(le.Uint32(h[2:]))
			w, y := int(le.Uint16(h[18:])), int(le.Uint16(h[20:]))
			if le.Uint32(h[14:]) != 12 {
				w = int(le.Uint32(h[18:]))
				y = int(int32(le.Uint32(h[22:])))
			}
			n, err := io.Copy(io.Discard, r)
			return image.Rect(0, 0, w, max(y, -y)), err == nil && n == size
		}
	case "P2", "P3", "P5", "P6":
		kind := h[1]
		_, _ = r.Discard(2)
		w, y, depth := number(r), number(r), number(r)
		if w <= 0 || y <= 0 || w > 65535 || y > 65535 || depth <= 0 || depth > 65535 {
			break
		}
		count := int64(w) * int64(y)
		if kind == '3' || kind == '6' {
			count *= 3
		}
		if kind == '2' || kind == '3' {
			for ; count > 0; count-- {
				if v := number(r); v < 0 || v > depth {
					return image.Rectangle{}, false
				}
			}
			_, err := nextToken(r)
			return image.Rect(0, 0, w, y), errors.Is(err, io.EOF)
		}
		if depth > 255 {
			count *= 2
		}
		_, err := io.CopyN(io.Discard, r, count)
		return image.Rect(0, 0, w, y), err == nil && atEnd(r)
	default:
		return targa(r)
	}
	return image.Rectangle{}, false
}

func nextToken(r *bufio.Reader) (byte, error) {
	for {
		c, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		if c == '#' {
			for c != '\n' && err == nil {
				c, err = r.ReadByte()
			}
			continue
		}
		if c > ' ' {
			return c, nil
		}
	}
}

func number(r *bufio.Reader) int {
	c, err := nextToken(r)
	if err != nil {
		return -1
	}
	var digits []byte
	for c >= '0' && c <= '9' {
		if len(digits) > 9 {
			return -1
		}
		digits = append(digits, c)
		c, err = r.ReadByte()
		if err != nil {
			break
		}
	}
	if err == nil && c > 32 {
		if c != 35 {
			return -1
		}
		_ = r.UnreadByte()
	}
	n, err := strconv.Atoi(string(digits))
	if err != nil {
		return -1
	}
	return n
}

func targa(r *bufio.Reader) (image.Rectangle, bool) {
	var h [18]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return image.Rectangle{}, false
	}
	le := binary.LittleEndian
	w, y := int(le.Uint16(h[12:])), int(le.Uint16(h[14:]))
	bounds := image.Rect(0, 0, w, y)
	skip := int(h[0]) + int(le.Uint16(h[5:]))*((int(h[7])+7)/8)
	if _, err := r.Discard(skip); err != nil {
		return bounds, false
	}
	for left := int64(w) * int64(y); left > 0; {
		n, samples := left, left
		if h[2]&8 != 0 {
			packet, err := r.ReadByte()
			if err != nil {
				return bounds, false
			}
			n = int64(packet&127) + 1
			samples = n
			if packet&128 != 0 {
				samples = 1
			}
		}
		if _, err := io.CopyN(io.Discard, r, samples*((int64(h[16])+7)/8)); err != nil || n > left {
			return bounds, false
		}
		left -= n
	}
	// TGA 2.0 can append extension and developer areas before its footer.
	var tail [26]byte
	n, err := io.ReadFull(r, tail[:])
	if n == 0 && errors.Is(err, io.EOF) {
		return bounds, true
	}
	if err != nil {
		return bounds, false
	}
	for {
		b, err := r.ReadByte()
		if err != nil {
			return bounds, errors.Is(err, io.EOF) && string(tail[8:]) == "TRUEVISION-XFILE.\x00"
		}
		copy(tail[:], tail[1:])
		tail[25] = b
	}
}
