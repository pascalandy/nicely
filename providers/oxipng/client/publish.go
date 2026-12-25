package client

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// unchanged reports whether a file to replace is still the one that the client read.
func (f *File) unchanged() bool {
	if f.was == nil {
		return true
	}
	now, err := os.Lstat(f.Output)
	return err == nil && os.SameFile(f.was, now) && f.was.Mode() == now.Mode() && f.was.Size() == now.Size() && f.was.ModTime().Equal(now.ModTime())
}

// publish copies the checked result to its path. The copy must equal the checked bytes.
func (f *File) publish(private string) error {
	data, err := os.ReadFile(private)
	if err != nil {
		return err
	}
	_, err = platform.FileOutput{Path: f.Output, Replace: f.Replaces}.Publish(
		func(stage string) error { return os.WriteFile(stage, data, 0o600) },
		func(r io.Reader) error {
			copied, err := io.ReadAll(r)
			if err == nil && !bytes.Equal(copied, data) {
				err = io.ErrUnexpectedEOF
			}
			// This is the last step before the replacement, so another program has the least time to write between them.
			if err == nil && !f.unchanged() {
				err = platform.ErrOutputChanged
			}
			return err
		})
	switch {
	case errors.Is(err, platform.ErrOutputChanged):
		return &PathError{CodeOutputConflict, f.Output}
	case errors.Is(err, fs.ErrExist):
		return &PathError{contract.ConfirmationRequired, f.Output}
	case errors.Is(err, fs.ErrPermission):
		return &PathError{CodePermissionDenied, f.Output}
	}
	return err
}
