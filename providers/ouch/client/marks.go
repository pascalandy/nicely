package client

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io"
	"os"
)

// marks finds a file that is cut short where ouch 0.8.3 still exits 0, as the intake shows.
// It reads no payload. Any other damage stays for ouch to find.
func marks(path, kind string) (whole bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	r := &reader{r: f, size: info.Size()}
	switch kind {
	case "tar":
		return r.size >= 1024 && r.size%512 == 0 && bytes.Equal(r.at(r.size-1024, 1024), make([]byte, 1024)), r.err
	case "lz":
		return r.lz(), r.err
	case "lz4":
		return r.lz4(), r.err
	case "sz":
		return r.snappy(), r.err
	case "rar":
		return r.rar(), r.err
	}
	return r.size > 0, nil
}

type reader struct {
	r    io.ReaderAt
	size int64
	err  error
}

// at gives n bytes, or zeros past the end, which no walk below takes for a whole file.
func (r *reader) at(pos int64, n int) []byte {
	data := make([]byte, n)
	if _, err := r.r.ReadAt(data, pos); err != nil && err != io.EOF && r.err == nil {
		r.err = err
	}
	return data
}

func (r *reader) word(pos int64) uint32 { return binary.LittleEndian.Uint32(r.at(pos, 4)) }

// lz walks the members from the end. The last 8 bytes of each one give its size.
func (r *reader) lz() bool {
	pos := r.size
	for pos >= 36 {
		size := binary.LittleEndian.Uint64(r.at(pos-8, 8))
		if size < 36 || size > uint64(pos) || string(r.at(pos-int64(size), 4)) != "LZIP" {
			return false
		}
		pos -= int64(size)
	}
	return pos == 0 && r.size > 0
}

// zipBytes adds up the sizes that a zip declares for its files. A name that comes twice counts once, as on the disk.
func zipBytes(path string) (uint64, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = z.Close() }()
	sizes := map[string]uint64{}
	for _, f := range z.File {
		if f.Mode().IsRegular() {
			sizes[f.Name] = f.UncompressedSize64
		}
	}
	total := uint64(0)
	for _, size := range sizes {
		total += size
	}
	return total, nil
}

// lz4 walks the blocks of each frame to its end mark, as the LZ4 frame format defines them.
func (r *reader) lz4() bool {
	pos := int64(0)
	for pos < r.size {
		magic := r.word(pos)
		if magic&0xfffffff0 == 0x184d2a50 {
			pos += 8 + int64(r.word(pos+4))
			continue
		}
		if magic != 0x184d2204 {
			// Another variant, or no lz4 at all: ouch decides.
			return pos == 0
		}
		flags := r.at(pos+4, 1)[0]
		pos += 7
		if flags&0x08 != 0 {
			pos += 8
		}
		if flags&0x01 != 0 {
			pos += 4
		}
		for {
			if pos+4 > r.size {
				return false
			}
			block := int64(r.word(pos) & 0x7fffffff)
			pos += 4
			if block == 0 {
				break
			}
			pos += block
			if flags&0x10 != 0 {
				pos += 4
			}
		}
		if flags&0x04 != 0 {
			pos += 4
		}
	}
	return pos == r.size && pos > 0
}

// snappy walks the chunks of a framed stream. A cut between two chunks leaves no trace.
func (r *reader) snappy() bool {
	pos, data := int64(0), false
	for pos < r.size {
		head := r.word(pos)
		if pos == 0 && head != 0x000006ff {
			return true
		}
		data = data || head&0xff < 2
		pos += 4 + int64(head>>8)
	}
	return pos == r.size && data
}

// rar walks the blocks of a RAR 5 file to its end block. RAR 4 has an optional end, so ouch decides there.
func (r *reader) rar() bool {
	if string(r.at(0, 8)) != "Rar!\x1a\x07\x01\x00" {
		return r.size > 0
	}
	pos := int64(8)
	for pos < r.size {
		// A size, a type, two flags and two lengths fit in 64 bytes.
		head := r.at(pos+4, 64)
		size, n := binary.Uvarint(head)
		if n <= 0 || size == 0 || size > 1<<21 {
			return false
		}
		next := pos + 4 + int64(n) + int64(size)
		var values [4]uint64
		at := n
		for i := range values {
			if (i == 2 && values[1]&1 == 0) || (i == 3 && values[1]&2 == 0) {
				continue
			}
			value, used := binary.Uvarint(head[at:])
			if used <= 0 {
				return false
			}
			values[i], at = value, at+used
		}
		switch values[0] {
		case 4:
			// The headers are encrypted, so no walk can go on.
			return true
		case 5:
			return next <= r.size
		}
		if values[3] > uint64(r.size) {
			return false
		}
		pos = next + int64(values[3])
	}
	return false
}
