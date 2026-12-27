// Package client runs ffmpeg and maps its output to typed results.
package client

import (
	"context"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	probeTimeout    = 120 * time.Second
	mediaTimeout    = time.Duration(0)
	largeOutputSize = 16_000_000
)

type outputMode uint8

const (
	discardOutput outputMode = iota
	smallOutput
	largeOutput
)

// Client executes bounded ffmpeg commands and parses typed outputs.
type Client struct {
	call     *provider.Call
	manifest []byte
}

// New constructs a Client bound to a Nicely provider call.
func New(call provider.Call, manifest []byte) *Client {
	return &Client{call: &call, manifest: manifest}
}

// NewDirect constructs a Client that calls ffmpeg directly in tests.
func NewDirect() *Client {
	return &Client{}
}

// ProgressInfo holds parsed fields from ffmpeg -progress pipe:1 output.
type ProgressInfo struct {
	Frame      int64  `json:"frame,omitempty"`
	OutTime    string `json:"out_time,omitempty"`
	OutTimeUS  int64  `json:"out_time_us,omitempty"`
	DupFrames  int64  `json:"dup_frames,omitempty"`
	DropFrames int64  `json:"drop_frames,omitempty"`
	Speed      string `json:"speed,omitempty"`
	Status     string `json:"status,omitempty"`
}

// BenchmarkInfo holds parsed summary metrics from ffmpeg -benchmark output.
type BenchmarkInfo struct {
	UserSeconds float64 `json:"user_seconds"`
	SysSeconds  float64 `json:"sys_seconds"`
	RealSeconds float64 `json:"real_seconds"`
	MaxRSSKiB   int64   `json:"max_rss_kib,omitempty"`
	TaskLines   int     `json:"task_lines,omitempty"`
}

// WriteResult describes a completed media file write operation.
type WriteResult struct {
	Output     string         `json:"output"`
	Outputs    []string       `json:"outputs,omitempty"`
	SizeBytes  int64          `json:"size_bytes,omitempty"`
	Progress   *ProgressInfo  `json:"progress,omitempty"`
	Benchmark  *BenchmarkInfo `json:"benchmark,omitempty"`
	ReportFile string         `json:"report_file,omitempty"`
}

type runSpec struct {
	mode      exitMode
	output    outputMode
	unbounded bool
	input     string
	extraEnv  map[string]string
	args      []string
}

func (c *Client) execRaw(ctx context.Context, spec runSpec) (rawResult, error) {
	env := map[string]string{"LC_ALL": "C"}
	maps.Copy(env, spec.extraEnv)
	timeout := probeTimeout
	if spec.unbounded {
		timeout = mediaTimeout
	}
	p := wrap.Program{
		Name:          "ffmpeg",
		Args:          spec.args,
		Env:           env,
		Input:         spec.input,
		Timeout:       timeout,
		OutputLimit:   wrap.OutputLimit,
		DiscardStdout: spec.output == discardOutput,
	}
	if spec.output == largeOutput {
		p.OutputLimit = largeOutputSize
	}
	var (
		raw rawResult
		err error
	)
	if c.call == nil {
		raw, err = runDirect(ctx, p)
	} else {
		decoded := false
		outcome := wrap.Run(ctx, *c.call, p, func(ended wrap.Ended) contract.Outcome {
			decoded = true
			raw = rawResult{exit: ended.Exit, stdout: ended.Stdout, stderr: ended.Stderr}
			return contract.Outcome{}
		})
		if !decoded {
			err = &WrapOutcomeError{Outcome: outcome}
		}
	}
	if err != nil {
		return rawResult{}, err
	}
	if err := mapExit(spec.mode, raw); err != nil {
		return raw, err
	}
	return raw, nil
}

func runDirect(ctx context.Context, p wrap.Program) (rawResult, error) {
	path, err := exec.LookPath(p.Name)
	if err != nil {
		outcome := contract.Outcome{Errors: []contract.Problem{{Code: contract.PrereqMissing}}}
		return rawResult{}, &WrapOutcomeError{Outcome: outcome}
	}
	stdout := runner.Capture{Limit: p.OutputLimit}
	stderr := runner.Capture{Limit: p.OutputLimit}
	var out io.Writer = &stdout
	if p.DiscardStdout {
		out = io.Discard
	}
	result, err := runner.Run(ctx, runner.Program{
		Path: path, Args: p.Args, Env: runner.Environ(os.Environ(), p.Env),
		Stdout: out, Stderr: &stderr, Limit: p.Timeout,
	})
	switch {
	case err != nil:
		return rawResult{}, &RuntimeError{Reason: "could not start ffmpeg"}
	case result.Signal != nil:
		return rawResult{}, &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(result.Signal)}}
	case result.TimedOut:
		return rawResult{}, &RuntimeError{Reason: "ffmpeg timed out"}
	case stdout.Over():
		return rawResult{}, &RuntimeError{Reason: "ffmpeg stdout exceeded the output limit"}
	}
	return rawResult{exit: result.Exit, stdout: stdout.Bytes(), stderr: stderr.Bytes()}, nil
}

