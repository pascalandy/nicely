// Package client runs markitdown behind typed requests, results, and errors.
//
// markitdown fetches a name that looks like a URI, sends a sound to a web service, and exits 0 after many partial results.
// So the client checks the content before the run, and the Markdown after it.
package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "markitdown"
	// Stdin is the input name that stands for the standard input of ncly.
	Stdin = "-"
)

// Client runs markitdown through sdk/runner, because sdk/wrap gives a program no stdin.
type Client struct {
	Manifest []byte
}

// Hints describe a stream to markitdown.
type Hints struct{ Extension, MIMEType, Charset string }

// Request describes one conversion or its dry run.
type Request struct {
	Input, Output string
	// Pipe sends the input to the stdin of markitdown, with the hints.
	Pipe                        bool
	Hints                       Hints
	KeepDataURIs, Force, DryRun bool
}

// Result reports a finished or a planned conversion.
type Result struct {
	Format    Format
	Overwrite bool
	Bytes     int64
	Lines     int
	// Files counts the converted files of a ZIP, and Skipped names the ones that markitdown left out.
	Files   int
	Skipped []string
	// Rounded counts the numbers of a workbook that can have lost digits.
	Rounded int
	// PlainText tells that markitdown dropped the structure of a deeply nested page.
	PlainText bool
}

// job is a checked request.
type job struct {
	Request
	doc  document
	path string
	data []byte
	out  platform.FileOutput
}

// Convert writes the Markdown. A dry run does the whole conversion in a private folder, so it refuses what a run refuses.
func (c Client) Convert(ctx context.Context, call provider.Call, req Request) (Result, error) {
	// The caller allows the replacement of the output as it is now, so its state is taken before any work.
	was, _ := os.Lstat(req.Output)
	found, problem := wrap.Check(ctx, call, wrap.Program{Name: program, Env: environment(), Manifest: c.Manifest})
	if problem != nil {
		return Result{}, &OutcomeError{Outcome: *problem}
	}
	j, err := prepare(call, req)
	if err != nil {
		return Result{}, err
	}
	res := Result{Format: j.doc.format, Overwrite: was != nil}
	produce := func(stage string) error {
		plain, runErr := j.run(ctx, found.Path, stage)
		res.PlainText = plain
		return runErr
	}
	if req.DryRun {
		err = j.rehearse(produce, &res)
	} else {
		res.Bytes, err = j.out.Publish(produce, func(r io.Reader) error {
			// The last step before the replacement looks for a change by another program.
			return errors.Join(j.verify(r, &res), unchanged(req.Output, was, req.Force))
		})
	}
	if err != nil {
		return Result{}, publishError(req.Output, err)
	}
	return res, nil
}

