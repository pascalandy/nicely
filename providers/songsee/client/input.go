package client

import (
	"bytes"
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
	cause, samples := "", -1
	switch {
	case n == 0:
		cause = "empty"
	case string(head[:4]) == "RIFF" && err != nil:
		cause = "truncated"
	case string(head[:4]) == "RIFF" && string(head[8:]) == "WAVE":
		info, err := f.Stat()
		if err != nil {
			return 0, usage("input", "%s", err)
		}
		cause = walkWAV(f, int64(binary.LittleEndian.Uint32(head[4:]))+8, info.Size())
	case string(head[:3]) == "ID3" || head[0] == 0xFF && head[1]&0xE6 == 0xE2:
		raw, err := os.ReadFile(path)
		if err != nil {
			return 0, usage("input", "%s", err)
		}
		samples, cause = walkMP3(raw)
	}
	if cause != "" {
		return 0, &AudioError{path, cause}
	}
	return samples, nil
}

// walkWAV checks that the chunks fill the file. songsee draws only the last data chunk, and believes each size.
func walkWAV(f io.ReaderAt, declared, size int64) string {
	switch {
	case declared > size:
		return "truncated"
	case declared < size:
		return "damaged"
	}
	count := 0
	for at := int64(12); at < size; {
		var head [8]byte
		if _, err := f.ReadAt(head[:], at); err != nil {
			return "truncated"
		}
		length := int64(binary.LittleEndian.Uint32(head[4:]))
		if at += 8 + length; at > size {
			return "truncated"
		}
		if string(head[:4]) == "data" {
			count++
		}
		at += length % 2
	}
	if count > 1 {
		return "chunks"
	}
	return ""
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
// For a first frame of another kind it returns 0 samples, and songsee then names the problem.
func walkMP3(b []byte) (samples int, cause string) {
	if len(b) >= 10 && string(b[:3]) == "ID3" {
		if (b[6]|b[7]|b[8]|b[9])&0x80 != 0 {
			return 0, "damaged"
		}
		size := 10 + int(b[6])<<21 + int(b[7])<<14 + int(b[8])<<7 + int(b[9])
		if b[5]&0x10 != 0 {
			size += 10
		}
		b = bytes.TrimLeft(b[min(size, len(b)):], "\x00")
	}
	b = trimTags(b)
	if len(b) < 4 {
		return 0, "truncated"
	}
	first := parseFrame(b)
	if first.size == 0 && b[0] == 0xFF && b[1]&0xE0 == 0xE0 {
		return 0, ""
	}
	listed := listedFrames(b[:min(first.size, len(b))], 4+first.side)
	frames := 0
	for ; len(b) > 0; frames++ {
		f := parseFrame(b)
		switch {
		case f.size == 0 && len(bytes.TrimLeft(b, "\x00")) == 0:
			b = nil
			frames--
			continue
		case len(b) < 4 && b[0] == 0xFF || f.size > len(b):
			return 0, "truncated"
		case f.size == 0 || f.rate != first.rate:
			return 0, "damaged"
		}
		samples += f.samples
		b = b[f.size:]
	}
	// The first frame then holds this count instead of sound.
	switch {
	case listed > frames-1:
		return 0, "truncated"
	case listed >= 0 && listed < frames-1:
		return 0, "damaged"
	}
	return samples, ""
}

// trimTags removes the ID3v1 and APE tags after the audio.
func trimTags(b []byte) []byte {
	if n := len(b); n >= 128 && string(b[n-128:n-125]) == "TAG" {
		b = b[:n-128]
	}
	if n := len(b); n >= 32 && string(b[n-32:n-24]) == "APETAGEX" {
		size := int(binary.LittleEndian.Uint32(b[n-20:]))
		if b[n-9]&0x80 != 0 {
			size += 32
		}
		b = b[:n-min(size, n)]
	}
	return b
}

// listedFrames reads the number of sound frames of a Xing or Info header, or -1 without one.
// The two bytes of a CRC move the header.
func listedFrames(b []byte, at int) int {
	if len(b) > 1 && b[1]&1 == 0 {
		at += 2
	}
	if len(b) < at+12 {
		return -1
	}
	if name := string(b[at : at+4]); name != "Xing" && name != "Info" || b[at+7]&1 == 0 {
		return -1
	}
	return int(binary.BigEndian.Uint32(b[at+8:]))
}
