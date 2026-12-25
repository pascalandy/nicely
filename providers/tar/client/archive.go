package client

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
)

const blockSize = 512

// checksum fields of a tar header.
const checksumStart, checksumEnd = 148, 156

// validHeader reports a header with a correct checksum, or the zero block of an archive without members.
func validHeader(block []byte) bool {
	if len(bytes.Trim(block, "\x00")) == 0 {
		return true
	}
	want, err := strconv.ParseInt(strings.Trim(string(block[checksumStart:checksumEnd]), " \x00"), 8, 64)
	if err != nil {
		return false
	}
	var unsigned, signed int64
	for i, b := range block {
		if i >= checksumStart && i < checksumEnd {
			b = ' '
		}
		unsigned += int64(b)
		signed += int64(int8(b))
	}
	return want == unsigned || want == signed
}

var compressedStarts = []string{
	"\x1f\x8b", "\x1f\x9d", "BZh", "\xfd7zXZ\x00", "\x28\xb5\x2f\xfd", "LZIP", "\x89LZO", "\x5d\x00\x00",
}

func isCompressed(start []byte) bool {
	return slices.ContainsFunc(compressedStarts, func(magic string) bool { return bytes.HasPrefix(start, []byte(magic)) })
}

// member is one entry of an archive, as an independent decoder reads it.
type member struct {
	name, link string
	kind       byte
	size, mode int64
	modified   int64
	sum        [sha256.Size]byte
}

func (m member) isFile() bool {
	return m.kind == tar.TypeReg || m.kind == tar.TypeCont || m.kind == tar.TypeGNUSparse
}

// key is the name without the slash that ends the name of a folder.
func (m member) key() string { return strings.TrimRight(m.name, "/") }

// contextReader stops a long read at a signal. It also hides Seek, so each byte is read.
type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if err := stopped(c.ctx); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// decode reads each member with its content.
func decode(r io.Reader) ([]member, error) {
	members := []member{}
	reader := tar.NewReader(r)
	for {
		h, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return members, nil
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		sum, err := hash(reader)
		if err != nil {
			return nil, err
		}
		m := member{name: h.Name, link: h.Linkname, kind: h.Typeflag, size: h.Size, mode: h.Mode, modified: h.ModTime.UnixNano(), sum: sum}
		members = append(members, m)
	}
}

// decodeAll also requires that only zero blocks follow the last member.
func decodeAll(r io.Reader) ([]member, error) {
	members, err := decode(r)
	if err != nil {
		return nil, err
	}
	buffer := make([]byte, 32*1024)
	for {
		n, err := r.Read(buffer)
		if len(bytes.Trim(buffer[:n], "\x00")) != 0 {
			return nil, broken("data follows the end of the archive")
		}
		if errors.Is(err, io.EOF) {
			return members, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// readArchive checks and decodes an archive of the caller.
func readArchive(ctx context.Context, path string) ([]member, error) {
	if err := checkArchive(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fileError(err, path, "")
	}
	defer func() { _ = f.Close() }()
	members, err := decode(contextReader{ctx, f})
	if err != nil {
		return nil, fileError(err, path, InvalidArchive)
	}
	return members, nil
}

func hash(r io.Reader) (sum [sha256.Size]byte, err error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return sum, err
	}
	h.Sum(sum[:0])
	return sum, nil
}

func hashFile(ctx context.Context, path string) (sum [sha256.Size]byte, err error) {
	f, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer func() { _ = f.Close() }()
	return hash(contextReader{ctx, f})
}
