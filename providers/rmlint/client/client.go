// Package client prepares local scans and publishes verified rmlint reports.
package client

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
	"golang.org/x/sys/unix"
)

type Request struct {
	Mode, Input, Other, Output string
	Force, Dry                 bool
	Manifest                   []byte
}
type Result struct {
	Equal                          bool
	Digest                         string
	Overwrite                      bool
	Bytes                          int64
	Findings, Originals, Protected int
	Paranoid                       bool
	Unreadable                     Unreadable
	Problem                        *contract.Outcome
}

func (r Request) checkInput(path string, replay bool) error {
	if path == "" || path == "//" || platform.CheckDistinctPaths(path, r.Output) != nil {
		return ErrInput
	}
	info, err := os.Stat(path)
	if err != nil {
		return ErrInput
	}
	if info.IsDir() && !replay {
		if unix.Access(path, unix.R_OK|unix.X_OK) != nil {
			return ErrInput
		}
		return nil
	}
	if platform.CheckRegularInput(path) != nil {
		return ErrInput
	}
	if replay {
		if !strings.HasSuffix(path, ".json") {
			return ErrInput
		}
		f, err := os.Open(path)
		if err != nil {
			return ErrInput
		}
		defer func() { _ = f.Close() }()
		if _, err = decode(f, "replay"); err != nil {
			return ErrInput
		}
	}
	return nil
}

func (r Request) args(stage string) []string {
	types := "duplicates"
	if r.Mode == "duplicate-directories" {
		types = "duplicatedirs"
	}
	if r.Mode == "empty-directories" {
		types = "emptydirs"
	}
	if r.Mode == "empty" {
		types = "emptyfiles"
	}
	if r.Mode == "replay" {
		types = "duplicates,emptyfiles"
	}
	args := []string{"-T", types, "-o", "json:stdout"}
	input := platform.FileArg(r.Input)
	switch r.Mode {
	case "script":
		args = append(args, "-o", "sh:"+stage)
	case "csv":
		args = append(args, "-o", "csv:"+stage)
	case "compare":
		args = append(args, "-p")
	case "protect":
		return append(args, "--", input, "//", platform.FileArg(r.Other))
	case "replay":
		return append(args, "--replay", input, "--", platform.FileArg(r.Other))
	}
	return append(args, "--", input)
}

func (r Request) Run(ctx context.Context, call provider.Call) (res Result, err error) {
	p := wrap.Program{Name: "rmlint", Manifest: r.Manifest, Env: map[string]string{"LC_ALL": "C"}}
	if _, res.Problem = wrap.Check(ctx, call, p); res.Problem != nil {
		return res, nil
	}
	if err = r.checkInput(r.Input, r.Mode == "replay"); err != nil {
		return res, err
	}
	if r.Mode == "protect" || r.Mode == "replay" {
		if err = r.checkInput(r.Other, false); err != nil {
			return res, err
		}
	}
	switch r.Mode {
	case "script", "empty-directories", "duplicate-directories":
		if err = r.checkLocalOutput(); err != nil {
			return res, err
		}
	}
	out := platform.FileOutput{Path: r.Output, Replace: r.Force}
	if err = out.Check(); err != nil {
		if errors.Is(err, fs.ErrExist) {
			res.Overwrite = true
			return res, err
		}
		return res, ErrOutput
	}
	_, statErr := os.Lstat(r.Output)
	res.Overwrite = statErr == nil
	if r.Dry {
		return res, nil
	}

	var report Report
	produce := func(stage string) (e error) {
		switch r.Mode {
		case "replay":
		case "protect":
			res.Unreadable, e = r.findUnreadable(ctx, r.Input, r.Other)
		default:
			res.Unreadable, e = r.findUnreadable(ctx, r.Input)
		}
		if e != nil {
			return e
		}
		p.Args = r.args(stage)
		jsonPath := stage
		if r.Mode == "csv" || r.Mode == "script" {
			jsonPath += ".json"
		}
		end, problem, e := wrap.StreamFile(ctx, call, p, jsonPath)
		if problem != nil {
			res.Problem = problem
			return errReport
		}
		if e != nil {
			return e
		}
		if end.Exit != 0 {
			return mapStderr(r.Mode, string(end.Stderr))
		}
		if r.Mode == "csv" || r.Mode == "script" {
			f, e := os.Open(jsonPath)
			if e != nil {
				return e
			}
			defer func() { _ = f.Close() }()
			report, e = decode(f, r.Mode)
			return e
		}
		return nil
	}
	verify := func(src io.Reader) error {
		if r.Mode == "script" {
			return report.verifyScript(src)
		}
		if r.Mode == "csv" {
			return report.verifyCSV(src)
		}
		var e error
		report, e = decode(src, r.Mode)
		if e == nil && r.Mode == "protect" {
			res.Protected, e = report.protectedOriginals(r.Other)
		}
		return e
	}
	res.Bytes, err = out.Publish(produce, verify)
	res.Findings = len(report.Rows)
	res.Originals = report.Originals
	res.Paranoid = report.Paranoid
	return res, err
}

// Count originals inside the tagged root using resolved paths, even for a symlink.
func (r Report) protectedOriginals(root string) (int, error) {
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return 0, err
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, item := range r.Rows {
		if !*item.Original {
			continue
		}
		rel, e := filepath.Rel(resolved, item.Path)
		if e != nil {
			return 0, e
		}
		if filepath.IsLocal(rel) {
			count++
		}
	}
	return count, nil
}
