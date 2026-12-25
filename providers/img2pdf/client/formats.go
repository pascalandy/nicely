package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image/jpeg"
)

// These readers follow the structure of a PNG, a TIFF, and a JPEG 2000 file up to its end.

// maxPixels is the limit of Pillow. Above it, img2pdf refuses the image, or the caller takes the risk.
const maxPixels = 178_956_970

// decodes reports a JPEG whose scan data gives a whole image. A kind of JPEG that Go does not know passes.
func decodes(b []byte) bool {
	var unknown jpeg.UnsupportedError
	size, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err == nil && size.Width*size.Height <= maxPixels {
		_, err = jpeg.Decode(bytes.NewReader(b))
	}
	return err == nil || errors.As(err, &unknown)
}

// intactJPEG checks the first image of a file, and each later one when all is set.
func intactJPEG(b []byte, all bool) (jpegMarkers, bool) {
	first := readJPEG(b)
	for j := first; ; j = readJPEG(b) {
		if !j.complete || !decodes(b) {
			return first, false
		}
		b = b[j.end:]
		next := bytes.Index(b, []byte{0xff, 0xd8, 0xff})
		if !all || !first.mpo || next < 0 {
			return first, true
		}
		b = b[next:]
	}
}

// readPNG checks each chunk up to the end chunk, and reports more frames than the first one.
func readPNG(b []byte) (complete, animated bool) {
	for b = b[len(pngMagic):]; len(b) >= 12; {
		size := uint64(binary.BigEndian.Uint32(b))
		if size > uint64(len(b)-12) || crc32.ChecksumIEEE(b[4:8+size]) != binary.BigEndian.Uint32(b[8+size:]) {
			return false, animated
		}
		switch string(b[4:8]) {
		case "IEND":
			return true, animated
		case "acTL":
			animated = size >= 4 && binary.BigEndian.Uint32(b[8:]) > 1
		}
		b = b[size+12:]
	}
	return false, animated
}

// readCodestream gives the channels of a raw JPEG 2000 codestream, or 0 when its parts do not reach its end.
func readCodestream(b []byte) int {
	if len(b) < 44 || !bytes.HasPrefix(b, j2kMagic) {
		return 0
	}
	at := skipSegments(b, 2, 0x90)
	for at > 0 && at+12 <= len(b) && b[at] == 0xff && b[at+1] == 0x90 {
		size := uint64(binary.BigEndian.Uint32(b[at+6:]))
		if size == 0 {
			size = uint64(len(b) - 2 - at)
		}
		if size < 14 || size > uint64(len(b)-2-at) {
			return 0
		}
		end := at + int(size)
		if skipSegments(b[:end], at+12, 0x93) == 0 {
			return 0
		}
		at = end
	}
	if at == 0 || !bytes.Equal(b[at:], []byte{0xff, 0xd9}) {
		return 0
	}
	return int(binary.BigEndian.Uint16(b[40:]))
}

// skipSegments gives the position of the marker that ends a header, or 0.
func skipSegments(b []byte, at int, last byte) int {
	for at+4 <= len(b) && b[at] == 0xff && b[at+1] != last {
		at += 2 + int(binary.BigEndian.Uint16(b[at+2:]))
	}
	if at+2 > len(b) || b[at] != 0xff || b[at+1] != last {
		return 0
	}
	return at
}

// readJPEG2000 gives the channels of a JPEG 2000 file, or 0 for a cut one.
func readJPEG2000(b []byte) int {
	if bytes.HasPrefix(b, j2kMagic) {
		return readCodestream(b)
	}
	channels := 0
	for len(b) > 0 {
		if len(b) < 8 {
			return 0
		}
		size, head := uint64(binary.BigEndian.Uint32(b)), uint64(8)
		switch {
		case size == 0:
			size = uint64(len(b))
		case size == 1 && len(b) >= 16:
			size, head = binary.BigEndian.Uint64(b[8:]), 16
		}
		if size < head || size > uint64(len(b)) {
			return 0
		}
		if string(b[4:8]) == "jp2c" {
			if channels = readCodestream(b[head:size]); channels == 0 {
				return 0
			}
		}
		b = b[size:]
	}
	return channels
}
