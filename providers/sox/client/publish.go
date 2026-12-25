package client

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
	"golang.org/x/sys/unix"
)

// File is one result, published or planned. Sound is empty for a file without audio.
type File struct {
	Sound
	Path     string
	Bytes    int64
	Replaces bool
	private  string
	// forced means that the caller allowed a replacement before the work.
	forced bool
	was    fs.FileInfo
}

// reserve checks each output against the inputs, against the other outputs, and against what stands there.
func (s *session) reserve(r Request, read []string, files []File) error {
	for i := range files {
		f := &files[i]
		for _, path := range read {
			if err := platform.CheckDistinctPaths(path, f.Path); err != nil {
				return invalid("output", "%s", err)
			}
		}
		if err := r.allow(f); err != nil {
			return err
		}
		// The parts of a split are known only after the work. The caller allowed the old file, not one that came since.
		if s != nil && f.was != nil && !same(s.before[f.Path], f.was) {
			return &ConflictError{f.Path}
		}
	}
	return nil
}

func (r Request) allow(f *File) error {
	f.forced = r.Force
	err := platform.FileOutput{Path: f.Path}.Check()
	dir, _ := filepath.Split(f.Path)
	if dir == "" {
		dir = "."
	}
	if (err == nil || errors.Is(err, fs.ErrExist)) && unix.Access(dir, unix.W_OK|unix.X_OK) != nil {
		return invalid("output", "the folder %s is not writable", dir)
	}
	switch {
	case err == nil:
		return nil
	case !errors.Is(err, fs.ErrExist):
		return invalid("output", "%s", err)
	case !r.Force && (r.DryRun || r.Confirm == nil):
		return &OverwriteRequiredError{f.Path}
	}
	if f.was, err = os.Lstat(f.Path); err != nil {
		return &ConflictError{f.Path}
	}
	if !r.Force {
		if err := r.Confirm(f.Path); err != nil {
			return err
		}
	}
	f.Replaces = true
	return nil
}

// unchanged reports whether a file to replace is still the one that the caller allowed to replace.
func (f *File) unchanged() bool {
	if f.was == nil {
		return true
	}
	now, err := os.Lstat(f.Path)
	return err == nil && same(f.was, now)
}

func same(a, b fs.FileInfo) bool {
	return a != nil && os.SameFile(a, b) && a.Mode() == b.Mode() && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// parts lists the files that stand at the names of a split.
func parts(pattern string) map[string]fs.FileInfo {
	list := map[string]fs.FileInfo{}
	for n := range maxParts {
		path := partPath(pattern, n+1)
		if info, err := os.Lstat(path); err == nil {
			list[path] = info
		}
	}
	return list
}

func digest(r io.Reader) (string, error) {
	h := sha256.New()
	_, err := io.Copy(h, r)
	return hex.EncodeToString(h.Sum(nil)), err
}

// publish copies the checked file to its path. The copy must equal the checked bytes.
func (f *File) publish() error {
	in, err := os.Open(f.private)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	want, err := digest(in)
	if err != nil {
		return err
	}
	_, err = platform.FileOutput{Path: f.Path, Replace: f.Replaces}.Publish(
		func(stage string) error {
			if _, err := in.Seek(0, io.SeekStart); err != nil {
				return err
			}
			out, err := os.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, in)
			return errors.Join(err, out.Close())
		},
		func(r io.Reader) error {
			got, err := digest(r)
			if err == nil && got != want {
				err = io.ErrUnexpectedEOF
			}
			// This is the last step before the replacement, so another program has the least time to write between them.
			if err == nil && !f.unchanged() {
				err = platform.ErrOutputChanged
			}
			return err
		})
	switch {
	case errors.Is(err, platform.ErrOutputChanged), f.forced && errors.Is(err, fs.ErrExist):
		return &ConflictError{f.Path}
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{f.Path}
	}
	return err
}
