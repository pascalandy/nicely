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

// File is one result, published or planned.
type File struct {
	Path     string
	Bytes    int64
	Replaces bool
	private  string
	was      fs.FileInfo
	forced   bool
}

// reserve checks each output against the paths that the call reads, and against what stands there.
func (r Request) reserve(read []string, files []File) error {
	for i := range files {
		for _, path := range read {
			if err := platform.CheckDistinctPaths(path, files[i].Path); err != nil {
				return invalid("output", "%s", err)
			}
		}
		if err := r.allow(&files[i]); err != nil {
			return err
		}
	}
	return nil
}

func (r Request) allow(f *File) error {
	f.forced = r.Force
	err := platform.FileOutput{Path: f.Path}.Check()
	if (err == nil || errors.Is(err, fs.ErrExist)) && !writable(f.Path) {
		return invalid("output", "the folder of %q is not writable", f.Path)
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

func writable(path string) bool {
	dir, _ := filepath.Split(path)
	if dir == "" {
		dir = "."
	}
	return unix.Access(dir, unix.W_OK|unix.X_OK) == nil
}

func same(a, b fs.FileInfo) bool {
	return a != nil && platform.Unchanged(a, b)
}

// unchanged reports whether a path still holds the file that the client saw before the work.
func (f *File) unchanged() bool {
	if f.was == nil {
		return true
	}
	now, err := os.Lstat(f.Path)
	return err == nil && same(f.was, now)
}

func digest(r io.Reader) (string, error) {
	h := sha256.New()
	_, err := io.Copy(h, r)
	return hex.EncodeToString(h.Sum(nil)), err
}

func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return digest(f)
}

// publish copies the checked file to its path. The copy must equal the checked bytes.
func (f *File) publish() error {
	want, err := fileDigest(f.private)
	if err != nil {
		return err
	}
	_, err = platform.FileOutput{Path: f.Path, Replace: f.Replaces}.Publish(
		func(stage string) error { return copyFile(f.private, stage) },
		func(r io.Reader) error {
			got, err := digest(r)
			if err == nil && got != want {
				err = io.ErrUnexpectedEOF
			}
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

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err = errors.Join(err, out.Close()); err != nil {
		return err
	}
	// vsi sync compares times, so a private copy keeps the time of its source.
	return os.Chtimes(to, info.ModTime(), info.ModTime())
}

// copyTree copies a file, or a folder of plain files.
func copyTree(from, to string) error {
	// The real path keeps its meaning when Join cleans it.
	from, err := filepath.EvalSymlinks(from)
	if err != nil {
		return err
	}
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return copyFile(from, to)
	}
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.Mkdir(filepath.Join(to, name), 0o777)
		case d.Type().IsRegular():
			return copyFile(path, filepath.Join(to, name))
		}
		return invalid("input", "%q is not a plain file", path)
	})
}

// checkFolder accepts only an unused name, because the client never replaces a folder.
func checkFolder(path string) error {
	err := platform.FileOutput{Path: path}.Check()
	switch _, statErr := os.Lstat(path); {
	case statErr == nil:
		return &FolderExistsError{path}
	case err != nil:
		return invalid("output", "%s", err)
	case !writable(path):
		return invalid("output", "the folder of %q is not writable", path)
	}
	return nil
}

// publishFolder shows a new folder whole. The empty folder reserves the name, and the rename fails when another program filled it.
func publishFolder(from, to string) error {
	dir, _ := filepath.Split(to)
	if dir == "" {
		dir = "./"
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(platform.FileArg(real), ".ncly-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	if err := copyTree(from, stage+"/result"); err != nil {
		return err
	}
	if err := os.Mkdir(to, 0o777); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return &ConflictError{to}
		}
		return err
	}
	// stagedreplace: The preceding exclusive mkdir reserves the empty output directory.
	if err := unix.Rename(stage+"/result", to); err != nil {
		// Remove takes away only an empty folder, so the files of another program stay.
		_ = os.Remove(to)
		return &ConflictError{to}
	}
	return nil
}
