package client

import (
	"bytes"
	"encoding/binary"
	"unicode/utf16"
)

var oleMagic = []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1")

func utf16le(text string) []byte {
	var out []byte
	for _, unit := range utf16.Encode([]rune(text)) {
		out = binary.LittleEndian.AppendUint16(out, unit)
	}
	return out
}

// oleKind tells what a compound file holds, from the names of its streams.
func oleKind(data []byte) Format {
	switch {
	case bytes.Contains(data, utf16le("EncryptedPackage")):
		return formatLocked
	case bytes.Contains(data, utf16le("__properties_version1.0")):
		return FormatMSG
	case bytes.Contains(data, utf16le("Workbook\x00")), bytes.Contains(data, utf16le("Book\x00")):
		return FormatXLS
	}
	return ""
}

// oleWhole tells whether the file reaches the last sector that its allocation table uses.
// markitdown drops an unreadable part of a message in silence, so a cut file must stop here.
func oleWhole(data []byte) bool {
	const header, inHeader = 512, 109
	if len(data) < header {
		return false
	}
	shift := binary.LittleEndian.Uint16(data[30:])
	if shift != 9 && shift != 12 {
		return false
	}
	size := 1 << shift
	last := -1
	for i := range inHeader {
		sector := binary.LittleEndian.Uint32(data[76+4*i:])
		if sector >= 0xFFFFFFFA {
			break
		}
		start := (int(sector) + 1) * size
		if start+size > len(data) {
			return false
		}
		for j := range size / 4 {
			if binary.LittleEndian.Uint32(data[start+4*j:]) != 0xFFFFFFFF {
				last = i*size/4 + j
			}
		}
	}
	// Some writers leave out the padding of the last sector.
	return last >= 0 && len(data) > (last+1)*size
}
