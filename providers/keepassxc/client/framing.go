package client

import (
	"encoding/binary"
	"io"
	"os"
)

// KeePassXC can read a KDBX 3 AES file missing its last byte. Check the payload alignment after the variable header.
func truncated(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return true
	}
	defer func() { _ = f.Close() }()
	var h [31]byte
	if _, err = io.ReadFull(f, h[:]); err != nil || string(h[:12]) != "\x03\xd9\xa2\x9a\x67\xfb\x4b\xb5\x01\x00\x03\x00" {
		return false
	}
	if string(h[12:]) != "\x02\x10\x00\x31\xc1\xf2\xe6\xbf\x71\x43\x50\xbe\x58\x05\x21\x6a\xfc\x5a\xff" {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return true
	}
	for {
		if _, err := io.ReadFull(f, h[:3]); err != nil {
			return true
		}
		offset, err := f.Seek(int64(binary.LittleEndian.Uint16(h[1:3])), io.SeekCurrent)
		if err != nil || offset >= info.Size() {
			return true
		}
		if h[0] == 0 {
			return (info.Size()-offset)%16 != 0
		}
	}
}
