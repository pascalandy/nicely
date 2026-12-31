package client

import (
	"encoding/binary"
	"io/fs"
)

type zipDirectory struct {
	start, end, count int
}

// ZIP64 writers may keep the classic directory fields when they fit. Both
// descriptions must agree unless the classic field contains a sentinel.
func readDirectory(data []byte, pos int) (zipDirectory, error) {
	le := binary.LittleEndian
	end := data[pos:]
	if le.Uint32(end[4:]) != 0 {
		return zipDirectory{}, fs.ErrInvalid
	}
	diskCount, count := uint64(le.Uint16(end[8:])), uint64(le.Uint16(end[10:]))
	size, start := uint64(le.Uint32(end[12:])), uint64(le.Uint32(end[16:]))
	limit := uint64(pos)
	if pos >= 20 && le.Uint32(data[pos-20:]) == zip64LocSig {
		loc := data[pos-20 : pos]
		offset := le.Uint64(loc[8:])
		if pos < 76 || le.Uint32(loc[4:]) != 0 || le.Uint32(loc[16:]) != 1 || offset > uint64(pos-76) {
			return zipDirectory{}, fs.ErrInvalid
		}
		z := data[offset : pos-20]
		if le.Uint32(z) != 0x06064b50 || le.Uint64(z[4:]) != uint64(len(z)-12) || le.Uint64(z[16:]) != 0 {
			return zipDirectory{}, fs.ErrInvalid
		}
		n := le.Uint64(z[32:])
		length, base := le.Uint64(z[40:]), le.Uint64(z[48:])
		if le.Uint64(z[24:]) != n || (diskCount != 0xffff && diskCount != n) || (count != 0xffff && count != n) ||
			(size != 0xffffffff && size != length) || (start != 0xffffffff && start != base) {
			return zipDirectory{}, fs.ErrInvalid
		}
		start, size, count, limit = base, length, n, offset
	} else if diskCount != count {
		return zipDirectory{}, fs.ErrInvalid
	}
	if count == 0 || start > limit || size != limit-start || count > size/46 {
		return zipDirectory{}, fs.ErrInvalid
	}
	return zipDirectory{int(start), int(limit), int(count)}, nil
}

// In a central entry only fields with all bits set have a ZIP64 replacement.
// The order in the extra field is uncompressed size, compressed size, offset.
func centralSizes(extra []byte, plain, compressed, offset uint32) (uint64, uint64, uint64, error) {
	u, c, o := uint64(plain), uint64(compressed), uint64(offset)
	if plain != 0xffffffff && compressed != 0xffffffff && offset != 0xffffffff {
		return u, c, o, nil
	}
	le := binary.LittleEndian
	for len(extra) >= 4 {
		tag, n := le.Uint16(extra), int(le.Uint16(extra[2:]))
		extra = extra[4:]
		if n > len(extra) {
			break
		}
		if tag == 1 {
			body := extra[:n]
			for _, v := range []*uint64{&u, &c, &o} {
				if *v != 0xffffffff {
					continue
				}
				if len(body) < 8 {
					return 0, 0, 0, fs.ErrInvalid
				}
				*v = le.Uint64(body)
				body = body[8:]
			}
			return u, c, o, nil
		}
		extra = extra[n:]
	}
	return 0, 0, 0, fs.ErrInvalid
}
