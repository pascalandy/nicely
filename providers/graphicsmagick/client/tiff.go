package client

import (
	"bytes"
	"encoding/binary"
	"os"
)

const (
	tagDocumentName = 269
	typeText        = 2
	entrySize       = 12
)

// hideName replaces the document name on each page of a TIFF file. gm always writes the path of the file there,
// and that path is private.
func hideName(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := renameDocument(data); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func renameDocument(data []byte) error {
	size := uint64(len(data))
	var order binary.ByteOrder = binary.LittleEndian
	switch {
	case bytes.HasPrefix(data, []byte("II*\x00")):
	case bytes.HasPrefix(data, []byte("MM\x00*")):
		order = binary.BigEndian
	default:
		return drift("TIFF header")
	}
	if size < 8 {
		return drift("TIFF header")
	}
	seen := map[uint64]bool{}
	for at := uint64(order.Uint32(data[4:])); at != 0; {
		if seen[at] || at+2 > size {
			return drift("TIFF page")
		}
		seen[at] = true
		end := at + 2 + uint64(order.Uint16(data[at:]))*entrySize
		if end+4 > size {
			return drift("TIFF page")
		}
		for e := at + 2; e < end; e += entrySize {
			if order.Uint16(data[e:]) != tagDocumentName {
				continue
			}
			count, start := uint64(order.Uint32(data[e+4:])), uint64(order.Uint32(data[e+8:]))
			if count <= 4 {
				start = e + 8
			}
			if order.Uint16(data[e+2:]) != typeText || count == 0 || start+count > size {
				return drift("TIFF document name")
			}
			clear(data[start : start+count])
			copy(data[start:start+count-1], "image")
		}
		at = uint64(order.Uint32(data[end:]))
	}
	return nil
}
