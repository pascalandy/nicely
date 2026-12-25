package client

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
)

// checkBoxes follows the outer boxes of a HEIF file to its end. heif-dec reads a file that is cut inside a box,
// and fills the lost tiles with one color or leaves out the lost metadata. It refuses a file of another kind itself.
func checkBoxes(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	for at, end := int64(0), info.Size(); at < end; {
		var head [16]byte
		n, err := file.ReadAt(head[:], at)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if at == 0 && string(head[4:8]) != "ftyp" {
			return nil
		}
		size, least := int64(binary.BigEndian.Uint32(head[:])), int64(8)
		if n >= 8 && size == 0 {
			// The last box can leave its size out.
			return nil
		}
		if size == 1 {
			size, least = int64(binary.BigEndian.Uint64(head[8:])), 16
		}
		if int64(n) < least || size < least || size > end-at {
			return &ImageError{path, "damaged"}
		}
		at += size
	}
	return nil
}
