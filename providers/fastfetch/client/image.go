package client

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
)

// isWholeImage walks the parts of an image file up to its end. fastfetch hands some images to the terminal
// without reading them, so a cut file would only fail there. Other formats, such as PostScript, could start a program.
func isWholeImage(b []byte) bool {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return wholePNG(b[8:])
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		return wholeJPEG(b[2:])
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return wholeGIF(b[6:])
	case bytes.HasPrefix(b, []byte("RIFF")):
		return wholeWebP(b)
	}
	return false
}

// wholePNG checks each chunk: a length, a name, the data, and a checksum. The pixels need an IHDR and an IDAT.
func wholePNG(b []byte) bool {
	for first, pixels := true, false; len(b) >= 12; first = false {
		size := uint64(binary.BigEndian.Uint32(b))
		if size > uint64(len(b)-12) {
			return false
		}
		end := 8 + int(size)
		name := string(b[4:8])
		if first != (name == "IHDR") || crc32.ChecksumIEEE(b[4:end]) != binary.BigEndian.Uint32(b[end:]) {
			return false
		}
		pixels = pixels || name == "IDAT"
		if name == "IEND" {
			return pixels
		}
		b = b[end+4:]
	}
	return false
}

// wholeJPEG checks each segment, then skips the coded data after a scan up to the next marker.
func wholeJPEG(b []byte) bool {
	scanned := false
	for len(b) >= 2 && b[0] == 0xff {
		switch marker := b[1]; {
		case marker == 0xff:
			b = b[1:]
			continue
		case marker == 0x01, marker >= 0xd0 && marker <= 0xd7:
			b = b[2:]
			continue
		case marker == 0xd9:
			return scanned
		case len(b) < 4 || int(binary.BigEndian.Uint16(b[2:])) < 2 || 2+int(binary.BigEndian.Uint16(b[2:])) > len(b):
			return false
		default:
			b = b[2+int(binary.BigEndian.Uint16(b[2:])):]
			if marker != 0xda {
				continue
			}
		}
		scanned = true
		for len(b) >= 2 && (b[0] != 0xff || b[1] == 0 || b[1] == 0xff || b[1] >= 0xd0 && b[1] <= 0xd7) {
			b = b[1:]
		}
	}
	return false
}

// wholeGIF walks the screen, the extensions, and the frames up to the trailer.
func wholeGIF(b []byte) bool {
	table := func(flags byte) int {
		if flags&0x80 == 0 {
			return 0
		}
		return 3 << (flags&7 + 1)
	}
	if len(b) < 7 {
		return false
	}
	at, frames := 7+table(b[4]), 0
	for at < len(b) {
		switch b[at] {
		case 0x3b:
			return frames > 0
		case 0x21:
			at += 2
		case 0x2c:
			if at+10 > len(b) {
				return false
			}
			frames++
			at += 11 + table(b[at+9])
		default:
			return false
		}
		for {
			if at >= len(b) {
				return false
			}
			size := int(b[at])
			if at += 1 + size; size == 0 {
				break
			}
		}
	}
	return false
}

// wholeWebP checks the length of the file and of each chunk.
func wholeWebP(b []byte) bool {
	if len(b) < 20 || string(b[8:12]) != "WEBP" {
		return false
	}
	// The length counts the name WEBP and all that follows it.
	length := uint64(binary.LittleEndian.Uint32(b[4:]))
	if length < 4 || length+8 > uint64(len(b)) {
		return false
	}
	b, pixels := b[12:8+length], false
	for len(b) >= 8 {
		size := uint64(binary.LittleEndian.Uint32(b[4:]))
		size += size & 1
		if size > uint64(len(b)-8) {
			return false
		}
		name := string(b[:4])
		pixels = pixels || name == "VP8 " || name == "VP8L" || name == "ANMF"
		b = b[8+size:]
	}
	return pixels && len(b) == 0
}
