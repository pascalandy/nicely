package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"

	"github.com/pascalandy/nicely/sdk/platform"
)

// SQLite stops replay at the first bad frame. Validate the current WAL generation
// before a partial replay can appear to be a successful, empty view.
// See https://sqlite.org/fileformat2.html#walformat
type journal struct {
	pages, shrinkFrom, shrinkTo uint32
	pageSize                    uint32
}

func (j *journal) valid(path, src string) bool {
	f, err := os.Open(path + "-wal")
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var h [32]byte
	if _, err = io.ReadFull(f, h[:]); err != nil {
		return errors.Is(err, io.EOF)
	}
	be := binary.BigEndian
	magic := be.Uint32(h[:])
	page := be.Uint32(h[8:])
	if magic&^1 != 0x377f0682 || be.Uint32(h[4:]) != 3007000 || page < 512 || page > 65536 || page&(page-1) != 0 {
		return false
	}
	var order binary.ByteOrder = binary.LittleEndian
	if magic&1 != 0 {
		order = be
	}
	sum := walSum{}
	sum.add(order, h[:24])
	if !sum.matches(h[24:]) {
		return false
	}
	j.pageSize = page
	frame := make([]byte, 24+page)
	var committed uint32
	var spill uint32
	for n := uint32(0); ; n++ {
		_, err := io.ReadFull(f, frame)
		if errors.Is(err, io.EOF) {
			return spill != 1
		}
		if err != nil {
			return false
		}
		pg, size := be.Uint32(frame), be.Uint32(frame[4:])
		if pg == 0 {
			return false
		}
		if spill > 0 {
			// The first two remaining frames must form a detached checksum
			// chain. Later pages can have been rewritten in place.
			if spill == 1 {
				sum.add(order, frame[:8])
				sum.add(order, frame[24:])
				if !sum.matches(frame[16:24]) {
					return false
				}
			}
			spill++
			// SQLite may leave zeroed salts and checksums during deferred writes.
			if size != 0 || pg <= j.pages || (!bytes.Equal(frame[8:16], h[16:24]) && !bytes.Equal(frame[8:24], make([]byte, 16))) {
				return false
			}
			continue
		}
		if !bytes.Equal(frame[8:16], h[16:24]) {
			// Restart increments salt-1 and randomizes salt-2. A single flipped
			// salt byte must never hide a later commit.
			info, err := f.Stat()
			return err == nil && committed > 0 && (info.Size()-32)%int64(len(frame)) == 0 &&
				be.Uint32(frame[8:])+1 == be.Uint32(h[16:]) && !bytes.Equal(frame[12:16], h[20:24])
		}
		next := sum
		next.add(order, frame[:8])
		next.add(order, frame[24:])
		if !next.matches(frame[16:24]) {
			// Rollback followed by a shorter transaction overwrites the start
			// of a spill. Require independent evidence of its exact boundary.
			if committed == 0 || committed != n || size != 0 || pg <= j.pages || !j.indexMatches(src, h[:], n, sum) {
				return false
			}
			spill = 1
			sum = walSum{be.Uint32(frame[16:]), be.Uint32(frame[20:])}
			continue
		}
		sum = next
		if size != 0 {
			committed = n + 1
			if size < j.pages {
				j.shrinkFrom, j.shrinkTo = j.pages, size
			}
			j.pages = size
		}
	}
}

// The two native-endian wal-index headers must agree with each other,
// their checksum and the last fully validated commit. Never open SQLite
// on the original or use index contents to replay frames.
func (j journal) indexMatches(src string, h []byte, n uint32, sum walSum) bool {
	path := src + "-shm"
	if platform.CheckRegularInput(path) != nil {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var buf [96]byte
	if _, err = io.ReadFull(f, buf[:]); err != nil || !bytes.Equal(buf[:48], buf[48:]) {
		return false
	}
	b := buf[:48]
	native := binary.NativeEndian
	var check walSum
	check.add(native, b[:40])
	return native.Uint32(b) == 3007000 && b[12] == 1 && b[13] == h[3]&1 &&
		native.Uint16(b[14:]) == uint16(j.pageSize|j.pageSize>>16) &&
		native.Uint32(b[16:]) == n && native.Uint32(b[20:]) == j.pages &&
		native.Uint32(b[24:]) == sum.a && native.Uint32(b[28:]) == sum.b &&
		bytes.Equal(b[32:40], h[16:24]) &&
		native.Uint32(b[40:]) == check.a && native.Uint32(b[44:]) == check.b
}

type walSum struct{ a, b uint32 }

func (s *walSum) add(order binary.ByteOrder, b []byte) {
	for len(b) >= 8 {
		s.a += order.Uint32(b) + s.b
		s.b += order.Uint32(b[4:]) + s.a
		b = b[8:]
	}
}

func (s walSum) matches(b []byte) bool {
	return s.a == binary.BigEndian.Uint32(b) && s.b == binary.BigEndian.Uint32(b[4:])
}
