package client

import (
	"bytes"
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// Bit rates in kbit/s, by the index of the frame header.
var (
	rateV1L2 = [16]int{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 0}
	rateV1L3 = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	rateV2   = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
	mpegHz   = [4][3]int{{11025, 12000, 8000}, {}, {22050, 24000, 16000}, {44100, 48000, 32000}}
)

// readMPEG walks every frame of an MP2 or MP3 file, whose layer field is 2 or 1.
func readMPEG(b []byte, layer byte) (media, error) {
	m := media{tags: map[string][]string{}}
	start := id3Size(b)
	if start > len(b) {
		return m, errDamaged
	}
	if err := readID3(b[:start], m.tags); err != nil {
		return m, err
	}
	audio := bytes.TrimLeft(b[start:], "\x00")
	// The tags after the audio stay in the digest: rsgain writes only ID3v2 tags.
	sound := newDigest()
	sound.part(audio)
	m.sound = sound.sum()
	if n := len(audio); n >= 128 && string(audio[n-128:n-125]) == "TAG" {
		audio = audio[:n-128]
	}
	if n := len(audio); n >= 32 && string(audio[n-32:n-24]) == "APETAGEX" {
		size := int(binary.LittleEndian.Uint32(audio[n-20:]))
		if audio[n-9]&0x80 != 0 {
			size += 32
		}
		tag, ok := cut(audio, n-size, size)
		if !ok {
			return m, errDamaged
		}
		m.apeGain = bytes.Contains(bytes.ToUpper(tag), []byte("REPLAYGAIN_"))
		audio = audio[:n-size]
	}
	frames, declared := 0, declaredFrames(audio, layer)
	for ; len(audio) > 0; frames++ {
		size := mpegFrame(audio, layer)
		if size == 0 && len(bytes.TrimLeft(audio, "\x00")) == 0 {
			break
		}
		if size == 0 || size > len(audio) {
			return m, errDamaged
		}
		audio = audio[size:]
	}
	// The frame that holds the count is not part of it.
	if frames == 0 || declared == 0 || declared > 0 && frames != declared+1 {
		return m, errDamaged
	}
	return m, nil
}

// declaredFrames returns the number of frames that the Xing or Info header of a file gives, or -1.
// The header sits in the first frame, after the CRC and the side information.
func declaredFrames(b []byte, layer byte) int {
	first, ok := cut(b, 0, mpegFrame(b, layer))
	if !ok || len(first) < 50 || layer != 1 {
		return -1
	}
	offset := 36
	switch mono := first[3]>>6 == 3; {
	case first[1]>>3&3 == 3 && mono, first[1]>>3&3 != 3 && !mono:
		offset = 21
	case mono:
		offset = 13
	}
	if first[1]&1 == 0 {
		offset += 2
	}
	name := string(first[offset : offset+4])
	if name != "Xing" && name != "Info" || first[offset+7]&1 == 0 {
		return -1
	}
	return int(binary.BigEndian.Uint32(first[offset+8:]))
}

// mpegFrame returns the size of the frame that starts here, or 0 without a valid header.
func mpegFrame(b []byte, layer byte) int {
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe0 != 0xe0 || b[1]>>1&3 != layer {
		return 0
	}
	version, index, hz := b[1]>>3&3, b[2]>>4, b[2]>>2&3
	if version == 1 || index == 0 || index == 15 || hz == 3 {
		return 0
	}
	rate, factor := rateV2[index], 144_000
	switch {
	case version == 3 && layer == 2:
		rate = rateV1L2[index]
	case version == 3:
		rate = rateV1L3[index]
	case layer == 1:
		factor = 72_000
	}
	return factor*rate/mpegHz[version][hz] + int(b[2]>>1&1)
}

// id3Size returns the size of the ID3v2 tag at the start of a file, or 0 without one.
func id3Size(b []byte) int {
	if len(b) < 10 || string(b[:3]) != "ID3" {
		return 0
	}
	size := 10 + synchsafe(b[6:])
	if b[3] == 4 && b[5]&0x10 != 0 {
		size += 10
	}
	return size
}

func synchsafe(b []byte) int {
	return int(b[0]&0x7f)<<21 | int(b[1]&0x7f)<<14 | int(b[2]&0x7f)<<7 | int(b[3]&0x7f)
}

// frameAt reports that a frame, the padding, or the end of an ID3v2 tag starts at a position.
func frameAt(b []byte, at, letters int) bool {
	if at >= len(b) || b[at] == 0 {
		return at <= len(b)
	}
	name, ok := cut(b, at, letters)
	return ok && len(bytes.Trim(name, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789")) == 0
}

// readID3 reads the user text frames of an ID3v2 tag, and refuses a tag whose frames do not fill it.
func readID3(b []byte, tags map[string][]string) error {
	size := id3Size(b)
	if size == 0 {
		return nil
	}
	if size > len(b) || (b[6]|b[7]|b[8]|b[9])&0x80 != 0 {
		return errDamaged
	}
	version, flags := b[3], b[5]
	end := size
	if version == 4 && flags&0x10 != 0 {
		// The footer repeats the header.
		if end -= 10; end < 10 || string(b[end:end+3]) != "3DI" || !bytes.Equal(b[end+3:size], b[3:10]) {
			return errDamaged
		}
	}
	b = b[10:end]
	if flags&0x80 != 0 && version < 4 {
		b = bytes.ReplaceAll(b, []byte{0xff, 0}, []byte{0xff})
	}
	if flags&0x40 != 0 && len(b) >= 4 {
		skip := synchsafe(b)
		if version == 3 {
			skip = 4 + int(binary.BigEndian.Uint32(b))
		}
		b = b[min(skip, len(b)):]
	}
	head, name := 10, "TXXX"
	if version == 2 {
		head, name = 6, "TXX"
	}
	for len(b) > head && b[0] != 0 {
		var n int
		switch version {
		case 2:
			n = int(b[3])<<16 | int(b[4])<<8 | int(b[5])
		case 3:
			n = int(binary.BigEndian.Uint32(b[4:]))
		default:
			n = synchsafe(b[4:])
			// Old versions of iTunes write a plain size here.
			if plain := int(binary.BigEndian.Uint32(b[4:])); !frameAt(b, head+n, 4) && frameAt(b, head+plain, 4) {
				n = plain
			}
		}
		text, ok := cut(b, head, n)
		if !ok || !frameAt(b, 0, len(name)) || !frameAt(b, head+n, len(name)) {
			return errDamaged
		}
		if string(b[:len(name)]) == name && n > 1 {
			if version == 4 && b[9]&1 != 0 && n > 4 {
				text = text[4:]
			}
			key, value, _ := strings.Cut(id3Text(text[0], text[1:]), "\x00")
			keep(tags, key, strings.TrimRight(value, "\x00"))
		}
		b = b[head+n:]
	}
	if len(b) > 0 && b[0] != 0 {
		return errDamaged
	}
	return nil
}

// id3Text decodes a text of a frame: Latin-1, UTF-16 with or without a byte order mark, or UTF-8.
func id3Text(encoding byte, b []byte) string {
	switch encoding {
	case 0:
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		return string(r)
	case 1, 2:
		units := make([]uint16, 0, len(b)/2)
		order := binary.ByteOrder(binary.BigEndian)
		for ; len(b) >= 2; b = b[2:] {
			switch {
			case b[0] == 0xff && b[1] == 0xfe:
				order = binary.LittleEndian
			case b[0] == 0xfe && b[1] == 0xff:
				order = binary.BigEndian
			default:
				units = append(units, order.Uint16(b))
			}
		}
		return string(utf16.Decode(units))
	}
	return string(b)
}
