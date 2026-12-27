package client

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func archiveReader(from string) bool {
	switch base(from) {
	case "docx", "odt", "pptx", "epub", "xlsx":
		return true
	}
	return false
}

// Pass Pandoc exactly the bytes checked, even if the source changes.
func snapshot(dir, path, from string) (string, error) {
	if !archiveReader(from) {
		return path, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(b) > limit {
		return "", fs.ErrInvalid
	}
	if _, err = checkZIP(b, nil); err != nil {
		return "", err
	}
	name := filepath.Join(dir, "source."+base(from))
	return name, os.WriteFile(name, b, 0o600)
}

var le = binary.LittleEndian

// Walk the central directory to recover local offsets, which archive/zip
// does not expose. Check the record count and extent before allocating.
func checkZIP(b []byte, visit func(string, []byte) error) (int, error) {
	end := len(b) - 22
	for ; end >= 0 && end >= len(b)-22-65535; end-- {
		if string(b[end:end+4]) == "PK\x05\x06" && end+22+int(le.Uint16(b[end+20:])) == len(b) {
			break
		}
	}
	if end < 0 || end < len(b)-22-65535 || !bytes.HasPrefix(b, []byte("PK\x03\x04")) {
		return 0, fs.ErrInvalid
	}
	e := b[end:]
	count := int(le.Uint16(e[10:]))
	start := int(le.Uint32(e[16:]))
	if count == 0 || count > 10000 || le.Uint32(e[4:]) != 0 || int(le.Uint16(e[8:])) != count || start < 0 || start > end || int(le.Uint32(e[12:])) != end-start {
		return 0, fs.ErrInvalid
	}
	cd := b[start:end]
	offsets := make([]int, count)
	for i := range offsets {
		if len(cd) < 46 || string(cd[:4]) != "PK\x01\x02" {
			return 0, fs.ErrInvalid
		}
		offsets[i] = int(le.Uint32(cd[42:]))
		size := 46 + int(le.Uint16(cd[28:])) + int(le.Uint16(cd[30:])) + int(le.Uint16(cd[32:]))
		if size > len(cd) {
			return 0, fs.ErrInvalid
		}
		cd = cd[size:]
	}
	if len(cd) != 0 {
		return 0, fs.ErrInvalid
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(z.File) != count {
		return 0, fs.ErrInvalid
	}
	// Central records may be in a different order from local records.
	order := slices.Clone(offsets)
	slices.Sort(order)
	bounds := make(map[int]int, count)
	for i, off := range order {
		if off < 0 || off >= start || i > 0 && off == order[i-1] {
			return 0, fs.ErrInvalid
		}
		bounds[off] = start
		if i > 0 {
			bounds[order[i-1]] = off
		}
	}
	remaining := limit
	for i, f := range z.File {
		data, err := entry(b[:bounds[offsets[i]]], offsets[i], f, remaining)
		if err != nil {
			return 0, err
		}
		remaining -= len(data)
		if visit != nil {
			if !f.Mode().IsRegular() || visit(f.Name, data) != nil {
				return 0, fs.ErrInvalid
			}
		}
	}
	return count, nil
}

func entry(b []byte, off int, f *zip.File, remaining int) ([]byte, error) {
	if off < 0 || off > len(b)-30 || f.UncompressedSize64 > uint64(remaining) {
		return nil, fs.ErrInvalid
	}
	h := b[off:]
	n := 30 + int(le.Uint16(h[26:]))
	pos := n + int(le.Uint16(h[28:]))
	if pos > len(h) || string(h[:4]) != "PK\x03\x04" || string(h[30:n]) != f.Name || le.Uint16(h[6:]) != f.Flags || le.Uint16(h[8:]) != f.Method || f.CompressedSize64 > uint64(len(h)-pos) {
		return nil, fs.ErrInvalid
	}
	end := pos + int(f.CompressedSize64)
	desc := f.Flags&8 != 0
	fields := []uint32{f.CRC32, f.CompressedSize, f.UncompressedSize}
	// Streaming writers can reserve ZIP64 sizes even for small documents.
	wide := le.Uint32(h[18:]) == 0xffffffff && le.Uint32(h[22:]) == 0xffffffff
	if wide {
		if !wideSizes(h[n:pos], f, desc) {
			return nil, fs.ErrInvalid
		}
		fields = fields[:1]
	}
	for i, want := range fields {
		if got := le.Uint32(h[14+4*i:]); got != want && (!desc || got != 0) {
			return nil, fs.ErrInvalid
		}
	}
	if desc {
		d := h[end:]
		if len(d) >= 4 && string(d[:4]) == "PK\x07\x08" && (f.CRC32 != 0x08074b50 || len(d) == 16 || len(d) == 24) {
			d = d[4:]
		}
		if len(d) < 12 || le.Uint32(d) != f.CRC32 {
			return nil, fs.ErrInvalid
		}
		if wide {
			if len(d) < 20 || le.Uint64(d[4:]) != f.CompressedSize64 || le.Uint64(d[12:]) != f.UncompressedSize64 {
				return nil, fs.ErrInvalid
			}
		} else if le.Uint32(d[4:]) != f.CompressedSize || le.Uint32(d[8:]) != f.UncompressedSize {
			return nil, fs.ErrInvalid
		}
	}
	// A byte reader prevents flate from consuming trailing junk as lookahead.
	raw := bytes.NewReader(h[pos:end])
	var data []byte
	switch f.Method {
	case zip.Store:
		data = h[pos:end]
	case zip.Deflate:
		r := flate.NewReader(raw)
		var err error
		data, err = io.ReadAll(io.LimitReader(r, int64(f.UncompressedSize64)+1))
		if r.Close() != nil || err != nil || raw.Len() != 0 {
			return nil, fs.ErrInvalid
		}
	default:
		return nil, fs.ErrInvalid
	}
	if uint64(len(data)) != f.UncompressedSize64 || crc32.ChecksumIEEE(data) != f.CRC32 || strings.HasSuffix(f.Name, "/") && len(data) != 0 {
		return nil, fs.ErrInvalid
	}
	return data, nil
}

func wideSizes(extra []byte, f *zip.File, desc bool) bool {
	for len(extra) >= 4 {
		id, n := le.Uint16(extra), int(le.Uint16(extra[2:]))
		extra = extra[4:]
		if n > len(extra) {
			return false
		}
		if id == 1 && n >= 16 {
			u, c := le.Uint64(extra), le.Uint64(extra[8:])
			return (u == f.UncompressedSize64 || desc && u == 0) && (c == f.CompressedSize64 || desc && c == 0)
		}
		extra = extra[n:]
	}
	return false
}
