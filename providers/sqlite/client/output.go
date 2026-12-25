package client

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Target describes one new output file.
type Target struct {
	Output        string
	DryRun, Force bool
}

// Written describes the published file, or the plan of a dry run.
type Written struct {
	Output    string `json:"output"`
	Bytes     int64  `json:"bytes_written"`
	Overwrite bool   `json:"overwrite"`
}

func (t Target) distinct(inputs ...string) error {
	for _, input := range inputs {
		if err := platform.CheckDistinctPaths(input, t.Output); err != nil {
			return invalid("output", "%s", err)
		}
	}
	return nil
}

// target checks the output against each input. A database with a journal beside it is in use, so nothing replaces it.
func (t Target) target(inputs ...string) (platform.FileOutput, bool, error) {
	out := platform.FileOutput{Path: t.Output, Replace: t.Force}
	if err := t.distinct(inputs...); err != nil {
		return out, false, err
	}
	if err := out.Check(); errors.Is(err, fs.ErrExist) {
		return out, false, &OverwriteRequiredError{t.Output}
	} else if errors.Is(err, fs.ErrPermission) {
		return out, false, fail(CodePermissionDenied, "permission_denied", t.Output)
	} else if err != nil {
		return out, false, invalid("output", "%s", err)
	}
	for _, suffix := range []string{"-wal", "-journal"} {
		if _, err := os.Lstat(t.Output + suffix); err == nil {
			return out, false, fail(CodeOutputConflict, "output_in_use", t.Output)
		}
	}
	_, err := os.Lstat(t.Output)
	return out, err == nil, nil
}

// publish makes the file in a private folder, then publishes it. A dry run stops before the publication.
func (c Client) publish(t Target, inputs []string, produce func(dir, file string) error) (Written, error) {
	res := Written{Output: t.Output}
	out, replaces, err := t.target(inputs...)
	if err != nil {
		return res, err
	}
	res.Overwrite = replaces
	produced := func(done func(file string) error) error {
		return private(func(dir string) error {
			file := filepath.Join(dir, "result")
			if err := produce(dir, file); err != nil {
				return err
			}
			info, err := os.Lstat(file)
			if errors.Is(err, fs.ErrNotExist) || err == nil && info.Mode().IsRegular() && info.Size() == 0 {
				return fail(CodeNoResult, "no_result", t.Output)
			}
			if err != nil || !info.Mode().IsRegular() {
				return errors.Join(errShape, err)
			}
			return done(file)
		})
	}
	if t.DryRun {
		return res, produced(func(string) error { return nil })
	}
	var sum [sha256.Size]byte
	res.Bytes, err = out.Publish(
		func(stage string) error {
			return produced(func(file string) (err error) { sum, err = copyFile(file, stage); return err })
		},
		func(r io.Reader) error {
			got, err := digest(r, io.Discard)
			if err != nil || got != sum {
				return errors.Join(errShape, err)
			}
			return nil
		})
	if errors.Is(err, fs.ErrExist) {
		return res, &OverwriteRequiredError{t.Output}
	}
	if errors.Is(err, platform.ErrOutputChanged) {
		return res, fail(CodeOutputConflict, "output_conflict", t.Output)
	}
	return res, err
}

func digest(r io.Reader, w io.Writer) (sum [sha256.Size]byte, err error) {
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(h, w), r)
	return [sha256.Size]byte(h.Sum(nil)), err
}

func copyFile(from, to string) (sum [sha256.Size]byte, err error) {
	src, err := os.Open(from)
	if err != nil {
		return sum, err
	}
	defer func() { _ = src.Close() }()
	dst, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return sum, err
	}
	sum, err = digest(src, dst)
	return sum, errors.Join(err, dst.Close())
}

// fromDatabase publishes a file that produce makes from one database.
func (c Client) fromDatabase(ctx context.Context, call provider.Call, db string, t Target, produce func(dir, file string) error) (Written, error) {
	if err := checkFile(db); err != nil {
		return Written{Output: t.Output}, err
	}
	res, err := c.publish(t, []string{db}, produce)
	return res, ownFailure(err)
}
