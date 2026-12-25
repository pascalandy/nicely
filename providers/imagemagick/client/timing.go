package client

import (
	"bytes"
	"encoding/binary"
	"image/gif"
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

// joined reports whether a WebP file holds the frames of an animation in fewer frames. The WebP library joins neighbors
// that look alike, and adds their times. So the total time must stay. A frame without a time gets a tenth of a second.
func joined(file, want []Image) bool {
	if len(file) == 0 || len(file) >= len(want) {
		return false
	}
	// A file with one frame left holds no time.
	if len(file) == 1 {
		return true
	}
	total := 0
	for _, f := range want {
		ticks := f.ticks * 10
		if ticks == 0 {
			ticks = 100
		}
		total += ticks
	}
	for _, f := range file {
		total -= f.ticks
	}
	return total == 0
}
