package client

import (
	"encoding/binary"
	"math/bits"
)

var (
	flacCRC8  = crcTable(0x07, 8)
	flacCRC16 = crcTable(0x8005, 16)
	oggCRC    = crcTable(0x04c11db7, 32)
)

// crcTable builds the table of a CRC whose highest bit comes first.
func crcTable(poly uint32, width int) (table [256]uint32) {
	for i := range table {
		r := uint32(i) << (width - 8)
		for range 8 {
			top := r>>(width-1)&1 == 1
			r <<= 1
			if top {
				r ^= poly
			}
		}
		table[i] = r & uint32(1<<width-1)
	}
	return table
}

// readFLAC checks every frame with its CRC, and the number of samples with STREAMINFO.
func readFLAC(b []byte) (media, error) {
	m := media{tags: map[string][]string{}}
	pos := id3Size(b)
	if mark, ok := cut(b, pos, 4); !ok || string(mark) != "fLaC" {
		return m, errDamaged
	}
	pos += 4
	sound, samples := newDigest(), uint64(0)
	for first, last := true, false; !last; first = false {
		head, ok := cut(b, pos, 4)
		if !ok {
			return m, errDamaged
		}
		last = head[0]&0x80 != 0
		kind, size := head[0]&0x7f, int(binary.BigEndian.Uint32(head)&0xffffff)
		block, ok := cut(b, pos+4, size)
		if !ok || first != (kind == 0) || kind == 0 && size != 34 {
			return m, errDamaged
		}
		switch kind {
		case 0:
			sound.part(block)
			samples = binary.BigEndian.Uint64(block[10:]) & (1<<36 - 1)
		case 4:
			if rest, err := readComments(block, m.tags); err != nil || len(rest) > 0 {
				return m, errDamaged
			}
		}
		pos += 4 + size
	}
	frames := b[pos:]
	if n := len(frames); n >= 128 && string(frames[n-128:n-125]) == "TAG" {
		frames = frames[:n-128]
	}
	sound.part(frames)
	total := uint64(0)
	for len(frames) > 0 {
		size, block := flacFrame(frames)
		if size == 0 {
			return m, errDamaged
		}
		total += block
		frames = frames[size:]
	}
	if total == 0 || samples != 0 && samples != total {
		return m, errDamaged
	}
	m.sound = sound.sum()
	return m, nil
}

// flacFrame returns the size of the first frame and its number of samples, or 0 for a damaged frame.
// The CRC of a frame with its own CRC-16 is 0, and another frame or the end follows it.
func flacFrame(b []byte) (int, uint64) {
	head, samples := flacHeader(b)
	if head == 0 {
		return 0, 0
	}
	crc := uint32(0)
	for i, c := range b {
		crc = (crc<<8)&0xffff ^ flacCRC16[byte(crc>>8)^c]
		if crc != 0 || i < head+2 {
			continue
		}
		if i+1 == len(b) {
			return i + 1, samples
		}
		if next, _ := flacHeader(b[i+1:]); next != 0 {
			return i + 1, samples
		}
	}
	return 0, 0
}

// flacHeader returns the size of a frame header and the samples of the frame, or 0 without a valid header.
func flacHeader(b []byte) (int, uint64) {
	if len(b) < 6 || b[0] != 0xff || b[1]&0xfe != 0xf8 || b[3]&1 != 0 {
		return 0, 0
	}
	size, rate := b[2]>>4, b[2]&15
	number := bits.LeadingZeros8(^b[4])
	if size == 0 || rate == 15 || number == 1 || number == 8 {
		return 0, 0
	}
	n := 4 + max(number, 1)
	var samples uint64
	switch {
	case size == 1:
		samples = 192
	case size < 6:
		samples = 576 << (size - 2)
	case size > 7:
		samples = 256 << (size - 8)
	default:
		raw, ok := cut(b, n, int(size)-5)
		if !ok {
			return 0, 0
		}
		for _, c := range raw {
			samples = samples<<8 | uint64(c)
		}
		samples++
		n += len(raw)
	}
	switch rate {
	case 12:
		n++
	case 13, 14:
		n += 2
	}
	head, ok := cut(b, 0, n+1)
	if !ok {
		return 0, 0
	}
	crc := uint32(0)
	for _, c := range head {
		crc = flacCRC8[byte(crc)^c]
	}
	if crc != 0 {
		return 0, 0
	}
	return n + 1, samples
}
