package client

import (
	"bufio"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
)

var errPNG = errors.New("malformed PNG file")

// chunkReader reads the chunks of a PNG file, and gives the content of its IDAT chunks as one stream.
type chunkReader struct {
	file *bufio.Reader
	name string
	left uint32
	sum  uint32
}

func (r *chunkReader) next() error {
	var head [8]byte
	if _, err := io.ReadFull(r.file, head[:]); err != nil {
		return errPNG
	}
	r.left, r.name = binary.BigEndian.Uint32(head[:4]), string(head[4:])
	r.sum = crc32.ChecksumIEEE(head[4:])
	return nil
}

func (r *chunkReader) content(p []byte) (int, error) {
	n, err := r.file.Read(p[:min(len(p), int(r.left))])
	r.sum = crc32.Update(r.sum, crc32.IEEETable, p[:n])
	r.left -= uint32(n)
	return n, err
}

// finish reads the rest of a chunk, and checks its sum.
func (r *chunkReader) finish() error {
	buffer := make([]byte, 4096)
	for r.left > 0 {
		if _, err := r.content(buffer); err != nil {
			return errPNG
		}
	}
	var sum [4]byte
	if _, err := io.ReadFull(r.file, sum[:]); err != nil || binary.BigEndian.Uint32(sum[:]) != r.sum {
		return errPNG
	}
	return nil
}

func (r *chunkReader) Read(p []byte) (int, error) {
	for r.left == 0 {
		if r.name != "IDAT" {
			return 0, io.EOF
		}
		if err := r.finish(); err != nil {
			return 0, err
		}
		if err := r.next(); err != nil {
			return 0, err
		}
	}
	if r.name != "IDAT" {
		return 0, io.EOF
	}
	return r.content(p)
}

// readPNG decodes every row of an image as a stream, because the largest one holds 4 GB of pixels.
func readPNG(file io.Reader) (drawing, error) {
	var d drawing
	r := &chunkReader{file: bufio.NewReaderSize(file, 1<<16)}
	magic, header := make([]byte, 8), make([]byte, 13)
	if _, err := io.ReadFull(r.file, magic); err != nil || string(magic) != "\x89PNG\r\n\x1a\n" {
		return d, errPNG
	}
	if err := r.next(); err != nil || r.name != "IHDR" || r.left != 13 {
		return d, errPNG
	}
	for read := 0; read < len(header); {
		n, err := r.content(header[read:])
		if err != nil {
			return d, errPNG
		}
		read += n
	}
	width, height := binary.BigEndian.Uint32(header), binary.BigEndian.Uint32(header[4:])
	// The program writes 8 bits for each sample, without a palette or interlacing. A color image is opaque.
	samples := map[string]int{"\x08\x02\x00\x00\x00": 3, "\x08\x06\x00\x00\x00": 4}[string(header[8:])]
	if samples == 0 || width < 1 || width > maxSide || height < 1 || height > maxSide {
		return d, errPNG
	}
	for r.name != "IDAT" {
		if err := r.finish(); err != nil {
			return d, err
		}
		if err := r.next(); err != nil || r.name == "IEND" {
			return d, errPNG
		}
	}
	visible, err := readRows(r, int(width), int(height), samples)
	if err != nil {
		return d, err
	}
	for r.name != "IEND" {
		if err := r.finish(); err != nil {
			return d, err
		}
		if err := r.next(); err != nil {
			return d, err
		}
	}
	if r.left != 0 || r.finish() != nil {
		return d, errPNG
	}
	if _, err := r.file.ReadByte(); !errors.Is(err, io.EOF) {
		return d, errPNG
	}
	d.sizes, d.Unit = [][2]float64{{float64(width), float64(height)}}, "px"
	d.Transparent, d.Visible = samples == 4, visible
	return d, nil
}

// readRows inflates and restores each row, and counts the pixels that are not fully transparent.
func readRows(r io.Reader, width, height, samples int) (int, error) {
	inflated, err := zlib.NewReader(r)
	if err != nil {
		return 0, errPNG
	}
	visible, above, row := 0, make([]byte, width*samples), make([]byte, 1+width*samples)
	for range height {
		if _, err := io.ReadFull(inflated, row); err != nil {
			return 0, errPNG
		}
		if !restore(row[0], row[1:], above, samples) {
			return 0, errPNG
		}
		copy(above, row[1:])
		if samples == 3 {
			visible += width
			continue
		}
		for i := 3; i < len(above); i += 4 {
			if above[i] != 0 {
				visible++
			}
		}
	}
	// The end of the stream holds its checksum, and no more data can follow.
	if n, err := io.Copy(io.Discard, inflated); err != nil || n != 0 {
		return 0, errPNG
	}
	if n, err := io.Copy(io.Discard, r); err != nil || n != 0 {
		return 0, errPNG
	}
	return visible, nil
}

// restore undoes the filter of one row, as the PNG specification defines it.
func restore(filter byte, row, above []byte, samples int) bool {
	if filter > 4 {
		return false
	}
	for i := range row {
		var left, corner byte
		if i >= samples {
			left, corner = row[i-samples], above[i-samples]
		}
		switch filter {
		case 1:
			row[i] += left
		case 2:
			row[i] += above[i]
		case 3:
			row[i] += byte((int(left) + int(above[i])) / 2)
		case 4:
			row[i] += paeth(left, above[i], corner)
		}
	}
	return true
}

func paeth(left, above, corner byte) byte {
	distance := func(n byte) int {
		d := int(left) + int(above) - int(corner) - int(n)
		return max(d, -d)
	}
	switch a, b, c := distance(left), distance(above), distance(corner); {
	case a <= b && a <= c:
		return left
	case b <= c:
		return above
	}
	return corner
}
