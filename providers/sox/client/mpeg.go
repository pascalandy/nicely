package client

import (
	"bufio"
	"bytes"
	"encoding/binary"
)

// bitrates holds the kilobits per second of MPEG-1 layers I to III, then of MPEG-2 layer I and of its layers II and III.
var bitrates = [5][15]int{
	{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448},
	{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384},
	{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320},
	{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256},
	{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
}

// frameSize gives the length of the frame that starts with the header, or 0 when this is no frame.
func frameSize(h []byte) (size, side int) {
	version, layer := h[1]>>3&3, 4-int(h[1]>>1&3)
	rate, step := int(h[2]>>4), h[2]>>2&3
	if h[0] != 0xff || h[1]&0xe0 != 0xe0 || version == 1 || layer == 4 || rate == 0 || rate == 15 || step == 3 {
		return 0, 0
	}
	hertz := [3]int{44100, 48000, 32000}[step]
	row, long := layer-1, version == 3
	side = 32
	if h[3]>>6 == 3 {
		side = 17
	}
	if !long {
		row, side = min(layer, 2)+2, side/2+1
		hertz >>= 1
		if version == 0 {
			hertz >>= 1
		}
	}
	kilobits, padding := bitrates[row][rate], int(h[2]>>1&1)
	switch {
	case layer == 1:
		return (12*1000*kilobits/hertz + padding) * 4, side
	case layer == 3 && !long:
		return 72*1000*kilobits/hertz + padding, side
	}
	return 144*1000*kilobits/hertz + padding, side
}

// nextFrame looks for two frames in a row, because a single header can be a coincidence.
func nextFrame(r *bufio.Reader) bool {
	const header = 4
	for {
		h, err := r.Peek(header)
		if err != nil {
			return false
		}
		if size, _ := frameSize(h); size > 0 {
			both, _ := r.Peek(size + header)
			if len(both) == size+header {
				if next, _ := frameSize(both[size:]); next > 0 && both[size+1] == both[1] {
					return true
				}
			}
		}
		_, _ = r.Discard(1)
	}
}

// checkMPEG walks the frames. A file is cut when its last frame lacks bytes, or when it has fewer frames than its first one declares.
func checkMPEG(r *bufio.Reader) state {
	const header, tagHeader = 4, 10
	for {
		tag, err := r.Peek(tagHeader)
		if err != nil || string(tag[:3]) != "ID3" {
			break
		}
		size := int(tag[6])<<21 | int(tag[7])<<14 | int(tag[8])<<7 | int(tag[9])
		if _, err := r.Discard(size + tagHeader); err != nil {
			return damaged
		}
	}
	frames, declared := int64(0), int64(-1)
	for {
		h, err := r.Peek(header)
		if err != nil {
			if len(h) > 0 && h[0] == 0xff {
				return damaged
			}
			break
		}
		size, side := frameSize(h)
		if size == 0 {
			// The tags at the end of a file start here. Frames after any other text mean a hole in the audio.
			if !bytes.HasPrefix(h, []byte("TAG")) && !bytes.Equal(h, []byte("APET")) && !bytes.Equal(h, []byte("LYRI")) && nextFrame(r) && frames > 0 {
				return damaged
			}
			break
		}
		if frames == 0 && declared < 0 {
			first, _ := r.Peek(header + side + 12)
			if len(first) == header+side+12 {
				mark := first[header+side:]
				if name := string(mark[:4]); (name == "Xing" || name == "Info") && mark[7]&1 != 0 {
					// The frame that declares the number holds no audio.
					declared, frames = int64(binary.BigEndian.Uint32(mark[8:])), -1
				}
			}
		}
		if _, err := r.Discard(size); err != nil {
			return damaged
		}
		frames++
	}
	switch {
	case frames < declared:
		return damaged
	case declared >= 0:
		return whole
	}
	return unknown
}
