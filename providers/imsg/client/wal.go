package client

import (
	"encoding/binary"
	"io"
	"os"

	"github.com/pascalandy/nicely/sdk/contract"
)

// SQLite file format, sections 4.1–4.2. Stored sums are always big endian.
// The magic selects the byte order of the words that enter the rolling sum.
type walSum struct {
	order binary.ByteOrder
	a, b  uint32
}

func (s *walSum) add(data []byte) {
	for len(data) >= 8 {
		s.a += s.order.Uint32(data) + s.b
		s.b += s.order.Uint32(data[4:]) + s.a
		data = data[8:]
	}
}

func (s walSum) matches(raw []byte) bool {
	return s.a == binary.BigEndian.Uint32(raw) && s.b == binary.BigEndian.Uint32(raw[4:])
}

// Recovery silently stops at an invalid frame. Validate the private copy
// before SQLite can checkpoint a prefix and discard the rest.
func validateWAL(path string, size int64, base [20]byte) (problem *Failure) {
	bad := failure("IMSG_CORRUPT")
	file, err := os.Open(path)
	if err != nil {
		return failure(contract.Runtime)
	}
	defer func() {
		if err := file.Close(); err != nil && problem == nil {
			problem = failure(contract.Runtime)
		}
	}()
	var h [32]byte
	if _, err := io.ReadFull(file, h[:]); err != nil {
		return bad
	}
	word := binary.BigEndian.Uint32
	sum := walSum{order: binary.LittleEndian}
	switch word(h[:]) {
	case 0x377f0682:
	case 0x377f0683:
		sum.order = binary.BigEndian
	default:
		return bad
	}
	page := uint32(binary.BigEndian.Uint16(base[16:]))
	if page == 1 {
		page = 65536
	}
	if page < 512 || page&(page-1) != 0 || word(h[8:]) != page || word(h[4:]) != 3007000 {
		return bad
	}
	sum.add(h[:24])
	stride := int64(24 + page)
	if !sum.matches(h[24:]) || (size-32)%stride != 0 {
		return bad
	}
	frame := make([]byte, stride)
	stale := false
	for pos := int64(32); pos < size; pos += stride {
		if _, err := io.ReadFull(file, frame); err != nil {
			return bad
		}
		// A restart increments salt-1 and the checkpoint sequence. A shorter
		// generation can leave a suffix from one or more prior generations.
		age := word(h[16:]) - word(frame[8:])
		if age > 0 && age <= word(h[12:]) && pos > 32 && word(h[20:]) != word(frame[12:]) {
			stale = true
			continue
		}
		if stale || age != 0 || word(h[20:]) != word(frame[12:]) || word(frame) == 0 {
			return bad
		}
		sum.add(frame[:8])
		sum.add(frame[24:])
		if !sum.matches(frame[16:]) {
			return bad
		}
	}
	return nil
}
