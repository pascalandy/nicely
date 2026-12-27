package client

import (
	"bufio"
	"crypto/sha256"
	"io"
	"sort"
)

type (
	span  struct{ start, end int64 }
	table struct {
		span
		track, width int
	}
	layout struct {
		payloads          []span
		tables            []table
		tracks            int
		chunks            [32]byte
		blocks            int
		eligible, inRange bool
	}
)

// Record table boundaries first. The media can follow the movie header.
func (m *movie) index(f io.ReaderAt, path string, off, end int64) error {
	var b [4]byte
	switch path {
	case "mdat":
		m.payloads = append(m.payloads, span{off, end})
	case "moov.trak":
		m.tracks++
	case "moov.trak.mdia.minf.stbl.stco", "moov.trak.mdia.minf.stbl.co64":
		width := 4
		if path[len(path)-4:] == "co64" {
			width = 8
		}
		if end-off < 8 {
			return ErrInvalid
		}
		if _, err := f.ReadAt(b[:], off+4); err != nil {
			return err
		}
		if int64(big.Uint32(b[:]))*int64(width) != end-off-8 {
			return ErrInvalid
		}
		m.tables = append(m.tables, table{span{off + 8, end}, m.tracks, width})
	case "moov.trak.mdia.minf.stbl.stsd.avc1":
		if end-off < 78 {
			return ErrInvalid
		}
		if _, err := f.ReadAt(b[:], off+24); err != nil {
			return err
		}
		m.blocks = int(big.Uint16(b[:])/16) * int(big.Uint16(b[2:])/16)
		m.inRange = m.inRange || m.blocks > 300 && m.blocks <= 1200
	case "moov.trak.mdia.minf.stbl.stsd.avc1.avcC":
		if end-off < 4 {
			return ErrInvalid
		}
		if _, err := f.ReadAt(b[:], off); err != nil {
			return err
		}
		if b[1] == 66 && b[3] <= 30 {
			m.eligible = m.eligible || m.blocks > 300 && m.blocks <= 1200
		}
	}
	return nil
}

// Hash ordered track boundaries and each (media index, relative position).
// stco may become co64 when moving a large payload.
func (m *movie) normalize(f io.ReaderAt) error {
	h := sha256.New()
	for _, t := range m.tables {
		var pair [16]byte
		big.PutUint64(pair[:], uint64(t.track))
		big.PutUint64(pair[8:], uint64((t.end-t.start)/int64(t.width)))
		_, _ = h.Write(pair[:])
		r := bufio.NewReader(io.NewSectionReader(f, t.start, t.end-t.start))
		var b [8]byte
		for pos := t.start; pos < t.end; pos += int64(t.width) {
			if _, err := io.ReadFull(r, b[8-t.width:]); err != nil {
				return err
			}
			absolute := int64(big.Uint64(b[:]))
			i := sort.Search(len(m.payloads), func(i int) bool { return m.payloads[i].end > absolute })
			if i == len(m.payloads) || absolute < m.payloads[i].start {
				return ErrInvalid
			}
			big.PutUint64(pair[:], uint64(i))
			big.PutUint64(pair[8:], uint64(absolute-m.payloads[i].start))
			_, _ = h.Write(pair[:])
		}
	}
	copy(m.chunks[:], h.Sum(nil))
	return nil
}
