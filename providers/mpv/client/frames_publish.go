package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
)

func publishFrames(ctx context.Context, stageDir, outDir string, names []string, force bool, before *platform.OutputListing) ([]string, error) {
	files := make([]string, 0, len(names))
	staged := make([]platform.StagedFile, 0, len(names))
	for _, name := range names {
		dest := filepath.Join(outDir, name)
		files = append(files, dest)
		old := before.Find(name)
		if old != nil && !force {
			return nil, &OverwriteConflictError{Path: dest, Reason: "frame destination already exists"}
		}
		stage := filepath.Join(stageDir, name)
		if err := platform.PreserveGeneratedMode(stage, dest, old); err != nil {
			return nil, err
		}
		staged = append(staged, platform.StagedFile{Stage: stage, Path: dest, Before: old, ReplaceLink: true})
	}
	if before == nil {
		if err := platform.CheckPreparedOutputs(ctx); err != nil {
			return nil, err
		}
		// stagedreplace: Check the prepared directory path again above. Go refuses an existing directory or file at the new name.
		if os.Chmod(stageDir, 0o755) != nil || os.Rename(stageDir, outDir) != nil {
			return nil, &OutputFailedError{Reason: "could not create output directory"}
		}
		return files, nil
	}
	if err := platform.PublishStaged(ctx, staged...); err != nil {
		var pathErr *os.PathError
		if !force && errors.Is(err, os.ErrExist) && errors.As(err, &pathErr) {
			return nil, errors.Join(&OverwriteConflictError{Path: pathErr.Path, Reason: "frame destination appeared before publication"}, err)
		}
		return nil, errors.Join(&OutputFailedError{Reason: "could not publish extracted frame"}, err)
	}
	return files, nil
}
