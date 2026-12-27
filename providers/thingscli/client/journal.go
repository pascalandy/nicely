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
	backfilled                  []byte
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
	index := j.readIndex(src, h[:])
	var pageOne, backfilled []byte
	var committed uint32
	var indexed bool
	for n := uint32(0); ; n++ {
		_, err := io.ReadFull(f, frame)
		if errors.Is(err, io.EOF) {
			return index.commit == 0 || indexed
		}
		if err != nil {
			return false
		}
		pg, size := be.Uint32(frame), be.Uint32(frame[4:])
		if pg == 0 {
			return false
		}
		next := sum
		next.add(order, frame[:8])
		next.add(order, frame[24:])
		if !bytes.Equal(frame[8:16], h[16:24]) || !next.matches(frame[16:24]) {
			// Only the independently confirmed end of a commit can
			// precede a detached spill or an earlier WAL generation.
			return indexed && committed == n && validTail(path, f, frame, h[16:24], order)
		}
		sum = next
		if pg == 1 && n < index.backfill {
			pageOne = append(pageOne[:0], frame[24:]...)
		}
		if size != 0 {
			committed = n + 1
			if size < j.pages {
				j.shrinkFrom, j.shrinkTo = j.pages, size
			}
			j.pages = size
			indexed = index.commit == committed && index.pages == size && index.sum == sum
			if committed == index.backfill && len(pageOne) > 0 && be.Uint32(pageOne[28:]) == size {
				backfilled = pageOne
			}
			j.backfilled = nil
			if indexed && committed > index.backfill {
				j.backfilled = backfilled
			}
		}
	}
}

// A shorter transaction can overwrite the start of a rolled-back spill.
// Updates and deletes spill existing pages too. Check the detached chain
// or a run of deferred writes, never infer a boundary from page numbers.
func validTail(path string, f io.Reader, frame, salt []byte, order binary.ByteOrder) bool {
	be := binary.BigEndian
	var oldSalt []byte
	var sum walSum
	var spill int
	var deferred bool
	for {
		if be.Uint32(frame) == 0 {
			return false
		}
		salts := frame[8:16]
		zero := bytes.Equal(frame[8:24], make([]byte, 16))
		switch {
		case oldSalt != nil:
			if !bytes.Equal(salts, oldSalt) {
				return false
			}
		case be.Uint32(salts)+1 == be.Uint32(salt) && !bytes.Equal(salts[4:], salt[4:]):
			// A restart increments salt-1 and randomizes salt-2.
			oldSalt = bytes.Clone(salts)
		default:
			if be.Uint32(frame[4:]) != 0 || (!zero && !bytes.Equal(salts, salt)) {
				return false
			}
			// Later pages may have been rewritten in place. Require
			// the first pair to chain, or all headers to be deferred.
			if spill == 0 {
				deferred = zero
				sum = walSum{be.Uint32(frame[16:]), be.Uint32(frame[20:])}
			} else if deferred {
				if !zero {
					return false
				}
			} else if spill == 1 {
				sum.add(order, frame[:8])
				sum.add(order, frame[24:])
				if !sum.matches(frame[16:24]) {
					return false
				}
			}
			spill++
		}
		if oldSalt != nil {
			sum = walSum{be.Uint32(frame[16:]), be.Uint32(frame[20:])}
		}
		if n, err := io.ReadFull(f, frame); err != nil {
			if spill == 1 {
				return false
			}
			return errors.Is(err, io.EOF) || (errors.Is(err, io.ErrUnexpectedEOF) &&
				oldSalt != nil && checkpointFragment(path, frame, n, oldSalt, sum, order))
		}
	}
}

// journal_size_limit can cut a previous generation mid-page. Only trust
// a complete old header whose payload prefix and rolling checksum agree
// with the checkpointed page in the staged database.
func checkpointFragment(path string, frame []byte, n int, salt []byte, sum walSum, order binary.ByteOrder) bool {
	if n <= 24 || !bytes.Equal(frame[8:16], salt) {
		return false
	}
	pg := binary.BigEndian.Uint32(frame)
	if pg == 0 {
		return false
	}
	db, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = db.Close() }()
	page := make([]byte, len(frame)-24)
	if _, err := db.ReadAt(page, int64(pg-1)*int64(len(page))); err != nil || !bytes.Equal(page[:n-24], frame[24:n]) {
		return false
	}
	sum.add(order, frame[:8])
	sum.add(order, page)
	return sum.matches(frame[16:24])
}

type walIndex struct {
	commit, pages, backfill uint32
	sum                     walSum
}

// Never open SQLite on the original or use index contents to replay frames.
func (j journal) readIndex(src string, h []byte) walIndex {
	path := src + "-shm"
	if platform.CheckRegularInput(path) != nil {
		return walIndex{}
	}
	f, err := os.Open(path)
	if err != nil {
		return walIndex{}
	}
	defer func() { _ = f.Close() }()
	var buf [100]byte
	if _, err = io.ReadFull(f, buf[:96]); err != nil || !bytes.Equal(buf[:48], buf[48:96]) {
		return walIndex{}
	}
	// Both native-endian headers must identify this WAL generation.
	b := buf[:48]
	native := binary.NativeEndian
	var check walSum
	check.add(native, b[:40])
	if native.Uint32(b) != 3007000 || b[12] != 1 || b[13] != h[3]&1 ||
		native.Uint16(b[14:]) != uint16(j.pageSize|j.pageSize>>16) ||
		!bytes.Equal(b[32:40], h[16:24]) ||
		native.Uint32(b[40:]) != check.a || native.Uint32(b[44:]) != check.b {
		return walIndex{}
	}
	index := walIndex{
		commit: native.Uint32(b[16:]),
		pages:  native.Uint32(b[20:]),
		sum:    walSum{native.Uint32(b[24:]), native.Uint32(b[28:])},
	}
	if _, err = io.ReadFull(f, buf[96:]); err == nil {
		index.backfill = native.Uint32(buf[96:])
	}
	return index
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
