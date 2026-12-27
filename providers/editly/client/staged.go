package client

import (
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
)

type stagedOutput struct {
	before os.FileInfo
	dir    string
	path   string
	dest   string
	mode   os.FileMode
}

// stageOutput creates a private sibling folder so editly-tmp-* leaks stay contained and get cleaned up.
func stageOutput(target OutputTarget) (*stagedOutput, error) {
	parentDir, _ := filepath.Split(target.Resolved)
	if parentDir == "" {
		parentDir = "."
	}
	stageDir, err := os.MkdirTemp(parentDir, ".ncly-editly-*")
	if err != nil {
		return nil, &RuntimeError{Reason: "could not stage editly output"}
	}
	path := stageDir + string(os.PathSeparator) + "out" + target.Ext
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err != nil {
		_ = os.RemoveAll(stageDir)
		return nil, &RuntimeError{Reason: "could not stage editly output"}
	}
	mode := os.FileMode(0o644)
	if target.ExistingInfo != nil {
		mode = target.ExistingInfo.Mode().Perm()
	} else if info, statErr := file.Stat(); statErr == nil {
		mode = info.Mode().Perm()
	}
	if err := file.Close(); err != nil {
		_ = os.RemoveAll(stageDir)
		return nil, &RuntimeError{Reason: "could not prepare staged editly output"}
	}
	return &stagedOutput{before: target.ExistingInfo, dir: stageDir, path: path, dest: target.Resolved, mode: mode}, nil
}

func (s *stagedOutput) cleanup() {
	_ = os.RemoveAll(s.dir)
}

func (s *stagedOutput) publish() (int64, error) {
	info, err := os.Stat(s.path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return 0, &RuntimeError{Reason: "editly did not produce an output file"}
	}
	if err := os.Chmod(s.path, s.mode); err != nil {
		return 0, &RuntimeError{Reason: "could not set editly output permissions"}
	}
	if err := platform.PublishStaged(platform.StagedFile{Stage: s.path, Path: s.dest, Before: s.before}); err != nil {
		return 0, &RuntimeError{Reason: "could not publish editly output"}
	}
	return info.Size(), nil
}
