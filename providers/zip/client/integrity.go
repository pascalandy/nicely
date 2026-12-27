package client

import (
	"archive/zip"
	"encoding/binary"
	"hash/crc32"
	"io"
	"os"
)

// archive/zip reads metadata from the central directory. Info-ZIP also uses
// local headers, so reject disagreements before either tool sees the archive.
func validate(path string, z *zip.ReadCloser) error {
	r, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	info, err := r.Stat()
	if err != nil {
		return err
	}
	var start [4]byte
	var end [22]byte
	if _, err = r.ReadAt(start[:], 0); err != nil || string(start[:]) != "PK\x03\x04" {
		return ErrInvalidInput
	}
	if _, err = r.ReadAt(end[:], info.Size()-22-int64(len(z.Comment))); err != nil || string(end[:4]) != "PK\x05\x06" || int(binary.LittleEndian.Uint16(end[20:])) != len(z.Comment) {
		return ErrInvalidInput
	}
	off := int64(0)
	for _, f := range z.File {
		next, err := localRecord(r, off, f)
		if err != nil {
			return err
		}
		off = next
		in, err := f.Open()
		if err != nil {
			return err
		}
		h := crc32.NewIEEE()
		n, readErr := io.Copy(h, in)
		closeErr := in.Close()
		if readErr != nil || closeErr != nil || h.Sum32() != f.CRC32 || uint64(n) != f.UncompressedSize64 {
			return ErrInvalidInput
		}
	}
	if _, err = r.ReadAt(start[:], off); err != nil || string(start[:]) != "PK\x01\x02" {
		return ErrInvalidInput
	}
	return nil
}

func localRecord(r io.ReaderAt, off int64, f *zip.File) (int64, error) {
	var b [30]byte
	le := binary.LittleEndian
	if _, err := r.ReadAt(b[:], off); err != nil || string(b[:4]) != "PK\x03\x04" || le.Uint16(b[6:]) != f.Flags || le.Uint16(b[8:]) != f.Method {
		return 0, ErrInvalidInput
	}
	n := int(le.Uint16(b[26:]))
	name := make([]byte, n)
	if _, err := r.ReadAt(name, off+30); err != nil || string(name) != f.Name {
		return 0, ErrInvalidInput
	}
	data, err := f.DataOffset()
	if err != nil || data != off+30+int64(n)+int64(le.Uint16(b[28:])) {
		return 0, ErrInvalidInput
	}
	desc := f.Flags&8 != 0
	for i, want := range []uint32{f.CRC32, f.CompressedSize, f.UncompressedSize} {
		got := le.Uint32(b[14+4*i:])
		if got != want && (!desc || got != 0) {
			return 0, ErrInvalidInput
		}
	}
	next := data + int64(f.CompressedSize64)
	if !desc {
		return next, nil
	}
	if _, err := r.ReadAt(b[:4], next); err != nil {
		return 0, err
	}
	if string(b[:4]) == "PK\x07\x08" {
		next += 4
	}
	size := 12
	if f.CompressedSize == 0xffffffff || f.UncompressedSize == 0xffffffff {
		size = 20
	}
	if _, err := r.ReadAt(b[:size], next); err != nil || le.Uint32(b[:]) != f.CRC32 {
		return 0, ErrInvalidInput
	}
	if size == 12 && (le.Uint32(b[4:]) != f.CompressedSize || le.Uint32(b[8:]) != f.UncompressedSize) {
		return 0, ErrInvalidInput
	}
	if size == 20 && (le.Uint64(b[4:]) != f.CompressedSize64 || le.Uint64(b[12:]) != f.UncompressedSize64) {
		return 0, ErrInvalidInput
	}
	return next + int64(size), nil
}
