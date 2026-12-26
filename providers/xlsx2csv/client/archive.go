package client

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"hash/crc32"
	"io"
	"os"
)

// The ZIP decoder trusts the directory and can ignore extra bytes after a
// deflate stream. Compare the local header and consume the exact stored span.
func member(raw []byte, m *zip.File, left int64) ([]byte, error) {
	if m.Flags&1 != 0 {
		return nil, password
	}
	if m.UncompressedSize64 > uint64(left) {
		return nil, tooLarge
	}
	off, err := m.DataOffset()
	if err != nil || off < 30 || off > int64(len(raw)) || m.CompressedSize64 > uint64(int64(len(raw))-off) {
		return nil, invalid
	}
	start := bytes.LastIndex(raw[:off], []byte("PK\x03\x04"))
	if start < 0 || off-int64(start) < 30 {
		return nil, invalid
	}
	h := raw[start:off]
	u16 := binary.LittleEndian.Uint16
	u32 := binary.LittleEndian.Uint32
	n := int(u16(h[26:]))
	if len(h) != 30+n+int(u16(h[28:])) || string(h[30:30+n]) != m.Name || u16(h[6:]) != m.Flags || u16(h[8:]) != m.Method {
		return nil, invalid
	}
	if m.Flags&8 == 0 {
		size, expanded := u32(h[18:]), u32(h[22:])
		if u32(h[14:]) != m.CRC32 || size != 0xffffffff && uint64(size) != m.CompressedSize64 || expanded != 0xffffffff && uint64(expanded) != m.UncompressedSize64 {
			return nil, invalid
		}
	}
	span := bytes.NewReader(raw[off : off+int64(m.CompressedSize64)])
	var r io.Reader = span
	switch m.Method {
	case zip.Deflate:
		decoder := flate.NewReader(span)
		defer func() { _ = decoder.Close() }()
		r = decoder
	case zip.Store:
	default:
		return nil, invalid
	}
	b, err := io.ReadAll(io.LimitReader(r, int64(m.UncompressedSize64)+1))
	if err != nil || span.Len() != 0 || uint64(len(b)) != m.UncompressedSize64 || crc32.ChecksumIEEE(b) != m.CRC32 {
		return nil, invalid
	}
	return b, nil
}

// Give Python only checked parts, with fresh headers and directory entries.
func writeSnapshot(dest string, files []*zip.File, parts map[string][]byte) error {
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	z := zip.NewWriter(f)
	for _, m := range files {
		w, err := z.CreateHeader(&zip.FileHeader{Name: m.Name, Method: zip.Store})
		if err != nil {
			return err
		}
		if _, err = w.Write(parts[m.Name]); err != nil {
			return err
		}
	}
	return z.Close()
}
