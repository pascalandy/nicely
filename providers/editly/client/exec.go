package client

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	stdoutLimit    = 4_000_000
	maxVerboseKeep = 80
)

type Client struct {
	call     *provider.Call
	manifest []byte
}

func New(call provider.Call, manifest []byte) *Client {
	return &Client{call: &call, manifest: manifest}
}

func NewDirect() *Client {
	return &Client{}
}

// Compose builds a video or GIF from positional clip operands.
func (c *Client) Compose(ctx context.Context, req ComposeReq) (RenderResult, error) {
	localInputs, _, err := ValidateComposeClips(req.Clips, req.Common.AllowRemoteRequests)
	if err != nil {
		return RenderResult{}, err
	}
	if err := ValidateCommonOpts(req.Common); err != nil {
		return RenderResult{}, err
	}
	outPath := req.Output
	if outPath == "" {
		outPath = DefaultOutputPath
	}
	target, err := ResolveOutputTarget(outPath, "output")
	if err != nil {
		return RenderResult{}, err
	}
	allInputs := append([]string{}, localInputs...)
	if req.Common.FontPath != "" {
		allInputs = append(allInputs, req.Common.FontPath)
	}
	if req.Common.AudioFilePath != "" && !IsHTTPURL(req.Common.AudioFilePath) {
		allInputs = append(allInputs, req.Common.AudioFilePath)
	}
	for _, input := range allInputs {
		if err := ValidateDistinctPaths(input, target, "output"); err != nil {
			return RenderResult{}, err
		}
	}
	staged, err := stageOutput(target)
	if err != nil {
		return RenderResult{}, err
	}
	defer platform.CleanupStage(ctx, staged.dir)

	args, err := BuildCommonArgs(req.Common, staged.path, false)
	if err != nil {
		return RenderResult{}, err
	}
	for _, clip := range req.Clips {
		if _, isTitle := IsTitleClip(clip); isTitle || IsHTTPURL(clip) {
			args = append(args, clip)
		} else {
			args = append(args, fileArg(clip))
		}
	}
	return c.executeRender(ctx, req.Common, target, staged, args)
}

// Render builds a video or GIF from a JSON or JSON5 edit spec file.
func (c *Client) Render(ctx context.Context, req RenderReq) (RenderResult, error) {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return RenderResult{}, err
	}
	spec, err := InspectSpec(req.SpecPath, req.Common.AllowRemoteRequests, req.Output, req.Common)
	if err != nil {
		return RenderResult{}, err
	}
	for _, local := range spec.LocalInputs {
		if err := ValidateInputFile(local, "spec"); err != nil {
			return RenderResult{}, err
		}
	}
	target, err := ResolveOutputTarget(spec.OutPath, "output")
	if err != nil {
		return RenderResult{}, err
	}
	distinctInputs := append([]string{req.SpecPath}, spec.LocalInputs...)
	if req.Common.FontPath != "" {
		distinctInputs = append(distinctInputs, req.Common.FontPath)
	}
	if req.Common.AudioFilePath != "" && !IsHTTPURL(req.Common.AudioFilePath) {
		distinctInputs = append(distinctInputs, req.Common.AudioFilePath)
	}
	for _, input := range distinctInputs {
		if err := ValidateDistinctPaths(input, target, "output"); err != nil {
			return RenderResult{}, err
		}
	}
	staged, err := stageOutput(target)
	if err != nil {
		return RenderResult{}, err
	}
	defer platform.CleanupStage(ctx, staged.dir)

	stagedSpec, err := spec.WriteStagedSpec(staged.path, req.Common)
	if err != nil {
		return RenderResult{}, err
	}
	defer func() { _ = os.Remove(stagedSpec) }()

	commonArgs, err := BuildCommonArgs(req.Common, staged.path, true)
	if err != nil {
		return RenderResult{}, err
	}
	args := append([]string{"--json=" + fileArg(stagedSpec)}, commonArgs...)
	opts := req.Common
	opts.Fast = opts.Fast || spec.Fast
	return c.executeRender(ctx, opts, target, staged, args)
}

func (c *Client) executeRender(ctx context.Context, opts CommonOpts, target OutputTarget, staged *stagedOutput, args []string) (RenderResult, error) {
	raw, err := c.invoke(ctx, opts.Timeout, target.Raw, args)
	if err != nil {
		return RenderResult{}, err
	}
	if err := mapExit(raw); err != nil {
		return RenderResult{}, err
	}
	summary, err := parseSummary(raw.stdout, opts.Verbose)
	if err != nil {
		return RenderResult{}, err
	}
	size, err := staged.publish(ctx)
	if err != nil {
		return RenderResult{}, err
	}
	format := strings.TrimPrefix(strings.ToLower(filepath.Ext(target.Resolved)), ".")
	return RenderResult{
		Output:       target.Raw,
		Format:       format,
		Width:        summary.width,
		Height:       summary.height,
		FPS:          summary.fps,
		SizeBytes:    size,
		Fast:         opts.Fast,
		VerboseLines: summary.verbose,
	}, nil
}

