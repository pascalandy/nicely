package client

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func archives(dir, cmd string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	sdist, wheel := false, false
	for _, entry := range entries {
		n := entry.Name()
		if !entry.Type().IsRegular() {
			return false
		}
		path := filepath.Join(dir, n)
		switch {
		case strings.HasSuffix(n, ".whl"):
			if wheel || !wheelArchive(path) {
				return false
			}
			wheel = true
		case strings.HasSuffix(n, ".tar.gz"):
			if sdist || !sourceArchive(path) {
				return false
			}
			sdist = true
		case n == ".gitignore":
		default:
			return false
		}
	}
	return wheel == (cmd != "uv build sdist") && sdist == (cmd != "uv build wheel")
}

func wheelArchive(path string) bool {
	z, err := zip.OpenReader(path)
	if err != nil {
		return false
	}
	defer func() { _ = z.Close() }()
	metadata, record, tag := false, false, false
	left := int64(128 << 20)
	for _, f := range z.File {
		if !fs.ValidPath(strings.TrimSuffix(f.Name, "/")) || f.Mode()&os.ModeSymlink != 0 {
			return false
		}
		r, err := f.Open()
		if err != nil {
			return false
		}
		n, err := io.Copy(io.Discard, io.LimitReader(r, left+1))
		_ = r.Close()
		left -= n
		if err != nil || left < 0 {
			return false
		}
		metadata = metadata || strings.HasSuffix(f.Name, ".dist-info/METADATA") && n > 0
		record = record || strings.HasSuffix(f.Name, ".dist-info/RECORD") && n > 0
		tag = tag || strings.HasSuffix(f.Name, ".dist-info/WHEEL") && n > 0
	}
	return metadata && record && tag
}

func sourceArchive(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return false
	}
	defer func() { _ = gz.Close() }()
	r := &io.LimitedReader{R: gz, N: 128 << 20}
	tr := tar.NewReader(r)
	found := false
	for i := 0; i < 100000; i++ {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			_, err = io.Copy(io.Discard, r)
			return found && err == nil && r.N > 0
		}
		if err != nil || !fs.ValidPath(strings.TrimSuffix(h.Name, "/")) || h.Linkname != "" {
			return false
		}
		found = found || strings.HasSuffix(h.Name, "/pyproject.toml") && h.Size > 0
	}
	return false
}
