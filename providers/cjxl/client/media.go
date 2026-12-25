package client

import (
	"bytes"
	"encoding/binary"
	"os"
)

type format int

const (
	formatOther format = iota
	formatPNG
	formatJPEG
)

// media holds what the provider reads from an input itself. cjxl exits 0 on a truncated JPEG,
// and on an APNG that lost frames. So the provider follows both formats to their end.
type media struct {
	format        format
	width, height int
	// comparable says that the decoded pixels of a lossless encode must equal those of the PNG.
	comparable bool
}

var (
	pngSignature = []byte("\x89PNG\r\n\x1a\n")
	jpegStart    = []byte{0xff, 0xd8, 0xff}
)

// inspect identifies the input and refuses a PNG or a JPEG that stops before its end marker.
func inspect(path string) (media, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return media{}, &InvalidError{err}
	}
	var m media
	ok := true
	switch {
	case bytes.HasPrefix(raw, pngSignature):
		m, ok = scanPNG(raw[len(pngSignature):])
	case bytes.HasPrefix(raw, jpegStart):
		m, ok = scanJPEG(raw[2:])
	}
	if !ok {
		return media{}, &InvalidMediaError{Path: path}
	}
	return m, nil
}

func scanPNG(raw []byte) (media, bool) {
	m := media{format: formatPNG, comparable: true}
	// An APNG declares its number of frames. A frame is a control chunk that data follows.
	declared, frames, control := -1, 0, false
	for len(raw) >= 12 {
		size := uint64(binary.BigEndian.Uint32(raw))
		if size > uint64(len(raw)-12) {
			return media{}, false
		}
		data := raw[8 : 8+size]
		switch string(raw[4:8]) {
		case "IHDR":
			if len(data) != 13 {
				return media{}, false
			}
			m.width, m.height = int(binary.BigEndian.Uint32(data)), int(binary.BigEndian.Uint32(data[4:]))
		case "fcTL":
			control = true
		case "IDAT", "fdAT":
			if control {
				frames, control = frames+1, false
			}
		case "acTL":
			if len(data) != 8 {
				return media{}, false
			}
			declared, m.comparable = int(binary.BigEndian.Uint32(data)), false
		case "eXIf", "sBIT":
			// An orientation or a lower depth changes the decoded pixels without a loss.
			m.comparable = false
		case "IEND":
			return m, m.width > 0 && m.height > 0 && (declared < 0 || declared == frames)
		}
		raw = raw[12+size:]
	}
	return media{}, false
}

// scanJPEG walks the segments after the start marker, through each scan, to the end marker.
func scanJPEG(raw []byte) (media, bool) {
	m := media{format: formatJPEG}
	for len(raw) >= 2 {
		if raw[0] != 0xff {
			return media{}, false
		}
		marker := raw[1]
		if marker == 0xff { // A fill byte before a marker.
			raw = raw[1:]
			continue
		}
		if marker == 0xd9 {
			return m, m.width > 0 && m.height > 0
		}
		if len(raw) < 4 {
			return media{}, false
		}
		size := int(binary.BigEndian.Uint16(raw[2:]))
		if size < 2 || size > len(raw)-2 {
			return media{}, false
		}
		data := raw[4 : 2+size]
		raw = raw[2+size:]
		// SOF0 to SOF15 without DHT (c4), JPG (c8), and DAC (cc).
		if marker >= 0xc0 && marker <= 0xcf && marker != 0xc4 && marker != 0xc8 && marker != 0xcc {
			if len(data) < 5 {
				return media{}, false
			}
			m.height, m.width = int(binary.BigEndian.Uint16(data[1:])), int(binary.BigEndian.Uint16(data[3:]))
		}
		if marker == 0xda {
			raw = skipScan(raw)
		}
	}
	return media{}, false
}

// skipScan drops the entropy-coded data up to the next marker that is no stuffing and no restart.
func skipScan(raw []byte) []byte {
	for {
		i := bytes.IndexByte(raw, 0xff)
		if i < 0 || i+1 >= len(raw) {
			return nil
		}
		if next := raw[i+1]; next != 0 && (next < 0xd0 || next > 0xd7) {
			return raw[i:]
		}
		raw = raw[i+2:]
	}
}
