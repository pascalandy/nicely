package client

import (
	"encoding/binary"
	"strings"
)

// readOgg checks each page of one Vorbis or Opus stream with its CRC and its number.
// It compares packets, because a longer comment moves them to other pages.
func readOgg(b []byte, head, comment string) (media, error) {
	m := media{tags: map[string][]string{}}
	sound := newDigest()
	var packet []byte
	var serial, flags uint32
	count, open := 0, false
	granule := make([]byte, 8)
	for page := uint32(0); len(b) > 0; page++ {
		h, ok := cut(b, 0, 27)
		if !ok || string(h[:4]) != "OggS" || h[4] != 0 {
			return m, errDamaged
		}
		sizes, ok := cut(b, 27, int(h[26]))
		if !ok {
			return m, errDamaged
		}
		size := 0
		for _, n := range sizes {
			size += int(n)
		}
		body, ok := cut(b, 27+len(sizes), size)
		if !ok || pageCRC(b[:27+len(sizes)+size]) != binary.LittleEndian.Uint32(h[22:]) {
			return m, errDamaged
		}
		flags = uint32(h[5])
		if page == 0 {
			serial = binary.LittleEndian.Uint32(h[14:])
		}
		// A second stream is a video, or a chain of songs, which has no single gain.
		if (page == 0) != (flags&2 != 0) || serial != binary.LittleEndian.Uint32(h[14:]) {
			return m, errUnsupported
		}
		if page != binary.LittleEndian.Uint32(h[18:]) || open != (flags&1 != 0) {
			return m, errDamaged
		}
		copy(granule, h[6:14])
		for _, n := range sizes {
			packet = append(packet, body[:n]...)
			body = body[n:]
			if open = n == 255; open {
				continue
			}
			if err := m.packet(packet, count, head, comment, sound); err != nil {
				return m, err
			}
			packet = packet[:0]
			count++
		}
		b = b[27+len(sizes)+size:]
	}
	// Opus has two packets before its sound, and Vorbis three.
	headers := 3
	if head == "OpusHead" {
		headers = 2
	}
	if open || flags&4 == 0 || count <= headers {
		return m, errDamaged
	}
	sound.part(granule)
	m.sound = sound.sum()
	return m, nil
}

func (m *media) packet(packet []byte, index int, head, comment string, sound digest) error {
	switch index {
	case 0:
		if !strings.HasPrefix(string(packet), head) {
			return errUnsupported
		}
		if head == "OpusHead" {
			if len(packet) < 19 {
				return errDamaged
			}
			m.headerGain = int16(binary.LittleEndian.Uint16(packet[16:]))
			packet[16], packet[17] = 0, 0
		}
	case 1:
		if !strings.HasPrefix(string(packet), comment) {
			return errDamaged
		}
		rest, err := readComments(packet[len(comment):], m.tags)
		// Vorbis ends with a set bit. Opus encoders leave room for later tags.
		marked := len(rest) > 0 && rest[0]&1 == 1
		if err != nil || !marked && (head != "OpusHead" || !blank(rest)) || marked && head != "OpusHead" && !blank(rest[1:]) {
			return errDamaged
		}
		return nil
	case 2:
		if head != "OpusHead" && !strings.HasPrefix(string(packet), "\x05vorbis") {
			return errDamaged
		}
	}
	sound.part(packet)
	return nil
}

func pageCRC(page []byte) uint32 {
	crc := uint32(0)
	for i, c := range page {
		if i >= 22 && i < 26 {
			c = 0
		}
		crc = crc<<8 ^ oggCRC[byte(crc>>24)^c]
	}
	return crc
}
