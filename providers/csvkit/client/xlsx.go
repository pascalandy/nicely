package client

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/binary"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	zipLocalSig  = 0x04034b50
	zipCDSig     = 0x02014b50
	zipEOCDSig   = 0x06054b50
	zipDataSig   = 0x08074b50
	zip64LocSig  = 0x07064b50
	zipFlagDataD = 0x0008
)

func isXLSXInput(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".xlsx":
		return true
	case ".xls", ".csv", ".tsv", ".json", ".ndjson", ".geojson", ".dbf", ".fixed":
		return false
	default:
		return hasZIPSignature(path)
	}
}

func hasZIPSignature(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var sig [4]byte
	if _, err := io.ReadFull(f, sig[:]); err != nil {
		return false
	}
	return binary.LittleEndian.Uint32(sig[:]) == zipLocalSig
}

type zipSpan struct{ start, end uint64 }

func verifyXLSX(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	totalEntries, err := verifyZIPStructure(data)
	if err != nil {
		return err
	}
	return verifyOOXML(data, totalEntries)
}

func findEOCD(data []byte) (int, error) {
	if len(data) < 22 {
		return 0, fs.ErrInvalid
	}
	minPos := max(0, len(data)-22-0xffff)
	for pos := len(data) - 22; pos >= minPos; pos-- {
		if binary.LittleEndian.Uint32(data[pos:]) != zipEOCDSig {
			continue
		}
		commentLen := int(binary.LittleEndian.Uint16(data[pos+20:]))
		if pos+22+commentLen == len(data) {
			return pos, nil
		}
	}
	return 0, fs.ErrInvalid
}

func verifyZIPStructure(data []byte) (int, error) {
	eocdPos, err := findEOCD(data)
	if err != nil {
		return 0, err
	}
	dir, err := readDirectory(data, eocdPos)
	if err != nil {
		return 0, err
	}
	type entry struct {
		offset, compressed, plain uint64
		flags, method             uint16
		crc                       uint32
		name                      []byte
	}
	entries := make([]entry, 0, dir.count)
	pos, cdEnd := dir.start, dir.end
	for pos < cdEnd {
		if pos+46 > cdEnd || binary.LittleEndian.Uint32(data[pos:]) != zipCDSig {
			return 0, fs.ErrInvalid
		}
		cdFlags := binary.LittleEndian.Uint16(data[pos+8:])
		cdMethod := binary.LittleEndian.Uint16(data[pos+10:])
		cdCRC := binary.LittleEndian.Uint32(data[pos+16:])
		cdComp := binary.LittleEndian.Uint32(data[pos+20:])
		cdUncomp := binary.LittleEndian.Uint32(data[pos+24:])
		nameLen := int(binary.LittleEndian.Uint16(data[pos+28:]))
		extraLen := int(binary.LittleEndian.Uint16(data[pos+30:]))
		commentLen := int(binary.LittleEndian.Uint16(data[pos+32:]))
		diskStart := binary.LittleEndian.Uint16(data[pos+34:])
		localOff := binary.LittleEndian.Uint32(data[pos+42:])
		if diskStart != 0 ||
			pos+46+nameLen+extraLen+commentLen > cdEnd {
			return 0, fs.ErrInvalid
		}
		cdName := data[pos+46 : pos+46+nameLen]
		extra := data[pos+46+nameLen : pos+46+nameLen+extraLen]
		plain, compressed, offset, err := centralSizes(extra, cdUncomp, cdComp, localOff)
		if err != nil {
			return 0, err
		}
		pos += 46 + nameLen + extraLen + commentLen
		entries = append(entries, entry{offset, compressed, plain, cdFlags, cdMethod, cdCRC, cdName})
	}
	if len(entries) != dir.count || pos != cdEnd {
		return 0, fs.ErrInvalid
	}
	// A descriptor cannot extend into the next local header. Central entries
	// need not follow the physical order of members.
	slices.SortFunc(entries, func(a, b entry) int { return cmp.Compare(a.offset, b.offset) })
	limit := uint64(dir.start)
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if _, err := verifyLocalHeader(data, limit, e.offset, e.flags, e.method, e.crc, e.compressed, e.plain, e.name); err != nil {
			return 0, err
		}
		limit = e.offset
	}
	return dir.count, nil
}

