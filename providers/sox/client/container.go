package client

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"os"
)

// sox reads a cut or damaged Ogg, MPEG, CAF, or W64 file without a word, so the client checks its frame structure.

type state int

const (
	unknown state = iota
	whole
	damaged
)

func checkContainer(path, format string) (state, error) {
	f, err := os.Open(path)
	if err != nil {
		return unknown, err
	}
	defer func() { _ = f.Close() }()
	r := bufio.NewReaderSize(f, 1<<16)
	switch format {
	case "ogg", "vorbis", "opus":
		return checkOgg(r), nil
	case "mp3", "mp2", "mp1", "m1a":
		return checkMPEG(r), nil
	case "caf":
		info, err := f.Stat()
		if err != nil {
			return unknown, err
		}
		return checkCAF(r, info.Size()), nil
	case "w64":
		const header = 24
		info, err := f.Stat()
		head := make([]byte, header)
		if _, readErr := io.ReadFull(r, head); err != nil || readErr != nil {
			return damaged, err
		}
		if binary.LittleEndian.Uint64(head[16:]) > uint64(info.Size()) {
			return damaged, nil
		}
		return whole, nil
	}
	return unknown, nil
}

// wavpackSamples reads the number of samples from the first block. sox skips a damaged first block and then declares fewer.
func wavpackSamples(path string) (int64, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, false
	}
	defer func() { _ = f.Close() }()
	const header, dsd, open = 32, 1 << 31, 1<<32 - 1
	head := make([]byte, header)
	if _, err := io.ReadFull(f, head); err != nil || string(head[:4]) != "wvpk" {
		return 0, false
	}
	total := int64(binary.LittleEndian.Uint32(head[12:]))
	return total, total != open && head[11] == 0 && binary.LittleEndian.Uint32(head[24:])&dsd == 0
}

// checkCAF walks the chunks. The size of the sound is -1 in a file that a recorder did not close.
func checkCAF(r *bufio.Reader, size int64) state {
	const fileHeader, chunkHeader = 8, 12
	at := int64(fileHeader)
	if _, err := r.Discard(fileHeader); err != nil {
		return damaged
	}
	for at < size {
		head := make([]byte, chunkHeader)
		if _, err := io.ReadFull(r, head); err != nil {
			return damaged
		}
		length := int64(binary.BigEndian.Uint64(head[4:]))
		at += chunkHeader
		if length < 0 {
			return unknown
		}
		if length > size-at {
			return damaged
		}
		if string(head[:4]) == "data" {
			// Nothing after the sound changes it, and some writers leave a few odd bytes there.
			return whole
		}
		at += length
		if _, err := io.CopyN(io.Discard, r, length); err != nil {
			return damaged
		}
	}
	return whole
}

func oggTable() (table [256]uint32) {
	for i := range table {
		c := uint32(i) << 24
		for range 8 {
			if c&(1<<31) != 0 {
				c = c<<1 ^ 0x04c11db7
			} else {
				c <<= 1
			}
		}
		table[i] = c
	}
	return table
}

// checkOgg walks the pages. Each one has a checksum, and each stream has a last page.
func checkOgg(r *bufio.Reader) state {
	const header, sumAt = 27, 22
	table := oggTable()
	open := map[uint32]uint32{}
	for {
		page := make([]byte, header)
		n, err := io.ReadFull(r, page)
		if n == 0 && errors.Is(err, io.EOF) {
			break
		}
		if err != nil || string(page[:4]) != "OggS" {
			return damaged
		}
		sizes := make([]byte, page[header-1])
		if _, err := io.ReadFull(r, sizes); err != nil {
			return damaged
		}
		total := 0
		for _, size := range sizes {
			total += int(size)
		}
		body := make([]byte, total)
		if _, err := io.ReadFull(r, body); err != nil {
			return damaged
		}
		want := binary.LittleEndian.Uint32(page[sumAt:])
		binary.LittleEndian.PutUint32(page[sumAt:], 0)
		sum := uint32(0)
		for _, part := range [][]byte{page, sizes, body} {
			for _, b := range part {
				sum = sum<<8 ^ table[byte(sum>>24)^b]
			}
		}
		stream, number := binary.LittleEndian.Uint32(page[14:]), binary.LittleEndian.Uint32(page[18:])
		if next, seen := open[stream]; sum != want || seen && next != number {
			return damaged
		}
		open[stream] = number + 1
		if page[5]&4 != 0 {
			delete(open, stream)
		}
	}
	if len(open) > 0 {
		return damaged
	}
	return whole
}
