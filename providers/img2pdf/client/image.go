package client

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"os"
)

// img2pdf copies a JPEG, a JPEG 2000, or the frames of a GIF without a look at the end of the file.
// So a cut file passes it with exit 0, as sources/img2pdf-experiments.txt shows. These readers find the end marker.

var (
	pngMagic = []byte("\x89PNG\r\n\x1a\n")
	jp2Magic = []byte("\x00\x00\x00\x0cjP  \r\n\x87\n")
	j2kMagic = []byte{0xff, 0x4f, 0xff, 0x51}
)

// jpeg is what the markers of a JPEG say. MPO reports that other images can follow the first one.
type jpeg struct {
	channels      int
	mpo, complete bool
}

func readJPEG(b []byte) jpeg {
	var j jpeg
	scanned := false
	for i := 2; i+1 < len(b); {
		if b[i] != 0xff || b[i+1] == 0xff {
			i++
			continue
		}
		marker := b[i+1]
		i += 2
		if marker == 0xd9 {
			j.complete = scanned && j.channels > 0
			return j
		}
		if marker <= 0x01 || marker >= 0xd0 && marker <= 0xd8 {
			continue
		}
		if i+2 > len(b) {
			return j
		}
		segment := b[i:]
		size := int(binary.BigEndian.Uint16(segment))
		if size < 2 || size > len(segment) {
			return j
		}
		segment = segment[:size]
		switch {
		case marker == 0xda:
			// The loop skips the scan data, because it only stops at a marker.
			scanned = true
		case marker >= 0xc0 && marker <= 0xcf && marker != 0xc4 && marker != 0xc8 && marker != 0xcc && size > 7:
			j.channels = int(segment[7])
		case marker == 0xe2 && bytes.HasPrefix(segment[2:], []byte("MPF\x00")):
			j.mpo = true
		}
		i += size
	}
	return j
}

// readCodestream gives the channels of a raw JPEG 2000 codestream, or 0 for a cut one.
func readCodestream(b []byte) int {
	if len(b) < 44 || !bytes.HasPrefix(b, j2kMagic) || !bytes.HasSuffix(b, []byte{0xff, 0xd9}) {
		return 0
	}
	return int(binary.BigEndian.Uint16(b[40:]))
}

// readJPEG2000 gives the channels of a JPEG 2000 file, or 0 for a cut one.
func readJPEG2000(b []byte) int {
	if bytes.HasPrefix(b, j2kMagic) {
		return readCodestream(b)
	}
	channels := 0
	for len(b) >= 8 {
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

// completeGIF walks the blocks of a GIF up to its trailer.
func completeGIF(b []byte) bool {
	table := func(flags byte) int {
		if flags&0x80 == 0 {
			return 0
		}
		return 3 << (flags&7 + 1)
	}
	if len(b) < 13 {
		return false
	}
	for i := 13 + table(b[10]); i < len(b); {
		switch b[i] {
		case 0x3b:
			return true
		case 0x00:
			i++
			continue
		case 0x21:
			i += 2
		case 0x2c:
			if i+10 > len(b) {
				return false
			}
			i += 11 + table(b[i+9])
		default:
			return false
		}
		for i < len(b) && b[i] != 0 {
			i += 1 + int(b[i])
		}
		i++
	}
	return false
}

// animated reports a PNG with more frames than the first one.
func animated(b []byte) bool {
	for b = b[len(pngMagic):]; len(b) >= 12; {
		size := int(binary.BigEndian.Uint32(b))
		switch kind := string(b[4:8]); {
		case kind == "IDAT" || size > len(b)-12:
			return false
		case kind == "acTL" && size >= 4:
			return binary.BigEndian.Uint32(b[8:]) > 1
		}
		b = b[size+12:]
	}
	return false
}

// readImages refuses each input that img2pdf would shorten without a word.
func (r *Request) readImages(firstFrame bool) error {
	r.sources, r.copied = map[[32]byte]bool{}, 0
	for _, path := range r.Inputs {
		data, err := os.ReadFile(path)
		if err != nil {
			return invalid("input", "%s", err)
		}
		good, copied := len(data) > 0, false
		switch {
		case bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}):
			j := readJPEG(data)
			good, copied = j.complete, !j.mpo
		case bytes.HasPrefix(data, jp2Magic), bytes.HasPrefix(data, j2kMagic):
			good, copied = readJPEG2000(data) > 0, true
		case bytes.HasPrefix(data, []byte("GIF8")):
			good = completeGIF(data)
		case bytes.HasPrefix(data, pngMagic) && !firstFrame && animated(data):
			return &ImageError{path, "animated"}
		}
		if !good {
			return &ImageError{path, "read"}
		}
		if copied {
			r.sources[sha256.Sum256(data)] = true
			r.copied++
		}
	}
	return nil
}

// checkProfile takes only an RGB display or printer profile of version 2. PDF/A-1b knows no newer version,
// and img2pdf always declares three channels.
func checkProfile(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return invalid("input", "%s", err)
	}
	if len(b) < 128 || string(b[36:40]) != "acsp" || int(binary.BigEndian.Uint32(b)) != len(b) {
		return invalid("profile", "--profile is no complete ICC profile")
	}
	if class := string(b[12:16]); b[8] != 2 || string(b[16:20]) != "RGB " || class != "mntr" && class != "prtr" {
		return invalid("profile", "--profile is no RGB output profile of ICC version 2")
	}
	return nil
}