func (j *job) rehearse(produce func(string) error, res *Result) error {
	dir, err := os.MkdirTemp("", "ncly-markitdown-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	stage := filepath.Join(dir, "result.md")
	if err := produce(stage); err != nil {
		return err
	}
	file, err := os.Open(stage)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	return j.verify(file, res)
}

// unchanged refuses to replace a file that another program wrote since the start of the command, also in place.
// Without force, the publication itself refuses a file that came after the start.
func unchanged(path string, was os.FileInfo, force bool) error {
	now, err := os.Lstat(path)
	if was == nil {
		if force && err == nil {
			return platform.ErrOutputChanged
		}
		return nil
	}
	if err != nil || !os.SameFile(was, now) || was.Mode() != now.Mode() || was.Size() != now.Size() || !was.ModTime().Equal(now.ModTime()) {
		return platform.ErrOutputChanged
	}
	return nil
}

func prepare(call provider.Call, req Request) (*job, error) {
	j := &job{Request: req, path: req.Input}
	if isURI(req.Input) {
		return nil, &UsageError{HintKey: "uri", Value: req.Input}
	}
	if !j.Pipe {
		if err := platform.CheckRegularInput(req.Input); err != nil {
			return nil, fileError(req.Input, err)
		}
	}
	format, err := j.hinted()
	if err != nil {
		return nil, err
	}
	if j.Pipe && req.Input == Stdin {
		if call.Mode == contract.Interactive || call.Stdin == nil {
			return nil, &UsageError{HintKey: "stdin", Value: req.Input}
		}
		j.data, err = readAll(call.Stdin, req.Input)
	} else {
		j.data, err = readInput(req.Input, req.Input)
	}
	if err != nil {
		return nil, err
	}
	if format == "" {
		if format, err = sniff(j.data, req.Input); err != nil {
			return nil, err
		}
	}
	if j.Hints.Charset != "" && !format.isText() {
		return nil, &UsageError{HintKey: "charset", Value: j.Hints.Charset}
	}
	if j.doc, err = inspect(j.data, format, j.Hints.Charset, req.Input); err != nil {
		return nil, err
	}
	if strings.HasPrefix(j.Hints.Charset, "utf-16") && hasWideMark(j.data) {
		// Only the plain name takes the mark out of the text.
		j.Hints.Charset = "utf-16"
	}
	if req.Input != Stdin || !j.Pipe {
		if err := platform.CheckDistinctPaths(req.Input, req.Output); err != nil {
			return nil, &UsageError{HintKey: "output", Value: req.Output}
		}
	}
	j.out = platform.FileOutput{Path: req.Output, Replace: req.Force}
	if err := j.out.Check(); err != nil {
		return nil, outputError(req.Output, err)
	}
	return j, nil
}

var mimeShape = regexp.MustCompile(`^[a-z0-9.+-]+/[a-z0-9.+-]+$`)

// hinted checks the hints, writes them in one form, and returns the format that they name.
func (j *job) hinted() (Format, error) {
	if !j.Pipe {
		return fileFormat(j.Input)
	}
	var format Format
	if raw := j.Hints.Extension; raw != "" {
		suffix := "." + strings.TrimPrefix(strings.ToLower(raw), ".")
		known, ok := fileFormats[suffix]
		if slices.Contains(textSuffixes, suffix) {
			known, ok = FormatText, true
		}
		if !ok {
			return "", &UsageError{HintKey: "extension", Value: raw}
		}
		format, j.Hints.Extension = known, suffix
	}
	if raw := j.Hints.MIMEType; raw != "" {
		kind := strings.ToLower(raw)
		known, ok := mimeFormats[kind]
		if !ok || !mimeShape.MatchString(kind) || format != "" && known != format {
			return "", &UsageError{HintKey: "mime_type", Value: raw}
		}
		format, j.Hints.MIMEType = known, kind
	}
	if raw := j.Hints.Charset; raw != "" {
		if j.Hints.Charset = charsetName(raw); j.Hints.Charset == "" {
			return "", &UsageError{HintKey: "charset", Value: raw}
		}
	}
	return format, nil
}

func (j *job) args(stage string) []string {
	args := []string{"--output=" + stage}
	for _, hint := range [][2]string{{"--extension=", j.Hints.Extension}, {"--mime-type=", j.Hints.MIMEType}, {"--charset=", j.Hints.Charset}} {
		if hint[1] != "" {
			args = append(args, hint[0]+hint[1])
		}
	}
	if j.KeepDataURIs {
		args = append(args, "--keep-data-uris")
	}
	if !j.Pipe {
		args = append(args, "--", platform.FileArg(j.path))
	}
	return args
}

// environment keeps markitdown on this machine: no exiftool, and a closed local port for any web request.
func environment() map[string]string {
	env := map[string]string{
		"LC_ALL": "C", "PYTHONUTF8": "1", "PYTHONPATH": "", "PYTHONWARNINGS": "", "EXIFTOOL_PATH": "",
		"NO_PROXY": "", "no_proxy": "",
	}
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY"} {
		env[name], env[strings.ToLower(name)] = "http://127.0.0.1:9", "http://127.0.0.1:9"
	}
	return env
}

// run converts the input into stage, and reports the fallback to plain text.
func (j *job) run(ctx context.Context, path, stage string) (bool, error) {
	stdout, stderr := runner.Capture{Limit: wrap.OutputLimit}, runner.Capture{Limit: wrap.OutputLimit}
	p := runner.Program{Path: path, Args: j.args(stage), Env: runner.Environ(os.Environ(), environment()), Stdout: &stdout, Stderr: &stderr}
	if j.Pipe {
		p.Stdin = bytes.NewReader(j.data)
	}
	ended, err := runner.Run(ctx, p)
	switch {
	case ctx.Err() != nil:
		return false, &OutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(ctx))}}
	case err != nil:
		return false, &RuntimeError{Err: err}
	case ended.Exit != 0:
		return false, mapFailure(j.Input, stdout.Bytes(), stderr.Bytes(), j.Hints.Charset)
	}
	info, err := os.Stat(stage)
	switch {
	case err != nil:
		return false, &RuntimeError{Err: err}
	case info.Size() == 0:
		return false, &SubjectError{Code: CodeEmptyOutput, Subject: j.Input}
	}
	return bytes.Contains(stderr.Bytes(), []byte("Falling back to plain-text extraction")), nil
}

func outputError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &SubjectError{Code: CodeOutputConflict, Subject: path}
	case errors.Is(err, fs.ErrPermission):
		return &SubjectError{Code: CodePermissionDenied, Subject: filepath.Dir(path)}
	}
	return &UsageError{HintKey: "output", Value: path}
}

func publishError(path string, err error) error {
	var outcome *OutcomeError
	var subject *SubjectError
	var usage *UsageError
	var broken *RuntimeError
	if errors.As(err, &outcome) || errors.As(err, &subject) || errors.As(err, &usage) || errors.As(err, &broken) {
		return err
	}
	if errors.Is(err, fs.ErrExist) || errors.Is(err, platform.ErrOutputChanged) || errors.Is(err, fs.ErrPermission) {
		return outputError(path, err)
	}
	return &RuntimeError{Err: err}
}
