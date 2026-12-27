package client

import (
	"context"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Duplicity skips bytes in its normal verification and treats timestamp
// changes as differences with --compare-data. Compare a private restore
// to check content even when the caller copied the tree to another disk.
func compare(ctx context.Context, saved, source string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	left, err := os.ReadDir(saved)
	if err != nil {
		return err
	}
	right, err := os.ReadDir(source)
	if err != nil || len(left) != len(right) {
		return errFailed
	}
	for i, a := range left {
		b := right[i]
		if a.Name() != b.Name() || a.Type() != b.Type() {
			return errFailed
		}
		x, y := filepath.Join(saved, a.Name()), filepath.Join(source, b.Name())
		switch {
		case a.IsDir():
			if err := compare(ctx, x, y); err != nil {
				return err
			}
		case a.Type().IsRegular():
			one, err := digest(x)
			if err != nil {
				return err
			}
			two, err := digest(y)
			if err != nil || one != two {
				return errFailed
			}
		case a.Type()&os.ModeSymlink != 0:
			one, err := os.Readlink(x)
			if err != nil {
				return err
			}
			two, err := os.Readlink(y)
			if err != nil || one != two {
				return errFailed
			}
		default:
			return errFailed
		}
	}
	return nil
}

func digest(path string) (string, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return string(h.Sum(nil)), err
}
