package client

import (
	"encoding/binary"
	"strings"
)

// chunked describes a format made of chunks: WAV or AIFF.
type chunked struct {
	outer, format, data string
	forms               []string
	order               binary.ByteOrder
	// minFormat and minData are the smallest sizes of the two chunks.
	minFormat, minData int
}

var (
	wav  = chunked{"RIFF", "fmt ", "data", []string{"WAVE"}, binary.LittleEndian, 16, 1}
	aiff = chunked{"FORM", "COMM", "SSND", []string{"AIFF", "AIFC"}, binary.BigEndian, 18, 9}
)

// readChunks checks that each chunk ends inside the file, and keeps the format and the samples.
func readChunks(b []byte, c chunked) (media, error) {
	m := media{tags: map[string][]string{}}
	head, ok := cut(b, 0, 12)
	if !ok || string(head[:4]) != c.outer {
		return m, errDamaged
	}
	known := false
	for _, form := range c.forms {
		known = known || string(head[8:]) == form
	}
	if !known || int(c.order.Uint32(head[4:]))+8 != len(b) {
		return m, errDamaged
	}
	sound, found := newDigest(), map[string]int{}
	for b = b[12:]; len(b) > 0; {
		head, ok := cut(b, 0, 8)
		if !ok {
			return m, errDamaged
		}
		name, size := string(head[:4]), int(c.order.Uint32(head[4:]))
		body, ok := cut(b, 8, size)
		if !ok {
			return m, errDamaged
		}
		switch {
		case name == c.format && size >= c.minFormat, name == c.data && size >= c.minData:
			found[name]++
			sound.part(body)
		case strings.EqualFold(name, "ID3 "):
			if err := readID3(body, m.tags); err != nil {
				return m, err
			}
		}
		// An odd chunk has a pad byte, which some writers leave out at the end.
		b = b[min(8+size+size%2, len(b)):]
	}
	if found[c.format] != 1 || found[c.data] != 1 {
		return m, errDamaged
	}
	m.sound = sound.sum()
	return m, nil
}
