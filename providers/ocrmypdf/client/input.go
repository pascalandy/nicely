package client

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"os"
)

// Reject incomplete containers before OCRmyPDF can silently repair them.
// Leave other image formats and document semantics to the upstream decoder.
func checkInput(path string) error {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return ErrInvalid
	}
	if bytes.HasPrefix(data, []byte("%PDF-")) && !validPDF(data) {
		return ErrInvalid
	}
	if rest, ok := bytes.CutPrefix(data, []byte("\x89PNG\r\n\x1a\n")); ok && !completePNG(rest) {
		return ErrInvalid
	}
	return nil
}

func completePNG(rest []byte) bool {
	for len(rest) >= 12 {
		n := int64(binary.BigEndian.Uint32(rest))
		if n > int64(len(rest)-12) {
			return false
		}
		chunk := rest[4 : 8+n]
		if crc32.ChecksumIEEE(chunk) != binary.BigEndian.Uint32(rest[8+n:]) {
			return false
		}
		rest = rest[12+n:]
		if string(chunk[:4]) == "IEND" {
			return n == 0 && len(rest) == 0
		}
	}
	return false
}

// See sources/bad.txt and the 17.16.0 refusal experiments in intake.toml.
func rejectedInput(exit int, stderr []byte) bool {
	if exit == 6 { // PriorOcrFoundError
		return true
	}
	for _, diagnostic := range []string{
		"UnsupportedImageFormatError", "InputFileError", "DpiError", "EncryptedPdfError",
		"DigitalSignatureError", "OSError: image file is truncated", "BadArgsError: --pages refers to page(s)",
	} {
		if bytes.Contains(stderr, []byte(diagnostic)) {
			return true
		}
	}
	return false
}
