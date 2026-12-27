package client

import "bufio"

func mp3(r *bufio.Reader, left int64) bool {
	h, err := r.Peek(10)
	if err != nil {
		return false
	}
	if string(h[:3]) == "ID3" {
		n := 0
		for _, b := range h[6:10] {
			if b > 127 {
				return false
			}
			n = n*128 + int(b)
		}
		if h[3] == 4 && h[5]&16 != 0 {
			n += 10
		}
		if !skip(r, 10+n) {
			return false
		}
		left -= int64(10 + n)
	}
	var frames, bytes, wantFrames, wantBytes int
	for left > 0 {
		h, err := r.Peek(4)
		if err != nil {
			return false
		}
		if left == 128 && string(h[:3]) == "TAG" {
			break
		}
		n, side := layer3(h)
		if n == 0 || int64(n) > left {
			return false
		}
		frame, err := r.Peek(n)
		if err != nil {
			return false
		}
		if frame[1]&1 == 0 && !protectedFrame(frame, side) {
			return false
		}
		if frames == 0 && side+16 <= n {
			tag := frame[side:]
			if string(tag[:4]) == "Xing" || string(tag[:4]) == "Info" {
				flags := be.Uint32(tag[4:])
				tag = tag[8:]
				if flags&1 != 0 {
					wantFrames = int(be.Uint32(tag)) + 1
					tag = tag[4:]
				}
				if flags&2 != 0 {
					wantBytes = int(be.Uint32(tag))
				}
			}
		}
		if !skip(r, n) {
			return false
		}
		frames++
		bytes += n
		left -= int64(n)
	}
	return frames > 0 && (wantFrames == 0 || wantFrames == frames) && (wantBytes == 0 || wantBytes == bytes)
}

// MPEG Layer III uses 1152 samples per frame in MPEG-1 and 576 in 2/2.5.
func layer3(h []byte) (int, int) {
	version, rate, index := (h[1]>>3)&3, (h[2]>>2)&3, h[2]>>4
	if h[0] != 255 || h[1]&0xe6 != 0xe2 || version == 1 || rate == 3 || index == 0 || index == 15 {
		return 0, 0
	}
	hz := [...]int{44100, 48000, 32000}[rate]
	kbps := [...]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}[index]
	side := 32
	mono := h[3]>>6 == 3
	if mono {
		side = 17
	}
	if version != 3 {
		kbps = [...]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}[index]
		if version == 0 {
			hz /= 2
		}
		side = 17
		if mono {
			side = 9
		}
	}
	return 144000*kbps/hz + int(h[2]>>1&1), 4 + side
}

// MPEG Layer III protects the lower header bits and side information.
func protectedFrame(frame []byte, side int) bool {
	if len(frame) < side+2 {
		return false
	}
	crc := uint16(0xffff)
	for _, part := range [][]byte{frame[2:4], frame[6 : side+2]} {
		for _, b := range part {
			crc ^= uint16(b) << 8
			for range 8 {
				if crc&0x8000 != 0 {
					crc = crc<<1 ^ 0x8005
				} else {
					crc <<= 1
				}
			}
		}
	}
	return crc == be.Uint16(frame[4:])
}
