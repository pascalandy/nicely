package client

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// proxyURL accepts a local Go proxy tree or a portable archive of that tree.
func proxyURL(dir, tmp string) (string, error) {
	path := filepath.Join(dir, "proxy")
	archive := path + ".zip"
	if _, err := os.Stat(archive); err == nil {
		z, err := zip.OpenReader(archive)
		if err != nil {
			return "", err
		}
		defer func() { _ = z.Close() }()
		path = filepath.Join(tmp, "proxy")
		var size uint64
		for _, f := range z.File {
			if f.FileInfo().IsDir() {
				continue
			}
			if !fs.ValidPath(f.Name) || !f.Mode().IsRegular() || f.UncompressedSize64 > 128<<20 {
				return "", fs.ErrInvalid
			}
			size += f.UncompressedSize64
			if size > 256<<20 {
				return "", fs.ErrInvalid
			}
			dst := filepath.Join(path, f.Name)
			if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
				return "", err
			}
			src, err := f.Open()
			if err != nil {
				return "", err
			}
			err = copyNew(dst, src)
			_ = src.Close()
			if err != nil {
				return "", err
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	return (&url.URL{Scheme: "file", Path: path}).String(), nil
}

func copyNew(dst string, src io.Reader) error {
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, src)
	return errors.Join(err, out.Close())
}

// saveModule exports one resolved version without leaking private cache paths.
func saveModule(raw, dir, cache string) (string, error) {
	var mod struct{ Path, Version, Info, GoMod, Zip, Sum, GoModSum, Error string }
	if json.Unmarshal([]byte(raw), &mod) != nil || mod.Error != "" || mod.Path == "" || mod.Version == "" || !strings.HasPrefix(mod.Sum, "h1:") {
		return "", fs.ErrInvalid
	}
	for name, path := range map[string]string{"module.info": mod.Info, "module.mod": mod.GoMod, "module.zip": mod.Zip} {
		rel, err := filepath.Rel(cache, path)
		if err != nil || !filepath.IsLocal(rel) {
			return "", fs.ErrInvalid
		}
		f, err := os.Open(path)
		if err != nil {
			return "", err
		}
		err = copyNew(filepath.Join(dir, name), f)
		_ = f.Close()
		if err != nil {
			return "", err
		}
	}
	return mod.Path + "@" + mod.Version + " " + mod.Sum, nil
}
