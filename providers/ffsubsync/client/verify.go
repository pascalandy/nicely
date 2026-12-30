package client

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const limit = 32 << 20

func readBounded(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(b) == 0 || len(b) > limit {
		return nil, ErrInput
	}
	return b, nil
}

func validFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	b, err := readBounded(f)
	return err == nil && subtitle(b)
}

var timing = regexp.MustCompile(`^([0-9]{2,}:[0-5][0-9]:[0-5][0-9],[0-9]{3}) --> ([0-9]{2,}:[0-5][0-9]:[0-5][0-9],[0-9]{3})$`)

func subtitle(b []byte) bool {
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return false
	}
	s := strings.ReplaceAll(strings.TrimPrefix(string(b), "\ufeff"), "\r\n", "\n")
	for _, block := range strings.Split(strings.TrimSpace(s), "\n\n") {
		lines := strings.SplitN(block, "\n", 3)
		if len(lines) != 3 || strings.TrimSpace(lines[2]) == "" || strings.Contains(lines[2], "-->") {
			return false
		}
		if _, err := strconv.ParseUint(lines[0], 10, 32); err != nil {
			return false
		}
		m := timing.FindStringSubmatch(lines[1])
		if m == nil || len(m[1]) > len(m[2]) || len(m[1]) == len(m[2]) && m[1] >= m[2] {
			return false
		}
	}
	return true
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
		return err
	}
	switch r.Kind {
	case "serialize":
		return cache(b)
	case "test-case":
		return checkArchive(b)
	default:
		if !subtitle(b) {
			return ErrInput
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
