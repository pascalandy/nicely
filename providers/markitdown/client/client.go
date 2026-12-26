// Package client runs markitdown behind typed requests, results, and errors.
//
// markitdown fetches a name that looks like a URI, sends a sound to a web service, and exits 0 after many partial results.
// So the client checks the content before the run, and the Markdown after it.
package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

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

// Convert checks the request in both modes, then writes the Markdown.
func (c Client) Convert(ctx context.Context, call provider.Call, req Request) (Result, error) {
	found, problem := wrap.Check(ctx, call, wrap.Program{Name: program, Env: environment(), Manifest: c.Manifest})
	if problem != nil {
		return Result{}, &OutcomeError{Outcome: *problem}
	}
	j, err := prepare(call, req)
	if err != nil {
		return Result{}, err
	}
	_, statErr := os.Lstat(req.Output)
	res := Result{Format: j.doc.format, Overwrite: statErr == nil}
	if req.DryRun {
		return res, nil
	}
	res.Bytes, err = j.out.Publish(
		func(stage string) error {
			plain, runErr := j.run(ctx, found.Path, stage)
			res.PlainText = plain
			return runErr
		},
		func(r io.Reader) error { return j.verify(r, &res) },
	)
	if err != nil {
		return Result{}, publishError(req.Output, err)
	}
	return res, nil
}

func prepare(call provider.Call, req Request) (*job, error) {
	j := &job{Request: req, path: req.Input}
	if isURI(req.Input) {
		return nil, &UsageError{HintKey: "uri", Value: req.Input}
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

const zipTitle = "Content from the zip file `"

// shapes hold the first text that each converter writes. Another start means that a fallback ran after a failure.
var shapes = map[Format]string{
	FormatCSV: "|", FormatXLS: "## ", FormatXLSX: "## ", FormatMSG: "# Email Message", FormatZIP: zipTitle, FormatPPTX: "<!-- Slide number: ",
}

// verify reads the whole Markdown before its publication.
func (j *job) verify(r io.Reader, res *Result) error {
	text, err := io.ReadAll(r)
	if err != nil {
		return &RuntimeError{Err: err}
	}
	if len(bytes.TrimSpace(text)) == 0 {
		return &SubjectError{Code: CodeEmptyOutput, Subject: j.Input}
	}
	drift := func(what string) error { return &RuntimeError{Err: fmt.Errorf("unexpected Markdown: %s", what)} }
	if !utf8.Valid(text) {
		return drift("not UTF-8")
	}
	format := j.doc.format
	fallback := format != FormatZIP && format != FormatText && bytes.HasPrefix(text, []byte(zipTitle))
	if fallback || !bytes.HasPrefix(bytes.TrimSpace(text), []byte(shapes[format])) {
		if format == FormatCSV {
			// The CSV reader failed, such as on a cell over 131072 characters, and the raw text came out.
			return &SubjectError{Code: CodeInvalidInput, Subject: j.Input}
		}
		return drift("shape of " + string(format))
	}
	res.Lines = bytes.Count(text, []byte("\n"))
	if !bytes.HasSuffix(text, []byte("\n")) {
		res.Lines++
	}
	if format == FormatZIP {
		res.Skipped = skipped(string(text), j.doc.names)
		if res.Files = len(j.doc.names) - len(res.Skipped); res.Files == 0 {
			return &SubjectError{Code: CodeEmptyOutput, Subject: j.Input}
		}
	}
	return nil
}

// skipped returns the files of a ZIP without a heading in the Markdown.
func skipped(text string, names []string) []string {
	headings := map[string]int{}
	for line := range strings.SplitSeq(text, "\n") {
		if name, ok := strings.CutPrefix(line, "## File: "); ok {
			headings[name]++
		}
	}
	missing := []string{}
	for _, name := range names {
		plain := strings.TrimRight(name, " \t")
		if headings[plain] == 0 {
			missing = append(missing, name)
			continue
		}
		headings[plain]--
	}
	return missing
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
