package client

import "encoding/binary"

// readMP4 checks that each atom ends inside the file, and that each chunk offset finds the same bytes.
func readMP4(b []byte) (media, error) {
	m := media{tags: map[string][]string{}}
	sound, found := newDigest(), map[string]bool{}
	var movie []byte
	var stored, needed uint64
	err := atoms(b, func(name string, body []byte) error {
		if len(found) == 0 && name != "ftyp" {
			return errDamaged
		}
		found[name] = true
		switch name {
		case "moof":
			return errUnsupported
		case "mdat":
			sound.part(body)
			stored += uint64(len(body))
		case "moov":
			movie = body
		}
		return nil
	})
	if err != nil {
		return m, err
	}
	audio, chunks := false, 0
	var walk func(string, []byte) error
	walk = func(name string, body []byte) error {
		switch name {
		case "trak", "mdia", "minf", "stbl", "udta", "ilst":
			return atoms(body, walk)
		case "meta":
			if len(body) < 4 {
				return errDamaged
			}
			return atoms(body[4:], walk)
		case "hdlr":
			audio = audio || len(body) >= 12 && string(body[8:12]) == "soun"
		case "stco", "co64":
			chunks++
			width := map[string]int{"stco": 4, "co64": 8}[name]
			return chunkOffsets(b, body, width, sound)
		case "stsz":
			n, err := sampleBytes(body)
			needed += n
			return err
		case "----":
			return freeform(body, m.tags)
		}
		return nil
	}
	if err := atoms(movie, walk); err != nil {
		return m, err
	}
	if !audio || chunks == 0 || needed == 0 || needed > stored {
		return m, errDamaged
	}
	m.sound = sound.sum()
	return m, nil
}

// atoms calls visit for each atom of b.
func atoms(b []byte, visit func(string, []byte) error) error {
	for len(b) > 0 {
		head, ok := cut(b, 0, 8)
		if !ok {
			// The user data can end with four zero bytes.
			if len(b) == 4 && binary.BigEndian.Uint32(b) == 0 {
				return nil
			}
			return errDamaged
		}
		start, size := 8, uint64(binary.BigEndian.Uint32(head))
		switch size {
		case 0:
			size = uint64(len(b))
		case 1:
			long, ok := cut(b, 8, 8)
			if !ok {
				return errDamaged
			}
			start, size = 16, binary.BigEndian.Uint64(long)
		}
		if size < uint64(start) || size > uint64(len(b)) {
			return errDamaged
		}
		if err := visit(string(head[4:8]), b[start:size]); err != nil {
			return err
		}
		b = b[size:]
	}
	return nil
}

// chunkOffsets hashes the first bytes of each chunk, so a wrong offset after a change of tags shows.
func chunkOffsets(file, table []byte, width int, sound digest) error {
	count, ok := cut(table, 4, 4)
	if !ok {
		return errDamaged
	}
	n := int(binary.BigEndian.Uint32(count))
	offsets, ok := cut(table, 8, n*width)
	if !ok || n == 0 || 8+n*width != len(table) {
		return errDamaged
	}
	for ; len(offsets) > 0; offsets = offsets[width:] {
		var off uint64
		for _, c := range offsets[:width] {
			off = off<<8 | uint64(c)
		}
		if off >= uint64(len(file)) {
			return errDamaged
		}
		sound.part(file[off:min(off+16, uint64(len(file)))])
	}
	return nil
}

// sampleBytes adds the sizes of the samples of a track, which the media data must hold.
func sampleBytes(table []byte) (uint64, error) {
	head, ok := cut(table, 4, 8)
	if !ok {
		return 0, errDamaged
	}
	size, count := uint64(binary.BigEndian.Uint32(head)), uint64(binary.BigEndian.Uint32(head[4:]))
	if size > 0 {
		if len(table) != 12 {
			return 0, errDamaged
		}
		return size * count, nil
	}
	if uint64(len(table)) != 12+4*count {
		return 0, errDamaged
	}
	for table = table[12:]; len(table) > 0; table = table[4:] {
		size += uint64(binary.BigEndian.Uint32(table))
	}
	return size, nil
}

// freeform reads one custom tag of iTunes: its name and its value.
func freeform(b []byte, tags map[string][]string) error {
	var name, value string
	err := atoms(b, func(kind string, body []byte) error {
		switch {
		case kind == "name" && len(body) >= 4:
			name = string(body[4:])
		case kind == "data" && len(body) >= 8:
			value = string(body[8:])
		}
		return nil
	})
	keep(tags, name, value)
	return err
}
