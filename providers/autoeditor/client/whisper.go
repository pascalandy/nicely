package client

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
)

// WhisperCue represents one JSON cue emitted by `auto-editor whisper -f json`.
type WhisperCue struct {
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	Text  string `json:"text"`
}

// WhisperResult holds transcribed output from `auto-editor whisper`.
type WhisperResult struct {
	Input    string       `json:"input"`
	Model    string       `json:"model"`
	Format   string       `json:"format"`
	Text     string       `json:"text"`
	Cues     []WhisperCue `json:"cues,omitempty"`
	Warnings []string     `json:"-"`
}

// WhisperWriteResult holds the published path written by `auto-editor whisper -o`.
type WhisperWriteResult struct {
	Output   string   `json:"output"`
	Format   string   `json:"format"`
	Warnings []string `json:"-"`
}

// WhisperTranscribe transcribes a media file using a local ggml model to stdout.
func (c *Client) WhisperTranscribe(ctx context.Context, input, model string, opts WhisperOpts, timeout time.Duration) (WhisperResult, error) {
	if err := ValidateInputFile(input, "input"); err != nil {
		return WhisperResult{}, err
	}
	if err := ValidateInputFile(model, "model"); err != nil {
		return WhisperResult{}, err
	}
	optArgs, err := BuildWhisperArgs(opts)
	if err != nil {
		return WhisperResult{}, err
	}
	args := append([]string{"whisper", safeFileArg(input), safeFileArg(model)}, optArgs...)
	raw, warnings, err := c.invoke(ctx, invokeOpts{input: input, output: largeOutput, timeout: timeout}, args...)
	if err != nil {
		return WhisperResult{}, err
	}
	format := opts.Format
	if format == "" {
		format = "text"
	}
	res := WhisperResult{
		Input:    input,
		Model:    model,
		Format:   format,
		Text:     string(raw.stdout),
		Warnings: warnings,
	}
	if format == "json" {
		cues, parseErr := parseWhisperJSON(string(raw.stdout))
		if parseErr != nil {
			return WhisperResult{}, parseErr
		}
		res.Cues = cues
	}
	return res, nil
}

// WhisperWrite transcribes a media file to an atomically staged output file.
func (c *Client) WhisperWrite(ctx context.Context, input, model, output string, opts WhisperOpts, timeout time.Duration) (WhisperWriteResult, error) {
	if err := ValidateInputFile(input, "input"); err != nil {
		return WhisperWriteResult{}, err
	}
	if err := ValidateInputFile(model, "model"); err != nil {
		return WhisperWriteResult{}, err
	}
	target, err := ResolveOutputTarget(output, "output")
	if err != nil {
		return WhisperWriteResult{}, err
	}
	if err := ValidateDistinctFromTarget(input, target, "output"); err != nil {
		return WhisperWriteResult{}, err
	}
	if err := ValidateDistinctFromTarget(model, target, "output"); err != nil {
		return WhisperWriteResult{}, err
	}
	optArgs, err := BuildWhisperArgs(opts)
	if err != nil {
		return WhisperWriteResult{}, err
	}
	stage, err := newStagedDir(target)
	if err != nil {
		return WhisperWriteResult{}, err
	}
	defer platform.CleanupStage(ctx, stage.dir)

	ext := filepath.Ext(target.Base)
	stagedPath := stage.path("transcript" + ext)
	args := append([]string{"whisper", safeFileArg(input), safeFileArg(model)}, optArgs...)
	args = append(args, "--output", safeFileArg(stagedPath))
	_, warnings, err := c.invoke(ctx, invokeOpts{input: input, output: discardOutput, timeout: timeout}, args...)
	if err != nil {
		return WhisperWriteResult{}, err
	}
	if _, statErr := os.Stat(stagedPath); statErr != nil {
		return WhisperWriteResult{}, &RuntimeError{Reason: "auto-editor whisper did not write the staged output"}
	}
	if err := stage.publishFile(ctx, stagedPath, target); err != nil {
		return WhisperWriteResult{}, err
	}
	format := opts.Format
	if format == "" {
		format = "text"
	}
	return WhisperWriteResult{Output: output, Format: format, Warnings: warnings}, nil
}

type rawWhisperCue struct {
	Start *int64  `json:"start"`
	End   *int64  `json:"end"`
	Text  *string `json:"text"`
}

func parseWhisperJSON(raw string) ([]WhisperCue, error) {
	cues := []WhisperCue{}
	for line := range strings.SplitSeq(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var cue rawWhisperCue
		if err := json.Unmarshal([]byte(line), &cue); err != nil {
			return nil, malformed("whisper JSON")
		}
		if cue.Start == nil || cue.End == nil || cue.Text == nil {
			return nil, malformed("whisper JSON")
		}
		cues = append(cues, WhisperCue{Start: *cue.Start, End: *cue.End, Text: *cue.Text})
	}
	return cues, nil
}
