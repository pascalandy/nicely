package client

import (
	"encoding/binary"
	"path/filepath"
	"strings"
)

func validPhoto(path string, raw []byte) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".tif", ".tiff", ".dng":
		return validTIFF(raw, strings.EqualFold(filepath.Ext(path), ".dng"))
	default:
		kind := format(path)
		if kind == "" {
			return false
		}
		_, err := decode(raw, kind)
		return err == nil
	}
}

// Classic TIFF stores full-resolution DNG data either in the first directory
// or in a SubIFD beside a preview. Check all image directories before rendering.
type tiffFile struct {
	binary.ByteOrder
	data []byte
	seen map[uint32]bool
	dng  bool
}

func validTIFF(data []byte, dng bool) bool {
	if len(data) < 8 {
		return false
	}
	f := tiffFile{data: data, seen: make(map[uint32]bool)}
	switch string(data[:4]) {
	case "II*\x00":
		f.ByteOrder = binary.LittleEndian
	case "MM\x00*":
		f.ByteOrder = binary.BigEndian
	default:
		return false
	}
	return f.directory(f.Uint32(data[4:])) && f.dng == dng
}

type tags map[uint16][]uint32

func (f *tiffFile) directory(off uint32) bool {
	if off < 8 || f.seen[off] || len(f.seen) >= 64 || uint64(off)+2 > uint64(len(f.data)) {
		return false
	}
	f.seen[off] = true
	b := f.data[off:]
	n := int(f.Uint16(b))
	if len(b) < 6+12*n {
		return false
	}
	t := tags{}
	for i := 0; i < n; i++ {
		entry := b[2+12*i:]
		key := f.Uint16(entry)
		switch key {
		case 50706: // DNGVersion
			if f.Uint16(entry[2:]) != 1 || f.Uint32(entry[4:]) != 4 || entry[8] != 1 {
				return false
			}
			f.dng = true
		case 256, 257, 258, 259, 273, 277, 278, 279, 284, 322, 323, 324, 325, 330:
			if t[key] != nil {
				return false
			}
			t[key] = f.values(entry)
			if t[key] == nil {
				return false
			}
		}
	}
	if !t.complete(uint64(len(f.data))) {
		return false
	}
	for _, sub := range t[330] {
		if !f.directory(sub) {
			return false
		}
	}
	next := f.Uint32(b[2+12*n:])
	return next == 0 || f.directory(next)
}

func (f *tiffFile) values(entry []byte) []uint32 {
	size := uint64(4)
	switch f.Uint16(entry[2:]) {
	case 3:
		size = 2
	case 4, 13: // LONG or IFD
	default:
		return nil
	}
	n := uint64(f.Uint32(entry[4:]))
	if n == 0 || n > 1<<20 {
		return nil
	}
	b := entry[8:12]
	if n*size > 4 {
		start := uint64(f.Uint32(b))
		if start+n*size > uint64(len(f.data)) {
			return nil
		}
		b = f.data[start : start+n*size]
	}
	values := make([]uint32, n)
	for i := range values {
		if size == 2 {
			values[i] = uint32(f.Uint16(b))
		} else {
			values[i] = f.Uint32(b)
		}
		b = b[size:]
	}
	return values
}

func (t tags) scalar(key uint16, fallback uint64) uint64 {
	if t[key] == nil {
		return fallback
	}
	if len(t[key]) != 1 {
		return 0
	}
	return uint64(t[key][0])
}

// sources/raw.txt shows that libtiff can silently repair an incorrect byte
// count. For uncompressed data, require enough bytes for every row.
func (t tags) complete(length uint64) bool {
	w, h := t.scalar(256, 0), t.scalar(257, 0)
	offsets, counts := t[273], t[279]
	rows := min(h, t.scalar(278, h))
	across := uint64(1)
	tiled := t[324] != nil || t[325] != nil
	if tiled {
		if offsets != nil || counts != nil {
			return false
		}
		offsets, counts = t[324], t[325]
		width := t.scalar(322, 0)
		if width == 0 {
			return false
		}
		across = (w + width - 1) / width
		w, rows = width, t.scalar(323, 0)
	}
	if w == 0 || h == 0 || rows == 0 || len(offsets) == 0 || len(offsets) != len(counts) {
		return false
	}
	samples := t.scalar(277, 1)
	if samples == 0 || (t[258] != nil && uint64(len(t[258])) != samples) {
		return false
	}
	planes := uint64(1)
	if t.scalar(284, 1) == 2 {
		planes = samples
	}
	blocks := across * ((h + rows - 1) / rows)
	if blocks == 0 || blocks > uint64(len(offsets)) || blocks*planes != uint64(len(offsets)) {
		return false
	}
	var bits uint64
	if t[258] == nil {
		bits = samples // TIFF defaults to one bit per sample.
	}
	for _, v := range t[258] {
		if v == 0 {
			return false
		}
		bits += uint64(v)
	}
	if bits > 65535 {
		return false
	}
	for i, offset := range offsets {
		size := uint64(counts[i])
		if offset < 8 || size == 0 || uint64(offset)+size > length {
			return false
		}
		if t.scalar(259, 1) == 1 {
			rowBits := bits
			if planes > 1 {
				rowBits = 1
				if t[258] != nil {
					rowBits = uint64(t[258][uint64(i)/blocks])
				}
			}
			lines := rows
			if !tiled {
				lines = min(rows, h-(uint64(i)%blocks)*rows)
			}
			if size/lines < (w*rowBits+7)/8 {
				return false
			}
		}
	}
	return true
}
