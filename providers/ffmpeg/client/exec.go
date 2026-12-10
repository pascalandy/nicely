// Package client runs ffmpeg and maps its output to typed results.
package client

import (
	"context"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	runTimeout      = 120 * time.Second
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
	UserSeconds float64 `json:"user_seconds,omitempty"`
	SysSeconds  float64 `json:"sys_seconds,omitempty"`
	RealSeconds float64 `json:"real_seconds,omitempty"`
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
	mode     exitMode
	output   outputMode
	input    string
	extraEnv map[string]string
	args     []string
}

func (c *Client) execRaw(ctx context.Context, spec runSpec) (rawResult, error) {
	env := map[string]string{"LC_ALL": "C"}
	maps.Copy(env, spec.extraEnv)
	p := wrap.Program{
		Name:          "ffmpeg",
		Args:          spec.args,
		Env:           env,
		Input:         spec.input,
		Timeout:       runTimeout,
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
	b, err := buildCommonArgs(w.common)
	if err != nil {
		return WriteResult{}, err
	}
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
		if err := staged.closeForFFmpeg(); err != nil {
			return WriteResult{}, err
		}
		targetPath = staged.file.Name()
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
		mode: modeNormal, output: capture, input: primaryInput, extraEnv: b.env, args: args,
	})
	if err != nil {
		return WriteResult{}, err
	}
	if staged != nil {
		if err := staged.publish(); err != nil {
			return WriteResult{}, err
		}
	}
	res := WriteResult{Output: w.output, ReportFile: w.common.ReportFile}
	if !w.direct {
		if info, statErr := os.Stat(w.output); statErr == nil {
			res.SizeBytes = info.Size()
		}
	}
	if w.common.Progress {
		res.Progress = parseProgress(string(raw.stdout))
	}
	if w.common.Benchmark || w.common.BenchmarkAll {
		res.Benchmark = parseBenchmark(string(raw.stderr))
	}
	return res, nil
}

func parseProgress(text string) *ProgressInfo {
	var p ProgressInfo
	found := false
	for line := range strings.SplitSeq(text, "\n") {
		key, val, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		found = true
		switch key {
		case "frame":
			p.Frame, _ = strconv.ParseInt(val, 10, 64)
		case "out_time":
			p.OutTime = val
		case "out_time_us":
			p.OutTimeUS, _ = strconv.ParseInt(val, 10, 64)
		case "dup_frames":
			p.DupFrames, _ = strconv.ParseInt(val, 10, 64)
		case "drop_frames":
			p.DropFrames, _ = strconv.ParseInt(val, 10, 64)
		case "speed":
			p.Speed = val
		case "progress":
			p.Status = val
		}
	}
	if !found {
		return nil
	}
	return &p
}

func parseBenchmark(stderr string) *BenchmarkInfo {
	var b BenchmarkInfo
	found := false
	for line := range strings.SplitSeq(stderr, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "bench:")
		if !ok {
			continue
		}
		found = true
		rest = strings.TrimSpace(rest)
		if val, ok := strings.CutPrefix(rest, "maxrss="); ok {
			val, _ = strings.CutSuffix(val, "KiB")
			b.MaxRSSKiB, _ = strconv.ParseInt(val, 10, 64)
			continue
		}
		if _, ok := strings.CutPrefix(rest, "utime="); ok {
			for field := range strings.FieldsSeq(rest) {
				if v, ok := strings.CutPrefix(field, "utime="); ok {
					v, _ = strings.CutSuffix(v, "s")
					b.UserSeconds, _ = strconv.ParseFloat(v, 64)
				} else if v, ok := strings.CutPrefix(field, "stime="); ok {
					v, _ = strings.CutSuffix(v, "s")
					b.SysSeconds, _ = strconv.ParseFloat(v, 64)
				} else if v, ok := strings.CutPrefix(field, "rtime="); ok {
					v, _ = strings.CutSuffix(v, "s")
					b.RealSeconds, _ = strconv.ParseFloat(v, 64)
				}
			}
			continue
		}
		b.TaskLines++
	}
	if !found {
		return nil
	}
	return &b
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
