// Package client runs pdftotext through sdk/wrap, and checks the whole output before its publication.
package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const program = "pdftotext"

// Client holds the manifest that declares pdftotext.
type Client struct{ Manifest []byte }

// Request describes one extraction. Verb is the last word of the command.
type Request struct {
	Options
	Verb, Input, Output string
	DryRun, Force       bool
}

// Result describes the published file, or the plan of a dry run.
type Result struct {
	Counts
	// Warnings counts the lines of pdftotext on stderr.
	Warnings int
	// Unencoded counts the characters that the encoding lacks, which pdftotext replaced or dropped.
	Unencoded int
	Bytes     int64
	Replaces  bool
}

func (c Client) program(input string, args ...string) wrap.Program {
	return wrap.Program{Name: program, Args: args, Manifest: c.Manifest, Input: input, Env: map[string]string{"LC_ALL": "C"}}
}

// target checks both paths. It gives the output, and whether a file is there that the call replaces.
func (r Request) target() (platform.FileOutput, bool, error) {
	out := platform.FileOutput{Path: r.Output, Replace: r.Force}
	if err := platform.CheckRegularInput(r.Input); err != nil {
		return out, false, invalid("input", "%s", err)
	}
	if err := platform.CheckDistinctPaths(r.Input, r.Output); err != nil {
		return out, false, invalid("output", "%s", err)
	}
	if err := out.Check(); errors.Is(err, fs.ErrExist) {
		return out, false, &OverwriteRequiredError{r.Output}
	} else if err != nil {
		return out, false, invalid("output", "%s", err)
	}
	_, err := os.Lstat(r.Output)
	return out, err == nil, nil
}

// Write extracts the text into a private folder, checks it, then publishes it. A dry run stops before the publication.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) (Result, error) {
	checkDestination := platform.WatchOutput(r.Output)
	args, err := r.args()
	if err != nil {
		return Result{}, err
	}
	out, replaces, err := r.target()
	if err != nil {
		return Result{}, err
	}
	if _, problem := wrap.Check(ctx, call, c.program(r.Input)); problem != nil {
		return Result{}, &WrapError{*problem}
	}
	if r.DryRun {
		_, res, err := c.read(ctx, call, r, args)
		res.Replaces = replaces
		return res, err
	}
	var data []byte
	var res Result
	// The extraction runs inside Publish, which sees a file that another program puts there meanwhile.
	if err := checkDestination(); r.Force && err != nil {
		return Result{}, mapOutput(r.Output, err)
	}
	_, err = out.Publish(
		func(stage string) (err error) {
			if data, res, err = c.read(ctx, call, r, args); err != nil {
				return err
			}
			return os.WriteFile(stage, data, 0o600)
		},
		func(file io.Reader) error {
			if saved, err := io.ReadAll(file); err != nil || !bytes.Equal(saved, data) {
				return errors.Join(errShape, err)
			}
			return nil
		})
	res.Replaces = replaces
	return res, mapOutput(r.Output, err)
}

// read gives the checked output of one request.
func (c Client) read(ctx context.Context, call provider.Call, r Request, args []string) ([]byte, Result, error) {
	var res Result
	data, warnings, err := c.extract(ctx, call, r.Input, append(slices.Clone(args), "-enc", "UTF-8"))
	if err != nil {
		return nil, res, err
	}
	res.Warnings = warnings
	if data, res.Counts, err = inspect(r.Verb, data); err != nil {
		return nil, res, err
	}
	if res.Words == 0 {
		return nil, res, &NoTextError{r.Input}
	}
	if r.NoPageBreaks || r.Encoding != "" && r.Encoding != "UTF-8" {
		if data, err = c.variant(ctx, call, r, args, data); err != nil {
			return nil, res, err
		}
		res.Unencoded = unencoded(r.Encoding, res.text)
	}
	res.Bytes = int64(len(data))
	return data, res, nil
}

// variant extracts the text again in the form that the caller asked for, and compares it with the checked text.
func (c Client) variant(ctx context.Context, call provider.Call, r Request, args []string, checked []byte) ([]byte, error) {
	encoding := r.Encoding
	if encoding == "" {
		encoding = "UTF-8"
	}
	args = append(slices.Clone(args), "-enc", encoding)
	want := string(checked)
	if r.NoPageBreaks {
		args = append(args, "-nopgbrk")
		want = strings.ReplaceAll(want, "\f", "")
	}
	data, _, err := c.extract(ctx, call, r.Input, args)
	if err != nil {
		return nil, err
	}
	if !same(encoding, data, want) {
		return nil, errShape
	}
	return data, nil
}

// extract gives the whole stdout of one call and the number of its warnings.
// pdftotext exits 0 after a failed write to a file, so it never opens the output itself.
func (c Client) extract(ctx context.Context, call provider.Call, input string, args []string) ([]byte, int, error) {
	dir, err := os.MkdirTemp("", "ncly-poppler-")
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	stage := filepath.Join(dir, "text")
	ended, problem, err := wrap.StreamFile(ctx, call, c.program(input, append(args, "--", platform.FileArg(input), "-")...), stage)
	if problem != nil {
		return nil, 0, &WrapError{*problem}
	}
	if err != nil {
		return nil, 0, err
	}
	warnings, err := mapStderr(input, ended)
	if err != nil {
		return nil, 0, err
	}
	data, err := os.ReadFile(stage)
	return data, warnings, err
}

// Encodings lists the names that pdftotext accepts.
func (c Client) Encodings(ctx context.Context, call provider.Call) ([]string, error) {
	ended, problem := wrap.Exec(ctx, call, c.program("", "-listenc"))
	if problem != nil {
		return nil, &WrapError{*problem}
	}
	lines := strings.Split(strings.TrimSuffix(string(ended.Stdout), "\n"), "\n")
	if ended.Exit != 0 || lines[0] != "Available encodings are:" || len(lines) < 2 {
		return nil, errShape
	}
	for _, name := range lines[1:] {
		if name == "" || strings.ContainsAny(name, " \t") {
			return nil, errShape
		}
	}
	return lines[1:], nil
}
