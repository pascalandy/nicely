package client

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Let qpdf decide whether warnings require a backup, but give it only a private copy.
// An edit to the original or its requested backup invalidates the whole set.
func (c *Client) replaceInput(ctx context.Context, req SimpleWriteReq, flags []string) (WriteResult, error) {
	path, err := filepath.EvalSymlinks(req.Input)
	if err != nil {
		return WriteResult{}, inputFileError(req.Input, "input", err)
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return WriteResult{}, inputFileError(req.Input, "input", err)
	}
	if _, err := os.Lstat(path + ".~qpdf-temp#"); !os.IsNotExist(err) {
		return WriteResult{}, &RuntimeError{Reason: "qpdf replacement temp path is unavailable"}
	}
	backup := path + ".~qpdf-orig"
	before, err := os.Lstat(backup)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return WriteResult{}, err
	}
	dir, err := os.MkdirTemp(filepath.Dir(path), ".ncly-qpdf-")
	if err != nil {
		return WriteResult{}, err
	}
	defer platform.CleanupStage(ctx, dir)
	staged := filepath.Join(dir, "input.pdf")
	if err := copyOriginal(path, staged); err != nil {
		return WriteResult{}, err
	}
	args := append([]string{fileArg(staged)}, flags...)
	result, err := c.runWrite(ctx, req, exitRules{}, req.Input, append(args, "--replace-input"))
	if err != nil {
		return WriteResult{}, err
	}
	if err := os.Chmod(staged, info.Mode().Perm()); err != nil {
		return WriteResult{}, err
	}
	files := []platform.StagedFile{{Stage: staged, Path: path, Before: info}}
	saved := staged + ".~qpdf-orig"
	if _, err := os.Lstat(saved); err == nil {
		if err := os.Chmod(saved, info.Mode().Perm()); err != nil {
			return WriteResult{}, err
		}
		files = append(files, platform.StagedFile{Stage: saved, Path: backup, Before: before})
		result.BackupOutput = backup
	} else if !errors.Is(err, os.ErrNotExist) {
		return WriteResult{}, err
	}
	if err := platform.PublishStaged(ctx, files...); err != nil {
		return WriteResult{}, err
	}
	return result, nil
}

func copyOriginal(path, stage string) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}
