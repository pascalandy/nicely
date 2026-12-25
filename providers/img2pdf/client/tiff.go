package client

import (
	"bytes"
	"encoding/binary"
)

func tiffOrder(b []byte) binary.ByteOrder {
	switch {
	case bytes.HasPrefix(b, []byte("II*\x00")):
		return binary.LittleEndian
	case bytes.HasPrefix(b, []byte("MM\x00*")):
		return binary.BigEndian
	}
	return nil
}

// completeTIFF follows the chain of pages, and expects each value, strip, and tile inside the file.
func completeTIFF(b []byte) bool {
	order, size, seen := tiffOrder(b), uint64(len(b)), map[uint64]bool{}
	if size < 8 {
		return false
	}
	for page := uint64(order.Uint32(b[4:])); page != 0; {
		if seen[page] || page+2 > size {
			return false
		}
		seen[page] = true
		end := page + 2 + 12*uint64(order.Uint16(b[page:]))
		if end+4 > size {
			return false
		}
		values := map[uint16][]uint64{}
		for at := page + 2; at < end; at += 12 {
			list, ok := tiffValues(b, order, at)
			if !ok {
				return false
			}
			values[order.Uint16(b[at:])] = list
		}
		// Tags 273 and 279 hold the strips, and tags 324 and 325 hold the tiles.
		strips, tiles := values[273], values[324]
		if len(strips)+len(tiles) == 0 || !inside(strips, values[279], size) || !inside(tiles, values[325], size) {
			return false
		}
		page = uint64(order.Uint32(b[end:]))
	}
	return len(seen) > 0
}

// tiffValues reads the integers of one entry. Another type gives an empty list.
func tiffValues(b []byte, order binary.ByteOrder, entry uint64) ([]uint64, bool) {
	widths := []uint64{0, 1, 1, 2, 4, 8, 1, 1, 2, 4, 8, 4, 8, 4}
	kind, count := order.Uint16(b[entry+2:]), uint64(order.Uint32(b[entry+4:]))
	if int(kind) >= len(widths) {
		return nil, true
	}
	at, length := entry+8, widths[kind]*count
	if length > 4 {
		at = uint64(order.Uint32(b[at:]))
	}
	if at+length > uint64(len(b)) {
		return nil, false
	}
	if kind != 3 && kind != 4 {
		return nil, true
	}
	list := make([]uint64, count)
	for i := range list {
		if kind == 3 {
			list[i] = uint64(order.Uint16(b[at:]))
		} else {
			list[i] = uint64(order.Uint32(b[at:]))
		}
		at += widths[kind]
	}
	return list, true
}

func inside(offsets, lengths []uint64, size uint64) bool {
	if len(offsets) != len(lengths) {
		return false
	}
	for i, offset := range offsets {
		if lengths[i] == 0 || offset+lengths[i] > size {
			return false
		}
	}
	return true
}
