package client

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"time"
)

// scan compares the size of the file, and of each part in it, with the sizes that the file declares.
// mkvmerge drops what does not fit, often without a word. The other formats declare no size.
func (m *Media) scan(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	size := info.Size()
	head := make([]byte, 26)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	switch {
	case m.Container.Type == "Matroska":
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		found, err := scanMatroska(f, size)
		m.Truncated, m.empty, m.frames = err != nil, found.clusters == 0, found.frames
	case m.Container.Type == "Ogg/OGM":
		m.Truncated = cutPage(f, size)
	case bytes.HasPrefix(head, []byte("fLaC")) && n == 26:
		// The first block gives 20 bits of the sample rate, 8 other bits, then 36 bits of the number of samples.
		rate, samples := binary.BigEndian.Uint32(head[18:])>>12, binary.BigEndian.Uint64(head[18:])&(1<<36-1)
		if rate > 0 {
			m.declared = time.Duration(float64(samples) / float64(rate) * float64(time.Second))
		}
	case bytes.HasPrefix(head, []byte("RIFF")) && n >= 12:
		m.Truncated = cutChunks(f, size)
	case n >= 8 && string(head[4:8]) == "ftyp":
		m.Truncated = cutBoxes(f, 0, size)
	}
	return nil
}

func readAt(f *os.File, at int64, n int) []byte {
	data := make([]byte, n)
	got, _ := f.ReadAt(data, at)
	return data[:got]
}

// named tells whether the name of a chunk or a box can be one.
func named(name []byte) bool {
	return !bytes.ContainsFunc(name, func(r rune) bool { return r < ' ' })
}

// cutChunks tells whether a chunk of a RIFF file passes the end of the list that holds it. A large AVI file has several lists.
func cutChunks(f *os.File, size int64) bool {
	// A program that writes to a pipe leaves a size open.
	const open, header = 0xffffffff, 8
	for at := int64(0); at < size; {
		head := readAt(f, at, 12)
		if at > 0 && !bytes.HasPrefix(head, []byte("RIFF")) {
			return false
		}
		if len(head) < 12 {
			return true
		}
		length := int64(binary.LittleEndian.Uint32(head[4:]))
		if length == open {
			return false
		}
		end := at + header + length
		if end > size {
			return true
		}
		// An odd chunk can lack its last filling byte.
		for at += 12; at < end; {
			chunk := readAt(f, at, header)
			if len(chunk) < header || !named(chunk[:4]) {
				return true
			}
			length := int64(binary.LittleEndian.Uint32(chunk[4:]))
			if length == open {
				return false
			}
			if at+header+length > end {
				return true
			}
			at += header + length + length&1
		}
		at = end + length&1
	}
	return false
}

// boxLists holds the boxes that contain only boxes.
var boxLists = map[string]bool{"moov": true, "trak": true, "mdia": true, "minf": true, "stbl": true}

// cutBoxes tells whether the boxes from at to end of an MP4 file do not fill that place.
func cutBoxes(f *os.File, at, end int64) bool {
	for at < end {
		head := readAt(f, at, int(min(16, end-at)))
		if len(head) < 8 || !named(head[4:8]) {
			return true
		}
		header, length := int64(8), int64(binary.BigEndian.Uint32(head))
		kind := string(head[4:8])
		switch {
		case length == 0 && kind == "mdat":
			return false
		case length == 1 && len(head) == 16:
			header, length = 16, int64(binary.BigEndian.Uint64(head[8:]))
		}
		if length < header || length > end-at || boxLists[kind] && cutBoxes(f, at+header, at+length) {
			return true
		}
		at += length
	}
	return false
}

// cutPage tells whether the last page of an Ogg file passes its end.
func cutPage(f *os.File, size int64) bool {
	const header, longest = 27, 27 + 255 + 255*255
	tail := readAt(f, max(0, size-longest), longest)
	page := tail[max(0, bytes.LastIndex(tail, []byte("OggS"))):]
	if len(page) < header || len(page) < header+int(page[26]) {
		return true
	}
	length := header + int(page[26])
	for _, segment := range page[header:length] {
		length += int(segment)
	}
	return length > len(page)
}
