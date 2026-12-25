package client

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"syscall"
)

// chunk is the size of one comparison. ddrescue uses the same size for one read, and to repeat fill data.
const chunk = 64 * 1024

const sector = 512

// piece is a part of an output with new data. The function read gives its bytes from an offset inside the piece.
type piece struct {
	Range
	read func(buf []byte, offset int64) error
}

// copied is a piece that comes from a position of a file.
func copied(to Range, from io.ReaderAt, position int64) piece {
	return piece{to, func(buf []byte, offset int64) error {
		_, err := from.ReadAt(buf, position+offset)
		return err
	}}
}

// filled is a piece that repeats the fill data. With location, each sector starts with its place in the input.
func filled(to Range, data []byte, location bool, position int64, status byte) piece {
	return piece{to, func(buf []byte, offset int64) error {
		for i := range buf {
			buf[i] = data[(offset+int64(i))%chunk%int64(len(data))]
		}
		if !location {
			return nil
		}
		for at := offset - offset%sector; at < offset+int64(len(buf)); at += sector {
			place := position + at
			text := fmt.Appendf(nil, "\n# position 0x%08X sector 0x%08X status %c ", place, place/sector, status)
			// ddrescue cuts a text that is longer than a short last sector, and ends it with a zero byte.
			if room := to.End - to.Start - at; int64(len(text)) > room {
				text = append(text[:room-1], 0)
			}
			for i, c := range text {
				if n := at + int64(i) - offset; n >= 0 && n < int64(len(buf)) {
					buf[n] = c
				}
			}
		}
		return nil
	}}
}

// errDiffers starts the error of compare for other data, and not the one of a failed read.
var errDiffers = errors.New("the output differs from the expected data")

// compare reads a whole output. It must hold each piece, and elsewhere the bytes of base, then zeros after its end.
func compare(r io.Reader, size int64, base io.ReaderAt, pieces []piece) error {
	got, want := make([]byte, chunk), make([]byte, chunk)
	for pos := int64(0); pos < size; {
		n := min(chunk, size-pos)
		if _, err := io.ReadFull(r, got[:n]); err != nil {
			return fmt.Errorf("the output is too short: %w", err)
		}
		clear(want)
		if base != nil {
			if _, err := base.ReadAt(want[:n], pos); err != nil && !errors.Is(err, io.EOF) {
				return err
			}
		}
		for len(pieces) > 0 && pieces[0].End <= pos {
			pieces = pieces[1:]
		}
		for _, p := range pieces {
			if p.Start >= pos+n {
				break
			}
			from, to := max(p.Start, pos)-pos, min(p.End, pos+n)-pos
			err := p.read(want[from:to], pos+from-p.Start)
			if errors.Is(err, syscall.EIO) {
				// A failing disk can refuse a second read of data that ddrescue already saved.
				copy(want[from:to], got[from:to])
			} else if err != nil {
				return err
			}
		}
		if !bytes.Equal(got[:n], want[:n]) {
			return fmt.Errorf("%w after byte %d", errDiffers, pos)
		}
		pos += n
	}
	if n, err := io.ReadFull(r, got[:1]); n != 0 || !errors.Is(err, io.EOF) {
		return errors.New("the output is longer than expected")
	}
	return nil
}
