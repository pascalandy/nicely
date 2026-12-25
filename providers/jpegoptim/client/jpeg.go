package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
)

// Kind names the metadata that one JPEG segment holds.
type Kind string

const (
	Comment Kind = "com"
	Exif    Kind = "exif"
	ICC     Kind = "icc"
	IPTC    Kind = "iptc"
	XMP     Kind = "xmp"
	// encoder marks the JFIF and Adobe segments, which libjpeg writes itself.
	encoder Kind = "encoder"
	// multiPicture marks the MPF index, whose offsets jpegoptim updates.
	multiPicture Kind = "mpf"
	other        Kind = "other"
)

var errStructure = errors.New("invalid JPEG structure")

// segment is one application or comment segment, with its marker and content.
type segment struct {
	marker  byte
	kind    Kind
	content []byte
}

// photo is the structure of one JPEG file.
type photo struct {
	width, height, components int
	progressive               bool
	segments                  []segment
	// primary counts the bytes up to the end of the first image.
	primary int
	// trailing holds what follows the first image, such as an HDR gain map.
	trailing []byte
}

var signatures = []struct {
	marker byte
	prefix string
	kind   Kind
}{
	{0xE0, "JFIF\x00", encoder},
	{0xE1, "Exif\x00", Exif},
	{0xE1, "http://ns.adobe.com/", XMP},
	{0xE2, "ICC_PROFILE\x00", ICC},
	{0xE2, "MPF\x00", multiPicture},
	{0xED, "Photoshop ", IPTC},
	{0xEE, "Adobe", encoder},
	{0xFE, "", Comment},
}

func classify(marker byte, content []byte) Kind {
	for _, s := range signatures {
		if s.marker == marker && bytes.HasPrefix(content, []byte(s.prefix)) {
			return s.kind
		}
	}
	return other
}

// parse reads the segments of the first image and finds where it ends.
func parse(raw []byte) (photo, error) {
	var p photo
	if !bytes.HasPrefix(raw, []byte{0xFF, 0xD8}) {
		return p, errStructure
	}
	scanned := false
	for i := 2; ; {
		if i >= len(raw) || raw[i] != 0xFF {
			return p, errStructure
		}
		for i < len(raw) && raw[i] == 0xFF {
			i++
		}
		if i >= len(raw) {
			return p, errStructure
		}
		marker := raw[i]
		i++
		if marker == 0xD9 {
			if !scanned || p.width == 0 {
				return p, errStructure
			}
			p.primary, p.trailing = i, raw[i:]
			return p, nil
		}
		if i+2 > len(raw) {
			return p, errStructure
		}
		size := int(binary.BigEndian.Uint16(raw[i:]))
		if size < 2 || i+size > len(raw) {
			return p, errStructure
		}
		content := raw[i+2 : i+size]
		i += size
		switch {
		case isFrame(marker):
			if err := p.frame(marker, content); err != nil {
				return p, err
			}
		case marker >= 0xE0 && marker <= 0xEF, marker == 0xFE:
			p.segments = append(p.segments, segment{marker, classify(marker, content), content})
		case marker == 0xDA:
			scanned = true
			i = scanEnd(raw, i)
		}
	}
}

// isFrame excludes the Huffman, arithmetic, and extension markers of that range.
func isFrame(marker byte) bool {
	return marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC
}

func (p *photo) frame(marker byte, content []byte) error {
	if len(content) < 6 || p.width != 0 {
		return errStructure
	}
	p.height = int(binary.BigEndian.Uint16(content[1:]))
	p.width = int(binary.BigEndian.Uint16(content[3:]))
	p.components = int(content[5])
	p.progressive = marker == 0xC2 || marker == 0xCA
	if p.width == 0 || p.height == 0 {
		return errStructure
	}
	return nil
}

// scanEnd skips entropy-coded data, with its stuffed zeros and restart markers.
func scanEnd(raw []byte, i int) int {
	for ; i+1 < len(raw); i++ {
		if raw[i] == 0xFF && raw[i+1] != 0x00 && raw[i+1] != 0xFF && (raw[i+1] < 0xD0 || raw[i+1] > 0xD7) {
			return i
		}
	}
	return len(raw)
}

// dropSecondEnd removes the end marker that a lossy jpegoptim can write twice.
// The trailing data of the input follows that second marker.
func dropSecondEnd(path string, trailing []byte) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	p, err := parse(raw)
	if err != nil || !bytes.Equal(p.trailing, append([]byte{0xFF, 0xD9}, trailing...)) {
		// checkOutput judges every other result.
		return nil
	}
	return os.WriteFile(path, append(raw[:p.primary:p.primary], trailing...), 0o600)
}

func (p photo) has(kind Kind) bool {
	for _, s := range p.segments {
		if s.kind == kind {
			return true
		}
	}
	return false
}

// rotated reports an Exif orientation that a viewer must apply.
func (p photo) rotated() bool {
	for _, s := range p.segments {
		if s.kind == Exif && len(s.content) > 6 && orientation(s.content[6:]) > 1 {
			return true
		}
	}
	return false
}

// orientation reads tag 0x0112 of the first directory, or returns 0.
func orientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 0
	}
	var order binary.ByteOrder = binary.BigEndian
	if tiff[0] == 'I' {
		order = binary.LittleEndian
	}
	start := uint64(order.Uint32(tiff[4:]))
	if start+2 > uint64(len(tiff)) {
		return 0
	}
	directory := tiff[start:]
	for n, at := int(order.Uint16(directory)), 2; n > 0 && at+12 <= len(directory); n, at = n-1, at+12 {
		if order.Uint16(directory[at:]) == 0x0112 {
			return int(order.Uint16(directory[at+8:]))
		}
	}
	return 0
}
