package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
)

// SQLite stops replay at the first bad frame. Validate the current WAL generation
// before a partial replay can appear to be a successful, empty view.
// See https://sqlite.org/fileformat2.html#walformat
func validJournal(path string) bool {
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
	frame := make([]byte, 24+page)
	for n := 0; ; n++ {
		_, err := io.ReadFull(f, frame)
		if errors.Is(err, io.EOF) {
			return true
		}
		if err != nil {
			return false
		}
		// After a checkpoint SQLite can reuse the beginning of an older WAL.
		if !bytes.Equal(frame[8:16], h[16:24]) {
			return n > 0
		}
		sum.add(order, frame[:8])
		sum.add(order, frame[24:])
		if be.Uint32(frame) == 0 || !sum.matches(frame[16:24]) {
			return false
		}
	}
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
