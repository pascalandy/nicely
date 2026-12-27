package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/pascalandy/nicely/sdk/platform"
)

var chdirMu sync.Mutex

// AttachmentAddReq configures attaching a file to a Matroska container.
type AttachmentAddReq struct {
	Input    string
	File     string
	Output   string
	MimeType string
	Common   CommonOpts
}

// AttachmentAdd embeds an attachment file into a container.
func (c *Client) AttachmentAdd(ctx context.Context, req AttachmentAddReq) (WriteResult, error) {
	if req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if req.File == "" {
		return WriteResult{}, missing("file")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return WriteResult{}, err
	}
	if err := ValidateInputFile(req.File, "file"); err != nil {
		return WriteResult{}, err
	}
	if err := req.Validate(); err != nil {
		return WriteResult{}, err
	}
	mime := req.MimeType
	if mime == "" {
		mime = "application/octet-stream"
	}
	return c.runWrite(ctx, writeInvocation{
		inputs: []string{req.Input, req.File}, output: req.Output, common: req.Common,
		inputArgs:  []string{"-i", fileArg(req.Input)},
		outputArgs: []string{"-map", "0", "-c", "copy", "-attach", fileArg(req.File), "-metadata:s:t", "mimetype=" + mime},
	})
}

// AttachmentExtractReq configures dumping an embedded attachment stream.
type AttachmentExtractReq struct {
	Input  string
	Output string
	Stream string
	Common CommonOpts
}

// AttachmentExtract dumps one attachment stream via -dump_attachment.
func (c *Client) AttachmentExtract(ctx context.Context, req AttachmentExtractReq) (WriteResult, error) {
	if req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return WriteResult{}, err
	}
	if err := validateWritePaths(req.Input, req.Output); err != nil {
		return WriteResult{}, err
	}
	b, reportStaged, err := prepareCommonArgs(req.Common)
	if err != nil {
		return WriteResult{}, err
	}
	defer reportStaged.cleanup()
	resolved, existingInfo, err := resolveOutputTarget(req.Output, "output")
	if err != nil {
		return WriteResult{}, err
	}
	dir, _ := filepath.Split(resolved)
	if dir == "" {
		dir = "."
	}
	tmpDir, err := os.MkdirTemp(dir, ".ncly-ffmpeg-att-*")
	if err != nil {
		return WriteResult{}, &RuntimeError{Reason: "could not stage ffmpeg attachment directory"}
	}
	defer platform.CleanupStage(ctx, tmpDir)
	payload := filepath.Join(tmpDir, "payload")
	spec := req.Stream
	if spec == "" {
		spec = "t:0"
	}
	args := append([]string{}, b.global...)
	args = append(args, "-y")
	args = append(args, b.input...)
	args = append(args, "-dump_attachment:"+spec, fileArg(payload), "-i", fileArg(req.Input), "-t", "0", "-f", "null", "-")
	if _, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: discardOutput, unbounded: true, input: req.Input, extraEnv: b.env, args: args,
	}); err != nil {
		return WriteResult{}, err
	}
	info, statErr := os.Stat(payload)
	if errors.Is(statErr, os.ErrNotExist) {
		return WriteResult{}, &StreamNotFoundError{Reason: "no matching attachment stream found"}
	}
	if statErr != nil {
		return WriteResult{}, &RuntimeError{Reason: "could not inspect extracted attachment"}
	}
	if existingInfo != nil {
		if err := os.Chmod(payload, existingInfo.Mode().Perm()); err != nil {
			return WriteResult{}, &RuntimeError{Reason: "could not set attachment permissions"}
		}
	}
	files := []platform.StagedFile{{Stage: payload, Path: resolved, Before: existingInfo}}
	if err := publishSet(ctx, files, reportStaged); err != nil {
		return WriteResult{}, err
	}
	return WriteResult{Output: req.Output, SizeBytes: info.Size()}, nil
}

// AttachmentExtractAllReq configures extracting every attachment by filename.
type AttachmentExtractAllReq struct {
	Input     string
	OutputDir string
	Common    CommonOpts
}

