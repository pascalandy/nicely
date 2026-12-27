package client

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
)

// darktable embeds its built-in profiles in a single JPEG APP2 or PNG iCCP.
func hasProfile(raw []byte, kind, name string) bool {
	var profile []byte
	if kind == "jpeg" {
		for rest := raw[2:]; len(rest) >= 4 && rest[0] == 0xff && rest[1] != 0xda; {
			n := 2 + int(binary.BigEndian.Uint16(rest[2:]))
			if n < 4 || n > len(rest) {
				return false
			}
			if rest[1] == 0xe2 {
				if data, ok := bytes.CutPrefix(rest[4:n], []byte("ICC_PROFILE\x00\x01\x01")); ok {
					profile = data
					break
				}
			}
			rest = rest[n:]
		}
	} else {
		for rest := raw[8:]; len(rest) >= 12; {
			n := int(binary.BigEndian.Uint32(rest))
			if n < 0 || n > len(rest)-12 {
				return false
			}
			if string(rest[4:8]) == "iCCP" {
				data, ok := bytes.CutPrefix(rest[8:8+n], []byte(name+"\x00\x00"))
				if !ok {
					return false
				}
				z, err := zlib.NewReader(bytes.NewReader(data))
				if err != nil {
					return false
				}
				defer func() { _ = z.Close() }()
				profile, err = io.ReadAll(io.LimitReader(z, 1<<20))
				if err != nil {
					return false
				}
				break
			}
			rest = rest[12+n:]
		}
	}
	return len(profile) >= 128 && int(binary.BigEndian.Uint32(profile)) == len(profile) && string(profile[36:40]) == "acsp" && bytes.Contains(profile[128:], []byte(name+"\x00"))
}
