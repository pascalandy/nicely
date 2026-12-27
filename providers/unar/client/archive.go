package client

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
)

// unar can recover partial files from an archive without its end records.
// Check the container first, before streaming bytes or publishing files.
func intact(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var header [512]byte
	n, err := f.ReadAt(header[:], 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	if bytes.HasPrefix(header[:n], []byte("PK\x03\x04")) || bytes.HasPrefix(header[:n], []byte("PK\x05\x06")) {
		info, err := f.Stat()
		if err != nil {
			return false
		}
		z, err := zip.NewReader(f, info.Size())
		return err == nil && len(z.File) > 0
	}
	if string(header[257:262]) == "ustar" || strings.HasSuffix(strings.ToLower(path), ".tar") {
		return intactTar(f)
	}
	return true
}

func intactTar(f *os.File) bool {
	r := tar.NewReader(f)
	for {
		pos, err := f.Seek(0, io.SeekCurrent)
		if err != nil {
			return false
		}
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			// A complete TAR ends with two zero blocks after the final padded entry.
			var end [1024]byte
			_, err = f.ReadAt(end[:], (pos+511)/512*512)
			return err == nil && end == [1024]byte{}
		}
		if err != nil {
			return false
		}
		// This unar release substitutes question marks for PAX extended paths.
		if h.PAXRecords["path"] != "" {
			return false
		}
		if _, err = io.Copy(io.Discard, r); err != nil {
			return false
		}
	}
}
