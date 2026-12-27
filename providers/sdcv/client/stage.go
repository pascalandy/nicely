package client

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// sdcv creates offset caches beside indexes. Give it private copies of
// dictionary components only, preserving nested book directories.
func stage(ctx context.Context, src, dst, home string, parents ...os.FileInfo) error {
	current, err := os.Stat(src)
	if err != nil {
		return err
	}
	for _, parent := range parents {
		if os.SameFile(current, parent) {
			return os.ErrInvalid
		}
	}
	files, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err = os.Mkdir(dst, 0o700); err != nil {
		return err
	}
	scratch, err := os.Stat(home)
	if err != nil {
		return err
	}
	for _, f := range files {
		if err = ctx.Err(); err != nil {
			return err
		}
		name := f.Name()
		in, out := src+"/"+name, dst+"/"+name
		info, err := os.Stat(in)
		if err != nil {
			return err
		}
		if info.IsDir() {
			if os.SameFile(info, scratch) {
				continue
			}
			if err = stage(ctx, in, out, home, append(parents, current)...); err != nil {
				return err
			}
			continue
		}
		switch filepath.Ext(name) {
		case ".ifo", ".idx", ".dict", ".syn":
		default:
			if !strings.HasSuffix(name, ".dict.dz") && !strings.HasSuffix(name, ".idx.gz") {
				continue
			}
		}
		if err = copyComponent(in, out); err != nil {
			return err
		}
	}
	for _, f := range files {
		if base, ok := strings.CutSuffix(f.Name(), ".ifo"); ok {
			if !validBook(ctx, dst+"/"+base) {
				return os.ErrInvalid
			}
		}
	}
	return nil
}

func copyComponent(src, dst string) error {
	if err := platform.CheckRegularInput(src); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	return closeErr
}
