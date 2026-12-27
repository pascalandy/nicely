package client

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func fingerprint(path string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	_, e = io.Copy(h, f)
	return h.Sum(nil), e
}

func (j Job) Extract(ctx context.Context, c provider.Call) (*contract.Outcome, error) {
	dir, e := os.MkdirTemp(filepath.Dir(j.Output), ".ncly-zip-")
	if e != nil {
		return nil, e
	}
	defer func() { _ = os.RemoveAll(dir) }()
	end, bad := wrap.Exec(ctx, c, j.program("unzip", "-n", "-qq", platform.FileArg(j.Archive), "-d", dir))
	if bad != nil {
		return bad, nil
	}
	if end.Exit != 0 {
		f := end.Failed()
		return &f, nil
	}
	for _, n := range j.Names {
		f, e := os.Lstat(filepath.Join(dir, n))
		want := j.members[n]
		if e != nil || f.IsDir() != want.Mode().IsDir() || (!f.Mode().IsRegular() && !f.IsDir()) {
			return nil, fs.ErrInvalid
		}
		if !f.IsDir() && !matches(filepath.Join(dir, n), want) {
			return nil, fs.ErrInvalid
		}
	}
	if _, e = os.Lstat(j.Output); !os.IsNotExist(e) {
		return nil, ErrOccupied
	}
	if e = privateTree(dir); e != nil {
		return nil, e
	}
	if e = publishDir(dir, j.Output); errors.Is(e, fs.ErrExist) {
		return nil, ErrOccupied
	}
	return nil, e
}

// UnZip restores archived mode bits even under a private umask.
func privateTree(dir string) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.Chmod(path, 0o700)
		}
		if !d.Type().IsRegular() {
			return fs.ErrInvalid
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.Chmod(path, info.Mode().Perm()&0o700)
	})
}
