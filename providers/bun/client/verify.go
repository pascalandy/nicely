package client

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"debug/elf"
	"debug/macho"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"
)

const footer = "// end of Bun bundle"

// The header counts transitive packages too. The default tree shows direct ones.
func validCount(s string, visible int) bool {
	raw, ok := strings.CutSuffix(s, " installed)")
	n, err := strconv.Atoi(raw)
	return ok && err == nil && n >= visible && (n == 0 || visible > 0)
}

func verify(op string, r io.Reader) error {
	if op == "pack" {
		return archive(r)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if op == "build" {
		if !utf8.Valid(data) || !bytes.HasSuffix(bytes.TrimSpace(data), []byte(footer)) {
			return fs.ErrInvalid
		}
		return nil
	}
	if runtime.GOOS == "darwin" {
		f, err := macho.NewFile(bytes.NewReader(data))
		if err != nil || f.Type != macho.TypeExec || f.Section("__bun") == nil {
			return fs.ErrInvalid
		}
		section := f.Section("__bun")
		return sectionBounds(uint64(len(data)), uint64(section.Offset), section.Size)
	}
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil || f.Section(".bun") == nil || f.Entry == 0 {
		return fs.ErrInvalid
	}
	section := f.Section(".bun")
	return sectionBounds(uint64(len(data)), section.Offset, section.Size)
}

func sectionBounds(length, offset, size uint64) error {
	if size == 0 || offset > length || size > length-offset {
		return fs.ErrInvalid
	}
	return nil
}

func archive(src io.Reader) error {
	gz, err := gzip.NewReader(src)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	found := false
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || !strings.HasPrefix(h.Name, "package/") || !fs.ValidPath(strings.TrimSuffix(h.Name, "/")) {
			return fs.ErrInvalid
		}
		if h.Name == "package/package.json" {
			var manifest map[string]any
			b, err := io.ReadAll(tr)
			if found || err != nil || json.Unmarshal(b, &manifest) != nil || manifest == nil {
				return fs.ErrInvalid
			}
			found = true
		}
	}
	// Read through gzip's checksum and allow only tar block padding.
	buf := make([]byte, 4096)
	for {
		n, err := gz.Read(buf)
		if len(bytes.Trim(buf[:n], "\x00")) != 0 {
			return fs.ErrInvalid
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
	}
	if !found {
		return fs.ErrInvalid
	}
	return nil
}
