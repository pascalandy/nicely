package client

import (
	"bufio"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"io"
	"strconv"
	"strings"
)

// side reads a positive size behind a letter, such as W64.
func side(word, letter string) (int, bool) {
	digits, found := strings.CutPrefix(word, letter)
	n, err := strconv.Atoi(digits)
	return n, found && err == nil && n > 0 && n < 1<<31
}

// pngReader gives the content of the image chunks as one stream, and checks the sum of every chunk.
type pngReader struct {
	file *bufio.Reader
	kind string
	left int64
	sum  uint32
}

func (r *pngReader) next() error {
	var head [8]byte
	if _, err := io.ReadFull(r.file, head[:]); err != nil {
		return errShape
	}
	r.left, r.kind, r.sum = int64(binary.BigEndian.Uint32(head[:])), string(head[4:]), crc32.ChecksumIEEE(head[4:])
	return nil
}

func (r *pngReader) content(p []byte) (int, error) {
	n, err := r.file.Read(p[:min(int64(len(p)), r.left)])
	r.sum = crc32.Update(r.sum, crc32.IEEETable, p[:n])
	r.left -= int64(n)
	return n, err
}

func (r *pngReader) finish() error {
	buffer := make([]byte, 4096)
	for r.left > 0 {
		if _, err := r.content(buffer); err != nil {
			return errShape
		}
	}
	var sum [4]byte
	if _, err := io.ReadFull(r.file, sum[:]); err != nil || binary.BigEndian.Uint32(sum[:]) != r.sum {
		return errShape
	}
	return nil
}

func (r *pngReader) Read(p []byte) (int, error) {
	for r.kind == "IDAT" && r.left == 0 {
		if err := r.finish(); err != nil {
			return 0, err
		}
		if err := r.next(); err != nil {
			return 0, err
		}
	}
	if r.kind != "IDAT" {
		return 0, io.EOF
	}
	return r.content(p)
}

// readPNG inflates every row. heif-dec writes RGB or RGBA with 8 or 16 bits, without interlacing.
func readPNG(file io.Reader) (Picture, error) {
	r := &pngReader{file: bufio.NewReaderSize(file, 1<<16)}
	magic, head := make([]byte, 8), make([]byte, 13)
	if _, err := io.ReadFull(r.file, magic); err != nil || string(magic) != "\x89PNG\r\n\x1a\n" {
		return Picture{}, errShape
	}
	if r.next() != nil || r.kind != "IHDR" || r.left != 13 {
		return Picture{}, errShape
	}
	for read := 0; read < len(head); {
		n, err := r.content(head[read:])
		if err != nil {
			return Picture{}, errShape
		}
		read += n
	}
	p := Picture{Width: int(binary.BigEndian.Uint32(head)), Height: int(binary.BigEndian.Uint32(head[4:])), Depth: int(head[8]), Alpha: head[9] == 6}
	samples := int64(3)
	if p.Alpha {
		samples = 4
	}
	if p.Width < 1 || p.Height < 1 || p.Depth != 8 && p.Depth != 16 || head[9] != 2 && head[9] != 6 || string(head[10:]) != "\x00\x00\x00" {
		return p, errShape
	}
	for r.kind != "IDAT" {
		if r.finish() != nil || r.next() != nil || r.kind == "IEND" {
			return p, errShape
		}
	}
	pixels, err := zlib.NewReader(r)
	if err != nil {
		return p, errShape
	}
	row := 1 + int64(p.Width)*samples*int64(p.Depth/8)
	if n, err := io.Copy(io.Discard, pixels); err != nil || n != row*int64(p.Height) {
		return p, errShape
	}
	if n, err := io.Copy(io.Discard, r); err != nil || n != 0 {
		return p, errShape
	}
	for r.kind != "IEND" {
		if r.finish() != nil || r.next() != nil {
			return p, errShape
		}
	}
	if r.left != 0 || r.finish() != nil {
		return p, errShape
	}
	if _, err := r.file.ReadByte(); err != io.EOF { //nolint:errorlint // ReadByte gives io.EOF itself.
		return p, errShape
	}
	return p, nil
}