type writeInvocation struct {
	inputs      []string
	output      string
	common      CommonOpts
	extraGlobal []string
	extraEnv    map[string]string
	inputArgs   []string
	outputArgs  []string
	format      string
	direct      bool
}

func (c *Client) runWrite(ctx context.Context, w writeInvocation) (WriteResult, error) {
	if !w.direct && w.format != "image2" {
		if err := ValidateSingleFileOutputFormat(w.format, w.output); err != nil {
			return WriteResult{}, err
		}
	}
	if w.common.ReportFile != "" {
		if err := ValidateDistinctPaths(w.output, w.common.ReportFile, "report-file"); err != nil {
			return WriteResult{}, err
		}
		for _, in := range w.inputs {
			if err := ValidateDistinctPaths(in, w.common.ReportFile, "report-file"); err != nil {
				return WriteResult{}, err
			}
		}
	}
	b, reportStaged, err := prepareCommonArgs(w.common)
	if err != nil {
		return WriteResult{}, err
	}
	defer reportStaged.cleanup()
	maps.Copy(b.env, w.extraEnv)
	capture := discardOutput
	if w.common.Progress {
		capture = smallOutput
	}
	var (
		staged     *stagedOutput
		targetPath = w.output
	)
	if !w.direct {
		if err := ValidateOutputFile(w.output, "output"); err != nil {
			return WriteResult{}, err
		}
		for _, in := range w.inputs {
			if err := ValidateDistinctPaths(in, w.output, "output"); err != nil {
				return WriteResult{}, err
			}
		}
		staged, err = stageOutput(w.output)
		if err != nil {
			return WriteResult{}, err
		}
		defer staged.cleanup()
		targetPath = staged.path
	}

	args := append([]string{}, b.global...)
	args = append(args, w.extraGlobal...)
	if w.direct && w.common.NoOverwrite {
		args = append(args, "-n")
	} else {
		args = append(args, "-y")
	}
	args = append(args, b.input...)
	args = append(args, w.inputArgs...)
	args = append(args, b.output...)
	args = append(args, w.outputArgs...)
	if w.format != "" {
		args = append(args, "-f", w.format)
	}
	args = append(args, fileArg(targetPath))

	primaryInput := ""
	if len(w.inputs) > 0 {
		primaryInput = w.inputs[0]
	}
	raw, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: capture, unbounded: true, input: primaryInput, extraEnv: b.env, args: args,
	})
	if err != nil {
		return WriteResult{}, err
	}
	res := WriteResult{Output: w.output, ReportFile: w.common.ReportFile}
	if w.common.Progress {
		progress, parseErr := parseProgress(string(raw.stdout))
		if parseErr != nil {
			return WriteResult{}, parseErr
		}
		res.Progress = progress
	}
	if w.common.Benchmark || w.common.BenchmarkAll {
		bench, parseErr := parseBenchmark(string(raw.stderr))
		if parseErr != nil {
			return WriteResult{}, parseErr
		}
		res.Benchmark = bench
	}
	if err := staged.publish(ctx); err != nil {
		return WriteResult{}, err
	}
	if err := reportStaged.publish(ctx); err != nil {
		return WriteResult{}, err
	}
	if !w.direct {
		if info, statErr := os.Stat(w.output); statErr == nil {
			res.SizeBytes = info.Size()
		}
	}
	return res, nil
}

func fileArg(path string) string {
	if path == "" || path == "." || filepath.IsAbs(path) {
		return path
	}
	if _, explicit := strings.CutPrefix(path, "./"); explicit {
		return path
	}
	if _, parent := strings.CutPrefix(path, "../"); parent {
		return path
	}
	return "./" + path
}

func missing(name string) *UsageError {
	return &UsageError{Name: name, HintKey: "required", Reason: name + " is required"}
}

func malformed(output string) *RuntimeError {
	return &RuntimeError{Reason: "ffmpeg returned malformed " + output}
}
