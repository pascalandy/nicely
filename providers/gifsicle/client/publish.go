package client

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/pascalandy/nicely/sdk/platform"
)

// reserve checks one output against the inputs, and against what stands there.
func (r Request) reserve(f *File) error {
	if ext := filepath.Ext(r.Output); ext != "" && !strings.EqualFold(ext, ".gif") {
		return invalid("output", "the result is a GIF, so %s needs the extension .gif", r.Output)
	}
	read := append(append([]string{}, r.Inputs...), r.Lists["add"]...)
	if from := r.Flags["from"]; from != "" {
		read = append(read, from)
	}
	for _, path := range read {
		if err := platform.CheckDistinctPaths(path, f.Path); err != nil {
			return invalid("output", "%s", err)
		}
	}
	err := platform.FileOutput{Path: f.Path, Replace: r.Force}.Check()
	switch {
	case errors.Is(err, fs.ErrExist):
		if r.DryRun || r.Confirm == nil {
			return &OverwriteRequiredError{f.Path}
		}
		if err := r.Confirm(f.Path); err != nil {
			return err
		}
		f.Replaces = true
	case err != nil:
		return invalid("output", "%s", err)
	case r.Force:
		_, err := os.Lstat(f.Path)
		f.Replaces = err == nil
	}
	return nil
}

// look keeps the state of an output before the work, so a later change by another program is seen.
func (f *File) look() { f.stood = unix.Lstat(f.Path, &f.was) == nil }

// unchanged reports whether a file to replace is still the one of look. A program cannot set the change time, as it can
// set the time of the content.
func (f *File) unchanged() bool {
	var now unix.Stat_t
	return !f.Replaces || f.stood && unix.Lstat(f.Path, &now) == nil &&
		now.Dev == f.was.Dev && now.Ino == f.was.Ino && now.Size == f.was.Size && now.Ctim == f.was.Ctim
}

// publish writes the checked bytes to the paths of the caller. A file that another program changed is kept.
func publish(files []File, force bool) error {
	for i := range files {
		// A change that is already there stops the call before the first file.
		if !files[i].unchanged() {
			return &ConflictError{files[i].Path}
		}
	}
	for i := range files {
		f := &files[i]
		_, err := platform.FileOutput{Path: f.Path, Replace: f.Replaces}.Publish(
			func(stage string) error { return os.WriteFile(stage, f.raw, 0o600) },
			func(content io.Reader) error {
				got, err := io.ReadAll(content)
				switch {
				case err != nil:
					return err
				case !bytes.Equal(got, f.raw):
					return io.ErrUnexpectedEOF
				case !f.unchanged():
					return platform.ErrOutputChanged
				}
				return nil
			})
		if err != nil {
			return mapOutput(f.Path, force || f.Replaces, err)
		}
	}
	return nil
}
