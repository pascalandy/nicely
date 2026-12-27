package client

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
)

// EditURL downloads a media URL via yt-dlp into staging and renders to output.
func (c *Client) EditURL(ctx context.Context, rawURL, output string, urlOpts URLOpts, editOpts EditOpts, renderOpts RenderOpts, timeout time.Duration) (EditResult, error) {
	if err := ValidateURL(rawURL); err != nil {
		return EditResult{}, err
	}
	if err := ValidateDownloadTemplate(urlOpts.OutputFormat); err != nil {
		return EditResult{}, err
	}
	ytDlpPath := ""
	if urlOpts.YtDlpLocation != "" {
		var err error
		ytDlpPath, err = ResolveExecutablePath(urlOpts.YtDlpLocation, "yt-dlp-location")
		if err != nil {
			return EditResult{}, err
		}
	} else if err := c.CheckProgram(ctx, "yt-dlp"); err != nil {
		return EditResult{}, err
	}
	target, err := ResolveOutputTarget(output, "output")
	if err != nil {
		return EditResult{}, err
	}
	ext := filepath.Ext(target.Base)
	if ext == "" {
		return EditResult{}, &UsageError{Name: "output", HintKey: "extension", Reason: "output filename must include a media extension"}
	}
	if IsExportExt(ext) {
		return EditResult{}, &UsageError{Name: "output", HintKey: "media_extension", Reason: "output extension is a timeline export format; use export"}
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
	defer platform.CleanupStage(ctx, stage.dir)

	dlTemplate := urlOpts.OutputFormat
	if dlTemplate == "" {
		dlTemplate = "download.%(ext)s"
	}
	dlDir := stage.path("dl")
	if err := os.Mkdir(dlDir, 0o700); err != nil {
		return EditResult{}, &RuntimeError{Reason: "could not create download staging directory"}
	}
	stagedDownload := joinDirBase(dlDir, dlTemplate)
	stagedPath := stage.path("render" + ext)

	args := []string{rawURL, "--output-format", safeFileArg(stagedDownload)}
	args = pairArg(args, "--yt-dlp-location", safeFileArg(ytDlpPath))
	args = append(args, editArgs...)
	args = append(args, renderArgs...)
	args = append(args, "--output", safeFileArg(stagedPath))
	_, warnings, err := c.invoke(ctx, invokeOpts{input: rawURL, output: discardOutput, allowLicense: true, timeout: timeout}, args...)
	if err != nil {
		return EditResult{}, err
	}
	if _, statErr := os.Stat(stagedPath); statErr != nil {
		return EditResult{}, &RuntimeError{Reason: "auto-editor did not write the staged URL output"}
	}
	if err := stage.publishFile(ctx, stagedPath, target); err != nil {
		return EditResult{}, err
	}
	return EditResult{Output: output, Warnings: warnings}, nil
}
