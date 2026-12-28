package client

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Stage the entire pattern so ffmpeg cannot replace a frame during processing.
func (c *Client) writeFrames(ctx context.Context, w writeInvocation) (WriteResult, error) {
	pattern := w.output
	dir := PatternDir(pattern)
	before, err := platform.OutputEntries(dir)
	if err != nil {
		return WriteResult{}, err
	}
	physical, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return WriteResult{}, err
	}
	stage, err := os.MkdirTemp(physical, ".ncly-ffmpeg-frames-")
	if err != nil {
		return WriteResult{}, err
	}
	defer platform.CleanupStage(ctx, stage)
	// Only the directory has already had doubled percent signs expanded.
	w.output = strings.ReplaceAll(stage, "%", "%%") + "/" + filepath.Base(pattern)
	result, err := c.runWrite(ctx, w)
	if err != nil {
		return WriteResult{}, err
	}
	result.Output = pattern
	entries, err := platform.StageEntries(stage)
	if err != nil {
		return WriteResult{}, err
	}
	var files []platform.StagedFile
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !MatchesFramePattern(pattern, name) {
			return WriteResult{}, &RuntimeError{Reason: "unexpected staged frame"}
		}
		path := filepath.Join(stage, name)
		dest := strings.TrimSuffix(dir, "/") + "/" + name
		if dir == "." {
			dest = name
		}
		if err := ValidateDistinctPaths(w.inputs[0], dest, "output"); err != nil {
			return WriteResult{}, err
		}
		old := before.Find(name)
		if old != nil && w.common.NoOverwrite {
			return WriteResult{}, platform.ErrOutputChanged
		}
		if err := platform.PreserveGeneratedMode(path, dest, old); err != nil {
			return WriteResult{}, err
		}
		files = append(files, platform.StagedFile{Stage: path, Path: dest, Before: old, ReplaceLink: true})
		result.Outputs = append(result.Outputs, dest)
	}
	if len(files) == 0 {
		return WriteResult{}, &RuntimeError{Reason: "ffmpeg produced no frames"}
	}
	if err := platform.PublishStaged(ctx, files...); err != nil {
		return WriteResult{}, err
	}
	return result, nil
}
