package client

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"strings"
)

// unar can recover partial files from an archive without its end records.
// Check the container first, before streaming bytes or publishing files.
func intact(ctx context.Context, path string, recurse bool) bool {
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
	if recurse && bytes.HasPrefix(header[:n], []byte{0x1f, 0x8b}) {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return false
		}
		defer func() { _ = gz.Close() }()
		stream := bufio.NewReader(gz)
		inner, _ := stream.Peek(512)
		lower := strings.ToLower(path)
		if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") || len(inner) >= 262 && string(inner[257:262]) == "ustar" {
			if !intactTar(ctx, stream) {
				return false
			}
			// Read through the gzip trailer to verify its checksum.
			_, err = io.Copy(io.Discard, &archiveStream{ctx: ctx, src: stream})
			return err == nil
		}
	}
	if string(header[257:262]) == "ustar" || strings.HasSuffix(strings.ToLower(path), ".tar") {
		return intactTar(ctx, f)
	}
	return true
}

type archiveStream struct {
	ctx    context.Context
	src    io.Reader
	offset int64
}

func (s *archiveStream) Read(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := s.src.Read(p)
	s.offset += int64(n)
	return n, err
}

func intactTar(ctx context.Context, src io.Reader) bool {
	stream := &archiveStream{ctx: ctx, src: src}
	r := tar.NewReader(stream)
	for {
		pos := stream.offset
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			// tar.Reader also reports EOF for a missing trailer or a single zero block.
			return stream.offset == (pos+511)/512*512+1024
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
