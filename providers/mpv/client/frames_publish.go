package client

import (
	"errors"
	"os"
	"path/filepath"
)

// publishFrames installs all extracted frames atomically, rolling back any partial moves on error.
func publishFrames(stageDir, outDir string, names []string, force bool) ([]string, error) {
	if _, err := os.Lstat(outDir); errors.Is(err, os.ErrNotExist) {
		if err := os.Chmod(stageDir, 0o755); err != nil {
			return nil, &OutputFailedError{Reason: "could not set output directory permissions"}
		}
		if err := os.Rename(stageDir, outDir); err == nil {
			files := make([]string, 0, len(names))
			for _, name := range names {
				files = append(files, filepath.Join(outDir, name))
			}
			return files, nil
		}
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, &OutputFailedError{Reason: "could not create output directory"}
	}
	for _, name := range names {
		dest := filepath.Join(outDir, name)
		info, err := os.Lstat(dest)
		if err == nil {
			if info.IsDir() {
				return nil, &OutputFailedError{Reason: "frame destination is an existing directory"}
			}
			if !force {
				return nil, &OverwriteConflictError{Path: dest, Reason: "frame destination already exists"}
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, &OutputFailedError{Reason: "could not inspect frame destination"}
		}
	}
	return moveFramesWithRollback(stageDir, outDir, names, force)
}

func moveFramesWithRollback(stageDir, outDir string, names []string, force bool) ([]string, error) {
	type backup struct{ dest, saved string }
	var created []string
	var replaced []backup
	rollback := func() {
		for _, p := range created {
			_ = os.Remove(p)
		}
		for i := len(replaced) - 1; i >= 0; i-- {
			_ = os.Rename(replaced[i].saved, replaced[i].dest)
		}
	}
	files := make([]string, 0, len(names))
	for _, name := range names {
		src := filepath.Join(stageDir, name)
		dest := filepath.Join(outDir, name)
		if !force {
			if err := os.Link(src, dest); err != nil {
				rollback()
				if errors.Is(err, os.ErrExist) {
					return nil, &OverwriteConflictError{Path: dest, Reason: "frame destination appeared before publication"}
				}
				return nil, &OutputFailedError{Reason: "could not publish extracted frame"}
			}
			created = append(created, dest)
			files = append(files, dest)
			continue
		}
		if _, err := os.Lstat(dest); err == nil {
			saved := filepath.Join(stageDir, ".bak-"+name)
			if err := os.Rename(dest, saved); err != nil {
				rollback()
				return nil, &OutputFailedError{Reason: "could not replace existing extracted frame"}
			}
			replaced = append(replaced, backup{dest: dest, saved: saved})
		}
		if err := os.Rename(src, dest); err != nil {
			rollback()
			return nil, &OutputFailedError{Reason: "could not move extracted frame into output directory"}
		}
		created = append(created, dest)
		files = append(files, dest)
	}
	return files, nil
}
