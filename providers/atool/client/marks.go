package client

import (
	"bytes"
	"io"
	"os"
	"strconv"
	"strings"
)

// marks finds a damaged file where atool 0.39.0 still exits 0, as the intake shows.
// Any other damage stays for the helper to find.
func marks(path, name string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	size := info.Size()
	at := func(pos int64, n int) []byte {
		data := make([]byte, n)
		if _, e := f.ReadAt(data, pos); e != nil && e != io.EOF && err == nil {
			err = e
		}
		return data
	}
	switch name {
	case "tar":
		// Two empty blocks end a tar.
		return size >= 1024 && size%512 == 0 && bytes.Equal(at(size-1024, 1024), make([]byte, 1024)), err
	case "rar":
		return bytes.HasPrefix(at(0, 8), []byte("Rar!\x1a\x07")), err
	case "a":
		if string(at(0, 8)) != "!<arch>\n" {
			return false, err
		}
		// Each member has a header of 60 bytes, which gives its size, and starts at an even place.
		pos := int64(8)
		for pos < size && err == nil {
			head := at(pos, 60)
			n, bad := strconv.ParseInt(strings.TrimSpace(string(head[48:58])), 10, 64)
			if bad != nil || n < 0 || n > size || string(head[58:]) != "`\n" {
				return false, err
			}
			end := pos + 60 + n
			if end > size {
				return false, err
			}
			pos = end + n%2
		}
		return true, err
	}
	return size > 0, nil
}
