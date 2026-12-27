package client

import (
	"bufio"
	"encoding/binary"
	"os"
)

var (
	le = binary.LittleEndian
	be = binary.BigEndian
)

// whisper-cli can return success after decoding only a prefix. Walk the
// recording before either mode, keeping at most one Ogg page buffered.
func validAudio(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return false
	}
	r := bufio.NewReaderSize(f, 65536)
	h, err := r.Peek(4)
	if err != nil {
		return false
	}
	switch string(h) {
	case "RIFF":
		return wave(r, st.Size())
	case "OggS":
		return ogg(r, st.Size())
	case "fLaC":
		return flac(r, st.Size())
	default:
		return mp3(r, st.Size())
	}
}

func skip(r *bufio.Reader, n int) bool {
	_, err := r.Discard(n)
	return err == nil
}

func wave(r *bufio.Reader, size int64) bool {
	h, err := r.Peek(12)
	if err != nil || int64(le.Uint32(h[4:]))+8 != size || string(h[8:]) != "WAVE" || !skip(r, 12) {
		return false
	}
	var align int
	data := false
	for left := size - 12; left != 0; {
		chunk, err := r.Peek(8)
		if err != nil {
			return false
		}
		n := int(le.Uint32(chunk[4:]))
		padded := n + n%2
		left -= int64(8 + padded)
		if left < 0 {
			return false
		}
		switch string(chunk[:4]) {
		case "fmt ":
			b, err := r.Peek(24)
			if err != nil || n < 16 || align != 0 {
				return false
			}
			format, channels, rate := le.Uint16(b[8:]), int(le.Uint16(b[10:])), int(le.Uint32(b[12:]))
			align = int(le.Uint16(b[20:]))
			bits := int(le.Uint16(b[22:]))
			if (format != 1 && format != 3 && format != 65534) || channels == 0 || rate == 0 || align == 0 || align != channels*((bits+7)/8) || int(le.Uint32(b[16:])) != rate*align {
				return false
			}
		case "data":
			if data || align == 0 || n == 0 || n%align != 0 {
				return false
			}
			data = true
		}
		if !skip(r, 8+padded) {
			return false
		}
	}
	return data
}

func ogg(r *bufio.Reader, left int64) bool {
	var serial uint32
	continued := false
	for seq := uint32(0); left > 0; seq++ {
		h, err := r.Peek(27)
		if err != nil || string(h[:5]) != "OggS\x00" || h[5]&^7 != 0 || le.Uint32(h[18:]) != seq || continued != (h[5]&1 != 0) || (seq == 0) != (h[5]&2 != 0) {
			return false
		}
		if seq == 0 {
			serial = le.Uint32(h[14:])
		}
		if serial != le.Uint32(h[14:]) {
			return false
		}
		start := 27 + int(h[26])
		table, err := r.Peek(start)
		if err != nil {
			return false
		}
		n := start
		for _, l := range table[27:] {
			n += int(l)
			continued = l == 255
		}
		page, err := r.Peek(n)
		if err != nil || oggCRC(page) != le.Uint32(page[22:]) {
			return false
		}
		if seq == 0 && (n-start < 7 || string(page[start:start+7]) != "\x01vorbis") {
			return false
		}
		left -= int64(n)
		if page[5]&4 != 0 {
			return left == 0 && !continued && seq > 0
		}
		if !skip(r, n) {
			return false
		}
	}
	return false
}

func oggCRC(page []byte) uint32 {
	var crc uint32
	for i, b := range page {
		if i < 22 || i >= 26 {
			crc ^= uint32(b) << 24
		}
		for range 8 {
			if crc&0x80000000 != 0 {
				crc = crc<<1 ^ 0x04c11db7
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}
