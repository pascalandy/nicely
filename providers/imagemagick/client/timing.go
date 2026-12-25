package client

import (
	"bytes"
	"encoding/binary"
	"image/gif"
	"regexp"
	"strconv"
)

// readTiming gives the time of the first frame in hundredths of a second, and how often the animation plays. 0 is forever.
func (f *File) readTiming(data []byte) error {
	switch {
	case f.Frames < 2:
	case f.format == "GIF":
		all, err := gif.DecodeAll(bytes.NewReader(data))
		if err != nil || len(all.Delay) != f.Frames {
			return drift("GIF timing")
		}
		// A GIF file counts the repetitions after the first time, and -1 stands for none.
		if f.Delay, f.Loop = all.Delay[0], all.LoopCount; f.Loop != 0 {
			f.Loop = max(f.Loop, 0) + 1
		}
	case f.format == "WEBP":
		loop, ok := webpLoop(data)
		if !ok {
			return drift("WebP timing")
		}
		// A WebP file counts in thousandths of a second.
		f.Delay, f.Loop = f.ticks/10, loop
	}
	return nil
}

// webpLoop finds the ANIM chunk of a WebP file, and gives its loop count. A color profile can stand before that chunk.
func webpLoop(data []byte) (int, bool) {
	const head = 8
	for at := 12; at+head <= len(data); {
		size := int(binary.LittleEndian.Uint32(data[at+4:]))
		body := data[at+head:]
		if size > len(body) {
			return 0, false
		}
		if string(data[at:at+4]) == "ANIM" {
			// The background color takes four bytes before the count.
			if size < 6 {
				return 0, false
			}
			return int(binary.LittleEndian.Uint16(body[4:])), true
		}
		// A chunk with an odd size has one more byte.
		at += head + size + size%2
	}
	return 0, false
}

// delayLine is the time of a frame in the long answer of identify, with its unit: 10x100 is 10 hundredths of a second.
var delayLine = regexp.MustCompile(`(?m)^  Delay: ([0-9]{1,9})x([1-9][0-9]{0,5})$`)

// lasting gives the time of an animation in thousandths of a second. The long answer leaves out a frame without a time,
// and the WebP library shows such a frame for a tenth of a second.
func lasting(answer string, frames int) int {
	lines := delayLine.FindAllStringSubmatch(answer, -1)
	total := 100 * (frames - len(lines))
	for _, parts := range lines {
		count, _ := strconv.Atoi(parts[1])
		unit, _ := strconv.Atoi(parts[2])
		if total += count * 1000 / unit; count == 0 {
			total += 100
		}
	}
	return total
}

// joined reports whether a WebP file holds the frames of an animation in fewer frames. The WebP library joins neighbors
// that look alike, and adds their times. So the total time must stay. A file with one frame left holds no time.
func (s *session) joined(file, want *picture) (bool, error) {
	if len(file.frames) >= len(want.frames) {
		return false, nil
	}
	if len(file.frames) == 1 {
		return true, nil
	}
	answer, err := s.magick("identify", "-verbose", want.arg)
	if err != nil {
		return false, err
	}
	total := 0
	for _, f := range file.frames {
		total += f.ticks
	}
	return total == lasting(answer, len(want.frames)), nil
}
