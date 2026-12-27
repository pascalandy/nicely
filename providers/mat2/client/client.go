// Package client checks local inputs and decodes mat2 reports.
package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Request carries one operation and its validated options.
type Request struct {
	Manifest                   []byte
	Job, Input, Output, Policy string
	Force, Dry                 bool
}

// Result describes a report or one local publication.
type Result struct {
	Report    string
	Count     int
	Size      int64
	Overwrite bool
}

func (r Request) program(name string, args ...string) wrap.Program {
	return wrap.Program{Name: name, Args: args, Manifest: r.Manifest, Env: map[string]string{"LC_ALL": "C", "PYTHONUTF8": "1"}}
}

func invalid(c provider.Call) *contract.Outcome {
	o := provider.Fail(c, contract.UsageInvalid, "mat2.invalid", "mat2.fix", nil)
	return &o
}

func runtimeFailure(c provider.Call) *contract.Outcome {
	o := provider.Fail(c, contract.Runtime, "mat2.runtime", "mat2.retry", nil)
	return &o
}

func read(path string) ([]byte, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, limit+1))
}

// Run shares input and destination checks between planning and execution.
func (r Request) Run(ctx context.Context, c provider.Call) (Result, *contract.Outcome) {
	var res Result
	if _, p := wrap.Check(ctx, c, r.program("mat2")); p != nil {
		return res, p
	}
	if r.Job == "formats" || r.Job == "dependencies" {
		return r.report(ctx, c)
	}
	if _, p := wrap.Check(ctx, c, r.program("perl")); p != nil {
		return res, p
	}
	if _, p := wrap.Check(ctx, c, r.program("exiftool")); p != nil {
		return res, p
	}
	ext := extension(r.Input)
	if r.Policy == "" {
		r.Policy = "abort"
	} else if ext != ".zip" || (r.Policy != "abort" && r.Policy != "keep" && r.Policy != "omit") {
		return res, invalid(c)
	}
	if r.Job == "show" {
		r.Policy = "keep"
	}
	data, err := read(r.Input)
	if err != nil || len(data) > limit || !valid(ext, data, r.Policy) || r.Job == "lightweight" && ext != ".png" {
		return res, invalid(c)
	}
	if r.Job == "show" {
		return r.report(ctx, c)
	}
	if r.Job != "inplace" && platform.CheckDistinctPaths(r.Input, r.Output) != nil || extension(r.Output) != ext {
		return res, invalid(c)
	}
	out := platform.FileOutput{Path: r.Output}
	err = out.Check()
	res.Overwrite = errors.Is(err, fs.ErrExist)
	if res.Overwrite && !r.Force {
		return res, r.confirmation(c)
	}
	if err != nil && !res.Overwrite {
		return res, invalid(c)
	}
	out.Replace = res.Overwrite && r.Force
	if r.Dry {
		return res, nil
	}
	return r.publish(ctx, c, out, data, res)
}

func (r Request) confirmation(c provider.Call) *contract.Outcome {
	o := provider.Fail(c, contract.ConfirmationRequired, "confirm.required", "confirm.hint", map[string]any{"Path": provider.Display(r.Output)})
	return &o
}

func (r Request) publish(ctx context.Context, c provider.Call, out platform.FileOutput, data []byte, res Result) (Result, *contract.Outcome) {
	var problem *contract.Outcome
	ext := extension(r.Input)
	produce := func(stage string) error {
		if r.Job == "inplace" {
			current, err := read(r.Input)
			if err != nil || !bytes.Equal(current, data) {
				return platform.ErrOutputChanged
			}
		}
		if err := os.WriteFile(stage, data, 0o600); err != nil {
			return err
		}
		args := []string{"--inplace"}
		if r.Job == "lightweight" {
			args = append(args, "--lightweight")
		}
		if ext == ".zip" {
			args = append(args, "--unknown-members", r.Policy)
		}
		end, p := wrap.Exec(ctx, c, r.program("mat2", append(args, platform.FileArg(stage))...))
		problem = p
		if p != nil || end.Exit != 0 || len(end.Stdout) != 0 {
			return fs.ErrInvalid
		}
		return nil
	}
	verify := func(in io.Reader) error {
		b, err := io.ReadAll(io.LimitReader(in, limit+1))
		if err != nil || len(b) > limit || !matches(ext, data, b, r.Policy) {
			return fs.ErrInvalid
		}
		return ctx.Err()
	}
	size, err := out.Publish(produce, verify)
	if errors.Is(err, fs.ErrExist) && !r.Force {
		return res, r.confirmation(c)
	}
	if problem != nil {
		return res, problem
	}
	if err != nil {
		return res, runtimeFailure(c)
	}
	res.Size = size
	return res, nil
}

func (r Request) report(ctx context.Context, c provider.Call) (Result, *contract.Outcome) {
	args := []string{"--list"}
	if r.Job == "dependencies" {
		args = []string{"--check-dependencies"}
	}
	if r.Job == "show" {
		args = []string{"--show", platform.FileArg(r.Input)}
	}
	end, p := wrap.Exec(ctx, c, r.program("mat2", args...))
	if p != nil {
		return Result{}, p
	}
	if end.Exit != 0 {
		return Result{}, runtimeFailure(c)
	}
	report := strings.TrimSpace(string(end.Stdout))
	lines := strings.Split(report, "\n")
	if r.Job == "show" && strings.HasPrefix(report, "No metadata found in ") && len(lines) == 1 && strings.HasSuffix(report, ".") {
		return Result{Report: report}, nil
	}
	if !header(r.Job, lines[0]) || len(lines) < 2 {
		return Result{}, runtimeFailure(c)
	}
	count := 0
	for _, line := range lines[1:] {
		if r.Job == "show" && strings.HasPrefix(line, "[++] Metadata for ") {
			continue
		}
		if !entry(r.Job, line) {
			return Result{}, runtimeFailure(c)
		}
		count++
	}
	if count == 0 {
		return Result{}, runtimeFailure(c)
	}
	return Result{Report: report, Count: count}, nil
}

func header(job, s string) bool {
	switch job {
	case "formats":
		return s == "[+] Supported formats:"
	case "dependencies":
		return strings.HasPrefix(s, "Dependencies for mat2 ") && strings.HasSuffix(s, ":")
	default:
		return strings.HasPrefix(s, "[+] Metadata for ") && strings.HasSuffix(s, ":")
	}
}

func entry(job, s string) bool {
	switch job {
	case "formats":
		return strings.HasPrefix(s, "  - ") && strings.Contains(s, "/") && strings.HasSuffix(s, ")")
	case "dependencies":
		_, v, ok := strings.Cut(s, ": ")
		v = strings.TrimSuffix(strings.TrimSpace(v), " (optional)")
		return ok && strings.HasPrefix(s, "- ") && (v == "yes" || v == "no")
	default:
		return strings.HasPrefix(s, "    ") && strings.Contains(s, ":")
	}
}
