package client

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"slices"
)

// length tells how well a file states the length of its audio.
type length int

const (
	// unstated is a file that can lose its end without a sign, such as an Ogg file. FFmpeg measures what is left.
	unstated length = iota
	// guessed is a file whose duration FFmpeg only guesses from the first frames, such as an AAC file.
	guessed
	// stated is a file whose header gives the length.
	stated
)

// headers holds the first bytes of the formats that state their length.
// WMA and Wave64 also state one, but FFmpeg gives the length of what is left.
var headers = [][]byte{
	[]byte("FORM"), []byte("wvpk"), []byte("\x1a\x45\xdf\xa3"),
}

// readLength reads the start of a file. broken means a WAV file whose sizes disagree with its content.
// fpcalc then exits 0 and prints the length of what it read, so nothing else shows the loss.
func readLength(path string) (kind length, broken bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return unstated, false, &UsageError{"input", err.Error()}
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return unstated, false, &UsageError{"input", err.Error()}
	}
	r := io.NewSectionReader(f, 0, info.Size())
	head := make([]byte, 4096)
	n, _ := r.ReadAt(head, skipTags(r))
	head = head[:n]
	switch {
	case len(head) < 12:
		return unstated, false, nil
	case string(head[:4]) == "RIFF" && string(head[8:12]) == "WAVE":
		kind, broken = readWAV(r)
		return kind, broken, nil
	case string(head[4:8]) == "ftyp", slices.ContainsFunc(headers, func(h []byte) bool { return bytes.HasPrefix(head, h) }):
		return stated, false, nil
	case string(head[:4]) == ".snd" && binary.BigEndian.Uint32(head[8:]) != 1<<32-1:
		return stated, false, nil
	case string(head[:4]) == "fLaC":
		// The last 36 bits of these eight are the number of samples, or 0.
		const facts = 18
		if len(head) >= facts+8 && binary.BigEndian.Uint64(head[facts:])&(1<<36-1) != 0 {
			return stated, false, nil
		}
		return unstated, false, nil
	}
	return readFrame(head), false, nil
}

// skipTags gives the place after the ID3v2 tags and the zero bytes at the start of a file.
func skipTags(r io.ReaderAt) int64 {
	const header, footer, most = 10, 0x10, 8
	at := int64(0)
	head := make([]byte, 4096)
	for range most {
		n, _ := r.ReadAt(head, at)
		if n >= header && string(head[:3]) == "ID3" {
			size := int64(head[6]&0x7f)<<21 | int64(head[7]&0x7f)<<14 | int64(head[8]&0x7f)<<7 | int64(head[9]&0x7f)
			at += header + size
			if head[5]&footer != 0 {
				at += header
			}
			continue
		}
		if !bytes.HasPrefix(head[:n], make([]byte, header)) {
			break
		}
		at += int64(n - len(bytes.TrimLeft(head[:n], "\x00")))
	}
	return at
}

// readFrame knows an AAC frame, and an MP3 frame that does or does not hold the number of frames.
func readFrame(head []byte) length {
	const layers, layer3 = 0x06, 0x02
	switch {
	case head[0] != 0xff || head[1]&0xe0 != 0xe0:
		return unstated
	case head[1]&0xf6 == 0xf0:
		return guessed
	case head[1]&layers != layer3:
		return unstated
	}
	first := head[:min(200, len(head))]
	for _, name := range []string{"Xing", "Info", "VBRI"} {
		if bytes.Contains(first, []byte(name)) {
			return stated
		}
	}
	return guessed
}

// readWAV walks the chunks. A program that writes to a pipe leaves a size of 0 or one near the maximum.
func readWAV(r *io.SectionReader) (length, bool) {
	const form, header, piped = 12, 8, 0x7fff0000
	head := make([]byte, header)
	size := func(at int64) int64 {
		if _, err := r.ReadAt(head, at); err != nil {
			return -1
		}
		return int64(binary.LittleEndian.Uint32(head[4:]))
	}
	open := func(n int64) bool { return n == 0 || n >= piped }
	whole, sound := size(0), int64(0)
	for at := int64(form); at < r.Size(); {
		n := size(at)
		end := at + header + n
		if n < 0 {
			return stated, true
		}
		if string(head[:4]) == "data" {
			if open(n) {
				return unstated, false
			}
			sound = end
		}
		if end > r.Size() || slices.ContainsFunc(head[:4], func(c byte) bool { return c < ' ' || c > '~' }) {
			return stated, true
		}
		at = end + n&1
	}
	// Some programs count the first eight bytes too.
	return stated, !open(whole) && (whole > r.Size() || whole+header < sound)
}