func (c *Client) invoke(ctx context.Context, timeout time.Duration, input string, args []string) (rawResult, error) {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	editlyPath, xvfbPath, err := c.CheckPrograms(ctx)
	if err != nil {
		return rawResult{}, err
	}
	envMap := map[string]string{"LC_ALL": "C"}
	if xvfbPath != "" {
		xvfbArgs := append([]string{"-a", editlyPath}, args...)
		return runRunner(ctx, xvfbPath, xvfbArgs, envMap, timeout)
	}
	declared := false
	if c.call != nil {
		_, declared = c.call.Requirement("editly")
	}
	if !declared {
		return runRunner(ctx, editlyPath, args, envMap, timeout)
	}
	decoded := false
	var raw rawResult
	outcome := wrap.Run(ctx, *c.call, wrap.Program{
		Name: "editly", Args: args, Env: envMap,
		Input: input, Timeout: timeout, OutputLimit: stdoutLimit,
	}, func(ended wrap.Ended) contract.Outcome {
		decoded = true
		raw = rawResult{exit: ended.Exit, stdout: ended.Stdout, stderr: ended.Stderr}
		return contract.Outcome{}
	})
	if !decoded {
		return rawResult{}, &WrapOutcomeError{Outcome: outcome}
	}
	return raw, nil
}

func runRunner(ctx context.Context, path string, args []string, envMap map[string]string, timeout time.Duration) (rawResult, error) {
	stdout := runner.Capture{Limit: stdoutLimit}
	stderr := runner.Capture{Limit: stdoutLimit}
	result, err := runner.Run(ctx, runner.Program{
		Path:   path,
		Args:   args,
		Env:    runner.Environ(os.Environ(), envMap),
		Stdout: &stdout,
		Stderr: &stderr,
		Limit:  timeout,
	})
	switch {
	case err != nil:
		return rawResult{}, &RuntimeError{Reason: "could not start editly"}
	case result.Signal != nil:
		return rawResult{}, &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(result.Signal)}}
	case result.TimedOut:
		return rawResult{}, &RuntimeError{Reason: "editly timed out"}
	case stdout.Over():
		return rawResult{}, &RuntimeError{Reason: "editly stdout exceeded the output limit"}
	}
	return rawResult{exit: result.Exit, stdout: stdout.Bytes(), stderr: stderr.Bytes()}, nil
}

type renderSummary struct {
	width   int
	height  int
	fps     float64
	verbose []string
}

func parseSummary(stdout []byte, keepVerbose bool) (renderSummary, error) {
	var summary renderSummary
	sawDone := false
	lines := textLines(string(stdout))
	for _, line := range lines {
		if w, h, fps, ok := parseDimLine(line); ok {
			summary.width, summary.height, summary.fps = w, h, fps
		}
		if line == "Done. Output file can be found at:" {
			sawDone = true
		}
	}
	if !sawDone || summary.width <= 0 || summary.height <= 0 || summary.fps <= 0 {
		return renderSummary{}, &RuntimeError{Reason: "editly returned unexpected stdout shape"}
	}
	if keepVerbose && len(lines) > 0 {
		if len(lines) > maxVerboseKeep {
			summary.verbose = append([]string{}, lines[len(lines)-maxVerboseKeep:]...)
		} else {
			summary.verbose = lines
		}
	}
	return summary, nil
}

func parseDimLine(line string) (int, int, float64, bool) {
	dims, fpsPart, found := strings.Cut(line, " ")
	if !found {
		return 0, 0, 0, false
	}
	fpsText, hasFPS := strings.CutSuffix(fpsPart, "fps")
	if !hasFPS {
		return 0, 0, 0, false
	}
	wStr, hStr, hasX := strings.Cut(dims, "x")
	if !hasX {
		return 0, 0, 0, false
	}
	w, errW := strconv.Atoi(wStr)
	h, errH := strconv.Atoi(hStr)
	fps, errF := strconv.ParseFloat(fpsText, 64)
	if errW != nil || errH != nil || errF != nil || w <= 0 || h <= 0 || fps <= 0 {
		return 0, 0, 0, false
	}
	return w, h, fps, true
}
