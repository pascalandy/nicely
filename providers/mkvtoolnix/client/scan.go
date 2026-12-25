package client

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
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
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		m.Truncated = cutPages(bufio.NewReaderSize(f, 1<<17))
	case bytes.HasPrefix(head, []byte("fLaC")) && n == 26:
		// The first block gives 20 bits of the sample rate, 8 other bits, then 36 bits of the number of samples.
		rate, samples := binary.BigEndian.Uint32(head[18:])>>12, binary.BigEndian.Uint64(head[18:])&(1<<36-1)
		if rate > 0 {
			m.declared = time.Duration(float64(samples) / float64(rate) * float64(time.Second))
		}
	case bytes.HasPrefix(head, []byte("RIFF")) && n >= 12:
		m.Truncated = cutChunks(f, size)
	case bytes.HasPrefix(head, []byte("FLV")) && n >= 13:
		m.Truncated = cutTags(f, size)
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
	found := false
	for at := int64(0); at < size; {
		head := readAt(f, at, 12)
		if at > 0 && !bytes.HasPrefix(head, []byte("RIFF")) {
			break
		}
		end, open, cut := cutList(f, at, size, &found)
		if cut || open {
			return cut
		}
		at = end
	}
	// A list that ends before the sound or the film has a wrong size.
	return !found
}

// cutList walks the chunks of the list at a place, and gives the place after it. Found tells that it holds a sound or a film.
func cutList(f *os.File, at, limit int64, found *bool) (next int64, open, cut bool) {
	const header, kind = 8, 4
	head := readAt(f, at, header+kind)
	if len(head) < header+kind {
		return 0, false, true
	}
	length := int64(binary.LittleEndian.Uint32(head[4:]))
	// A program that writes to a pipe leaves a size open.
	if length == math.MaxUint32 {
		return 0, true, false
	}
	end := at + header + length
	if end > limit || length < kind {
		return 0, false, true
	}
	*found = *found || string(head[header:]) == "movi"
	for at += header + kind; at < end; {
		chunk := readAt(f, at, header)
		if len(chunk) < header || !named(chunk[:4]) {
			return 0, false, true
		}
		if string(chunk[:4]) == "LIST" {
			if at, open, cut = cutList(f, at, end, found); open || cut {
				return at, open, cut
			}
			continue
		}
		*found = *found || string(chunk[:4]) == "data"
		length := int64(binary.LittleEndian.Uint32(chunk[4:]))
		if length == math.MaxUint32 {
			return 0, true, false
		}
		if at+header+length > end {
			return 0, false, true
		}
		// An odd chunk can lack its last filling byte.
		at += header + length + length&1
	}
	return end + length&1, false, false
}

// cutTags tells whether an FLV file is no unbroken series of tags. The size of each tag stands before and after it.
func cutTags(f *os.File, size int64) bool {
	const header = 11
	at := int64(binary.BigEndian.Uint32(readAt(f, 5, 4))) + 4
	for at < size {
		tag := readAt(f, at, header)
		if len(tag) < header {
			return true
		}
		length := header + int64(binary.BigEndian.Uint32(tag)&0xffffff)
		after := readAt(f, at+length, 4)
		if len(after) < 4 || int64(binary.BigEndian.Uint32(after)) != length {
			return true
		}
		at += length + 4
	}
	return at > size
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

// cutPages tells whether an Ogg file is no unbroken series of pages. Each page holds its number in its stream and a checksum, and the last one says so.
func cutPages(r io.Reader) bool {
	const header, first, last = 27, 2, 4
	next, open := map[uint32]uint32{}, map[uint32]bool{}
	for pages := 0; ; pages++ {
		page := make([]byte, header, header+255+255*255)
		if _, err := io.ReadFull(r, page); err != nil {
			return pages == 0 || len(open) > 0 || !errors.Is(err, io.EOF)
		}
		page = page[:header+int(page[26])]
		if !bytes.HasPrefix(page, []byte("OggS")) {
			return true
		}
		if _, err := io.ReadFull(r, page[header:]); err != nil {
			return true
		}
		at := len(page)
		length := at
		for _, segment := range page[header:at] {
			length += int(segment)
		}
		page = page[:length]
		if _, err := io.ReadFull(r, page[at:]); err != nil {
			return true
		}
		stream, number, sum := binary.LittleEndian.Uint32(page[14:]), binary.LittleEndian.Uint32(page[18:]), binary.LittleEndian.Uint32(page[22:])
		want, known := next[stream]
		clear(page[22:26])
		again := page[5]&first != 0
		if sum != pageSum(page) || known && !again && number != want || again && open[stream] {
			return true
		}
		next[stream], open[stream] = number+1, true
		if page[5]&last != 0 {
			delete(open, stream)
		}
	}
}

// pageSum is the CRC-32 of Ogg, which starts at zero and takes the highest bit first.
func pageSum(page []byte) uint32 {
	var sum uint32
	for _, b := range page {
		sum = sum<<8 ^ pageTable[byte(sum>>24)^b]
	}
	return sum
}

var pageTable = func() (table [256]uint32) {
	for i := range table {
		sum := uint32(i) << 24
		for range 8 {
			sum = sum<<1 ^ sum>>31*0x04c11db7
		}
		table[i] = sum
	}
	return table
}()
