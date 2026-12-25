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

// endSize is the size of the two zero blocks that end an archive.
const endSize = 2 * blockSize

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

// endReader tells whether the end of the file came before the end of the archive.
type endReader struct {
	r     io.Reader
	ended bool
}

func (e *endReader) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	e.ended = e.ended || errors.Is(err, io.EOF)
	return n, err
}

// onlyZeros reads the rest of a file. clean is false when a byte is not zero.
func onlyZeros(r io.Reader) (count int64, clean bool, err error) {
	buffer := make([]byte, 32*1024)
	for {
		n, err := r.Read(buffer)
		if len(bytes.Trim(buffer[:n], "\x00")) != 0 {
			return count, false, nil
		}
		count += int64(n)
		if errors.Is(err, io.EOF) {
			return count, true, nil
		}
		if err != nil {
			return count, false, err
		}
	}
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

// decodeAll also requires both zero blocks of the end, and that only zeros follow them.
func decodeAll(r io.Reader, subject string) ([]member, error) {
	source := &endReader{r: r}
	members, err := decode(source)
	if err != nil {
		return nil, err
	}
	if source.ended {
		return nil, refuse(InvalidArchive, subject)
	}
	_, clean, err := onlyZeros(r)
	if err == nil && !clean {
		err = refuse(TrailingData, subject)
	}
	return members, err
}

// readArchive checks and decodes an archive. subject is the path that the caller knows.
func readArchive(ctx context.Context, path, subject string) ([]member, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fileError(err, subject, "")
	}
	defer func() { _ = f.Close() }()
	members, err := decodeAll(contextReader{ctx, f}, subject)
	if err != nil {
		return nil, fileError(err, subject, InvalidArchive)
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
