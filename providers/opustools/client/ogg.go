package client

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
)

// page is one Ogg page, whose checksum fits.
type page struct {
	flags          byte
	granule        int64
	serial, number uint32
	sizes, body    []byte
}

const (
	pageContinued = 1
	pageFirst     = 2
	pageLast      = 4
)

var errNoPage = errors.New("no Ogg page")

// readPage gives io.EOF at the end of the file, errNoPage for other bytes, and errCut or errDamaged for a bad page.
func readPage(r *bufio.Reader) (page, error) {
	var p page
	head := make([]byte, 27, 27+255+255*255)
	n, err := io.ReadFull(r, head)
	switch {
	case errors.Is(err, io.EOF):
		return p, io.EOF
	case string(head[:min(n, 4)]) != "OggS"[:min(n, 4)]:
		return p, errNoPage
	case errors.Is(err, io.ErrUnexpectedEOF):
		return p, errCut
	case err != nil:
		return p, err
	case head[4] != 0:
		return p, errDamaged
	}
	p.flags, p.granule = head[5], int64(binary.LittleEndian.Uint64(head[6:]))
	p.serial, p.number = binary.LittleEndian.Uint32(head[14:]), binary.LittleEndian.Uint32(head[18:])
	whole := head[:27+int(head[26])]
	if err := readRest(r, whole[27:]); err != nil {
		return p, err
	}
	p.sizes = whole[27:]
	size := 0
	for _, n := range p.sizes {
		size += int(n)
	}
	whole = whole[:len(whole)+size]
	p.body = whole[27+len(p.sizes):]
	if err := readRest(r, p.body); err != nil {
		return p, err
	}
	if pageCRC(whole) != binary.LittleEndian.Uint32(whole[22:]) {
		return p, errDamaged
	}
	return p, nil
}

func readRest(r io.Reader, b []byte) error {
	_, err := io.ReadFull(r, b)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return errCut
	}
	return err
}

var oggCRC = func() (table [256]uint32) {
	for i := range table {
		crc := uint32(i) << 24
		for range 8 {
			if crc&(1<<31) != 0 {
				crc = crc<<1 ^ 0x04c11db7
			} else {
				crc <<= 1
			}
		}
		table[i] = crc
	}
	return table
}()

// pageCRC reads the four bytes of the checksum itself as zero.
func pageCRC(page []byte) uint32 {
	crc := uint32(0)
	for i, c := range page {
		if i >= 22 && i < 26 {
			c = 0
		}
		crc = crc<<8 ^ oggCRC[byte(crc>>24)^c]
	}
	return crc
}
