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

// span is a part of a file. img2pdf cuts an MPO file at these places.
type span struct{ from, size uint64 }

// intactJPEG checks a JPEG. It also checks each image that the index of an MPO file names, or only the first without all.
func intactJPEG(b []byte, all bool) (jpegMarkers, bool) {
	first := readJPEG(b)
	if !first.complete || !decodes(b) {
		return first, false
	}
	if len(first.images) < 2 {
		return first, true
	}
	for i, s := range first.images {
		if i > 0 && !all {
			break
		}
		if s.from+s.size > uint64(len(b)) {
			return first, false
		}
		image := b[s.from : s.from+s.size]
		if !bytes.HasPrefix(image, []byte{0xff, 0xd8, 0xff}) || !readJPEG(image).complete || !decodes(image) {
			return first, false
		}
	}
	return first, true
}

// readIndex reads the index of an MPO file, a small TIFF directory whose tag B002 lists the images.
// A file without a readable index is a plain JPEG, also for Pillow.
func readIndex(b []byte, base int) []span {
	order := tiffOrder(b[min(base, len(b)):])
	if order == nil || base+8 > len(b) {
		return nil
	}
	index := b[base:]
	size, at := uint64(len(index)), uint64(order.Uint32(index[4:]))
	if at+2 > size {
		return nil
	}
	var list []span
	for entry, left := at+2, order.Uint16(index[at:]); left > 0 && entry+12 <= size; entry, left = entry+12, left-1 {
		if order.Uint16(index[entry:]) != 0xb002 {
			continue
		}
		length, from := uint64(order.Uint32(index[entry+4:])), uint64(order.Uint32(index[entry+8:]))
		for image := from; image+16 <= from+length && image+16 <= size; image += 16 {
			place := span{uint64(order.Uint32(index[image+8:])), uint64(order.Uint32(index[image+4:]))}
			// Only the first image has the place 0, the start of the file.
			if place.from > 0 {
				place.from += uint64(base)
			}
			list = append(list, place)
		}
	}
	return list
}

// pngChunks is what the chunks of a PNG say. loses reports transparency that img2pdf drops without a word:
// in a palette image with a color profile, and in a gray image of one bit.
type pngChunks struct{ complete, animated, loses bool }

// readPNG checks each chunk up to the end chunk.
func readPNG(b []byte) pngChunks {
	var p pngChunks
	var transparent, profile, palette, bits bool
	for b = b[len(pngMagic):]; len(b) >= 12; {
		size := uint64(binary.BigEndian.Uint32(b))
		if size > uint64(len(b)-12) || crc32.ChecksumIEEE(b[4:8+size]) != binary.BigEndian.Uint32(b[8+size:]) {
			return p
		}
		switch string(b[4:8]) {
		case "IHDR":
			palette = size > 9 && b[17] == 3
			bits = size > 9 && b[16] == 1 && b[17] == 0
		case "tRNS":
			transparent = true
		case "iCCP":
			profile = true
		case "acTL":
			p.animated = size >= 4 && binary.BigEndian.Uint32(b[8:]) > 1
		case "IEND":
			p.complete, p.loses = true, transparent && (palette && profile || bits)
			return p
		}
		b = b[size+12:]
	}
	return p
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