// AttachmentExtractAll extracts all attachments via -dump_attachment:t "".
func (c *Client) AttachmentExtractAll(ctx context.Context, req AttachmentExtractAllReq) (WriteResult, error) {
	if req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if req.OutputDir == "" {
		return WriteResult{}, missing("output")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return WriteResult{}, err
	}
	dirInfo, err := os.Stat(req.OutputDir)
	if err != nil || !dirInfo.IsDir() {
		return WriteResult{}, &UsageError{Name: "output", HintKey: "output_directory", Reason: "output must be an existing directory"}
	}
	absInput, err := filepath.Abs(req.Input)
	if err != nil {
		return WriteResult{}, &RuntimeError{Reason: "could not resolve input path"}
	}
	b, reportStaged, err := prepareCommonArgs(req.Common)
	if err != nil {
		return WriteResult{}, err
	}
	defer reportStaged.cleanup()
	physical, err := filepath.EvalSymlinks(req.OutputDir)
	if err != nil {
		return WriteResult{}, &RuntimeError{Reason: "could not resolve attachment output directory"}
	}
	before, err := platform.OutputEntries(physical)
	if err != nil {
		return WriteResult{}, &RuntimeError{Reason: "could not inspect attachment output directory"}
	}
	tmpDir, err := os.MkdirTemp(physical, ".ncly-ffmpeg-attall-*")
	if err != nil {
		return WriteResult{}, &RuntimeError{Reason: "could not create attachment staging directory"}
	}
	defer platform.CleanupStage(ctx, tmpDir)

	args := append([]string{}, b.global...)
	args = append(args, "-y")
	args = append(args, b.input...)
	args = append(args, "-dump_attachment:t", "", "-i", fileArg(absInput), "-t", "0", "-f", "null", "-")

	if err := runInDir(tmpDir, func() error {
		_, runErr := c.execRaw(ctx, runSpec{
			mode: modeNormal, output: discardOutput, unbounded: true, input: req.Input, extraEnv: b.env, args: args,
		})
		return runErr
	}); err != nil {
		return WriteResult{}, err
	}
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		return WriteResult{}, &RuntimeError{Reason: "could not read extracted attachments"}
	}
	inputEntry, err := os.Lstat(req.Input)
	if err != nil {
		return WriteResult{}, err
	}
	var outputs []string
	var files []platform.StagedFile
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := filepath.Base(entry.Name())
		dst := filepath.Join(physical, name)
		// A generated link is itself replaced. Its target may be the input.
		old := before[name]
		if old == nil || old.Mode()&os.ModeSymlink == 0 || os.SameFile(inputEntry, old) {
			if err := ValidateDistinctPaths(req.Input, dst, "output"); err != nil {
				return WriteResult{}, err
			}
		}
		stage := filepath.Join(tmpDir, name)
		if !entry.Type().IsRegular() {
			return WriteResult{}, &RuntimeError{Reason: "attachment is not a regular file"}
		}
		if old != nil && old.Mode().IsRegular() {
			if err := os.Chmod(stage, old.Mode().Perm()); err != nil {
				return WriteResult{}, err
			}
		}
		files = append(files, platform.StagedFile{Stage: stage, Path: dst, Before: before[name], ReplaceLink: true})
		outputs = append(outputs, strings.TrimRight(req.OutputDir, "/")+"/"+name)
	}
	if len(outputs) == 0 {
		return WriteResult{}, &StreamNotFoundError{Reason: "no attachment streams found"}
	}
	if err := publishSet(ctx, files, reportStaged); err != nil {
		return WriteResult{}, err
	}
	return WriteResult{Output: req.OutputDir, Outputs: outputs}, nil
}

func runInDir(dir string, fn func() error) error {
	chdirMu.Lock()
	defer chdirMu.Unlock()
	orig, err := os.Getwd()
	if err != nil {
		return &RuntimeError{Reason: "could not read working directory"}
	}
	if err := os.Chdir(dir); err != nil {
		return &RuntimeError{Reason: "could not enter staging directory"}
	}
	defer func() { _ = os.Chdir(orig) }()
	return fn()
}
