package client

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
)

// EditResult holds the published file and any retimed subtitle sidecars.
type EditResult struct {
	Output   string   `json:"output"`
	Sidecars []string `json:"sidecars,omitempty"`
	Warnings []string `json:"-"`
}

// ExportResult holds the published single-file NLE or timeline artifact.
type ExportResult struct {
	Output   string   `json:"output"`
	Format   string   `json:"format"`
	Warnings []string `json:"-"`
}

// ClipSequenceResult holds the published clip files, removed stale clips, and sidecars.
type ClipSequenceResult struct {
	Files    []string `json:"files"`
	Removed  []string `json:"removed,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Warnings []string `json:"-"`
}

// Edit renders one or more media or timeline inputs to an atomically staged file.
func (c *Client) Edit(ctx context.Context, inputs []string, output string, editOpts EditOpts, renderOpts RenderOpts, timeout time.Duration) (EditResult, error) {
	if len(inputs) == 0 {
		return EditResult{}, &UsageError{Name: "input", HintKey: "required", Reason: "at least one input file is required"}
	}
	for _, in := range inputs {
		if err := ValidateInputFile(in, "input"); err != nil {
			return EditResult{}, err
		}
	}
	if output == "" {
		output = DefaultOutputPath(inputs[0])
	}
	target, err := ResolveOutputTarget(output, "output")
	if err != nil {
		return EditResult{}, err
	}
	for _, in := range inputs {
		if err := ValidateDistinctFromTarget(in, target, "output"); err != nil {
			return EditResult{}, err
		}
	}
	ext := filepath.Ext(target.Base)
	if ext == "" {
		return EditResult{}, &UsageError{Name: "output", HintKey: "extension", Reason: "output filename must include a media extension"}
	}
	if IsExportExt(ext) {
		return EditResult{}, &UsageError{Name: "output", HintKey: "media_extension", Reason: "output extension is a timeline export format; use export"}
	}
	sidecarExts := ActiveSidecarExts(inputs)
	if err := ValidateSidecarGuards(inputs, target, sidecarExts); err != nil {
		return EditResult{}, err
	}
	editArgs, err := BuildEditArgs(editOpts)
	if err != nil {
		return EditResult{}, err
	}
	renderArgs, err := BuildRenderArgs(renderOpts)
	if err != nil {
		return EditResult{}, err
	}
	stage, err := newStagedDir(target)
	if err != nil {
		return EditResult{}, err
	}
	defer stage.cleanup()
	if err := stage.observe(sidecarExts, false); err != nil {
		return EditResult{}, err
	}

	stageStem := "render"
	stagedPath := stage.path(stageStem + ext)
	args := make([]string, 0, len(inputs)+len(editArgs)+len(renderArgs)+4)
	for _, in := range inputs {
		args = append(args, safeFileArg(in))
	}
	args = append(args, editArgs...)
	args = append(args, renderArgs...)
	args = append(args, "--output", safeFileArg(stagedPath))
	_, warnings, err := c.invoke(ctx, invokeOpts{input: inputs[0], output: discardOutput, allowLicense: true, timeout: timeout}, args...)
	if err != nil {
		return EditResult{}, err
	}
	if _, statErr := os.Stat(stagedPath); statErr != nil {
		return EditResult{}, &RuntimeError{Reason: "auto-editor did not write the staged output"}
	}
	plannedSidecars, err := stage.resolveSidecarOutputs(stageStem, sidecarExts)
	if err != nil {
		return EditResult{}, err
	}
	if err := stage.publishFile(stagedPath, target); err != nil {
		return EditResult{}, err
	}
	sidecars, err := stage.publishOutputs(plannedSidecars)
	if err != nil {
		return EditResult{}, err
	}
	return EditResult{Output: output, Sidecars: sidecars, Warnings: warnings}, nil
}

// Export writes a single-file NLE project or JSON timeline via atomic staging.
func (c *Client) Export(ctx context.Context, inputs []string, output string, exportOpts ExportOpts, editOpts EditOpts, timeout time.Duration) (ExportResult, error) {
	if len(inputs) == 0 {
		return ExportResult{}, &UsageError{Name: "input", HintKey: "required", Reason: "at least one input file is required"}
	}
	for _, in := range inputs {
		if err := ValidateInputFile(in, "input"); err != nil {
			return ExportResult{}, err
		}
	}
	exportSpec, formatExt, err := BuildExportSpec(exportOpts)
	if err != nil {
		return ExportResult{}, err
	}
	if output == "" {
		output = DefaultExportPath(inputs[0], formatExt)
	}
	target, err := ResolveOutputTarget(output, "output")
	if err != nil {
		return ExportResult{}, err
	}
	if strings.ToLower(filepath.Ext(target.Base)) != formatExt {
		return ExportResult{}, &UsageError{
			Name:     "output",
			HintKey:  "export_extension",
			HintData: map[string]any{"Ext": formatExt, "Format": exportOpts.Format},
			Reason:   "output extension must match export format " + formatExt,
		}
	}
	for _, in := range inputs {
		if err := ValidateDistinctFromTarget(in, target, "output"); err != nil {
			return ExportResult{}, err
		}
	}
	editArgs, err := BuildEditArgs(editOpts)
	if err != nil {
		return ExportResult{}, err
	}
	stage, err := newStagedDir(target)
	if err != nil {
		return ExportResult{}, err
	}
	defer stage.cleanup()

	stagedPath := stage.path("export" + formatExt)
	args := make([]string, 0, len(inputs)+len(editArgs)+6)
	for _, in := range inputs {
		args = append(args, safeFileArg(in))
	}
	args = append(args, editArgs...)
	args = append(args, "--export", exportSpec, "--output", safeFileArg(stagedPath))
	_, warnings, err := c.invoke(ctx, invokeOpts{input: inputs[0], output: discardOutput, allowLicense: true, timeout: timeout}, args...)
	if err != nil {
		return ExportResult{}, err
	}
	if _, statErr := os.Stat(stagedPath); statErr != nil {
		return ExportResult{}, &RuntimeError{Reason: "auto-editor did not write the staged export"}
	}
	if err := stage.publishFile(stagedPath, target); err != nil {
		return ExportResult{}, err
	}
	return ExportResult{Output: output, Format: exportOpts.Format, Warnings: warnings}, nil
}

// ClipSequence exports each kept clip as a numbered file in target.Dir.
func (c *Client) ClipSequence(ctx context.Context, input, output string, editOpts EditOpts, renderOpts RenderOpts, timeout time.Duration) (ClipSequenceResult, error) {
	if err := ValidateInputFile(input, "input"); err != nil {
		return ClipSequenceResult{}, err
	}
	target, err := ResolveOutputTarget(output, "output")
	if err != nil {
		return ClipSequenceResult{}, err
	}
	ext := filepath.Ext(target.Base)
	if ext == "" {
		return ClipSequenceResult{}, &UsageError{Name: "output", HintKey: "extension", Reason: "output filename must include a media extension"}
	}
	if IsExportExt(ext) {
		return ClipSequenceResult{}, &UsageError{Name: "output", HintKey: "media_extension", Reason: "output extension is a timeline export format; use export"}
	}
	sidecarExts := ActiveSidecarExts([]string{input})
	if err := ValidateClipSequenceGuards(input, target, sidecarExts); err != nil {
		return ClipSequenceResult{}, err
	}
	prevContiguous, err := ContiguousClipSequence(target)
	if err != nil {
		return ClipSequenceResult{}, err
	}
	editArgs, err := BuildEditArgs(editOpts)
	if err != nil {
		return ClipSequenceResult{}, err
	}
	renderArgs, err := BuildRenderArgs(renderOpts)
	if err != nil {
		return ClipSequenceResult{}, err
	}
	stage, err := newStagedDir(target)
	if err != nil {
		return ClipSequenceResult{}, err
	}
	defer stage.cleanup()
	if err := stage.observe(sidecarExts, true); err != nil {
		return ClipSequenceResult{}, err
	}

	stagedBase := stage.path(target.Base)
	args := []string{safeFileArg(input)}
	args = append(args, editArgs...)
	args = append(args, renderArgs...)
	args = append(args, "--export", "clip-sequence", "--output", safeFileArg(stagedBase))
	_, warnings, err := c.invoke(ctx, invokeOpts{input: input, output: discardOutput, allowLicense: true, timeout: timeout}, args...)
	if err != nil {
		return ClipSequenceResult{}, err
	}
	entries, err := os.ReadDir(stage.dir)
	if err != nil {
		return ClipSequenceResult{}, &RuntimeError{Reason: "could not read staged clip sequence"}
	}
	var clipNames []string
	for _, entry := range entries {
		if !entry.IsDir() && MatchesClipSequence(target.Base, entry.Name()) {
			clipNames = append(clipNames, entry.Name())
		}
	}
	sortClipSequenceNames(target.Base, clipNames)
	if len(clipNames) == 0 {
		return ClipSequenceResult{}, &RuntimeError{Reason: "auto-editor produced no clip sequence files"}
	}
	plannedClips, clipTargets, err := stage.resolveClipOutputs(input, clipNames)
	if err != nil {
		return ClipSequenceResult{}, err
	}
	stem := target.Base[:len(target.Base)-len(ext)]
	plannedSidecars, err := stage.resolveSidecarOutputs(stem, sidecarExts, clipTargets...)
	if err != nil {
		return ClipSequenceResult{}, err
	}
	published, err := stage.publishOutputs(plannedClips)
	if err != nil {
		return ClipSequenceResult{}, err
	}
	publishedSet := make(map[string]bool, len(published))
	for _, path := range published {
		publishedSet[path] = true
	}
	var removed []string
	for _, prev := range prevContiguous {
		if publishedSet[prev] {
			continue
		}
		if info, statErr := os.Lstat(prev); statErr == nil && info.Mode().IsRegular() {
			if was := stage.before[prev].Info; was == nil || !platform.Unchanged(was, info) {
				return ClipSequenceResult{}, &RuntimeError{Reason: "stale clip changed during rendering"}
			}
			if rmErr := os.Remove(prev); rmErr != nil {
				return ClipSequenceResult{}, &RuntimeError{Reason: "could not remove stale clip file"}
			}
			removed = append(removed, prev)
		}
	}
	sidecars, err := stage.publishOutputs(plannedSidecars)
	if err != nil {
		return ClipSequenceResult{}, err
	}
	return ClipSequenceResult{Files: published, Removed: removed, Sidecars: sidecars, Warnings: warnings}, nil
}