// readTIFF checks the one directory that heif-dec writes, and that each row of samples lies inside the file.
func readTIFF(r *io.SectionReader) (Picture, error) {
	order := binary.LittleEndian
	head := make([]byte, 8)
	if _, err := r.ReadAt(head, 0); err != nil || string(head[:4]) != "II*\x00" {
		return Picture{}, errShape
	}
	at := int64(order.Uint32(head[4:]))
	count := make([]byte, 2)
	if _, err := r.ReadAt(count, at); err != nil {
		return Picture{}, errShape
	}
	entries := make([]byte, 12*int(order.Uint16(count))+4)
	if _, err := r.ReadAt(entries, at+2); err != nil && err != io.EOF || order.Uint32(entries[len(entries)-4:]) != 0 { //nolint:errorlint // ReadAt gives io.EOF itself.
		return Picture{}, errShape
	}
	tags := map[uint16][]uint32{}
	for ; len(entries) > 4; entries = entries[12:] {
		values, ok := tiffValues(r, entries[:12])
		if !ok {
			return Picture{}, errShape
		}
		tags[order.Uint16(entries)] = values
	}
	one := func(tag uint16) int {
		if v := tags[tag]; len(v) > 0 {
			return int(v[0])
		}
		return 0
	}
	p := Picture{Width: one(256), Height: one(257), Depth: one(258), Alpha: one(277) == 4}
	offsets, sizes := tags[273], tags[279]
	if p.Width < 1 || p.Height < 1 || p.Depth < 8 || p.Depth > 16 || one(277) != 3 && one(277) != 4 || one(259) != 1 || one(278) != 1 ||
		len(offsets) != p.Height || len(sizes) != p.Height {
		return p, errShape
	}
	row := (int64(p.Width)*int64(one(277))*int64(p.Depth) + 7) / 8
	for i := range offsets {
		if int64(sizes[i]) != row || offsets[i] < 8 || int64(offsets[i])+row > r.Size() {
			return p, errShape
		}
	}
	return p, nil
}

// tiffValues reads the whole numbers of one entry. It gives no value for another type.
func tiffValues(r *io.SectionReader, entry []byte) ([]uint32, bool) {
	order := binary.LittleEndian
	size := map[uint16]int64{3: 2, 4: 4}[order.Uint16(entry[2:])]
	total := size * int64(order.Uint32(entry[4:]))
	if size == 0 {
		return nil, true
	}
	if total > r.Size() {
		return nil, false
	}
	data := entry[8:12]
	if total > 4 {
		data = make([]byte, total)
		if n, _ := r.ReadAt(data, int64(order.Uint32(entry[8:]))); int64(n) != total {
			return nil, false
		}
	}
	var values []uint32
	for ; total > 0; total -= size {
		if size == 2 {
			values = append(values, uint32(order.Uint16(data)))
		} else {
			values = append(values, order.Uint32(data))
		}
		data = data[size:]
	}
	return values, true
}

// readWebP walks the chunks, whose sizes must fill the file, and reads the size of the image.
func readWebP(r *io.SectionReader) (Picture, error) {
	head := make([]byte, 12)
	order := binary.LittleEndian
	if _, err := r.ReadAt(head, 0); err != nil || string(head[:4]) != "RIFF" || string(head[8:]) != "WEBP" || int64(order.Uint32(head[4:]))+8 != r.Size() {
		return Picture{}, errShape
	}
	p, images := Picture{Depth: 8}, 0
	for at := int64(12); at < r.Size(); {
		chunk := make([]byte, 18)
		if n, _ := r.ReadAt(chunk, at); n < 8 {
			return p, errShape
		}
		size := int64(order.Uint32(chunk[4:]))
		body := chunk[8:]
		if at += 8 + size + size%2; at > r.Size() {
			return p, errShape
		}
		switch string(chunk[:4]) {
		case "ALPH":
			p.Alpha = true
		case "VP8 ":
			if string(body[3:6]) != "\x9d\x01\x2a" {
				return p, errShape
			}
			p.Width, p.Height = int(order.Uint16(body[6:])&0x3fff), int(order.Uint16(body[8:])&0x3fff)
			images++
		case "VP8L":
			bits := order.Uint32(body[1:])
			if body[0] != 0x2f {
				return p, errShape
			}
			p.Width, p.Height, p.Alpha = int(bits&0x3fff)+1, int(bits>>14&0x3fff)+1, bits>>28&1 == 1
			images++
		}
	}
	if images != 1 || p.Width < 1 || p.Height < 1 {
		return p, errShape
	}
	return p, nil
}
