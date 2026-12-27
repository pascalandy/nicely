package client

import (
	"archive/zip"
	"hash/crc32"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
)

func matches(path string, f *zip.File) bool {
	in, err := os.Open(path)
	if err != nil {
		return false
	}
	h := crc32.NewIEEE()
	n, err := io.Copy(h, in)
	return in.Close() == nil && err == nil && uint64(n) == f.UncompressedSize64 && h.Sum32() == f.CRC32
}

// Check both sides of an update: the requested files and the members copied
// unchanged. A valid ZIP alone does not prove that the intended files won.
func (j Job) checkContents(files []*zip.File) error {
	unchanged := maps.Clone(j.members)
	remaining := make(map[string]*zip.File, len(files))
	for _, f := range files {
		remaining[f.Name] = f
	}
	if j.Op != "remove" {
		err := filepath.WalkDir(j.Item, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				path += "/"
			}
			f := remaining[path]
			if f == nil || f.Mode().IsDir() != d.IsDir() || (!d.IsDir() && (!d.Type().IsRegular() || !matches(path, f))) {
				return fs.ErrInvalid
			}
			delete(remaining, path)
			delete(unchanged, path)
			return nil
		})
		if err != nil {
			return err
		}
	}
	for name, original := range unchanged {
		if j.Op == "remove" && name == j.Item {
			continue
		}
		f := remaining[name]
		if f == nil || original.CRC32 != f.CRC32 || original.UncompressedSize64 != f.UncompressedSize64 {
			return fs.ErrInvalid
		}
		delete(remaining, name)
	}
	if len(remaining) != 0 {
		return fs.ErrInvalid
	}
	return nil
}
