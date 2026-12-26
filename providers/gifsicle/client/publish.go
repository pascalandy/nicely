package client

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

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

// publish makes the files with work, and writes the checked bytes to the paths of the caller.
// Each publication starts before work, so a file that another program changes meanwhile is kept.
func publish(files []File, force bool, work func() error) error {
	if len(files) == 0 {
		return work()
	}
	f := &files[0]
	_, err := platform.FileOutput{Path: f.Path, Replace: f.Replaces}.Publish(
		func(stage string) error {
			if err := publish(files[1:], force, work); err != nil {
				return err
			}
			return os.WriteFile(stage, f.raw, 0o600)
		},
		func(content io.Reader) error {
			got, err := io.ReadAll(content)
			if err == nil && !bytes.Equal(got, f.raw) {
				err = io.ErrUnexpectedEOF
			}
			return err
		})
	return mapOutput(f.Path, force || f.Replaces, err)
}
