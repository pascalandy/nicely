package client

import (
	"bytes"
	"encoding/binary"
)

// Walk the complete, non-fragmented MP4 box tree and account for every media byte.
func boxes(b []byte, visit func(string, []byte) error) error {
	for len(b) > 0 {
		if len(b) < 8 {
			return errMedia
		}
		n := int(binary.BigEndian.Uint32(b))
		if n < 8 || n > len(b) {
			return errMedia
		}
		if err := visit(string(b[4:8]), b[8:n]); err != nil {
			return err
		}
		b = b[n:]
	}
	return nil
}

func movie(b []byte) (media, error) {
	var m media
	var payload, samples int64
	if len(b) < 12 || string(b[4:8]) != "ftyp" {
		return m, errMedia
	}
	err := boxes(b, func(kind string, body []byte) error {
		switch kind {
		case "ftyp", "free":
		case "mdat":
			payload += int64(len(body))
		case "moov":
			return boxes(body, func(k string, v []byte) error {
				if k != "trak" {
					return nil
				}
				t, err := parseTrack(v)
				if err != nil {
					return err
				}
				samples += t.size
				switch t.kind {
				case "vide":
					if m.frames != 0 || t.codec != "avc1" {
						return errMedia
					}
					m.frames = t.count
				case "soun":
					if m.audio || t.codec != "mp4a" {
						return errMedia
					}
					m.audio = true
				default:
					return errMedia
				}
				return nil
			})
		default:
			return errMedia
		}
		return nil
	})
	if err != nil || m.frames == 0 || payload == 0 || payload != samples {
		return media{}, errMedia
	}
	return m, nil
}

type track struct {
	kind, codec string
	count       int
	size        int64
	local       bool
}

func parseTrack(b []byte) (track, error) {
	var t track
	var walk func([]byte, int) error
	walk = func(data []byte, depth int) error {
		if depth > 5 {
			return errMedia
		}
		return boxes(data, func(k string, v []byte) error {
			switch k {
			case "mdia", "minf", "stbl", "dinf":
				return walk(v, depth+1)
			case "dref":
				if !bytes.Equal(v, []byte("\x00\x00\x00\x00\x00\x00\x00\x01\x00\x00\x00\x0curl \x00\x00\x00\x01")) {
					return errMedia
				}
				t.local = true
			case "hdlr":
				if len(v) < 12 {
					return errMedia
				}
				t.kind = string(v[8:12])
			case "stsd":
				if len(v) < 16 || int(binary.BigEndian.Uint32(v[8:])) != len(v)-8 {
					return errMedia
				}
				t.codec = string(v[12:16])
			case "stsz":
				return t.sampleSizes(v)
			}
			return nil
		})
	}
	err := walk(b, 0)
	if err != nil || !t.local || t.count == 0 || t.size == 0 {
		return track{}, errMedia
	}
	return t, nil
}

func (t *track) sampleSizes(v []byte) error {
	if len(v) < 12 || t.count != 0 {
		return errMedia
	}
	size := int64(binary.BigEndian.Uint32(v[4:]))
	t.count = int(binary.BigEndian.Uint32(v[8:]))
	if t.count > maxBytes || size > maxBytes {
		return errMedia
	}
	if size > 0 && len(v) == 12 {
		t.size = size * int64(t.count)
		return nil
	}
	if size != 0 || len(v) != 12+4*t.count {
		return errMedia
	}
	for i := 12; i < len(v); i += 4 {
		n := binary.BigEndian.Uint32(v[i:])
		if n == 0 {
			return errMedia
		}
		t.size += int64(n)
	}
	return nil
}
