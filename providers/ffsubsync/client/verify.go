package client

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"regexp"
	"strconv"
)

const limit = 32 << 20

func readBounded(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(b) == 0 || len(b) > limit {
		return nil, ErrInput
	}
	return b, nil
}

func mediaHeader(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var h [16]byte
	if _, err = io.ReadFull(f, h[:]); err != nil {
		return false
	}
	return string(h[:4]) == "\x1aE\xdf\xa3" || string(h[4:8]) == "ftyp" || string(h[:4]) == "RIFF" || string(h[:4]) == "fLaC" || string(h[:3]) == "ID3" || h[0] == 255 && h[1]&224 == 224
}

func validCache(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	return Request{Kind: "serialize"}.verify(f) == nil
}

func (r Request) verify(in io.Reader) error {
	b, err := readBounded(in)
	if err != nil {
		return ErrResult
	}
	switch r.Kind {
	case "serialize":
		return cache(b)
	case "test-case":
		return r.checkArchive(b)
	default:
		if !r.matches(b) {
			return ErrResult
		}
	}
	return nil
}

var shape = regexp.MustCompile(`'shape': \(([0-9]+),\)`)

func cache(b []byte) error {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(z.File) != 1 || z.File[0].Name != "speech.npy" || len(b) < 22 || string(b[len(b)-22:len(b)-18]) != "PK\x05\x06" {
		return ErrInput
	}
	f, err := z.File[0].Open()
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	raw, err := readBounded(f)
	if err != nil || len(raw) < 10 || string(raw[:8]) != "\x93NUMPY\x01\x00" {
		return ErrInput
	}
	offset := 10 + int(binary.LittleEndian.Uint16(raw[8:10]))
	if offset >= len(raw) || !bytes.Contains(raw[10:offset], []byte("'descr': '<f8'")) {
		return ErrInput
	}
	match := shape.FindSubmatch(raw[10:offset])
	if match == nil {
		return ErrInput
	}
	n, err := strconv.ParseUint(string(match[1]), 10, 32)
	if err != nil || n*8 != uint64(len(raw)-offset) {
		return ErrInput
	}
	return nil
}
