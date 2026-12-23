package client

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
)

var (
	errIncomplete = errors.New("incomplete AVIF output")
	errNotAVIF    = errors.New("invalid AVIF output")
)

// maxFtyp bounds the file type box, which holds a few four-byte brands.
const maxFtyp = 4096

// VerifyAVIF reads the whole staged file.
// It accepts an AVIF image or an AVIF sequence.
// The file must start with an ftyp box that has the avif or avis brand.
// It must also hold a meta or moov box.
// Its top-level boxes must end exactly at the last byte.
// A file that stops inside a box is incomplete, even when avifenc exited zero.
func VerifyAVIF(r io.Reader) error {
	var seenFtyp, avifBrand, container bool
	for first := true; ; first = false {
		kind, payload, err := readHeader(r)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if first && kind != "ftyp" {
			return errNotAVIF
		}
		switch kind {
		case "ftyp":
			if payload < 8 || payload > maxFtyp {
				return errNotAVIF
			}
			body := make([]byte, payload)
			if _, err := io.ReadFull(r, body); err != nil {
				return errIncomplete
			}
			seenFtyp, avifBrand = true, isAVIFBrand(body)
			continue
		case "meta", "moov":
			container = true
		}
		if _, err := io.CopyN(io.Discard, r, payload); err != nil {
			return errIncomplete
		}
	}
	if !seenFtyp || !avifBrand || !container {
		return errNotAVIF
	}
	return nil
}

// readHeader returns the type and payload length of the next box. A clean end
// of the stream returns io.EOF. A box of size zero runs to the end of the
// file, which avifenc never writes, so it is refused.
func readHeader(r io.Reader) (string, int64, error) {
	var head [8]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		if errors.Is(err, io.EOF) {
			return "", 0, io.EOF
		}
		return "", 0, errIncomplete
	}
	size := uint64(binary.BigEndian.Uint32(head[:4]))
	kind := string(head[4:8])
	header := uint64(8)
	if size == 1 {
		var large [8]byte
		if _, err := io.ReadFull(r, large[:]); err != nil {
			return "", 0, errIncomplete
		}
		size = binary.BigEndian.Uint64(large[:])
		header = 16
	}
	if size < header || size > math.MaxInt64 {
		return "", 0, errNotAVIF
	}
	return kind, int64(size - header), nil
}

// isAVIFBrand reports whether the major or a compatible brand is avif or avis.
func isAVIFBrand(ftyp []byte) bool {
	for i := 0; i+4 <= len(ftyp); i += 4 {
		if i == 4 { // minor_version, which is not a brand
			continue
		}
		switch string(ftyp[i : i+4]) {
		case "avif", "avis":
			return true
		}
	}
	return false
}
