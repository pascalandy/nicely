package client

import (
	"bufio"
	"compress/flate"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
)

// Expand only in scratch so sdcv reads exactly the bytes we checked.
// Reading through EOF verifies gzip's CRC and uncompressed size.
func expand(path, suffix string) bool {
	f, err := os.Open(path + suffix)
	if os.IsNotExist(err) {
		return true
	}
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	input := bufio.NewReader(f)
	z, err := gzip.NewReader(input)
	if err != nil {
		return false
	}
	defer func() { _ = z.Close() }()
	z.Multistream(false)
	start, err := f.Seek(0, io.SeekCurrent)
	if err != nil {
		return false
	}
	start -= int64(input.Buffered())
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return false
	}
	size, err := io.Copy(out, z)
	if closeErr := out.Close(); err != nil || closeErr != nil || size == 0 {
		return false
	}
	if _, err = input.ReadByte(); !errors.Is(err, io.EOF) {
		return false
	}
	if suffix == ".dz" && !validChunks(f, z.Extra, start, size) {
		return false
	}
	return os.Remove(path+suffix) == nil
}

// Dictzip adds a random-access table to the gzip extra fields.
// Each chunk ends with a full flush, then a final deflate block follows.
func validChunks(f *os.File, extra []byte, start, size int64) bool {
	le := binary.LittleEndian
	seen := false
	for len(extra) > 0 {
		if len(extra) < 4 {
			return false
		}
		id, n := string(extra[:2]), int(le.Uint16(extra[2:]))
		if n > len(extra)-4 {
			return false
		}
		table := extra[4 : 4+n]
		extra = extra[4+n:]
		if id != "RA" {
			continue
		}
		if seen || n < 6 || le.Uint16(table) != 1 {
			return false
		}
		seen = true
		width, count := int64(le.Uint16(table[2:])), int64(le.Uint16(table[4:]))
		if width == 0 || count == 0 || int64(n) != 6+2*count || (size-1)/width+1 != count {
			return false
		}
		info, err := f.Stat()
		if err != nil {
			return false
		}
		for i := 6; i < n; i += 2 {
			length := int64(le.Uint16(table[i:]))
			if length == 0 {
				return false
			}
			chunk := io.NewSectionReader(f, start, length)
			start += length
			// Finish a full-flush block independently to check both the
			// compressed boundaries and the declared uncompressed width.
			r := flate.NewReader(io.MultiReader(chunk, strings.NewReader("\x03\x00")))
			got, err := io.Copy(io.Discard, r)
			if closeErr := r.Close(); err != nil || closeErr != nil || got != min(width, size) {
				return false
			}
			size -= got
		}
		// Some writers include the final empty block in the last chunk.
		if start != info.Size()-8 && start != info.Size()-10 {
			return false
		}
	}
	return true
}
