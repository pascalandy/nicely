package client

import (
	"encoding/binary"
	"io"
	"os"
)

// inspect finds the losses that songsee does not report. It returns the samples of an MP3 file, and -1 for
// any other file, which songsee checks itself.
func inspect(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, usage("input", "%s", err)
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, 12)
	n, err := io.ReadFull(f, head)
	if n == 0 {
		return 0, &AudioError{path, "empty"}
	}
	switch {
	case string(head[:4]) == "RIFF" && err != nil:
		return 0, &AudioError{path, "truncated"}
	case string(head[:4]) == "RIFF":
		// songsee draws only the last data chunk.
		if string(head[8:]) == "WAVE" && dataChunks(f) > 1 {
			return 0, &AudioError{path, "chunks"}
		}
	case string(head[:3]) == "ID3" || head[0] == 0xFF && head[1]&0xE6 == 0xE2:
		raw, err := os.ReadFile(path)
		if err != nil {
			return 0, usage("input", "%s", err)
		}
		samples, cause := walkMP3(raw)
		if cause != "" {
			return 0, &AudioError{path, cause}
		}
		return samples, nil
	}
	return -1, nil
}

// dataChunks counts the data chunks after the RIFF header.
func dataChunks(f io.ReaderAt) int {
	count, at := 0, int64(12)
	for {
		var head [8]byte
		if _, err := f.ReadAt(head[:], at); err != nil {
			return count
		}
		if string(head[:4]) == "data" {
			count++
		}
		size := int64(binary.LittleEndian.Uint32(head[4:]))
		at += 8 + size + size%2
	}
}

// frame describes one MP3 frame. Size 0 marks bytes that are no frame of MPEG-1 or MPEG-2 Layer III.
type frame struct{ size, samples, rate, side int }

var (
	bitrates = [2][15]int{
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
	}
	rates = [3]int{44100, 48000, 32000}
)

func parseFrame(b []byte) frame {
	if len(b) < 4 || b[0] != 0xFF || b[1]&0xF6 != 0xF2 {
		return frame{}
	}
	low := 1 - int(b[1]>>3&1)
	bitrate, rate, padding, mono := int(b[2]>>4), int(b[2]>>2&3), int(b[2]>>1&1), b[3]>>6 == 3
	if bitrate == 0 || bitrate == 15 || rate == 3 || b[3]&3 == 2 {
		return frame{}
	}
	f := frame{samples: 1152 >> low, rate: rates[rate] >> low, side: [2]int{32, 17}[low]}
	if mono {
		f.side = [2]int{17, 9}[low]
	}
	f.size = f.samples/8*bitrates[low][bitrate]*1000/f.rate + padding
	return f
}

// walkMP3 counts the samples of every frame. The cause names a cut or a gap, which songsee passes over in silence.
// Without any frame it returns 0 samples, and songsee then names the problem.
func walkMP3(b []byte) (samples int, cause string) {
	at := 0
	if len(b) >= 10 && string(b[:3]) == "ID3" {
		at = 10 + int(b[6])<<21 + int(b[7])<<14 + int(b[8])<<7 + int(b[9])
		if at >= len(b) {
			return 0, "truncated"
		}
	}
	if parseFrame(b[at:]).size == 0 {
		next := nextFrame(b[at:], 0)
		if next < 0 {
			return 0, ""
		}
		at += next
	}
	first := parseFrame(b[at:])
	frames, listed := 0, 0
	for at < len(b) {
		f := parseFrame(b[at:])
		if f.size == 0 {
			rest := b[at:]
			switch {
			case len(rest) < 4 && rest[0] == 0xFF:
				return 0, "truncated"
			case nextFrame(rest, first.rate) >= 0:
				return 0, "damaged"
			}
			break // a tag or other data ends the file
		}
		if f.rate != first.rate {
			return 0, "damaged"
		}
		if at+f.size > len(b) {
			return 0, "truncated"
		}
		if frames == 0 {
			listed = listedFrames(b[at:at+f.size], 4+f.side)
		}
		frames++
		samples += f.samples
		at += f.size
	}
	// The first frame then holds this count instead of sound.
	if listed > frames-1 {
		return 0, "truncated"
	}
	return samples, ""
}

// nextFrame finds the next two frames in a row, or the last frame. Rate 0 accepts any sample rate.
func nextFrame(b []byte, rate int) int {
	for i := range b {
		f := parseFrame(b[i:])
		if f.size == 0 || rate != 0 && f.rate != rate {
			continue
		}
		end := i + f.size
		if end == len(b) || end < len(b) && parseFrame(b[end:]).rate == f.rate {
			return i
		}
	}
	return -1
}

// listedFrames reads the number of sound frames of a Xing or Info header, or 0.
func listedFrames(b []byte, at int) int {
	if len(b) < at+12 {
		return 0
	}
	if name := string(b[at : at+4]); name != "Xing" && name != "Info" || b[at+7]&1 == 0 {
		return 0
	}
	return int(binary.BigEndian.Uint32(b[at+8:]))
}
