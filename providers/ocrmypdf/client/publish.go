package client

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
)

// The PDF and transcript can live on different volumes. Make each verified
// copy beside its destination, then commit both against the pre-OCR observations.
// A blank transcript is a valid file.
func publishFiles(ctx context.Context, files []platform.FileOutput, data [][]byte) error {
	staged := make([]platform.StagedFile, 0, len(files))
	for i, file := range files {
		dir, _ := filepath.Split(file.Path)
		if dir == "" {
			dir = "."
		}
		private, err := os.MkdirTemp(dir, ".ncly-ocr-")
		if err != nil {
			return err
		}
		defer platform.CleanupStage(ctx, private)
		item := platform.StagedFile{Path: file.Path, Stage: private + "/result"}
		if err := os.WriteFile(item.Stage, data[i], 0o666); err != nil {
			return err
		}
		got, err := os.ReadFile(item.Stage)
		if err != nil || !bytes.Equal(got, data[i]) {
			return errors.New("staging mismatch")
		}
		if file.Replace {
			info, err := os.Lstat(file.Path)
			if err != nil || !info.Mode().IsRegular() {
				return ErrConflict
			}
			item.Before = info
			if err := os.Chmod(item.Stage, info.Mode().Perm()); err != nil {
				return err
			}
		}
		staged = append(staged, item)
	}
	err := platform.PublishStaged(ctx, staged...)
	var recovery *platform.RecoveryError
	if !errors.As(err, &recovery) && (errors.Is(err, fs.ErrExist) || errors.Is(err, platform.ErrOutputChanged)) {
		return ErrConflict
	}
	return err
}
