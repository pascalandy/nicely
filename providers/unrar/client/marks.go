package client

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
)

// programLimit is the size of the program that can stand before a self-extracting archive.
const programLimit = 4 << 20

var mark = []byte("Rar!\x1a\x07\x01\x00")

// checkEnds finds a cut between two blocks, where unrar 7.30 still exits 0.
// RAR 4 has an optional end block, and encrypted headers hide the blocks, so only unrar decides there.
func (l Listing) checkEnds() error {
	if l.Format != "RAR 5" || l.NamesEncrypted {
		return nil
	}
	for i, path := range l.Volumes {
		f, err := os.Open(path)
		if err != nil {
			return outputError(path, err)
		}
		found, more, err := endBlock(f)
		_ = f.Close()
		switch {
		case err != nil:
			return broken(err.Error())
		case !found:
			return fail(CodeInvalidArchive, path)
		case more && i == len(l.Volumes)-1:
			return fail(CodeVolumeMissing, path)
		}
	}
	return nil
}

// endBlock walks the blocks of a RAR 5 file. More is set when the set goes on in another volume.
func endBlock(f *os.File) (found, more bool, err error) {
	info, err := f.Stat()
	if err != nil {
		return false, false, err
	}
	head, err := io.ReadAll(io.NewSectionReader(f, 0, programLimit+int64(len(mark))))
	if err != nil {
		return false, false, err
	}
	start := bytes.Index(head, mark)
	if start < 0 {
		return false, false, nil
	}
	for pos := int64(start + len(mark)); pos < info.Size(); {
		// A checksum of 4 bytes, a size, a type, flags, and two lengths fit in 64 bytes.
		b := make([]byte, 64)
		if n, err := f.ReadAt(b, pos); err != nil && err != io.EOF || n < 7 {
			return false, false, nil
		}
		at := 4
		next := func() uint64 {
			v, n := binary.Uvarint(b[at:])
			at += max(n, 0)
			return v
		}
		size := next()
		after := pos + int64(at)
		if size == 0 || size > 2<<20 {
			return false, false, nil
		}
		kind, flags := next(), next()
		if flags&1 != 0 {
			next()
		}
		var data uint64
		if flags&2 != 0 {
			data = next()
		}
		after += int64(size)
		if after > info.Size() || data > uint64(info.Size()) {
			return false, false, nil
		}
		if kind == 5 {
			return true, next()&1 != 0, nil
		}
		pos = after + int64(data)
	}
	return false, false, nil
}