func verifyLocalHeader(data []byte, limit, base uint64, cdFlags, cdMethod uint16, cdCRC uint32, cdComp, cdUncomp uint64, cdName []byte) (zipSpan, error) {
	if base > limit || limit-base < 30 || binary.LittleEndian.Uint32(data[base:]) != zipLocalSig {
		return zipSpan{}, fs.ErrInvalid
	}
	lhFlags := binary.LittleEndian.Uint16(data[base+6:])
	lhMethod := binary.LittleEndian.Uint16(data[base+8:])
	lhCRC := binary.LittleEndian.Uint32(data[base+14:])
	lhComp := uint64(binary.LittleEndian.Uint32(data[base+18:]))
	lhUncomp := uint64(binary.LittleEndian.Uint32(data[base+22:]))
	lhNameLen := uint64(binary.LittleEndian.Uint16(data[base+26:]))
	lhExtraLen := uint64(binary.LittleEndian.Uint16(data[base+28:]))
	dataStart := base + 30 + lhNameLen + lhExtraLen
	if dataStart > limit {
		return zipSpan{}, fs.ErrInvalid
	}
	lhName := data[base+30 : base+30+lhNameLen]
	if !bytes.Equal(lhName, cdName) || lhMethod != cdMethod || lhFlags != cdFlags {
		return zipSpan{}, fs.ErrInvalid
	}
	if cdComp > limit-dataStart {
		return zipSpan{}, fs.ErrInvalid
	}
	dataEnd := dataStart + cdComp
	wide := lhComp == 0xffffffff || lhUncomp == 0xffffffff
	if wide {
		// A writer may reserve both local sizes before it knows the final length.
		if lhComp != 0xffffffff || lhUncomp != 0xffffffff || !validLocalZIP64(data[dataStart-lhExtraLen:dataStart], cdComp, cdUncomp, cdFlags&zipFlagDataD != 0) {
			return zipSpan{}, fs.ErrInvalid
		}
		lhComp, lhUncomp = cdComp, cdUncomp
	}
	if cdFlags&zipFlagDataD == 0 {
		if lhCRC != cdCRC || lhComp != cdComp || lhUncomp != cdUncomp {
			return zipSpan{}, fs.ErrInvalid
		}
		return zipSpan{base, dataEnd}, nil
	}
	if (lhCRC != 0 && lhCRC != cdCRC) || (lhComp != 0 && lhComp != cdComp) || (lhUncomp != 0 && lhUncomp != cdUncomp) {
		return zipSpan{}, fs.ErrInvalid
	}
	descriptor := data[dataEnd:limit]
	if len(descriptor) >= 4 && binary.LittleEndian.Uint32(descriptor) == zipDataSig {
		if n := descriptorLength(descriptor[4:], wide, cdCRC, cdComp, cdUncomp); n != 0 {
			return zipSpan{base, dataEnd + 4 + n}, nil
		}
	}
	// An unsigned descriptor can have a CRC equal to the optional signature.
	if n := descriptorLength(descriptor, wide, cdCRC, cdComp, cdUncomp); n != 0 {
		return zipSpan{base, dataEnd + n}, nil
	}
	return zipSpan{}, fs.ErrInvalid
}

func descriptorLength(data []byte, wide bool, crc uint32, compressed, plain uint64) uint64 {
	le := binary.LittleEndian
	if len(data) < 12 || le.Uint32(data) != crc {
		return 0
	}
	// With deferred sizes a ZIP 4.5 writer may use either width. Match
	// the actual sizes, requiring 64 bits only for explicit ZIP64 markers.
	if len(data) >= 20 && le.Uint64(data[4:]) == compressed && le.Uint64(data[12:]) == plain {
		return 20
	}
	if wide {
		return 0
	}
	if uint64(le.Uint32(data[4:])) == compressed && uint64(le.Uint32(data[8:])) == plain {
		return 12
	}
	return 0
}

func validLocalZIP64(extra []byte, compressed, plain uint64, streamed bool) bool {
	found := false
	for len(extra) != 0 {
		if len(extra) < 4 {
			return false
		}
		tag := binary.LittleEndian.Uint16(extra)
		size := int(binary.LittleEndian.Uint16(extra[2:]))
		extra = extra[4:]
		if size > len(extra) {
			return false
		}
		if tag == 1 {
			if found || size != 16 {
				return false
			}
			matches := func(size, want uint64) bool {
				return size == want || (streamed && size == 0)
			}
			if !matches(binary.LittleEndian.Uint64(extra), plain) || !matches(binary.LittleEndian.Uint64(extra[8:]), compressed) {
				return false
			}
			found = true
		}
		extra = extra[size:]
	}
	return found
}

func readZIPMember(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fs.ErrInvalid
	}
	plain, readErr := io.ReadAll(rc)
	closeErr := rc.Close()
	if readErr != nil || closeErr != nil ||
		uint64(len(plain)) != f.UncompressedSize64 ||
		crc32.ChecksumIEEE(plain) != f.CRC32 {
		return nil, fs.ErrInvalid
	}
	return plain, nil
}
