package client

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"hash"
	"io"
	"os"
)

const kdbxSignature = "\x03\xd9\xa2\x9a\x67\xfb\x4b\xb5"

var (
	cipherAES      = [16]byte{0x31, 0xc1, 0xf2, 0xe6, 0xbf, 0x71, 0x43, 0x50, 0xbe, 0x58, 0x05, 0x21, 0x6a, 0xfc, 0x5a, 0xff}
	cipherTwofish  = [16]byte{0xad, 0x68, 0xf2, 0x9f, 0x57, 0x6f, 0x4b, 0xb9, 0xa3, 0x6a, 0xd4, 0x7a, 0xf9, 0x65, 0x34, 0x6c}
	cipherChaCha20 = [16]byte{0xd6, 0x03, 0x8a, 0x2b, 0x8b, 0x6f, 0x4c, 0xb5, 0xa5, 0x24, 0x33, 0x9a, 0x31, 0xdb, 0xb5, 0x9a}
)

// Validate KDBX 3 and KDBX 4 framing during preparation so dry-run and execution agree.
func invalidDatabase(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return true
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || info.Size() < 12 {
		return true
	}
	hasher := sha256.New()
	r := io.TeeReader(f, hasher)
	var head [12]byte
	if _, err = io.ReadFull(r, head[:]); err != nil || string(head[:8]) != kdbxSignature {
		return true
	}
	_ = binary.LittleEndian.Uint16(head[8:10])
	switch binary.LittleEndian.Uint16(head[10:12]) {
	case 3:
		return !validKDBX3(f, info.Size())
	case 4:
		return !validKDBX4(f, r, hasher, info.Size())
	default:
		return true
	}
}

func parseCipher(id [16]byte) (block16, chacha, ok bool) {
	switch id {
	case cipherAES, cipherTwofish:
		return true, false, true
	case cipherChaCha20:
		return false, true, true
	default:
		return false, false, false
	}
}

func validIV(ivSize uint32, chacha bool) bool {
	if ivSize == 0 {
		return true
	}
	if chacha {
		return ivSize == 12
	}
	return ivSize == 16
}

func validKDBX3(r io.Reader, fileSize int64) bool {
	offset := int64(12)
	var seenCipher, seenMasterSeed, block16, chacha bool
	var ivSize uint32
	var fh [3]byte
	var cid [16]byte
	var comp [4]byte
	for {
		if _, err := io.ReadFull(r, fh[:]); err != nil {
			return false
		}
		id := fh[0]
		size := int64(binary.LittleEndian.Uint16(fh[1:3]))
		offset += 3
		if size > fileSize-offset {
			return false
		}
		switch id {
		case 0:
			if _, err := io.CopyN(io.Discard, r, size); err != nil {
				return false
			}
			offset += size
			rem := fileSize - offset
			if !seenCipher || !seenMasterSeed || !validIV(ivSize, chacha) || rem <= 0 {
				return false
			}
			return !block16 || rem%16 == 0
		case 2:
			if size != 16 {
				return false
			}
			if _, err := io.ReadFull(r, cid[:]); err != nil {
				return false
			}
			var ok bool
			block16, chacha, ok = parseCipher(cid)
			if !ok {
				return false
			}
			seenCipher = true
		case 3:
			if size != 4 {
				return false
			}
			if _, err := io.ReadFull(r, comp[:]); err != nil || binary.LittleEndian.Uint32(comp[:]) > 1 {
				return false
			}
		case 4:
			if size != 32 {
				return false
			}
			if _, err := io.CopyN(io.Discard, r, size); err != nil {
				return false
			}
			seenMasterSeed = true
		case 5, 8, 9:
			if size != 32 {
				return false
			}
			if _, err := io.CopyN(io.Discard, r, size); err != nil {
				return false
			}
		case 6:
			if size != 8 {
				return false
			}
			if _, err := io.CopyN(io.Discard, r, size); err != nil {
				return false
			}
		case 7:
			if size != 16 && size != 12 {
				return false
			}
			if _, err := io.CopyN(io.Discard, r, size); err != nil {
				return false
			}
			ivSize = uint32(size)
		case 10:
			if size != 4 {
				return false
			}
			if _, err := io.CopyN(io.Discard, r, size); err != nil {
				return false
			}
		default:
			if _, err := io.CopyN(io.Discard, r, size); err != nil {
				return false
			}
		}
		offset += size
	}
}

func validKDBX4(f, r io.Reader, hasher hash.Hash, fileSize int64) bool {
	offset := int64(12)
	var seenCipher, seenMasterSeed, seenKDF, chacha bool
	var ivSize uint32
	var fh [5]byte
	var cid [16]byte
	var comp [4]byte
	for {
		if _, err := io.ReadFull(r, fh[:]); err != nil {
			return false
		}
		id := fh[0]
		size := int64(binary.LittleEndian.Uint32(fh[1:5]))
		offset += 5
		if size > fileSize-offset {
			return false
		}
		switch id {
		case 0:
			if _, err := io.CopyN(io.Discard, r, size); err != nil {
				return false
			}
			offset += size
			if !seenCipher || !seenMasterSeed || !seenKDF || !validIV(ivSize, chacha) || fileSize-offset <= 64 {
				return false
			}
			var stored [32]byte
			if _, err := io.ReadFull(f, stored[:]); err != nil {
				return false
			}
			return bytes.Equal(hasher.Sum(nil), stored[:])
		case 2:
			if size != 16 {
				return false
			}
			if _, err := io.ReadFull(r, cid[:]); err != nil {
				return false
			}
			var ok bool
			_, chacha, ok = parseCipher(cid)
			if !ok {
				return false
			}
			seenCipher = true
		case 3:
			if size != 4 {
				return false
			}
			if _, err := io.ReadFull(r, comp[:]); err != nil || binary.LittleEndian.Uint32(comp[:]) > 1 {
				return false
			}
		case 4:
			if size != 32 {
				return false
			}
			if _, err := io.CopyN(io.Discard, r, size); err != nil {
				return false
			}
			seenMasterSeed = true
		case 7:
			if size != 16 && size != 12 {
				return false
			}
			if _, err := io.CopyN(io.Discard, r, size); err != nil {
				return false
			}
			ivSize = uint32(size)
		case 11:
			if size == 0 {
				return false
			}
			if _, err := io.CopyN(io.Discard, r, size); err != nil {
				return false
			}
			seenKDF = true
		default:
			if _, err := io.CopyN(io.Discard, r, size); err != nil {
				return false
			}
		}
		offset += size
	}
}
