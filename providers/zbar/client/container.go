package client

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"os"
)

// containers holds the check of each format whose damage zbarimg can hide behind exit 0 or 4.
// It reports every cut PNG and WebP itself, but ignores the checksum of the PNG header.
var containers = map[string]func([]byte) bool{
	"jpeg": jpegComplete, "gif": gifComplete, "bmp": bmpComplete, "tiff": tiffComplete, "png": pngHeaderIntact,
}

func checkContainer(path, format string) error {
	complete, ok := containers[format]
	if !ok {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return &RuntimeError{Err: err}
	}
	if !complete(data) {
		return &PathError{Code: CodeInvalidImage, Path: path}
	}
	return nil
}

// pngHeaderIntact leaves a file that ends inside its header to zbarimg.
func pngHeaderIntact(data []byte) bool {
	return len(data) < 33 || crc32.ChecksumIEEE(data[12:29]) == binary.BigEndian.Uint32(data[29:])
}

// jpegComplete follows the segments and scans of the first image to its end marker.
func jpegComplete(data []byte) bool {
	scanned := false
	for at := 2; at+1 < len(data); {
		marker := data[at+1]
		switch {
		case data[at] != 0xff:
			// Entropy data, and the padding that zbarimg skips between segments.
			at++
		case marker == 0xff:
			at++
		case marker == 0xd9:
			return scanned
		case marker <= 0x01 || marker >= 0xd0 && marker <= 0xd7:
			at += 2
		case at+4 > len(data):
			return false
		default:
			scanned = scanned || marker == 0xda
			at += 2 + int(binary.BigEndian.Uint16(data[at+2:]))
		}
	}
	return false
}

// gifComplete follows the blocks to the trailer.
func gifComplete(data []byte) bool {
	table := func(flags byte) int {
		if flags&0x80 == 0 {
			return 0
		}
		return 6 << (flags & 7)
	}
	if len(data) < 13 {
		return false
	}
	at := 13 + table(data[10])
	for at < len(data) {
		switch data[at] {
		case 0x3b:
			return true
		case 0x21:
			at += 2
		case 0x2c:
			if at+10 > len(data) {
				return false
			}
			at += 11 + table(data[at+9])
		default:
			// zbarimg skips an unknown byte between two blocks.
			at++
			continue
		}
		for at < len(data) && data[at] != 0 {
			at += 1 + int(data[at])
		}
		at++
	}
	return false
}

// bmpComplete compares the declared size of the file with its real one.
func bmpComplete(data []byte) bool {
	return len(data) >= 6 && uint64(binary.LittleEndian.Uint32(data[2:])) == uint64(len(data))
}

// tiffComplete follows the chain of pages, and expects each value, strip, and tile inside the file.
func tiffComplete(data []byte) bool {
	var order binary.ByteOrder = binary.LittleEndian
	if bytes.HasPrefix(data, []byte("MM")) {
		order = binary.BigEndian
	}
	size := uint64(len(data))
	if size < 8 {
		return false
	}
	seen := map[uint64]bool{}
	for page := uint64(order.Uint32(data[4:])); page != 0; {
		if seen[page] || page+2 > size {
			return false
		}
		seen[page] = true
		entries := page + 2
		end := entries + 12*uint64(order.Uint16(data[page:]))
		if end+4 > size {
			return false
		}
		values := map[uint16][]uint64{}
		for at := entries; at < end; at += 12 {
			list, ok := tiffValues(data, order, at)
			if !ok {
				return false
			}
			values[order.Uint16(data[at:])] = list
		}
		if !inside(values[273], values[279], size) || !inside(values[324], values[325], size) {
			return false
		}
		page = uint64(order.Uint32(data[end:]))
	}
	return len(seen) > 0
}

// tiffValues reads the integers of the entry at a position. Another type gives an empty list.
func tiffValues(data []byte, order binary.ByteOrder, entry uint64) ([]uint64, bool) {
	widths := []uint64{0, 1, 1, 2, 4, 8, 1, 1, 2, 4, 8, 4, 8, 4}
	kind, count := order.Uint16(data[entry+2:]), uint64(order.Uint32(data[entry+4:]))
	if int(kind) >= len(widths) {
		return nil, true
	}
	at, length := entry+8, widths[kind]*count
	if length > 4 {
		at = uint64(order.Uint32(data[at:]))
	}
	if at+length > uint64(len(data)) {
		return nil, false
	}
	if kind != 3 && kind != 4 {
		return nil, true
	}
	list := make([]uint64, 0, count)
	for ; count > 0; count-- {
		if kind == 3 {
			list = append(list, uint64(order.Uint16(data[at:])))
		} else {
			list = append(list, uint64(order.Uint32(data[at:])))
		}
		at += widths[kind]
	}
	return list, true
}

func inside(offsets, lengths []uint64, size uint64) bool {
	for i, offset := range offsets {
		if offset > size || i < len(lengths) && offset+lengths[i] > size {
			return false
		}
	}
	return true
}
